package stint

import (
	"context"

	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

// Repo 是在座记录仓储；查询不到时返回空列表或 nil 记录。
type Repo interface {
	MGetById(ctx context.Context, id string) (*entity.Stint, value.Error)
	MGetOpenByTableAndUser(ctx context.Context, tableId string, userId int64) (*entity.Stint, value.Error)
	MGetOpen(ctx context.Context) ([]*entity.Stint, value.Error)
	MaxNumericTableId(ctx context.Context) (uint64, value.Error)
	MGetByTableId(ctx context.Context, tableId string) ([]*entity.Stint, value.Error)
	MGetByUserId(ctx context.Context, userId int64) ([]*entity.Stint, value.Error)
	Create(ctx context.Context, stint *entity.Stint) value.Error
	Update(ctx context.Context, stint *entity.Stint) value.Error
}
