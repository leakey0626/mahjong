package txn

import (
	"context"

	"mahjong/src/domain/value"
)

// Service 提供跨表的原子写入。
type Service interface {
	CreateStint(ctx context.Context, param StintCreateParam) value.Error
	SettleHand(ctx context.Context, param HandSettleParam) (map[int64]int64, value.Error)
	CloseStint(ctx context.Context, param StintCloseParam) value.Error
	CloseTable(ctx context.Context, param TableCloseParam) value.Error
}
