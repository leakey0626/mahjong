package player_resource

import (
	"context"
	"database/sql"
	"strings"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	dalinternal "mahjong/src/manager/dal/internal"
)

const resourceColumns = "user_id, coins, version, create_time, modify_time"

type sqlRepo struct {
	db *sql.DB
}

// NewSQLRepo 返回基于 MySQL 的玩家资源仓储。
func NewSQLRepo(db *sql.DB) Repo {
	return &sqlRepo{db: db}
}

func (r *sqlRepo) MGetByUserIds(ctx context.Context, userIds []int64) (map[int64]*entity.PlayerResource, value.Error) {
	result := make(map[int64]*entity.PlayerResource, len(userIds))
	placeholders := make([]string, 0, len(userIds))
	args := make([]any, 0, len(userIds))
	for _, userId := range userIds {
		if userId <= 0 {
			continue
		}
		placeholders = append(placeholders, "?")
		args = append(args, userId)
	}
	if len(args) == 0 {
		return result, nil
	}

	query := "SELECT " + resourceColumns + " FROM player_resources WHERE user_id IN (" + strings.Join(placeholders, ",") + ")"
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, dalinternal.SQLInternal("query player resources", err)
	}
	defer rows.Close()

	for rows.Next() {
		resource := &entity.PlayerResource{}
		if err := rows.Scan(&resource.UserId, &resource.Coins, &resource.Version, &resource.CreateTime, &resource.ModifyTime); err != nil {
			return nil, dalinternal.SQLInternal("scan player resource", err)
		}
		result[resource.UserId] = resource
	}
	if err := rows.Err(); err != nil {
		return nil, dalinternal.SQLInternal("iterate player resources", err)
	}
	return result, nil
}

func (r *sqlRepo) Create(ctx context.Context, resource *entity.PlayerResource) value.Error {
	if resource == nil || resource.UserId <= 0 {
		return dalinternal.ParamError("invalid player resource")
	}
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO player_resources (user_id, coins, version, create_time, modify_time) VALUES (?, ?, 1, ?, ?)",
		resource.UserId, resource.Coins, resource.CreateTime, resource.ModifyTime)
	if err != nil {
		if dalinternal.IsDuplicateKey(err) {
			return status_code.AlreadyExists.ToError("player resource already exists")
		}
		return dalinternal.SQLInternal("create player resource", err)
	}
	return nil
}

func (r *sqlRepo) Increment(ctx context.Context, userId int64, delta int64, now int64) value.Error {
	if userId <= 0 || userId >= constant.BotUserIDBase || now <= 0 {
		return dalinternal.ParamError("invalid player resource increment")
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO player_resources (user_id, coins, version, create_time, modify_time) VALUES (?, ?, 1, ?, ?)
		 ON DUPLICATE KEY UPDATE coins = coins + VALUES(coins), version = version + 1, modify_time = VALUES(modify_time)`,
		userId, delta, now, now)
	if err != nil {
		return dalinternal.SQLInternal("increment player resource", err)
	}
	return nil
}

func (r *sqlRepo) Update(ctx context.Context, resource *entity.PlayerResource) value.Error {
	if resource == nil || resource.UserId <= 0 {
		return dalinternal.ParamError("invalid player resource")
	}
	result, err := r.db.ExecContext(ctx,
		"UPDATE player_resources SET coins = ?, version = version + 1, modify_time = ? WHERE user_id = ? AND version = ?",
		resource.Coins, resource.ModifyTime, resource.UserId, resource.Version)
	if err != nil {
		return dalinternal.SQLInternal("update player resource", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return dalinternal.SQLInternal("read player resource rows", err)
	}
	if affected == 0 {
		return status_code.ActionNotAllowed.ToError("player resource version conflict")
	}
	resource.Version++
	return nil
}
