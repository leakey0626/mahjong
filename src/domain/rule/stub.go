package rule

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

// Stub 放行定缺与出牌、不提供鸣牌选项，并返回空结算。
type Stub struct{}

// NewStub 返回规则引擎占位实现，供旧流程测试使用。
func NewStub() *Stub {
	return &Stub{}
}

// ValidateDingque 不做额外定缺限制。
func (s *Stub) ValidateDingque(_ *entity.Table, _ *entity.Hand, _ int, _ constant.Suit) value.Error {
	return nil
}

// ValidateDiscard 不做额外出牌限制。
func (s *Stub) ValidateDiscard(_ *entity.Table, _ *entity.Hand, _ int, _ entity.Tile) value.Error {
	return nil
}

// ClaimOptions 返回空选项。
func (s *Stub) ClaimOptions(_ *entity.Table, _ *entity.Hand, _ int, _ value.ClaimInput) []*value.ClaimOption {
	return nil
}

// TurnOptions 返回空选项。
func (s *Stub) TurnOptions(_ *entity.Table, _ *entity.Hand, _ int) []*value.ClaimOption {
	return nil
}

// EvaluateWin 不判定胡牌。
func (s *Stub) EvaluateWin(_ *entity.Table, _ *entity.Hand, _ int, _ value.WinInput) *value.Win {
	return nil
}

// Waits 不返回听牌。
func (s *Stub) Waits(_ *entity.Table, _ *entity.Hand, _ int) []entity.Tile {
	return nil
}

// KongTransfers 不产生杠分。
func (s *Stub) KongTransfers(_ *entity.Table, _ *entity.Hand, _ int, _ constant.MeldKind, _ int) []value.ScoreTransfer {
	return nil
}

// Settle 只返回空结算。
func (s *Stub) Settle(_ *entity.Table, hand *entity.Hand, reason constant.HandEndReason, _ int64) *value.Settlement {
	return &value.Settlement{HandId: hand.Id, Reason: reason, Entries: []value.SettlementEntry{}}
}
