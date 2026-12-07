package discardroutepreservation

import (
	"context"
	"math"
	"testing"
)

func TestInitiativeDeepReplyPricesTheActualLastDraw(t *testing.T) {
	arenaWarmup()
	position := policyPosition{
		task: policyTaskTurn, wall: 8,
		hand: arenaCounts{0: 2, 1: 2, 2: 2, 3: 2, 4: 2, 5: 2, 6: 1},
		players: [4]policyPlayer{
			{voidSuit: 2}, {voidSuit: 0, concealedCount: 13},
			{voidSuit: 1, concealedCount: 13}, {voidSuit: 2, concealedCount: 13},
		},
	}
	weights := defaultWeights()
	p := newPolicy(&position, nil, &weights)
	const first, win = 8, 6
	p.available = arenaCounts{first: 1, win: 1}
	p.drawBias[first], p.drawBias[win], p.unseen = 1, 1, 2
	search := p.newDiscardSearch()
	secondDraws := search.initiativeDeepDrawOrder(first)
	if len(secondDraws) != 1 || secondDraws[0] != win || search.drawChance(win, first, -1) != 1 {
		t.Fatalf("second draw must consume the observed first tile, got %v", secondDraws)
	}
	hand := p.hand
	firstWall := position.wall - search.circuit
	got := search.initiativeDeepReply(context.Background(), &hand, first, firstWall, 0, first, secondDraws,
		search.settlementClock(), initiativeBranch{points: -40, highFan: 0.05})
	if hand != p.hand {
		t.Fatal("rollout mutated its input hand")
	}
	winner := hand
	winner.change(win, 1)
	if winner.distance() >= 0 {
		t.Fatal("test draw must win")
	}
	fan := arenaBaseFan(winner.tiles, winner.meldTiles, winner.melds, winner.exposed) + 2
	before := search.beforeDraw(&hand, firstWall, first)
	want := before.score - search.danger(first) + before.survives*arenaEstimatedMultiplier(fan)*float64(p.active)
	if got.points != want || got.highFan <= 0.5 || got.highFan > 1+1e-9 {
		t.Fatalf("actual last-draw branch = %+v, want net %g and high-fan win mass", got, want)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	shallow := initiativeBranch{points: -40, highFan: 0.05}
	if got := search.initiativeDeepReply(ctx, &hand, first, firstWall, 0, first, secondDraws, search.settlementClock(), shallow); got != shallow {
		t.Fatalf("canceled rollout must retain shallow branch, got %+v", got)
	}
}

func TestInitiativeDeepRecoversTheExactPureSurplusReply(t *testing.T) {
	arenaWarmup()
	position := policyPosition{
		task: policyTaskTurn, wall: 30,
		hand:        arenaCounts{2: 2, 3: 2, 4: 2, 5: 2, 6: 1, 15: 1},
		publicTiles: arenaCounts{1: 3},
		players: [4]policyPlayer{
			{voidSuit: 2, meldCount: 1}, {voidSuit: 0, concealedCount: 13},
			{voidSuit: 1, concealedCount: 13}, {voidSuit: 2, concealedCount: 13},
		},
	}
	position.players[0].meldTiles[0] = 1
	position.players[0].meldKinds[0] = int(policyKindPong)
	weights := defaultWeights()
	p := newPolicy(&position, nil, &weights)
	search := p.newDiscardSearch()
	clock := search.settlementClock()
	find := search.initiativePureContinuations(&p.hand, clock)
	first := 4
	if find.drawHighFan[first] <= 0 {
		first = 5
	}
	if find.drawHighFan[first] <= 0 {
		t.Fatal("fixture must provide a concrete pure continuation")
	}
	drawn := p.hand
	drawn.change(first, 1)
	shallow := initiativeBranch{points: find.draw[first], highFan: find.drawHighFan[first]}
	discard := search.initiativeDeepPureReply(context.Background(), &p.hand, &drawn, first, clock, shallow)
	if discard != 15 {
		t.Fatalf("pure branch discard = %d, want the unique off-suit surplus tile 15", discard)
	}
	drawn.change(discard, -1)
	if drawn.distance() != 0 || math.IsNaN(shallow.points) {
		t.Fatal("exact reply must leave a priceable ready hand")
	}
}

func TestInitiativeDeepRejectsInsufficientSecondWall(t *testing.T) {
	p := &policy{position: &policyPosition{wall: 7}}
	search := discardSearch{policy: p, circuit: 4, mass: 1}
	if got := search.initiativeDeepValue(context.Background(), &discardSearchRoot{}, discardSettlementClock{}, initiativeValue{available: true}); got.available {
		t.Fatal("without a complete second circuit, the chooser must retain its protected decision")
	}
}
