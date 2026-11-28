package handsettlement

import (
	"context"

	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

// Repo 是已落库的单手结算仓储；查询不到时返回空列表。
type Repo interface {
	ListByUser(ctx context.Context, userId int64, limit int) ([]*entity.HandSettlement, value.Error)
}
