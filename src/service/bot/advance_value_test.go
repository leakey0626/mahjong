package bot

import (
	"math"
	"testing"
)

func TestArenaOpponentIntervalBoundaries(t *testing.T) {
	if got := arenaOpponentInterval(0, 0.2, 0.1); got.survival != 1 {
		t.Fatalf("zero duration survival = %v, want 1", got.survival)
	}
	if got := arenaOpponentInterval(1, 1, 0); got.survival != 0 || got.pong != 1 || got.checkout != 0 {
		t.Fatalf("pong-certain interval = %+v", got)
	}
	if got := arenaOpponentInterval(1, 0, 1); got.survival != 0 || got.pong != 0 || got.checkout != 1 {
		t.Fatalf("checkout-certain interval = %+v", got)
	}
	if got := arenaOpponentInterval(1, 1, 1); got.survival != 0 || got.pong != 0.5 || got.checkout != 0.5 {
		t.Fatalf("both-certain interval = %+v", got)
	}
	if got := arenaOpponentInterval(2, 0, 0); got.survival != 1 || got.exposure != 2 {
		t.Fatalf("zero-rate interval = %+v", got)
	}
}

func TestArenaOpponentIntervalGeneral(t *testing.T) {
	interval := arenaOpponentInterval(1, 0.2, 0.1)
	rate := -math.Log1p(-0.2) - math.Log1p(-0.1)
	mass := rate
	wantExposure := -math.Expm1(-mass) / rate
	wantDelay := 1/rate - 1/math.Expm1(mass)
	if math.Abs(interval.survival-math.Exp(-mass)) > 1e-12 {
		t.Fatalf("survival = %v, want %v", interval.survival, math.Exp(-mass))
	}
	if math.Abs(interval.survival+interval.pong+interval.checkout-1) > 1e-12 {
		t.Fatalf("probabilities do not sum to one: %+v", interval)
	}
	if math.Abs(interval.exposure-wantExposure) > 1e-12 {
		t.Fatalf("exposure = %v, want %v", interval.exposure, wantExposure)
	}
	if math.Abs(interval.eventDelay-wantDelay) > 1e-12 {
		t.Fatalf("event delay = %v, want %v", interval.eventDelay, wantDelay)
	}

	tiny := arenaOpponentInterval(1e-3, 1e-6, 1e-6)
	tinyMass := (2e-6) * 1e-3
	if math.Abs(tiny.eventDelay-1e-3*(0.5-tinyMass/12)) > 1e-15 {
		t.Fatalf("small-mass delay = %v, want linear approximation", tiny.eventDelay)
	}
}

func TestArenaAdvanceToTenpaiBounds(t *testing.T) {
	base := arenaAdvanceRaceInput{
		cycles:                0,
		drawProbability:       0.5,
		unresolvedValue:       -3,
		opponentTaxPerCircuit: 1,
	}
	for _, cycles := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -2} {
		input := base
		input.cycles = cycles
		result := arenaAdvanceToTenpai(input)
		if result.unresolvedProbability != 1 || result.netValue != -3 || result.meanTenpaiDelay != 0 {
			t.Fatalf("cycles %v result = %+v", cycles, result)
		}
	}

	certain := base
	certain.cycles = 1
	certain.drawProbability = 2
	certain.firstDrawDelay = -1
	certain.drawTenpaiValue = 2
	certain.unresolvedValue = 0
	result := arenaAdvanceToTenpai(certain)
	if math.Abs(result.drawTenpaiProbability-1) > 1e-12 || math.Abs(result.netValue-2) > 1e-12 {
		t.Fatalf("certain draw result = %+v", result)
	}
}

func TestArenaAdvanceToTenpaiAccounting(t *testing.T) {
	input := arenaAdvanceRaceInput{
		cycles:                2,
		firstDrawDelay:        0,
		drawProbability:       0.5,
		drawTenpaiValue:       10,
		missDiscardCost:       1,
		opponentTaxPerCircuit: 0,
	}
	result := arenaAdvanceToTenpai(input)
	if math.Abs(result.drawTenpaiProbability-0.75) > 1e-12 ||
		math.Abs(result.unresolvedProbability-0.25) > 1e-12 ||
		math.Abs(result.missDiscardCost-0.75) > 1e-12 ||
		math.Abs(result.netValue-6.75) > 1e-12 {
		t.Fatalf("accounting result = %+v", result)
	}
	if math.Abs(result.meanTenpaiDelay-1.0/3.0) > 1e-12 {
		t.Fatalf("mean tenpai delay = %v, want 1/3", result.meanTenpaiDelay)
	}

	taxed := input
	taxed.opponentTaxPerCircuit = 1
	withTax := arenaAdvanceToTenpai(taxed)
	if !(withTax.netValue < result.netValue) || !(withTax.opponentTax > 0) {
		t.Fatalf("opponent tax did not reduce value: %+v vs %+v", withTax, result)
	}

	checkout := arenaAdvanceRaceInput{
		cycles:              2,
		checkoutProbability: 1,
		checkoutValue:       4,
		unresolvedValue:     -9,
	}
	if got := arenaAdvanceToTenpai(checkout); math.Abs(got.netValue-4) > 1e-12 ||
		math.Abs(got.checkoutProbability-1) > 1e-12 || got.unresolvedProbability != 0 {
		t.Fatalf("checkout result = %+v", got)
	}
}
