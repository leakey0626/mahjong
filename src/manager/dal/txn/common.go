package txn

import (
	"context"

	"mahjong/src/domain/value"
)

// Service 提供跨表的原子写入。
type Service interface {
	CreateStint(ctx context.Context, param StintCreateParam) value.Error
	SettleStint(ctx context.Context, param StintSettleParam) value.Error
	EndTable(ctx context.Context, param TableEndParam) value.Error
}
