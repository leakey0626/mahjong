package bot

import (
	"context"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

func discardSearchObservation() Observation {
	var observation Observation
	observation.Phase = constant.HandPhasePlaying
	observation.WallRemaining = 25
	observation.OwnTiles = append(tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 7, 8),
		tilesOf(constant.SuitTiao, 2, 3, 4, 6, 7, 8, 9)...)
	observation.OwnDrawn = &observation.OwnTiles[len(observation.OwnTiles)-1]
	observation.OwnHasDingque = true
	observation.OwnDingqueSuit = constant.SuitTong
	observation.SeatHasDingque = [4]bool{true, true, true, true}
	observation.SeatDingqueSuit = [4]constant.Suit{constant.SuitTong, constant.SuitWan, constant.SuitTong, constant.SuitTiao}
	observation.TileCounts = [4]int{14, 13, 13, 13}
	return observation
}

func TestOrdinaryDiscardGate(t *testing.T) {
	if !IsOrdinaryDiscardObservation(discardSearchObservation()) {
		t.Fatal("own drawn turn is eligible for discard search")
	}
	for _, test := range []struct {
		name   string
		change func(*Observation)
	}{
		{"another seat", func(obs *Observation) { obs.ActingSeat = 1 }},
		{"claim", func(obs *Observation) { obs.Phase = constant.HandPhaseClaiming }},
		{"dingque pending", func(obs *Observation) { obs.OwnHasDingque = false }},
		{"forced dingque discard", func(obs *Observation) { obs.OwnTiles[0] = tile(constant.SuitTong, 6) }},
		{"post pong", func(obs *Observation) { obs.OwnDrawn = nil }},
		{"post kong", func(obs *Observation) { obs.OwnAfterKong = true }},
		{"one discard", func(obs *Observation) { obs.OwnTiles = tilesOf(constant.SuitWan, 1, 1) }},
		{"hu", func(obs *Observation) { obs.TurnOptions = []entity.ClaimOption{{Kind: constant.ClaimKindHu}} }},
		{"concealed kong", func(obs *Observation) {
			obs.TurnOptions = []entity.ClaimOption{{Kind: constant.ClaimKindConcealedKong}}
		}},
		{"added kong", func(obs *Observation) {
			obs.TurnOptions = []entity.ClaimOption{{Kind: constant.ClaimKindAddedKong}}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			observation := discardSearchObservation()
			test.change(&observation)
			if IsOrdinaryDiscardObservation(observation) {
				t.Fatal("position must keep baseline policy")
			}
		})
	}
}

func TestDiscardSearchKeepsBaselineOutsideOrdinaryDraws(t *testing.T) {
	ctx := context.Background()
	baseline := NewEngine(DefaultConfig())
	for _, extra := range []bool{false, true} {
		engine := NewDiscardSearchEngine(DefaultConfig(), extra)
		for _, observation := range []Observation{
			policyExchangeObservation(constant.ExchangeOpposite),
			{Seat: 0, Phase: constant.HandPhaseDingque, WallRemaining: 55, OwnTiles: mappingHand()},
			policyClaimObservation(),
			policyTurnDiscardObservation(),
		} {
			want, err := baseline.Decide(ctx, observation)
			if err != nil {
				t.Fatal(err)
			}
			got, err := engine.Decide(ctx, observation)
			if err != nil || got != want {
				t.Fatalf("extra=%t phase=%v: got %+v (%v), want %+v", extra, observation.Phase, got, err, want)
			}
		}
		observation := discardSearchObservation()
		got, err := engine.Decide(ctx, observation)
		if err != nil || got.Kind != TaskKindTurn || got.ClaimKind != 0 {
			t.Fatalf("extra=%t: got %+v (%v)", extra, got, err)
		}
		if !containsSearchTile(observation.OwnTiles, got.Tile) {
			t.Fatalf("extra=%t chose a discard that isn't in the hand: %v", extra, got.Tile)
		}
		repeated, err := engine.Decide(ctx, observation)
		if err != nil || repeated != got {
			t.Fatalf("extra=%t repeat got %+v (%v), want %+v", extra, repeated, err, got)
		}
	}
}

func TestDiscardSearchAdmitsLiveTripletRoute(t *testing.T) {
	// Two exposed melds and 22w3488w19t. Discarding 2w keeps the
	// 234w sequence, while discarding 4w keeps both potential pongs.
	hand := handState{melds: 2, exposed: 2, meldSuitMask: 3}
	hand.setVoid(2)
	hand.meldTiles[0], hand.meldTiles[15] = 3, 3
	for _, tile := range []int{1, 1, 2, 3, 7, 7, 9, 17} {
		hand.change(tile, 1)
	}
	position := policyPosition{wall: 24}
	weights := DefaultConfig().weights()
	p := policy{hand: hand, position: &position, weights: &weights}
	search := discardSearch{policy: &p, circuit: 4}
	for tile := range p.available {
		p.available[tile] = 4 - hand.tiles[tile] - hand.meldTiles[tile]
		search.drawMass[tile] = float64(p.available[tile])
		search.mass += search.drawMass[tile]
	}
	p.releaseRates[1], p.releaseRates[7] = 0.1, 0.1
	actions := []policyAction{{kind: policyKindDiscard, a: 1}, {kind: policyKindDiscard, a: 3}}
	ordinary := make([]policyValue, len(actions))
	for index, action := range actions {
		after := hand
		after.change(action.a, -1)
		ordinary[index].distance = after.distance()
	}
	if ordinary[0].distance != 1 || ordinary[1].distance != 2 {
		t.Fatalf("ordinary positions = %+v, want one and two shanten", ordinary)
	}
	indices := search.rootIndices(actions, ordinary, 0)
	if len(indices) != 1 || indices[0] != 0 {
		t.Fatalf("ordinary roots = %v, want only the sequence discard", indices)
	}
	if choice := search.tripletRoot(actions, ordinary, indices); choice != 1 {
		t.Fatalf("extra triplet root = %d, want discard 4w", choice)
	}
	p.releaseRates[1], p.releaseRates[7] = 0, 0
	if choice := search.tripletRoot(actions, ordinary, indices); choice != -1 {
		t.Fatalf("extra triplet root without releases = %d, want none", choice)
	}
}

