package discardroutepreservation

import (
	"context"
	"testing"
)

func TestInitiativeHighFanCountsOnlyQualifyingHuMethods(t *testing.T) {
	const tile = 7
	search := allShapeSearch{}
	search.stock[tile], search.drawStock[tile] = 3, 2
	search.draw[tile], search.ron[tile] = 0.12, 0.18
	search.initialized = true
	target := concreteRouteTarget{count: 1, needs: [arenaRankCount]targetNeed{{tile: tile, copies: 1, stock: 3, held: 1}}}
	clock := discardSettlementClock{circuits: 4, checkoutRate: 0.1, payerLossRate: 0.5}
	if got := initiativeTargetHighFan(&search, &target, 3, clock, 1); got != 0 {
		t.Fatalf("three-fan terminal has high-fan probability %g", got)
	}
	drawOnly := initiativeTargetHighFan(&search, &target, 4, clock, 1)
	both := initiativeTargetHighFan(&search, &target, 5, clock, 1)
	if !(drawOnly > 0 && both > drawOnly && both < 1) {
		t.Fatalf("draw-only and both-method probabilities = %g and %g", drawOnly, both)
	}
	clock.payerLossRate = 0
	if got := initiativeTargetHighFan(&search, &target, 5, clock, 1); got != both {
		t.Fatalf("losing an active payer must not reduce win probability: %g vs %g", got, both)
	}
	if got := initiativeTargetHighFan(&search, &target, 5, clock, clock.circuits); got != 0 {
		t.Fatalf("no time after the first arrival, got probability %g", got)
	}
}

func TestInitiativeContinuationRemovesTheObservedCopy(t *testing.T) {
	const tile = 7
	search := allShapeSearch{initialized: true}
	search.stock[tile], search.drawStock[tile] = 2, 2
	search.draw[tile] = 0.2
	target := concreteRouteTarget{count: 1, draws: 2, needs: [arenaRankCount]targetNeed{{tile: tile, copies: 2, stock: 2, held: 1}}}
	choice := routeContinuation{target: target}
	clock := discardSettlementClock{circuits: 3}
	got := choice.afterArrival(&search, false, func(after *concreteRouteTarget) float64 {
		if after.count != 1 || after.needs[0].stock != 1 || after.needs[0].usedDrawable != 1 {
			t.Fatalf("first own draw must consume one copy, got %+v", after.needs[0])
		}
		return initiativeTargetHighFan(&search, after, 4, clock, 1)
	})
	if want := 0.1 * targetOutcomeExposure(0.1, 2); got != want {
		t.Fatalf("conditional high-fan win probability = %g, want %g", got, want)
	}
}

func TestInitiativePureContinuationsIncludeAnExistingSameSuitMeld(t *testing.T) {
	arenaWarmup()
	position := policyPosition{
		task: policyTaskTurn, wall: 30,
		hand:        arenaCounts{2: 2, 3: 2, 4: 2, 5: 2, 6: 1, 15: 1},
		publicTiles: arenaCounts{1: 3},
		players: [4]policyPlayer{
			{voidSuit: 2, meldCount: 1},
			{voidSuit: 0, concealedCount: 13}, {voidSuit: 1, concealedCount: 13}, {voidSuit: 2, concealedCount: 13},
		},
	}
	position.players[0].meldTiles[0] = 1
	position.players[0].meldKinds[0] = int(policyKindPong)
	weights := defaultWeights()
	p := newPolicy(&position, nil, &weights)
	search := p.newDiscardSearch()
	clock := search.settlementClock()
	routes := search.initiativePureContinuations(&p.hand, clock)
	if routes.drawHighFan[4] <= 0 && routes.drawHighFan[5] <= 0 {
		t.Fatal("expected the 5/6 arrivals to yield a pure high-fan route with the existing 2 pong")
	}
	for tile, highFan := range routes.drawHighFan {
		if tile/9 != 0 && highFan != 0 {
			t.Fatalf("off-suit draw %d has pure pursuit mass %g", tile, highFan)
		}
	}
	root := discardSearchRoot{hand: p.hand, ordinaryValue: 2, settlementValue: 99, survival: 0.5}
	if got := search.initiativeRootValue(&root, clock); !got.available || got.settlement != root.ordinaryValue {
		t.Fatalf("conditional continuation must not borrow its standalone settlement: %+v", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p.shapeSearch.ctx = ctx
	if got := search.initiativeRootValue(&discardSearchRoot{hand: p.hand}, clock); got.available {
		t.Fatal("canceled valuation must fall back to the legacy decision")
	}
}
