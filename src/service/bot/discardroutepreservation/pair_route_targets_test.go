package discardroutepreservation

import (
	"context"
	"math/bits"
	"testing"
)

func TestConcretePairTargetsUseLiveStockAndExactFan(t *testing.T) {
	hand := handState{voidSuit: 2, tiles: arenaCounts{0: 3, 1: 2, 2: 2, 3: 2, 4: 2, 5: 1, 9: 1}}
	stock := arenaCounts{0: 1, 5: 1, 9: 1}
	pure, mixed := 0, 0
	arenaVisitConcretePairTargets(&hand, &stock, -1, true, 2, func(target *concreteRouteTarget) bool {
		if target.draws != 2 || target.count != 2 || bits.OnesCount64(target.terminal[0]&15) != 4 {
			t.Fatalf("unexpected dragon target %+v", target)
		}
		for _, need := range target.needs[:target.count] {
			if need.pong || need.copies > stock[need.tile] {
				t.Fatalf("illegal target need %+v", need)
			}
		}
		fan := target.terminalFan(&hand)
		if target.terminal[1] == 0 {
			pure++
			if fan != 7 {
				t.Errorf("pure dragon target = %d fan, want 7 with concealed bonus", fan)
			}
		} else {
			mixed++
			if fan != 5 {
				t.Errorf("mixed dragon target = %d fan, want 5 with concealed bonus", fan)
			}
		}
		return true
	})
	if pure != 1 || mixed != 1 {
		t.Fatalf("got %d pure and %d mixed dragon targets, want one each", pure, mixed)
	}
	visits := 0
	arenaVisitConcretePairTargets(&hand, &stock, -1, true, 2, func(*concreteRouteTarget) bool {
		visits++
		return false
	})
	if visits != 1 {
		t.Fatalf("stopped dragon target visits = %d, want one", visits)
	}
	visits = 0
	arenaVisitConcretePairTargets(&hand, &stock, 0, true, 2, func(target *concreteRouteTarget) bool {
		visits++
		if target.terminal[1] != 0 || target.terminal[2] != 0 {
			t.Errorf("single-suit enumeration admitted %+v", target.terminal)
		}
		return false
	})
	if visits != 1 {
		t.Fatalf("pure dragon target visits = %d, want one", visits)
	}

	stock[0] = 0
	arenaVisitConcretePairTargets(&hand, &stock, -1, true, 2, func(target *concreteRouteTarget) bool {
		t.Fatalf("dragon target with exhausted fourth copy %+v", target)
		return false
	})
	visits = 0
	arenaVisitConcretePairTargets(&hand, &stock, -1, false, 2, func(target *concreteRouteTarget) bool {
		visits++
		if got := target.terminalFan(&hand); got != 4 {
			t.Errorf("normal target = %d fan, want 4 with concealed bonus", got)
		}
		return true
	})
	if visits != 1 {
		t.Fatalf("normal pair target visits = %d, want one", visits)
	}
	hand.melds = 1
	arenaVisitConcretePairTargets(&hand, &stock, -1, false, 2, func(target *concreteRouteTarget) bool {
		t.Fatalf("open hand admitted seven-pairs target %+v", target)
		return false
	})
}

func TestBigHandSearchPricesAClosedPairRoute(t *testing.T) {
	arenaWarmup()
	position := policyPosition{
		task: policyTaskTurn,
		wall: 20,
		hand: arenaCounts{0: 2, 2: 2, 4: 2, 6: 1, 9: 2, 11: 2, 13: 1, 15: 1},
		players: [4]policyPlayer{
			{voidSuit: 2}, {voidSuit: 0, concealedCount: 13},
			{voidSuit: 1, concealedCount: 13}, {voidSuit: 2, concealedCount: 13},
		},
	}
	weights := defaultWeights()
	policy := newPolicy(&position, nil, &weights)
	policy.options.expandBigHands = true
	policy.available = arenaCounts{6: 1, 13: 1}
	search := policy.newDiscardSearch()
	clock := discardSettlementClock{circuits: 5, payers: 3, readyPayers: 2}
	baseline := search.discardRouteSettlement(&policy.hand, clock)
	if baseline != emptyDiscardRoutePoints() {
		t.Fatalf("conditional pair route leaked into ordinary settlement: %+v", baseline)
	}
	root := discardSearchRoot{hand: policy.hand, survival: 1, settlementDraws: baseline.draw}
	root.branches[6].count = 1
	root.branches[13].count = 1
	protected := emptyDiscardRoutePoints()
	search.priceDiscardPairRoutes(&policy.hand, clock, &protected)
	if got := search.protectedPairSettlement(&root, clock); got <= 0 || protected.value != policyWorst ||
		protected.draw[6] <= 0 || protected.draw[13] <= 0 {
		t.Fatalf("protected option did not price only the useful draw continuations: %g, %+v", got, protected)
	}
	root.settlementDraws = protected.draw
	if got := search.protectedPairSettlement(&root, clock); got != 0 {
		t.Fatalf("protected option double counted existing continuation, adding %g", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	policy.shapeSearch.ctx = ctx
	canceled := emptyDiscardRoutePoints()
	search.priceDiscardPairRoutes(&policy.hand, clock, &canceled)
	if canceled != emptyDiscardRoutePoints() {
		t.Fatalf("canceled search committed pair route value %+v", canceled)
	}
}

func TestBigHandReserveAdmitsOnlyALiveOutsideRoute(t *testing.T) {
	arenaWarmup()
	position := policyPosition{
		task: policyTaskTurn,
		wall: 20,
		hand: arenaCounts{0: 2, 2: 2, 4: 2, 6: 1, 7: 1, 9: 2, 11: 2, 13: 1, 15: 1},
		players: [4]policyPlayer{
			{voidSuit: 2}, {voidSuit: 0, concealedCount: 13},
			{voidSuit: 1, concealedCount: 13}, {voidSuit: 2, concealedCount: 13},
		},
	}
	weights := defaultWeights()
	policy := newPolicy(&position, nil, &weights)
	policy.available = arenaCounts{6: 1, 13: 1}
	search := policy.newDiscardSearch()
	actions := []policyAction{{kind: policyKindDiscard, a: 7}, {kind: policyKindDiscard, a: 2}, {kind: policyKindDiscard, a: 15}}
	ordinary := []policyValue{
		{distance: 1, bigHandValue: 0.3}, {distance: 2, bigHandValue: 0.9}, {distance: 1, bigHandValue: 0.5},
	}
	if got := search.settlementBigHandRoot(actions, ordinary, []int{0}); got != 2 {
		t.Fatalf("outside root = %d, want 2 (highest heuristic at 1 lacks stock)", got)
	}
	ordinary[0].distance, ordinary[0].copies = 0, 2
	if got := search.settlementBigHandRoot(actions, ordinary, []int{0}); got != -1 {
		t.Fatalf("reserve left a live ready hand for outside root %d", got)
	}
}