func containsSearchTile(tiles []entity.Tile, target entity.Tile) bool {
	for _, tile := range tiles {
		if tile.Equal(target) {
			return true
		}
	}
	return false
}

func TestDiscardSearchRefinesOnlyCloseChoices(t *testing.T) {
	observation := discardSearchObservation()
	position, err := policyPositionFrom(observation, policyTaskTurn)
	if err != nil {
		t.Fatal(err)
	}
	weights := DefaultConfig().weights()
	p := newPolicy(&position, nil, &weights)
	p.initializeNetWorld()
	search := discardSearch{policy: p, next: p.nextActiveSeat(position.seat), circuit: p.active + 1}
	for tile := range search.drawMass {
		search.drawMass[tile] = p.drawCopies(tile, 0)
		search.mass += search.drawMass[tile]
	}
	wall := position.wall - search.circuit
	var roots [2]discardSearchRoot
	for index := range roots {
		root := &roots[index]
		root.hand = p.hand
		root.hand.change(index, -1)
		root.survival = 1
		for draw := range root.branches {
			if search.drawMass[draw] > 0 {
				root.branches[draw] = search.afterDraw(&root.hand, draw, wall, -1)
			}
		}
	}
	roots[0].value = discardSearchDeepGap * 2
	if search.refine(context.Background(), &roots[0], &roots[1], wall, false) {
		t.Fatal("well-separated values started another search")
	}
	roots[0].value = discardSearchDeepGap / 2
	before := roots
	if !search.refine(context.Background(), &roots[0], &roots[1], wall, false) {
		t.Fatal("close values with legal replies must compare a second draw")
	}
	if roots[0].value == before[0].value && roots[1].value == before[1].value {
		t.Fatal("second draw did not update either estimate")
	}
	if roots[0].hand != before[0].hand || roots[1].hand != before[1].hand {
		t.Fatal("search did not restore the hand after evaluating a branch")
	}

	// A comparison between challengers cannot override the incumbent when
	// neither challenger clears the shallow margin.
	before[0].index, before[0].value = 2, 0.15
	before[1].index, before[1].value = 3, 0.10
	comparison := [3]discardSearchRoot{{index: 1}, before[0], before[1]}
	legacy := comparison
	ctx := context.Background()
	var trace DecisionTrace
	if got := search.chooseDiscard(ctx, legacy[:], discardSearchTwoDraws, wall, false, &trace); got != 1 || !trace.SecondDraw || trace.SecondDrawChanged {
		t.Fatalf("legacy chose %d with trace %+v, want incumbent after refinement", got, trace)
	}
	trace = DecisionTrace{}
	if got := search.chooseDiscard(ctx, comparison[:], discardSearchTwoDraws, wall, true, &trace); got != 1 || trace.SecondDraw || trace.SecondDrawChanged {
		t.Fatalf("impact chose %d with trace %+v, want incumbent without refinement", got, trace)
	}

	trace = DecisionTrace{}
	shallowRoots := before
	choice := search.chooseDiscard(ctx, shallowRoots[:], discardSearchOneDraw, wall, true, nil)
	refined := search.chooseDiscard(ctx, before[:], discardSearchTwoDraws, wall, true, &trace)
	if !trace.SecondDraw || trace.SecondDrawChanged != (refined != choice) {
		t.Fatalf("incumbent in pair must refine; shallow %d, refined %d, trace %+v", choice, refined, trace)
	}
}

func TestDiscardRefinementPrioritizesSensitivityAtSameBudget(t *testing.T) {
	search := discardSearch{mass: 10, drawMass: [27]float64{4, 3, 2, 1}}
	var roots [2]discardSearchRoot
	for i := range roots {
		root := &roots[i]
		root.survival = 1
		for tile := 0; tile < 4; tile++ {
			root.branches[tile] = discardSearchBranch{
				value:   6,
				count:   2,
				replies: [2]discardSearchReply{{value: 6}, {value: 1}},
			}
		}
		root.branches[3].value = 3 * float64(i+1)
		root.branches[3].replies[0].value = root.branches[3].value
		root.branches[3].replies[1].value = root.branches[3].value
	}
	if got := search.refinementOrder(&roots[0], &roots[1], false); got != [discardSearchDeepDraws]int{0, 1, 2} {
		t.Errorf("frequency order = %v, want [0 1 2]", got)
	}
	if got := search.refinementOrder(&roots[0], &roots[1], true); got != [discardSearchDeepDraws]int{3, 0, 1} {
		t.Errorf("impact order = %v, want [3 0 1] within the same three draws", got)
	}
}
