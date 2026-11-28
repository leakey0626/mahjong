package hand_test

import (
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	svchand "mahjong/src/service/hand"
)

type nilSettlementRules struct {
	*rule.Stub
}

func (nilSettlementRules) Settle(_ *entity.Table, _ *entity.Hand, _ constant.HandEndReason, _ int64) *value.Settlement {
	return nil
}

func TestSettleTableClosed(t *testing.T) {
	f := newFixture(t, 17)
	f.startHand(t, "hand-1", testNow)

	settlement, err := f.settle.Settle(f.table, constant.HandEndReasonTableClosed, testNow+5, f.rec)
	if err != nil {
		t.Fatalf("settle: %v", err)
	}
	if settlement == nil || settlement.HandId != "hand-1" || settlement.Reason != constant.HandEndReasonTableClosed {
		t.Fatalf("unexpected settlement: %+v", settlement)
	}
	if len(settlement.Entries) != 0 {
		t.Fatalf("stub settlement entries = %d, want 0", len(settlement.Entries))
	}
	current := f.table.Hand
	if current.Phase != constant.HandPhaseEnded {
		t.Fatalf("phase = %d, want ended", current.Phase)
	}
	if current.EndReason != constant.HandEndReasonTableClosed || current.EndTime != testNow+5 {
		t.Fatalf("end reason/time = %d/%d", current.EndReason, current.EndTime)
	}
	if current.ActingSeat != -1 || current.Deadline != 0 || current.DingqueDeadline != 0 {
		t.Fatalf("ended hand still active: %+v", current)
	}
	if f.table.Status != constant.TableStatusWaiting {
		t.Fatalf("table status = %d, want waiting", f.table.Status)
	}
	if f.settle.LastSettlement("hand-1") != settlement {
		t.Fatal("last settlement mismatch")
	}
	if got := f.rec.count(constant.EventKindHandEnded); got != 1 {
		t.Fatalf("hand ended events = %d, want 1", got)
	}
	ended, ok := f.rec.lastPayload(constant.EventKindHandEnded).(*value.HandEndedEvent)
	if !ok || ended.Settlement != settlement {
		t.Fatalf("unexpected hand ended payload: %+v", ended)
	}

	requireCode(t, mustSettle(t, f, constant.HandEndReasonTableClosed, testNow+6), status_code.ActionNotAllowed)
}

func mustSettle(t *testing.T, f *fixture, reason constant.HandEndReason, now int64) svchand.Error {
	t.Helper()
	_, err := f.settle.Settle(f.table, reason, now, f.rec)
	return err
}

func TestSettleRequiresActiveHand(t *testing.T) {
	f := newFixture(t, 18)
	requireCode(t, mustSettle(t, f, constant.HandEndReasonTableClosed, testNow), status_code.HandNotFound)

	nilTableSettle := svchand.NewSettleService(rule.NewStub())
	_, err := nilTableSettle.Settle(nil, constant.HandEndReasonTableClosed, testNow, f.rec)
	requireCode(t, err, status_code.HandNotFound)
}

func TestSettleFallsBackWhenRulesReturnNil(t *testing.T) {
	settle := svchand.NewSettleService(nilSettlementRules{Stub: rule.NewStub()})
	table := newTestTable(t)
	table.Status = constant.TableStatusRunning
	table.Hand = &entity.Hand{
		Id:         "hand-nil",
		Phase:      constant.HandPhaseDingque,
		Wall:       entity.NewWall(),
		ActingSeat: 0,
		Players:    map[int]*entity.HandPlayer{},
	}
	rec := &eventRecorder{}

	settlement, err := settle.Settle(table, constant.HandEndReasonWallEmpty, testNow, rec)
	if err != nil {
		t.Fatalf("settle: %v", err)
	}
	if settlement == nil || settlement.HandId != "hand-nil" || settlement.Reason != constant.HandEndReasonWallEmpty {
		t.Fatalf("fallback settlement = %+v", settlement)
	}
	if settlement.Entries == nil || len(settlement.Entries) != 0 {
		t.Fatalf("fallback entries = %v", settlement.Entries)
	}
	if table.Hand.Phase != constant.HandPhaseEnded {
		t.Fatalf("phase = %d, want ended", table.Hand.Phase)
	}
	if got := rec.count(constant.EventKindHandEnded); got != 1 {
		t.Fatalf("hand ended events = %d, want 1", got)
	}
	ended, ok := rec.lastPayload(constant.EventKindHandEnded).(*value.HandEndedEvent)
	if !ok || ended.Settlement != settlement {
		t.Fatalf("unexpected hand ended payload: %+v", ended)
	}
}

func TestSettleScopeFollowsCurrentHand(t *testing.T) {
	f := newFixture(t, 19)
	f.startHand(t, "hand-1", testNow)
	first, err := f.settle.Settle(f.table, constant.HandEndReasonTableClosed, testNow+1, f.rec)
	if err != nil {
		t.Fatalf("settle first: %v", err)
	}
	f.startHand(t, "hand-2", testNow+2)
	if f.settle.LastSettlement("hand-2") != nil {
		t.Fatal("new hand should not reuse previous settlement")
	}
	if f.settle.LastSettlement("hand-1") != first {
		t.Fatal("previous hand settlement should remain available")
	}
}
