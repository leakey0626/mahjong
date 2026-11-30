package bot

import (
	"math"
	"testing"
)

func TestReadyNextActive(t *testing.T) {
	cases := []struct {
		mask, seat, want int
	}{
		{0b1110, 0, 1},
		{0b1110, 1, 2},
		{0b1001, 1, 3},
		{0b1010, 3, 1},
		{0b0001, 0, 0},
		{0b0000, 2, 2},
	}
	for _, test := range cases {
		if got := readyNextActive(uint32(test.mask), test.seat); got != test.want {
			t.Fatalf("next active(mask %b, seat %d) = %d, want %d", test.mask, test.seat, got, test.want)
		}
	}
}

func TestReadyProbabilityClamps(t *testing.T) {
	if got := readyProbability(-1); got != 0 {
		t.Fatalf("negative probability = %v, want 0", got)
	}
	if got := readyProbability(2); got != 1 {
		t.Fatalf("large probability = %v, want 1", got)
	}
	if got := readyProbability(0.25); got != 0.25 {
		t.Fatalf("probability = %v, want 0.25", got)
	}
}

func TestReadyForecastDefaultsAndOverrides(t *testing.T) {
	forecast := readyForecast(readyRaceSeat{ready: 0.5, discardLoss: -1, selfDrawChance: -1, selfDrawTax: -1}, 1)
	if math.Abs(forecast.ready-0.5) > 1e-12 {
		t.Fatalf("ready = %v, want 0.5", forecast.ready)
	}
	if math.Abs(forecast.selfDraw-(0.009+0.082*0.5)) > 1e-12 {
		t.Fatalf("self draw = %v", forecast.selfDraw)
	}
	if math.Abs(forecast.selfDrawTax-(3.4+3.3*0.5)) > 1e-12 {
		t.Fatalf("self draw tax = %v", forecast.selfDrawTax)
	}
	if math.Abs(forecast.ownDiscardLoss-(0.035+0.21*0.5)) > 1e-12 {
		t.Fatalf("own discard loss = %v", forecast.ownDiscardLoss)
	}
	if math.Abs(forecast.receivesOtherRon-(0.005+0.038*0.5)) > 1e-12 {
		t.Fatalf("receives other ron = %v", forecast.receivesOtherRon)
	}
	if math.Abs(forecast.ownDiscardWin-(0.14/(2.5+1))) > 1e-12 {
		t.Fatalf("own discard win = %v", forecast.ownDiscardWin)
	}

	mature := readyForecast(readyRaceSeat{ready: 0.5, discardLoss: -1, selfDrawChance: -1, selfDrawTax: -1}, 0)
	if math.Abs(mature.ready-1) > 1e-12 {
		t.Fatalf("mature ready = %v, want 1", mature.ready)
	}

	override := readyForecast(readyRaceSeat{ready: 0, selfDrawChance: 0.3, selfDrawTax: 7, discardLoss: 0}, 1)
	if override.selfDraw != 0.3 || override.selfDrawTax != 7 || override.ownDiscardLoss != 0 {
		t.Fatalf("overrides ignored: %+v", override)
	}
}

func TestReadySettlementFor(t *testing.T) {
	context := readyRaceContext{settlement: 4, wallReady: true}
	var forecasts [4]readySeatForecast
	forecasts[1].ready = 0.25
	forecasts[2].ready = 0.5
	if got := readySettlementFor(&context, 0b0110, &forecasts); math.Abs(got-5) > 1e-12 {
		t.Fatalf("wall-ready settlement = %v, want 5", got)
	}
	context.wallReady = false
	context.settlement = 0
	want := -(0.25*(1.8+2.4*0.25) + 0.5*(1.8+2.4*0.5))
	if got := readySettlementFor(&context, 0b0110, &forecasts); math.Abs(got-want) > 1e-12 {
		t.Fatalf("not-ready settlement = %v, want %v", got, want)
	}
}

func TestReadyActiveOpponents(t *testing.T) {
	context := readyRaceContext{opponents: 0b1011}
	if got := readyActiveOpponents(&context, 1); got != 0b1001 {
		t.Fatalf("active opponents = %b, want 1001", got)
	}
	if got := readyActiveOpponents(&context, 2); got != 0b1011 {
		t.Fatalf("active opponents without self = %b", got)
	}
}

