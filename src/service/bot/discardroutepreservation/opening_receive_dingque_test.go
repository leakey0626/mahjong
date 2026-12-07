package discardroutepreservation

import (
	"context"
	"math"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/service/bot"
)

func TestReceivedDingqueStockUsesSenderAndKnownSentTiles(t *testing.T) {
	ctx := context.Background()
	const seat = 1
	for _, direction := range []constant.ExchangeDirection{constant.ExchangeNext, constant.ExchangeOpposite, constant.ExchangePrevious} {
		obs := bot.Observation{
			Seat: seat, ExchangeDirection: direction, WallRemaining: 55,
			OwnSentTiles: []entity.Tile{
				{Suit: constant.SuitWan, Rank: 1}, {Suit: constant.SuitWan, Rank: 1}, {Suit: constant.SuitWan, Rank: 7},
			},
			OwnReceivedTiles: []entity.Tile{
				{Suit: constant.SuitTiao, Rank: 2}, {Suit: constant.SuitTiao, Rank: 5}, {Suit: constant.SuitTiao, Rank: 8},
			},
			TileCounts: [constant.SeatCount]int{4, 13, 4, 4},
		}
		obs.OwnTiles = append(append([]entity.Tile(nil), obs.OwnReceivedTiles...), entity.Tile{Suit: constant.SuitWan, Rank: 1})
		for possibleSender := 0; possibleSender < constant.SeatCount; possibleSender++ {
			if direction.Recipient(possibleSender) == seat {
				obs.TileCounts[possibleSender] = 13
			}
		}
		position, err := policyPositionFrom(obs, policyTaskDingque)
		if err != nil {
			t.Fatal(err)
		}
		weights := defaultWeights()
		p := newPolicy(&position, nil, &weights)
		stock, ok := p.receivedDingqueStock(ctx, obs)
		if !ok || stock.drawable[0] != 1 || stock.drawable[6] != 3 {
			t.Fatalf("direction %v did not subtract known sent cards: %v", direction, stock.drawable)
		}
		if math.Abs(stock.suitMass[0]+stock.suitMass[1]+stock.suitMass[2]-stock.total) > 1e-9 {
			t.Fatalf("direction %v changed total draw mass", direction)
		}
		obs.OwnReceivedTiles = nil
		fallback, ok := p.receivedDingqueStock(ctx, obs)
		if !ok || fallback.drawable != stock.drawable || fallback.total != stock.total {
			t.Fatalf("direction %v should keep the known-card estimate without incoming tiles", direction)
		}
		for tile, copies := range fallback.drawable {
			if fallback.mass[tile] != float64(copies) {
				t.Fatalf("direction %v changed known-card estimate for tile %d without incoming tiles", direction, tile)
			}
		}
		if stock.suitMass[1] <= fallback.suitMass[1] {
			t.Fatalf("direction %v did not use sender evidence: base %v, posterior %v", direction, fallback.suitMass, stock.suitMass)
		}
	}
}

func TestReceivedDingqueKeepsLegacyWaitWeightWithNeutralStock(t *testing.T) {
	position := policyPosition{wall: 55, hand: arenaCounts{0: 3, 3: 3, 6: 3, 8: 3, 4: 1}}
	for seat := range position.players {
		position.players[seat].voidSuit = -1
		position.players[seat].concealedCount = constant.HandSize
	}
	weights := defaultWeights()
	p := newPolicy(&position, nil, &weights)
	hand := p.hand
	hand.setVoid(2)
	if hand.distance() != 0 {
		t.Fatal("fixture must be ready")
	}
	stock := receivedDingqueStock{drawable: p.available}
	for tile, count := range stock.drawable {
		mass := float64(count)
		stock.mass[tile] = mass
		stock.suitMass[tile/arenaRankCount] += mass
		stock.total += mass
	}
	want := p.opening(&hand, &p.available) + 0.09*math.Log1p(p.acceptance(&hand, -2, false, false).copies)
	if got := p.receivedDingqueValue(&hand, &stock, false); math.Abs(got-want) > 1e-9 {
		t.Fatalf("neutral estimate reduced or inflated the original wait value: got %g, want %g", got, want)
	}
}

func TestAbsoluteDingqueClearanceReplacesMissingTilePenalty(t *testing.T) {
	position := policyPosition{wall: 55, hand: arenaCounts{0: 2, 1: 2, 9: 3, 10: 2, 11: 2, 18: 1, 19: 2}}
	for seat := range position.players {
		position.players[seat].voidSuit = -1
		position.players[seat].concealedCount = constant.HandSize
	}
	weights := defaultWeights()
	p := newPolicy(&position, nil, &weights)
	hand := p.hand
	hand.setVoid(2)
	stock := receivedDingqueStock{drawable: p.available, total: 90,
		suitMass: [3]float64{30, 30, 30}}
	for tile, count := range stock.drawable {
		stock.mass[tile] = float64(count)
	}
	fixedPenaltyScore := p.opening(&hand, &p.available) + 0.09*math.Log1p(p.acceptance(&hand, -2, false, false).copies)
	for _, test := range []struct {
		dealerFirstDiscard bool
		wantClearDraws     float64
	}{
		{false, 4.5},
		{true, 3},
	} {
		want := fixedPenaltyScore + weights[weightVoid]*(3-test.wantClearDraws)
		got := p.receivedDingqueValue(&hand, &stock, test.dealerFirstDiscard)
		if math.Abs(got-want) > 1e-9 {
			t.Errorf("first discard %t: score = %g, want %g", test.dealerFirstDiscard, got, want)
		}
	}
	if got := expectedDingqueClearanceDraws(0, 90, 0); got != 0 {
		t.Errorf("cleared hand requires %g draws", got)
	}
	if got := expectedDingqueClearanceDraws(2, 180, 120); got != 3 {
		t.Errorf("an equivalent rescaled stock requires %g draws, want 3", got)
	}
}
