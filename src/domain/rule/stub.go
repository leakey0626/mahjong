package rule

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

// Stub 放行定缺与出牌、不提供鸣牌选项，并返回空结算。
type Stub struct{}

// NewStub 返回本期使用的规则引擎占位实现。
func NewStub() *Stub {
	return &Stub{}
}

// ValidateDingque 本期不做额外定缺限制。
func (s *Stub) ValidateDingque(_ *entity.Table, _ *entity.Hand, _ int, _ constant.Suit) value.Error {
	return nil
}

// ValidateDiscard 本期不做额外出牌限制。
func (s *Stub) ValidateDiscard(_ *entity.Table, _ *entity.Hand, _ int, _ entity.Tile) value.Error {
	return nil
}

// ClaimOptions 本期不支持碰/杠/胡，返回空选项。
func (s *Stub) ClaimOptions(_ *entity.Table, _ *entity.Hand, _ int, _ entity.Tile) []*value.ClaimOption {
	return nil
}

// Settle 本期不做输赢计算，只返回空结算。
func (s *Stub) Settle(_ *entity.Table, hand *entity.Hand, reason constant.HandEndReason, _ int64) *value.Settlement {
	return &value.Settlement{HandId: hand.Id, Reason: reason, Entries: []value.SettlementEntry{}}
}
