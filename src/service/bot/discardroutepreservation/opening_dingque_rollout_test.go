package discardroutepreservation

import (
	"context"
	"slices"
	"testing"
)

func TestDingqueDrawSamplesUsePosteriorWithoutReplacement(t *testing.T) {
	stock := receivedDingqueStock{
		drawable: arenaCounts{0: 2, 1: 1, 8: 1},
		mass:     [27]float64{0: 3, 1: 0.3},
	}
	first := newDingqueDrawSamples(&stock, 8, 32)
	second := newDingqueDrawSamples(&stock, 8, 32)
	if len(first) != 32 || len(second) != 32 {
		t.Fatal("expected one path per sample")
	}
	var highMassFirst int
	for i, sequence := range first {
		if !slices.Equal(sequence, second[i]) || len(sequence) != 3 {
			t.Fatalf("sample %d is not deterministic over the three supported physical copies: %v", i, sequence)
		}
		var counts arenaCounts
		for _, tile := range sequence {
			counts[tile]++
		}
		if counts != (arenaCounts{0: 2, 1: 1}) {
			t.Fatalf("sample %d did not respect available copies: %v", i, sequence)
		}
		if sequence[0] == 0 {
			highMassFirst++
		}
	}
	if highMassFirst <= 24 {
		t.Fatalf("larger posterior mass should usually be drawn first, got %d of 32", highMassFirst)
	}
}

func TestDingqueRolloutCannotPeekPastDealerDiscard(t *testing.T) {
	position := policyPosition{wall: 55}
	p := policy{position: &position, active: 3}
	hand := handState{tiles: arenaCounts{0: 3, 1: 1, 3: 3, 4: 1, 6: 3, 8: 3}}
	hand.codes = arenaEncode(hand.tiles)
	hand.setVoid(2)
	original := hand
	stock := receivedDingqueStock{drawable: arenaCounts{1: 1, 4: 1}, mass: [27]float64{1: 1, 4: 1}}
	forecast := p.forecastDingqueOwnDraw(context.Background(), &hand, &stock, true, [][]int{{1}, {4}})
	if samples := forecast.samplePoints; len(samples) != 2 || (samples[0] > 0) == (samples[1] > 0) {
		t.Fatalf("a dealer with two competing waits can only choose one on either identical opening, got %+v", forecast)
	}
	if hand != original || stock.drawable[1] != 1 || stock.drawable[4] != 1 {
		t.Fatal("forecasts must not mutate shared input")
	}
}

func TestDingqueRolloutForcesClearBeforeHu(t *testing.T) {
	position := policyPosition{wall: 55}
	p := policy{position: &position, active: 3}
	hand := handState{tiles: arenaCounts{0: 3, 3: 3, 6: 3, 8: 3, 18: 1}}
	hand.codes = arenaEncode(hand.tiles)
	hand.setVoid(2)
	stock := receivedDingqueStock{drawable: arenaCounts{1: 2, 19: 1}, mass: [27]float64{1: 2, 19: 1}}
	first := p.forecastDingqueOwnDraw(context.Background(), &hand, &stock, false, [][]int{{19}, {1}})
	if first.points != 0 || first.readyRate != 0.5 {
		t.Fatalf("missing suit prevents Hu and must be discarded before live tenpai, got %+v", first)
	}
	second := p.forecastDingqueOwnDraw(context.Background(), &hand, &stock, false, [][]int{{1, 1}})
	winning := hand
	winning.change(18, -1)
	winning.change(1, 2)
	points := 3 * arenaEstimatedMultiplier(arenaBaseFan(winning.tiles, winning.meldTiles, winning.melds, winning.exposed)+1)
	if second.readyRate != 0 || second.points != points {
		t.Fatalf("the second draw should Hu for the three active payers, got %+v want %g points", second, points)
	}
}
