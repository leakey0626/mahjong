package discardroutepreservation

import (
	"context"
	"testing"
)

func TestFinishDiscardRequiresMaterialSettlementGain(t *testing.T) {
	search := discardSearch{}
	roots := []discardSearchRoot{
		{index: 0, value: 10, settlementValue: 1},
		{index: 1, value: 9, settlementValue: 1.1},
		{index: 2, value: 0, settlementValue: 1.3},
	}
	clock := discardSettlementClock{}
	ctx := context.Background()
	if got := search.finishDiscard(ctx, nil, roots, clock, 0, 1); got != 0 {
		t.Fatalf("small settlement gain changed legacy discard to %d", got)
	}
	if got := search.finishDiscard(ctx, nil, roots, clock, 0, 1, 2); got != 2 {
		t.Fatalf("discard = %d, want strongest settlement value despite lower ordinary score", got)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if got := search.finishDiscard(canceled, nil, roots, clock, 0, 2); got != 0 {
		t.Fatalf("cancellation changed legacy discard to %d", got)
	}
}

func TestFinishDiscardPricesAnUnlistedFinalist(t *testing.T) {
	arenaWarmup()
	position := policyPosition{
		task: policyTaskTurn,
		wall: 12,
		hand: arenaCounts{0: 2, 1: 1, 2: 1, 3: 1, 4: 2, 6: 1, 9: 1, 10: 1, 11: 1, 12: 2, 13: 1},
		players: [4]policyPlayer{
			{voidSuit: 2}, {voidSuit: 0, concealedCount: 13},
			{voidSuit: 1, concealedCount: 13}, {voidSuit: 2, concealedCount: 13},
		},
	}
	weights := defaultWeights()
	policy := newPolicy(&position, nil, &weights)
	search := policy.newDiscardSearch()
	clock := search.settlementClock()
	ctx := context.Background()
	actions := []policyAction{{kind: policyKindDiscard, a: 0}, {kind: policyKindDiscard, a: 1}}
	var finalist discardSearchRoot
	if !search.priceDiscardRoot(ctx, &finalist, actions[0].a, 0, clock) {
		t.Fatal("could not price the finalist")
	}
	roots := []discardSearchRoot{{index: 1, settlementValue: finalist.settlementValue - 1}}
	if got := search.finishDiscard(ctx, actions, roots, clock, 1, 0); got != 0 {
		t.Fatalf("discard = %d, want unlisted finalist with stronger settlement value", got)
	}
}
