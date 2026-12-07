package discardroutepreservation

import (
	"context"
	"math"
	"testing"
)

func TestSecondDrawPayerForecastConditionsOnReachingTheDraw(t *testing.T) {
	position := readyRaceContext{self: 0, opponents: readyBit(1) | readyBit(2)}
	var starting payerMaskWeights
	starting[position.opponents] = 1
	if got := starting.afterOpponentRound(&position, [4]readySeatForecast{}).expectedPayers(); got != 2 {
		t.Fatalf("without departures, expected payers = %g, want 2", got)
	}
	rates := [4]readySeatForecast{1: {selfDraw: 0.5}, 2: {selfDraw: 0.5}}
	first := starting.afterOpponentRound(&position, rates)
	second := first.afterOpponentRound(&position, rates)
	// Each opponent stays with probability 1/4 after two rounds. The
	// expected active count is 1/2 and the chance of any payer is 7/16.
	if got := second.expectedPayers(); math.Abs(got-8.0/7.0) > 1e-12 {
		t.Fatalf("two-round expected payers = %g, want %g", got, 8.0/7.0)
	}
	position.opponents = readyBit(1)
	starting = payerMaskWeights{}
	starting[position.opponents] = 1
	if got := starting.afterOpponentRound(&position, rates).afterOpponentRound(&position, rates).expectedPayers(); got != 1 {
		t.Fatalf("one opponent conditional on reaching the draw = %g, want 1", got)
	}
}

func TestSecondDrawPayerForecastAccountsForWinningClaims(t *testing.T) {
	position := readyRaceContext{self: 0, opponents: readyBit(1) | readyBit(2)}
	var starting payerMaskWeights
	starting[position.opponents] = 1
	rates := [4]readySeatForecast{2: {receivesOtherRon: 0.5}}
	if got := starting.afterOpponentRound(&position, rates).expectedPayers(); got != 1.5 {
		t.Fatalf("an expected other Ron must remove its winner, got %g payers", got)
	}
	position.seats[1].ronChance = 1
	rates = [4]readySeatForecast{1: {selfDraw: 0.5}}
	if got := starting.afterOpponentRound(&position, rates).expectedPayers(); got != 1 {
		t.Fatalf("only the world where the first opponent wins reaches the draw, got %g payers", got)
	}
}

func TestSecondDrawPayerCorrectionAppliesOnlyToTerminalReceipt(t *testing.T) {
	arenaWarmup()
	position := policyPosition{
		task: policyTaskTurn, wall: 6,
		hand: arenaCounts{0: 2, 1: 2, 2: 2, 3: 2, 4: 2, 5: 2, 6: 1},
		players: [4]policyPlayer{
			{voidSuit: 2}, {voidSuit: 0, concealedCount: 13},
			{voidSuit: 1, concealedCount: 13}, {won: 1, voidSuit: 2},
		},
	}
	weights := defaultWeights()
	p := newPolicy(&position, nil, &weights)
	const first, win, miss = 8, 6, 22
	p.available = arenaCounts{first: 1, win: 1}
	p.drawBias[first], p.drawBias[win], p.unseen = 1, 1, 2
	search := p.newDiscardSearch()
	hand := p.hand
	payers := -1.0
	previous := search.afterSecondDraw(&hand, win, 0, first, first, &payers)
	if previous.count != 0 || previous.value <= 0 || payers != -1 {
		t.Fatalf("flag off should leave a terminal receipt at original price, got %+v and %g", previous, payers)
	}
	firstWall := position.wall - search.circuit
	shallow := initiativeBranch{points: -40, highFan: 0.05}
	secondDraws := search.initiativeDeepDrawOrder(first)
	clock := search.settlementClock()
	oldRollout := search.initiativeDeepReply(context.Background(), &hand, first, firstWall, 0, first, secondDraws, clock, shallow)
	p.options.adjustSecondDrawPayers = true
	corrected := search.afterSecondDraw(&hand, win, 0, first, first, &payers)
	winner := hand
	winner.change(win, 1)
	perPayer := arenaEstimatedMultiplier(arenaBaseFan(winner.tiles, winner.meldTiles, winner.melds, winner.exposed) + 2)
	if payers <= 1 || payers >= 2 || math.Abs(corrected.value-perPayer*payers) > 1e-12 {
		t.Fatalf("terminal last-tile receipt = %+v with %g payers, want %g per payer", corrected, payers, perPayer)
	}
	if got := search.afterDraw(&hand, win, 0, -1); got != previous {
		t.Fatalf("first-draw win changed from %+v to %+v", previous, got)
	}
	if got, plain := search.afterSecondDraw(&hand, miss, 0, first, first, &payers), search.afterDraw(&hand, miss, 0, first); got != plain {
		t.Fatalf("miss branch changed from %+v to %+v", plain, got)
	}
	newRollout := search.initiativeDeepReply(context.Background(), &hand, first, firstWall, 0, first, secondDraws, clock, shallow)
	want := oldRollout.points + search.beforeDraw(&hand, firstWall, first).survives*(corrected.value-previous.value)
	if math.Abs(newRollout.points-want) > 1e-12 || newRollout.highFan != oldRollout.highFan || hand != p.hand {
		t.Fatalf("rollout changed outside its terminal receipt: old %+v, new %+v, want net %g", oldRollout, newRollout, want)
	}
}
