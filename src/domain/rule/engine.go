package rule

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

// Engine 是四川麻将规则引擎的边界。
type Engine interface {
	ValidateDingque(table *entity.Table, hand *entity.Hand, seat int, suit constant.Suit) value.Error
	ValidateDiscard(table *entity.Table, hand *entity.Hand, seat int, tile entity.Tile) value.Error
	ClaimOptions(table *entity.Table, hand *entity.Hand, seat int, input value.ClaimInput) []*value.ClaimOption
	TurnOptions(table *entity.Table, hand *entity.Hand, seat int) []*value.ClaimOption
	EvaluateWin(table *entity.Table, hand *entity.Hand, seat int, input value.WinInput) *value.Win
	Waits(table *entity.Table, hand *entity.Hand, seat int) []entity.Tile
	KongTransfers(table *entity.Table, hand *entity.Hand, seat int, kind constant.MeldKind, fromSeat int) []value.ScoreTransfer
	Settle(table *entity.Table, hand *entity.Hand, reason constant.HandEndReason, now int64) *value.Settlement
}
