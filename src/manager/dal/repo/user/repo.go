package user

import (
	"context"

	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

// Repo 是账号仓储；查询不到时返回 nil 记录与 nil 错误。
type Repo interface {
	MGetByIds(ctx context.Context, ids []int64) (map[int64]*entity.User, value.Error)
	MGetById(ctx context.Context, id int64) (*entity.User, value.Error)
	MGetByNickname(ctx context.Context, nickname string) (*entity.User, value.Error)
	MaxId(ctx context.Context) (int64, value.Error)
	Create(ctx context.Context, user *entity.User) (int64, value.Error)
	UpdateAvatar(ctx context.Context, userId int64, avatar string, now int64) value.Error
}
