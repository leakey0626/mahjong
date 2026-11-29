package user

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	dalinternal "mahjong/src/manager/dal/internal"
)

const userColumns = "id, nickname, avatar, password_hash, version, create_time, modify_time"

type sqlRepo struct {
	db *sql.DB
}

// NewSQLRepo 返回基于 MySQL 的账号仓储。
func NewSQLRepo(db *sql.DB) Repo {
	return &sqlRepo{db: db}
}

func (r *sqlRepo) MGetByIds(ctx context.Context, ids []int64) (map[int64]*entity.User, value.Error) {
	result := make(map[int64]*entity.User, len(ids))
	placeholders := make([]string, 0, len(ids))
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		placeholders = append(placeholders, "?")
		args = append(args, id)
	}
	if len(args) == 0 {
		return result, nil
	}

	query := "SELECT " + userColumns + " FROM users WHERE id IN (" + strings.Join(placeholders, ",") + ")"
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, dalinternal.SQLInternal("query users by ids", err)
	}
	defer rows.Close()

	for rows.Next() {
		user, scanErr := scanUser(rows)
		if scanErr != nil {
			return nil, dalinternal.SQLInternal("scan user", scanErr)
		}
		result[user.Id] = user
	}
	if err := rows.Err(); err != nil {
		return nil, dalinternal.SQLInternal("iterate users", err)
	}
	return result, nil
}

func (r *sqlRepo) MGetById(ctx context.Context, id int64) (*entity.User, value.Error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE id = ?", id)
	user, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, dalinternal.SQLInternal("get user by id", err)
	}
	return user, nil
}

func (r *sqlRepo) MGetByNickname(ctx context.Context, nickname string) (*entity.User, value.Error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE nickname = ?", nickname)
	user, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, dalinternal.SQLInternal("get user by nickname", err)
	}
	return user, nil
}

func (r *sqlRepo) MaxId(ctx context.Context) (int64, value.Error) {
	var maxId int64
	if err := r.db.QueryRowContext(ctx, "SELECT COALESCE(MAX(id), 0) FROM users").Scan(&maxId); err != nil {
		return 0, dalinternal.SQLInternal("query max user id", err)
	}
	return maxId, nil
}

func (r *sqlRepo) Create(ctx context.Context, user *entity.User) (int64, value.Error) {
	if user == nil || strings.TrimSpace(user.Nickname) == "" || user.PasswordHash == "" {
		return 0, dalinternal.ParamError("invalid user")
	}
	result, err := r.db.ExecContext(ctx,
		"INSERT INTO users (nickname, avatar, password_hash, version, create_time, modify_time) VALUES (?, ?, ?, 1, ?, ?)",
		user.Nickname, user.Avatar, user.PasswordHash, user.CreateTime, user.ModifyTime)
	if err != nil {
		if dalinternal.IsDuplicateKey(err) {
			return 0, status_code.AlreadyExists.ToError("nickname already exists")
		}
		return 0, dalinternal.SQLInternal("create user", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, dalinternal.SQLInternal("read created user id", err)
	}
	user.Id = id
	return id, nil
}

func (r *sqlRepo) UpdateAvatar(ctx context.Context, userId int64, avatar string, now int64) value.Error {
	result, err := r.db.ExecContext(ctx,
		"UPDATE users SET avatar = ?, version = version + 1, modify_time = ? WHERE id = ?",
		avatar, now, userId)
	if err != nil {
		return dalinternal.SQLInternal("update user avatar", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return dalinternal.SQLInternal("read updated user count", err)
	}
	if affected == 0 {
		return status_code.RecordNotFound.ToError("user not found")
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanUser(scanner rowScanner) (*entity.User, error) {
	user := &entity.User{}
	if err := scanner.Scan(
		&user.Id,
		&user.Nickname,
		&user.Avatar,
		&user.PasswordHash,
		&user.Version,
		&user.CreateTime,
		&user.ModifyTime,
	); err != nil {
		return nil, err
	}
	return user, nil
}
