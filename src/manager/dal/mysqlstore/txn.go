package mysqlstore

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"

	"mahjong/src/constant"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	dalinternal "mahjong/src/manager/dal/internal"
	"mahjong/src/manager/dal/txn"
)

type txnService struct {
	db *sql.DB
}

func newTxnService(db *sql.DB) txn.Service {
	return &txnService{db: db}
}

func (s *txnService) CreateStint(ctx context.Context, param txn.StintCreateParam) value.Error {
	current := param.Stint
	if current == nil || current.Id == "" || current.TableId == "" || current.UserId <= 0 || current.StartTime <= 0 {
		return status_code.ParamInvalid.ToError("invalid stint")
	}
	if current.SeatIndex < 0 || current.SeatIndex >= constant.SeatCount {
		return status_code.ParamInvalid.ToError("invalid stint seat")
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO stints (id, table_id, user_id, seat_index, entry, exit_resources, start_time, end_time, version, create_time, modify_time)
		 VALUES (?, ?, ?, ?, ?, 0, ?, 0, 1, ?, ?)`,
		current.Id, current.TableId, current.UserId, current.SeatIndex, current.Entry,
		current.StartTime, current.CreateTime, current.ModifyTime)
	if err != nil {
		if dalinternal.IsDuplicateKey(err) {
			return status_code.AlreadyExists.ToError("stint already exists")
		}
		return dalinternal.SQLInternal("create stint", err)
	}
	return nil
}

func (s *txnService) SettleHand(ctx context.Context, param txn.HandSettleParam) (map[int64]int64, value.Error) {
	if err := validateHandSettle(param); err != nil {
		return nil, err
	}
	balances := make(map[int64]int64, len(param.Entries))
	if len(param.Entries) == 0 {
		return balances, nil
	}
	entries := append([]txn.HandSettleEntry(nil), param.Entries...)
	sort.Slice(entries, func(i int, j int) bool { return entries[i].UserId < entries[j].UserId })

	txErr := s.withTx(ctx, func(tx *sql.Tx) value.Error {
		for _, entry := range entries {
			saved, err := settlementExists(ctx, tx, param.HandId, entry.UserId)
			if err != nil {
				return err
			}
			if !saved {
				if err := insertSettlement(ctx, tx, param, entry); err != nil {
					return err
				}
				if err := accumulateStint(ctx, tx, entry, param.Now); err != nil {
					return err
				}
				if err := applyCoins(ctx, tx, entry.UserId, entry.DeltaCoins, param.Now); err != nil {
					return err
				}
			}
			coins, err := readCoins(ctx, tx, entry.UserId)
			if err != nil {
				return err
			}
			balances[entry.UserId] = coins
		}
		return nil
	})
	if txErr != nil {
		return nil, txErr
	}
	return balances, nil
}

func (s *txnService) CloseStint(ctx context.Context, param txn.StintCloseParam) value.Error {
	if strings.TrimSpace(param.StintId) == "" || param.Now <= 0 {
		return status_code.ParamInvalid.ToError("invalid stint close param")
	}
	return s.withTx(ctx, func(tx *sql.Tx) value.Error {
		return closeLockedStint(ctx, tx, param.StintId, param.Now)
	})
}

func (s *txnService) CloseTable(ctx context.Context, param txn.TableCloseParam) value.Error {
	if param.Now <= 0 {
		return status_code.ParamInvalid.ToError("invalid table close param")
	}
	if len(param.StintIds) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(param.StintIds))
	ids := make([]string, 0, len(param.StintIds))
	for _, id := range param.StintIds {
		if strings.TrimSpace(id) == "" {
			return status_code.ParamInvalid.ToError("invalid table close stint")
		}
		if _, exists := seen[id]; exists {
			return status_code.ParamInvalid.ToError("duplicate table close stint")
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	sort.Strings(ids)

	return s.withTx(ctx, func(tx *sql.Tx) value.Error {
		for _, id := range ids {
			if err := closeLockedStint(ctx, tx, id, param.Now); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *txnService) withTx(ctx context.Context, fn func(tx *sql.Tx) value.Error) value.Error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return dalinternal.SQLInternal("begin transaction", err)
	}
	if txErr := fn(tx); txErr != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			return dalinternal.SQLInternal("rollback transaction", rollbackErr)
		}
		return txErr
	}
	if err := tx.Commit(); err != nil {
		return dalinternal.SQLInternal("commit transaction", err)
	}
	return nil
}

func validateHandSettle(param txn.HandSettleParam) value.Error {
	if strings.TrimSpace(param.HandId) == "" || strings.TrimSpace(param.TableId) == "" {
		return status_code.ParamInvalid.ToError("invalid hand settlement")
	}
	if param.Now <= 0 {
		return status_code.ParamInvalid.ToError("invalid hand settlement time")
	}
	if len(param.Entries) > constant.SeatCount {
		return status_code.ParamInvalid.ToError("too many hand settlement entries")
	}
	users := make(map[int64]struct{}, len(param.Entries))
	seats := make(map[int]struct{}, len(param.Entries))
	for _, entry := range param.Entries {
		if entry.UserId <= 0 || entry.UserId >= constant.BotUserIDBase {
			return status_code.ParamInvalid.ToError("invalid hand settlement user")
		}
		if entry.SeatIndex < 0 || entry.SeatIndex >= constant.SeatCount {
			return status_code.ParamInvalid.ToError("invalid hand settlement seat")
		}
		if strings.TrimSpace(entry.StintId) == "" {
			return status_code.ParamInvalid.ToError("invalid hand settlement stint")
		}
		if _, exists := users[entry.UserId]; exists {
			return status_code.ParamInvalid.ToError("duplicate hand settlement user")
		}
		if _, exists := seats[entry.SeatIndex]; exists {
			return status_code.ParamInvalid.ToError("duplicate hand settlement seat")
		}
		users[entry.UserId] = struct{}{}
		seats[entry.SeatIndex] = struct{}{}
	}
	return nil
}

func settlementExists(ctx context.Context, tx *sql.Tx, handId string, userId int64) (bool, value.Error) {
	var one int
	err := tx.QueryRowContext(ctx,
		"SELECT 1 FROM hand_settlements WHERE hand_id = ? AND user_id = ? FOR UPDATE", handId, userId).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, dalinternal.SQLInternal("lock hand settlement", err)
	}
	return true, nil
}

func insertSettlement(ctx context.Context, tx *sql.Tx, param txn.HandSettleParam, entry txn.HandSettleEntry) value.Error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO hand_settlements (hand_id, table_id, stint_id, user_id, seat_index, delta_coins, end_reason, won, fan_total, multiplier, hua_zhu, create_time)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		param.HandId, param.TableId, entry.StintId, entry.UserId, entry.SeatIndex, entry.DeltaCoins,
		int64(param.Reason), boolToInt(entry.Won), entry.FanTotal, entry.Multiplier, boolToInt(entry.HuaZhu), param.Now)
	if err != nil {
		return dalinternal.SQLInternal("insert hand settlement", err)
	}
	return nil
}

func accumulateStint(ctx context.Context, tx *sql.Tx, entry txn.HandSettleEntry, now int64) value.Error {
	result, err := tx.ExecContext(ctx,
		"UPDATE stints SET exit_resources = exit_resources + ?, version = version + 1, modify_time = ? WHERE id = ?",
		entry.DeltaCoins, now, entry.StintId)
	if err != nil {
		return dalinternal.SQLInternal("accumulate stint resources", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return dalinternal.SQLInternal("read stint rows", err)
	}
	if affected == 0 {
		return status_code.RecordNotFound.ToError("stint not found")
	}
	return nil
}

func applyCoins(ctx context.Context, tx *sql.Tx, userId int64, delta int64, now int64) value.Error {
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO player_resources (user_id, coins, version, create_time, modify_time) VALUES (?, ?, 1, ?, ?)
		 ON DUPLICATE KEY UPDATE coins = coins + VALUES(coins), version = version + 1, modify_time = VALUES(modify_time)`,
		userId, delta, now, now); err != nil {
		return dalinternal.SQLInternal("apply hand settlement", err)
	}
	return nil
}

func readCoins(ctx context.Context, tx *sql.Tx, userId int64) (int64, value.Error) {
	var coins int64
	err := tx.QueryRowContext(ctx, "SELECT coins FROM player_resources WHERE user_id = ?", userId).Scan(&coins)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, dalinternal.SQLInternal("read player coins", err)
	}
	return coins, nil
}

func closeLockedStint(ctx context.Context, tx *sql.Tx, stintId string, now int64) value.Error {
	result, err := tx.ExecContext(ctx,
		"UPDATE stints SET end_time = ?, version = version + 1, modify_time = ? WHERE id = ? AND end_time = 0",
		now, now, stintId)
	if err != nil {
		return dalinternal.SQLInternal("close stint", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return dalinternal.SQLInternal("read stint rows", err)
	}
	if affected > 0 {
		return nil
	}
	var one int
	err = tx.QueryRowContext(ctx, "SELECT 1 FROM stints WHERE id = ?", stintId).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return status_code.RecordNotFound.ToError("stint not found")
	}
	if err != nil {
		return dalinternal.SQLInternal("read stint", err)
	}
	return nil
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

var _ txn.Service = (*txnService)(nil)
