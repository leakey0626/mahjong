package discardroutepreservation

import (
	"context"
	"math"
	"math/rand/v2"
)

type dingqueOwnDrawForecast struct {
	points, readyRate float64
	samplePoints      []float64
}

// newDingqueDrawSamples returns common scenarios for all candidate void suits.
// Each physical copy is sampled at most once, using the posterior relative
// weight of its tile kind. The seed depends only on information already known.
func newDingqueDrawSamples(stock *receivedDingqueStock, horizon, samples int) [][]int {
	if horizon <= 0 || samples <= 0 {
		return nil
	}
	unitMass := dingqueCopyMass(stock)
	var supported int
	var totalMass float64
	seed := uint64(1442695040888963407)
	for tile, copies := range stock.drawable {
		seed = seed*131 + uint64(max(0, copies)+1)
		if unitMass[tile] > 0 {
			supported += copies
			totalMass += stock.mass[tile]
		}
	}
	horizon = min(horizon, supported)
	if horizon == 0 {
		return nil
	}
	rng := rand.New(rand.NewPCG(seed, 0xb3aab982876af417))
	scenarios := make([][]int, samples)
	flat := make([]int, samples*horizon)
	for sample := range scenarios {
		sequence := flat[sample*horizon : (sample+1)*horizon]
		scenarios[sample] = sequence
		remaining, currentMass := stock.drawable, totalMass
		for draw := range sequence {
			threshold := rng.Float64() * currentMass
			chosen := -1
			for tile, copies := range remaining {
				if copies <= 0 || unitMass[tile] <= 0 {
					continue
				}
				chosen = tile
				threshold -= float64(copies) * unitMass[tile]
				if threshold < 0 {
					break
				}
			}
			sequence[draw] = chosen
			remaining[chosen]--
			currentMass -= unitMass[chosen]
		}
	}
	return scenarios
}

func dingqueCopyMass(stock *receivedDingqueStock) [27]float64 {
	var unitMass [27]float64
	for tile, copies := range stock.drawable {
		if copies > 0 && stock.mass[tile] > 0 {
			unitMass[tile] = stock.mass[tile] / float64(copies)
		}
	}
	return unitMass
}

// forecastDingqueOwnDraw estimates gross self-draw receipts from the currently
// active seats. It does not model opponent exits or payouts from their actions.
// readyRate is the probability of a live wait at the horizon without a win.
func (p *policy) forecastDingqueOwnDraw(ctx context.Context, hand *handState, stock *receivedDingqueStock,
	firstDiscard bool, draws [][]int) dingqueOwnDrawForecast {
	var forecast dingqueOwnDrawForecast
	if len(draws) == 0 || ctx.Err() != nil {
		return forecast
	}
	forecast.samplePoints = make([]float64, 0, len(draws))
	unitMass := dingqueCopyMass(stock)
	for _, sequence := range draws {
		if ctx.Err() != nil {
			break
		}
		current := *hand
		remaining := stock.drawable
		won := false
		if firstDiscard {
			won = p.dingqueRolloutTurn(&current, &remaining, &unitMass, -1)
		}
		if !won {
			for _, tile := range sequence {
				current.change(tile, 1)
				remaining[tile]--
				if p.dingqueRolloutTurn(&current, &remaining, &unitMass, tile) {
					won = true
					break
				}
			}
		}
		points := 0.0
		if won {
			fan := arenaBaseFan(current.tiles, current.meldTiles, current.melds, current.exposed)
			points = float64(p.active) * arenaEstimatedMultiplier(fan+1)
		} else if p.voidTiles(&current) == 0 && current.distance() == 0 &&
			dingqueRolloutOuts(&current, &remaining, &unitMass, 0) > 0 {
			forecast.readyRate++
		}
		forecast.points += points
		forecast.samplePoints = append(forecast.samplePoints, points)
	}
	if completed := len(forecast.samplePoints); completed > 0 {
		forecast.points /= float64(completed)
		forecast.readyRate /= float64(completed)
	}
	return forecast
}

// dingqueRolloutTurn uses the hand and only the stock remaining after the
// current draw. Giving this policy no future draws keeps paired trials honest.
func (p *policy) dingqueRolloutTurn(hand *handState, remaining *arenaCounts, unitMass *[27]float64, drawn int) bool {
	firstVoid := hand.voidSuit * arenaRankCount
	if drawn >= firstVoid && drawn < firstVoid+arenaRankCount {
		hand.change(drawn, -1)
		return false
	}
	for tile := firstVoid; tile < firstVoid+arenaRankCount; tile++ {
		if hand.tiles[tile] > 0 {
			hand.change(tile, -1)
			return false
		}
	}
	if hand.distance() < 0 {
		return true
	}

	var distances [27]int
	nearest := arenaUnreachable
	for tile, copies := range hand.tiles {
		if copies == 0 {
			continue
		}
		hand.change(tile, -1)
		distances[tile] = hand.distance()
		hand.change(tile, 1)
		nearest = min(nearest, distances[tile])
	}
	best, bestDistance, bestScore := -1, arenaUnreachable, policyWorst
	for tile, copies := range hand.tiles {
		distance := distances[tile]
		if copies == 0 || (distance > nearest && !(nearest == 0 && distance == 1)) {
			continue
		}
		hand.change(tile, -1)
		outs := dingqueRolloutOuts(hand, remaining, unitMass, distance)
		score := math.Log1p(outs) + 0.22*p.purity(hand, distance)
		hand.change(tile, 1)
		// A nominal tenpai with no drawable winning tile competes at one
		// shanten. This avoids preferring a dead wait solely by tile order.
		effectiveDistance := distance + arenaIntOf(distance == 0 && outs == 0)
		if effectiveDistance < bestDistance || (effectiveDistance == bestDistance && score > bestScore) {
			best, bestDistance, bestScore = tile, effectiveDistance, score
		}
	}
	if best >= 0 {
		hand.change(best, -1)
	}
	return false
}

func dingqueRolloutOuts(hand *handState, remaining *arenaCounts, unitMass *[27]float64, distance int) float64 {
	var outs float64
	for tile, copies := range remaining {
		if copies <= 0 || unitMass[tile] <= 0 || hand.tiles[tile] >= 4 || tile/arenaRankCount == hand.voidSuit {
			continue
		}
		hand.change(tile, 1)
		if hand.distance() < distance {
			mass := float64(copies) * unitMass[tile]
			if distance == 0 {
				mass *= 1 + 0.10*float64(arenaBaseFan(hand.tiles, hand.meldTiles, hand.melds, hand.exposed))
			}
			outs += mass
		}
		hand.change(tile, -1)
	}
	return outs
}
