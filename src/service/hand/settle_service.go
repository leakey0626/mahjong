package hand

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

// SettleService 结束一手牌并调用规则引擎生成结算。
type SettleService struct {
	rules          rule.Engine
	lastSettlement *value.Settlement
}

// NewSettleService 使用规则引擎构造结算服务。
func NewSettleService(rules rule.Engine) *SettleService {
	return &SettleService{rules: rules}
}

// Settle 将当前手牌置为结束态，并发布带结算的 HandEnded 事件。
func (s *SettleService) Settle(table *entity.Table, reason constant.HandEndReason, now int64, emit Emitter) (*value.Settlement, Error) {
	if table == nil || table.Hand == nil {
		return nil, status_code.HandNotFound.ToError("no active hand")
	}
	current := table.Hand
	if current.Phase == constant.HandPhaseEnded {
		return nil, status_code.ActionNotAllowed.ToError("hand already ended")
	}

	current.Phase = constant.HandPhaseEnded
	current.EndReason = reason
	current.EndTime = now
	current.Deadline = 0
	current.DingqueDeadline = 0
	current.ActingSeat = -1
	current.ClaimWindow = nil
	current.ClearTurnOptions()
	current.AfterKongSeat = -1
	table.Status = constant.TableStatusWaiting

	settlement := s.rules.Settle(table, current, reason, now)
	if settlement == nil {
		settlement = &value.Settlement{HandId: current.Id, Reason: reason, Entries: []value.SettlementEntry{}}
	}
	s.lastSettlement = settlement
	emit.Emit(constant.EventKindHandEnded, &value.HandEndedEvent{
		HandId:     current.Id,
		Reason:     reason,
		Settlement: settlement,
	})
	return settlement, nil
}

// LastSettlement 返回指定手牌的结算，用于结束态视图投影。
func (s *SettleService) LastSettlement(handId string) *value.Settlement {
	if s == nil || s.lastSettlement == nil || s.lastSettlement.HandId != handId {
		return nil
	}
	return s.lastSettlement
}
