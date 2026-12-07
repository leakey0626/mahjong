package discardroutepreservation

import (
	"context"
	"math"

	"mahjong/src/constant"
	"mahjong/src/service/bot"
)

type receivedDingqueStock struct {
	drawable arenaCounts
	mass     [27]float64
	suitMass [constant.SuitCount]float64
	total    float64
}

func (p *policy) receivedDingqueStock(ctx context.Context, observation bot.Observation) (receivedDingqueStock, bool) {
	var result receivedDingqueStock
	var sentTotal int
	for tile, sent := range retainedExchangeTiles(observation, p.position) {
		if sent > 0 {
			sentTotal += sent
		}
		result.drawable[tile] = max(0, p.available[tile]-sent)
		result.mass[tile] = float64(result.drawable[tile])
	}
	if sentTotal != constant.ExchangeTileCount {
		return result, false
	}
	var received [constant.ExchangeTileCount]int
	if len(observation.OwnReceivedTiles) == len(received) {
		valid := true
		for index, tile := range observation.OwnReceivedTiles {
			var ok bool
			received[index], ok = policyTileID(tile)
			valid = valid && ok
		}
		if valid {
			sender := (observation.Seat + constant.SeatCount - p.position.exchangeOffset) % constant.SeatCount
			retained := observation.TileCounts[sender] - constant.ExchangeTileCount
			if estimate, ok := estimateReceivedTileStock(ctx, result.drawable, received, retained); ok {
				result.mass = estimate
			}
		}
	}
	for tile, mass := range result.mass {
		result.suitMass[tile/arenaRankCount] += mass
		result.total += float64(result.drawable[tile])
	}
	return result, result.total > 0
}

func (p *policy) receivedDingqueValue(hand *handState, stock *receivedDingqueStock, firstDiscard bool) float64 {
	// Form the improving-tile set once, then compare the weighted mass to the
	// count implied by known cards alone.
	distance := hand.distance()
	var copies, weighted float64
	for tile, count := range stock.drawable {
		if count == 0 || tile/arenaRankCount == hand.voidSuit || hand.tiles[tile] == constant.CopiesPerTile {
			continue
		}
		hand.change(tile, 1)
		if hand.distance() < distance {
			knownMass := float64(count) * p.drawBias[tile]
			inferredMass := stock.mass[tile] * p.drawBias[tile]
			if distance == 0 {
				waitWeight := p.waitWeight(tile)
				knownMass = (float64(count) + 0.76*(knownMass-float64(count))) * waitWeight
				inferredMass = (float64(count) + 0.76*(inferredMass-float64(count))) * waitWeight
			}
			copies += knownMass
			weighted += inferredMass
		}
		hand.change(tile, -1)
	}
	value := p.opening(hand, &stock.drawable) + 0.09*math.Log1p(copies)
	value += 0.30 * (math.Log1p(weighted) - math.Log1p(copies))

	rawMissing := p.voidTiles(hand)
	missing := max(0, rawMissing-arenaIntOf(firstDiscard))
	// Replace opening's fixed per-tile penalty with the expected number
	// of own draws needed to clear; a dealer can discard once before drawing.
	draws := expectedDingqueClearanceDraws(missing, stock.total, stock.total-stock.suitMass[hand.voidSuit])
	return value + p.weights[weightVoid]*(float64(rawMissing)-draws)
}

// Under a fixed next-draw distribution a retained-suit draw clears one tile,
// while drawing the missing suit leaves the number still to clear unchanged.
func expectedDingqueClearanceDraws(missing int, total, keep float64) float64 {
	if missing == 0 {
		return 0
	}
	if keep <= 0 {
		return math.Inf(1)
	}
	return float64(missing) * total / keep
}
