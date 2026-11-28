package handsettlement

import (
	"context"
	"database/sql"

	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	dalinternal "mahjong/src/manager/dal/internal"
)

const (
	settlementColumns = "hand_id, table_id, stint_id, user_id, seat_index, delta_coins, end_reason, won, fan_total, multiplier, hua_zhu, create_time"
	maxListLimit      = 100
)

type sqlRepo struct {
	db *sql.DB
}

// NewSQLRepo 返回基于 MySQL 的结算历史仓储。
func NewSQLRepo(db *sql.DB) Repo {
	return &sqlRepo{db: db}
}

func (r *sqlRepo) ListByUser(ctx context.Context, userId int64, limit int) ([]*entity.HandSettlement, value.Error) {
	if userId <= 0 {
		return nil, dalinternal.ParamError("invalid settlement user")
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+settlementColumns+" FROM hand_settlements WHERE user_id = ? ORDER BY create_time DESC, hand_id DESC LIMIT ?",
		userId, limit)
	if err != nil {
		return nil, dalinternal.SQLInternal("query hand settlements", err)
	}
	defer rows.Close()

	result := make([]*entity.HandSettlement, 0)
	for rows.Next() {
		current := &entity.HandSettlement{}
		var won, huaZhu int
		if err := rows.Scan(
			&current.HandId,
			&current.TableId,
			&current.StintId,
			&current.UserId,
			&current.SeatIndex,
			&current.DeltaCoins,
			&current.EndReason,
			&won,
			&current.FanTotal,
			&current.Multiplier,
			&huaZhu,
			&current.CreateTime,
		); err != nil {
			return nil, dalinternal.SQLInternal("scan hand settlement", err)
		}
		current.Won = won != 0
		current.HuaZhu = huaZhu != 0
		result = append(result, current)
	}
	if err := rows.Err(); err != nil {
		return nil, dalinternal.SQLInternal("iterate hand settlements", err)
	}
	return result, nil
}
