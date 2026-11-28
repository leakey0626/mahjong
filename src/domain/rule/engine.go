package rule

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

// Engine 是四川麻将规则引擎的边界；本期只有放行 stub。
type Engine interface {
	ValidateDingque(table *entity.Table, hand *entity.Hand, seat int, suit constant.Suit) value.Error
	ValidateDiscard(table *entity.Table, hand *entity.Hand, seat int, tile entity.Tile) value.Error
	ClaimOptions(table *entity.Table, hand *entity.Hand, fromSeat int, tile entity.Tile) []*value.ClaimOption
	Settle(table *entity.Table, hand *entity.Hand, reason constant.HandEndReason, now int64) *value.Settlement
}
