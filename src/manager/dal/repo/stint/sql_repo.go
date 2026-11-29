package stint

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	dalinternal "mahjong/src/manager/dal/internal"
)

const stintColumns = "id, table_id, user_id, seat_index, entry, exit_resources, start_time, end_time, version, create_time, modify_time"

type sqlRepo struct {
	db *sql.DB
}

// NewSQLRepo 返回基于 MySQL 的在座记录仓储。
func NewSQLRepo(db *sql.DB) Repo {
	return &sqlRepo{db: db}
}

func (r *sqlRepo) MGetById(ctx context.Context, id string) (*entity.Stint, value.Error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+stintColumns+" FROM stints WHERE id = ?", id)
	current, err := scanStint(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, dalinternal.SQLInternal("get stint by id", err)
	}
	return current, nil
}

func (r *sqlRepo) MGetOpenByTableAndUser(ctx context.Context, tableId string, userId int64) (*entity.Stint, value.Error) {
	row := r.db.QueryRowContext(ctx,
		"SELECT "+stintColumns+" FROM stints WHERE table_id = ? AND user_id = ? AND end_time = 0 ORDER BY start_time DESC LIMIT 1",
		tableId, userId)
	current, err := scanStint(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, dalinternal.SQLInternal("get open stint", err)
	}
	return current, nil
}

func (r *sqlRepo) MGetOpen(ctx context.Context) ([]*entity.Stint, value.Error) {
	return r.queryStints(ctx, "SELECT "+stintColumns+" FROM stints WHERE end_time = 0 ORDER BY start_time")
}

func (r *sqlRepo) MaxNumericTableId(ctx context.Context) (uint64, value.Error) {
	var highest uint64
	err := r.db.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(CAST(table_id AS UNSIGNED)), 0)
		FROM stints
		WHERE table_id REGEXP '^[1-9][0-9]{0,19}$'
	`).Scan(&highest)
	if err != nil {
		return 0, dalinternal.SQLInternal("load highest numeric table id", err)
	}
	return highest, nil
}

func (r *sqlRepo) MGetByTableId(ctx context.Context, tableId string) ([]*entity.Stint, value.Error) {
	return r.queryStints(ctx, "SELECT "+stintColumns+" FROM stints WHERE table_id = ? ORDER BY start_time", tableId)
}

func (r *sqlRepo) MGetByUserId(ctx context.Context, userId int64) ([]*entity.Stint, value.Error) {
	return r.queryStints(ctx, "SELECT "+stintColumns+" FROM stints WHERE user_id = ? ORDER BY start_time DESC", userId)
}

func (r *sqlRepo) Create(ctx context.Context, current *entity.Stint) value.Error {
	if err := validateStint(current); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx,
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

func (r *sqlRepo) Update(ctx context.Context, current *entity.Stint) value.Error {
	if err := validateStint(current); err != nil {
		return err
	}
	if current.EndTime <= 0 {
		return dalinternal.ParamError("stint end time is required")
	}
	result, err := r.db.ExecContext(ctx,
		"UPDATE stints SET exit_resources = ?, end_time = ?, version = version + 1, modify_time = ? WHERE id = ? AND version = ?",
		current.ExitCoins, current.EndTime, current.ModifyTime, current.Id, current.Version)
	if err != nil {
		return dalinternal.SQLInternal("update stint", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return dalinternal.SQLInternal("read stint rows", err)
	}
	if affected == 0 {
		return status_code.ActionNotAllowed.ToError("stint version conflict")
	}
	current.Version++
	return nil
}

func (r *sqlRepo) queryStints(ctx context.Context, query string, args ...any) ([]*entity.Stint, value.Error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, dalinternal.SQLInternal("query stints", err)
	}
	defer rows.Close()

	current := make([]*entity.Stint, 0)
	for rows.Next() {
		stint, scanErr := scanStint(rows)
		if scanErr != nil {
			return nil, dalinternal.SQLInternal("scan stint", scanErr)
		}
		current = append(current, stint)
	}
	if err := rows.Err(); err != nil {
		return nil, dalinternal.SQLInternal("iterate stints", err)
	}
	return current, nil
}

func validateStint(current *entity.Stint) value.Error {
	if current == nil || strings.TrimSpace(current.Id) == "" || strings.TrimSpace(current.TableId) == "" {
		return dalinternal.ParamError("invalid stint")
	}
	if current.UserId <= 0 {
		return dalinternal.ParamError("invalid stint user")
	}
	if current.SeatIndex < 0 || current.SeatIndex >= constant.SeatCount {
		return dalinternal.ParamError("invalid stint seat")
	}
	if current.StartTime <= 0 {
		return dalinternal.ParamError("invalid stint start time")
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanStint(scanner rowScanner) (*entity.Stint, error) {
	current := &entity.Stint{}
	if err := scanner.Scan(
		&current.Id,
		&current.TableId,
		&current.UserId,
		&current.SeatIndex,
		&current.Entry,
		&current.ExitCoins,
		&current.StartTime,
		&current.EndTime,
		&current.Version,
		&current.CreateTime,
		&current.ModifyTime,
	); err != nil {
		return nil, err
	}
	return current, nil
}