func TestArenaReadyRaceNoOpponents(t *testing.T) {
	context := readyRaceContext{wall: 20}
	if got := arenaReadyRace(&context); got != 0 {
		t.Fatalf("race without opponents = %v, want 0", got)
	}
	if got := arenaReadyQuick(&context); got != 0 {
		t.Fatalf("quick without opponents = %v, want 0", got)
	}
}

func TestArenaReadyRaceSettlementBoundary(t *testing.T) {
	context := readyRaceContext{
		self: 0, next: 0, wall: 0, opponents: 0b1110,
		seats: [4]readyRaceSeat{
			0: {discardLoss: -1, selfDrawChance: -1, selfDrawTax: -1},
			1: {ready: 1, discardLoss: -1, selfDrawChance: -1, selfDrawTax: -1},
			2: {ready: 1, discardLoss: -1, selfDrawChance: -1, selfDrawTax: -1},
			3: {ready: 1, discardLoss: -1, selfDrawChance: -1, selfDrawTax: -1},
		},
	}
	if got := arenaReadyRace(&context); math.Abs(got+12.6) > 1e-12 {
		t.Fatalf("ready settlement = %v, want -12.6", got)
	}
	context.wallReady = true
	context.settlement = 4
	for seat := 1; seat < 4; seat++ {
		context.seats[seat].ready = 0
	}
	if got := arenaReadyRace(&context); math.Abs(got-12) > 1e-12 {
		t.Fatalf("wall-ready settlement = %v, want 12", got)
	}
}

func TestArenaReadyRaceKongReplacement(t *testing.T) {
	base := readyRaceContext{
		self: 0, next: 0, wall: 1, opponents: 0b1110,
		drawChance: 1, drawPoints: 1,
		seats: [4]readyRaceSeat{
			0: {discardLoss: -1, selfDrawChance: -1, selfDrawTax: -1},
			1: {discardLoss: -1, selfDrawChance: -1, selfDrawTax: -1},
			2: {discardLoss: -1, selfDrawChance: -1, selfDrawTax: -1},
			3: {discardLoss: -1, selfDrawChance: -1, selfDrawTax: -1},
		},
	}
	plain := arenaReadyRace(&base)
	base.kongReplacement = true
	replacement := arenaReadyRace(&base)
	if math.Abs(plain-6) > 1e-12 || math.Abs(replacement-12) > 1e-12 {
		t.Fatalf("kong replacement scores = %v/%v, want 6/12", plain, replacement)
	}
}

func TestArenaReadyQuickSmallWallMatchesRace(t *testing.T) {
	context := readyRaceContext{
		self: 0, next: 1, wall: 3, opponents: 0b1110,
		drawChance: 0.4, drawPoints: 3, settlement: 2,
		seats: [4]readyRaceSeat{
			1: {ready: 0.3, ronChance: 0.2, ronPoints: 2},
			2: {ready: 0.5, ronChance: 0.1, ronPoints: 4},
			3: {ready: 0.1},
		},
	}
	if got, want := arenaReadyQuick(&context), arenaReadyRace(&context); got != want {
		t.Fatalf("quick at wall 3 = %v, race = %v", got, want)
	}
}

func TestArenaReadyQuickCountsOwnDraws(t *testing.T) {
	context := readyRaceContext{
		self: 0, next: 1, wall: 16, opponents: 0b1110,
		drawChance: 0.3, drawPoints: 4,
		seats: [4]readyRaceSeat{
			1: {discardLoss: -1, selfDrawChance: -1, selfDrawTax: -1},
			2: {discardLoss: -1, selfDrawChance: -1, selfDrawTax: -1},
			3: {discardLoss: -1, selfDrawChance: -1, selfDrawTax: -1},
		},
	}
	if got := arenaReadyQuick(&context); got <= 1 {
		t.Fatalf("quick with live own draws = %v, want a positive draw continuation", got)
	}
}

func TestArenaReadyQuickFinite(t *testing.T) {
	for _, wall := range []int{4, 8, 16, 32, 64} {
		context := readyRaceContext{
			self: 1, next: 2, wall: wall, opponents: 0b1101,
			drawChance: 0.3, drawPoints: 4, settlement: 2,
			seats: [4]readyRaceSeat{
				0: {ready: 0.3, ronChance: 0.2, ronPoints: 2},
				2: {ready: 0.5, ronChance: 0.1, ronPoints: 4},
				3: {ready: 0.1},
			},
		}
		got := arenaReadyQuick(&context)
		if math.IsNaN(got) || math.IsInf(got, 0) {
			t.Fatalf("quick at wall %d is not finite: %v", wall, got)
		}
	}
}
