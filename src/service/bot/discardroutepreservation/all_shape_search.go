package discardroutepreservation

import (
	"context"
	"math"
	"math/bits"
)

const (
	shapeStandard = iota
	shapeTriplets
	shapeFlush
	shapePureTriplets
	shapeSevenPairs
	shapeDragonPairs
	shapePureSevenPairs
	shapePureDragonPairs
	shapeCount
)

// allShapeSearch keeps the draw and release estimates shared by all discards
// in one decision. Each resulting hand gets its own stock-aware routes.
type allShapeSearch struct {
	ctx         context.Context
	initialized bool
	stock       arenaCounts
	drawStock   arenaCounts
	draw        [27]float64
	pong        [27]float64
	ron         [27]float64
}

func (s *allShapeSearch) initialize(p *policy) {
	if s.initialized {
		return
	}
	p.initializeNetWorld()
	s.stock = p.available
	var total float64
	for tile := range s.draw {
		s.drawStock[tile] = p.drawStock(tile)
		s.draw[tile] = p.drawCopies(tile, 0)
		total += s.draw[tile]
		s.pong[tile] = p.tripletReleaseRate(tile, -1, -1)
		s.ron[tile] = p.releaseRates[tile]
	}
	if total > 0 {
		for tile := range s.draw {
			s.draw[tile] /= total
		}
	}
	s.initialized = true
}

func (s *allShapeSearch) routeValue(route liveShapeRoute, fan int, circuits float64, mayClaim bool) float64 {
	if route.draws < 1 || route.draws >= arenaUnreachable {
		return 0
	}
	var rate float64
	for tiles := route.improvingTiles; tiles != 0; tiles &= tiles - 1 {
		tile := bits.TrailingZeros32(tiles)
		rate += s.draw[tile]
		if mayClaim {
			if route.draws == 1 {
				rate += s.ron[tile]
			} else if route.pongTiles&(1<<uint(tile)) != 0 {
				rate += s.pong[tile]
			}
		}
	}
	// There are fewer chances to make progress once some of the target is
	// filled. Approximate this by giving each required arrival an equal
	// share of the initial rate. No fixed distance or shanten gap cuts a route.
	needed := float64(route.draws)
	completion := math.Pow(-math.Expm1(-rate*circuits/needed), needed)
	return math.Log1p(completion * arenaEstimatedMultiplier(fan))
}

func (s *allShapeSearch) forecasts(p *policy, hand *handState) [shapeCount]float64 {
	var values [shapeCount]float64
	if p.position.wall <= 0 || p.active == 0 {
		return values
	}
	s.initialize(p)
	circuits := float64(p.position.wall) / float64(p.active+1)
	mayClaim := p.voidTiles(hand) == 0
	standard, flush := arenaLiveStandardRoutes(hand, &p.available)
	triplets := arenaLiveTripletRoutes(hand.tiles, p.available, hand.melds, hand.voidSuit, hand.meldSuitMask)
	seven, dragon, pureSeven, pureDragon := arenaLiveShapePairRoutes(hand, &p.available)

	values[shapeStandard] = s.routeValue(standard, 1, circuits, mayClaim)
	values[shapeTriplets] = s.eventRouteValue(liveShapeRoute(triplets.all), 2, circuits, mayClaim, func(visit func(*concreteRouteTarget) bool) {
		arenaVisitConcreteTripletTargets(hand, &p.available, -1, triplets.all.draws, visit)
	})
	values[shapePureTriplets] = s.eventRouteValue(liveShapeRoute(triplets.pure), 4, circuits, mayClaim, func(visit func(*concreteRouteTarget) bool) {
		for suit := range flush {
			arenaVisitConcreteTripletTargets(hand, &p.available, suit, triplets.pure.draws, visit)
		}
	})
	values[shapeSevenPairs] = s.routeValue(seven, 3, circuits, mayClaim)
	values[shapeDragonPairs] = s.routeValue(dragon, 4, circuits, mayClaim)
	for suit := range flush {
		flushValue := s.eventRouteValue(flush[suit], 3, circuits, mayClaim, func(visit func(*concreteRouteTarget) bool) {
			arenaVisitConcreteFlushTargets(hand, &p.available, suit, flush[suit].draws, visit)
		})
		values[shapeFlush] = max(values[shapeFlush], flushValue)
		values[shapePureSevenPairs] = max(values[shapePureSevenPairs], s.routeValue(pureSeven[suit], 5, circuits, mayClaim))
		values[shapePureDragonPairs] = max(values[shapePureDragonPairs], s.routeValue(pureDragon[suit], 6, circuits, mayClaim))
	}
	return values
}

func (p *policy) shapeRankingBonus(values [shapeCount]float64, distance int, protectReady bool) float64 {
	// The forecast already includes the real payout. Apply the preferences
	// only to the ranking bonus, using the original weights as neutral values.
	pairsScale := p.weights[weightPairs] / baselinePairsWeight
	values[shapeSevenPairs] *= pairsScale
	values[shapeDragonPairs] *= pairsScale
	values[shapePureSevenPairs] *= pairsScale
	values[shapePureDragonPairs] *= pairsScale
	tripletScale := p.weights[weightTripletFollow] / baselineTripletFollowWeight
	values[shapeTriplets] *= tripletScale
	values[shapePureTriplets] *= tripletScale

	var best, total float64
	for _, value := range values {
		best = max(best, value)
		total += value
	}
	// Give fallback routes some weight without adding overlapping win
	// probabilities. The exact wait and payout already dominate at tenpai.
	bonus := 0.65*best + 0.35*total/shapeCount
	if distance == 0 {
		return 0.15 * bonus
	}
	if protectReady {
		return 0.5 * bonus
	}
	return bonus
}
