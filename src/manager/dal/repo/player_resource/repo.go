package player_resource

import (
	"context"

	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

// Repo 是玩家资源仓储；查询不到时返回空 map 或 nil 记录。
type Repo interface {
	MGetByUserIds(ctx context.Context, userIds []int64) (map[int64]*entity.PlayerResource, value.Error)
	Create(ctx context.Context, resource *entity.PlayerResource) value.Error
	Increment(ctx context.Context, userId int64, delta int64, now int64) value.Error
	Update(ctx context.Context, resource *entity.PlayerResource) value.Error
}
