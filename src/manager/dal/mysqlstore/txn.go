package mysqlstore

import (
	"context"
	"database/sql"
	"errors"
	"sort"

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

func (s *txnService) SettleStint(ctx context.Context, param txn.StintSettleParam) value.Error {
	if param.StintId == "" || param.Now <= 0 {
		return status_code.ParamInvalid.ToError("invalid stint settle param")
	}
	return s.withTx(ctx, func(tx *sql.Tx) value.Error {
		return settleLockedStint(ctx, tx, param.StintId, param.ExitCoins, param.Now)
	})
}

func (s *txnService) EndTable(ctx context.Context, param txn.TableEndParam) value.Error {
	if param.Now <= 0 {
		return status_code.ParamInvalid.ToError("invalid table end param")
	}
	if len(param.Stints) == 0 {
		return nil
	}

	entries := make(map[string]int64, len(param.Stints))
	ids := make([]string, 0, len(param.Stints))
	for _, current := range param.Stints {
		if current == nil || current.Id == "" {
			return status_code.ParamInvalid.ToError("invalid table end stint")
		}
		if _, exists := entries[current.Id]; exists {
			return status_code.ParamInvalid.ToError("duplicate table end stint")
		}
		entries[current.Id] = current.ExitCoins
		ids = append(ids, current.Id)
	}
	sort.Strings(ids)

	return s.withTx(ctx, func(tx *sql.Tx) value.Error {
		for _, id := range ids {
			if err := settleLockedStint(ctx, tx, id, entries[id], param.Now); err != nil {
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

func settleLockedStint(ctx context.Context, tx *sql.Tx, stintId string, exitCoins int64, now int64) value.Error {
	var userId int64
	var entry int64
	var endTime int64
	err := tx.QueryRowContext(ctx,
		"SELECT user_id, entry, end_time FROM stints WHERE id = ? FOR UPDATE", stintId).
		Scan(&userId, &entry, &endTime)
	if errors.Is(err, sql.ErrNoRows) {
		return status_code.RecordNotFound.ToError("stint not found")
	}
	if err != nil {
		return dalinternal.SQLInternal("lock stint", err)
	}
	if endTime != 0 {
		return nil
	}

	if _, err := tx.ExecContext(ctx,
		"UPDATE stints SET exit_resources = ?, end_time = ?, version = version + 1, modify_time = ? WHERE id = ?",
		exitCoins, now, now, stintId); err != nil {
		return dalinternal.SQLInternal("settle stint", err)
	}
	delta := exitCoins - entry
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO player_resources (user_id, coins, version, create_time, modify_time) VALUES (?, ?, 1, ?, ?)
		 ON DUPLICATE KEY UPDATE coins = coins + VALUES(coins), version = version + 1, modify_time = VALUES(modify_time)`,
		userId, delta, now, now); err != nil {
		return dalinternal.SQLInternal("apply stint delta", err)
	}
	return nil
}

var _ txn.Service = (*txnService)(nil)
