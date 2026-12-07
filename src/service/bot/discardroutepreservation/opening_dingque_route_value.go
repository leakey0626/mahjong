package discardroutepreservation

import "math/bits"

// dingqueRouteForecast estimates gross self-draw receipts in base-point units
// for one kept route, including the self-draw fan.
type dingqueRouteForecast struct {
	points      float64
	probability float64
}

func (p *policy) forecastDingqueRoutes(hand *handState, stock *receivedDingqueStock, clearDraws float64) dingqueRouteForecast {
	if p.active <= 0 {
		return dingqueRouteForecast{}
	}
	payers := float64(p.active)
	missing := p.voidTiles(hand)
	if hand.distance() < 0 && missing == 0 {
		// A completed dealer hand can win immediately, without taking a draw.
		fan := arenaBaseFan(hand.tiles, hand.meldTiles, hand.melds, hand.exposed) + 1
		return dingqueRouteForecast{points: payers * arenaEstimatedMultiplier(fan), probability: 1}
	}
	ownTurns := float64(p.position.wall) / (payers + 1)
	clearDraws = max(0, clearDraws)
	if stock.total <= 0 || !(ownTurns > clearDraws) {
		return dingqueRouteForecast{}
	}
	if missing == 0 {
		size := 0
		for _, copies := range hand.tiles {
			size += copies
		}
		if size == 14-3*hand.melds {
			// The dealer commits a discard before seeing another draw. Keep
			// the best resulting forecast instead of pooling incompatible outs.
			var best dingqueRouteForecast
			for tile, copies := range hand.tiles {
				if copies > 0 {
					reply := *hand
					reply.change(tile, -1)
					candidate := p.forecastDingqueRoutes(&reply, stock, clearDraws)
					if candidate.betterThan(best) {
						best = candidate
					}
				}
			}
			return best
		}
	}

	reachable := stock.drawable
	for tile, mass := range stock.mass {
		if mass <= 0 {
			reachable[tile] = 0
		}
	}
	standard, flush := arenaLiveStandardRoutes(hand, &reachable)
	triplets := arenaLiveTripletRoutes(hand.tiles, reachable, hand.melds, hand.voidSuit, hand.meldSuitMask)
	seven, dragon, pureSeven, pureDragon := arenaLiveShapePairRoutes(hand, &reachable)
	closed := arenaIntOf(hand.melds == 0)

	var result dingqueRouteForecast
	consider := func(route liveShapeRoute, baseFan int) {
		if route.draws <= 0 || route.draws >= arenaUnreachable {
			return
		}
		var outMass float64
		for tiles := route.improvingTiles; tiles != 0; tiles &= tiles - 1 {
			tile := bits.TrailingZeros32(tiles)
			if reachable[tile] > 0 {
				outMass += stock.mass[tile]
			}
		}
		chance, payerMass := dingqueRouteCompletion(route.draws, outMass/stock.total, ownTurns, clearDraws)
		fan := baseFan + closed + 1
		candidate := dingqueRouteForecast{points: payerMass * payers * arenaEstimatedMultiplier(fan), probability: chance}
		if candidate.betterThan(result) {
			result = candidate
		}
	}

	// Each lane describes an alternative allocation of the same retained tiles.
	// Price the best lane once, including when an out serves multiple patterns.
	consider(standard, 1)
	consider(liveShapeRoute(triplets.all), 2)
	consider(liveShapeRoute(triplets.pure), 4)
	consider(seven, 3)
	consider(dragon, 4)
	for suit := range flush {
		consider(flush[suit], 3)
		consider(pureSeven[suit], 5)
		consider(pureDragon[suit], 6)
	}
	return result
}

func (forecast dingqueRouteForecast) betterThan(other dingqueRouteForecast) bool {
	return forecast.points > other.points || (forecast.points == other.points && forecast.probability > other.probability)
}

// dingqueRouteCompletion follows the mass at each number of completed route
// arrivals. The initial mask is the union of useful tiles in minimum-draw
// targets; availability narrows as a route commits to particular arrivals.
func dingqueRouteCompletion(required int, rate, turns, clearDraws float64) (chance, payerMass float64) {
	if rate <= 0 || turns <= clearDraws || required <= 0 || required >= arenaUnreachable {
		return 0, 0
	}
	rate = min(1, rate)
	var progress [arenaUnreachable]float64
	progress[0] = 1
	for start := 0.0; start < turns; start++ {
		end := min(turns, start+1)
		for filled := required - 1; filled >= 0; filled-- {
			// Earlier arrivals in a retained suit also clear a missing tile.
			// The last one only pays if clearance has already completed.
			exposure := end - start
			if filled == required-1 {
				exposure = max(0, end-max(start, clearDraws))
			}
			hit := progress[filled] * rate * exposure * float64(required-filled) / float64(required)
			progress[filled] -= hit
			if filled+1 == required {
				chance += hit
				// Late self-draws tend to have fewer active payers. Use the
				// elapsed wall fraction as a discount, without treating the
				// other players' hidden hands or outcomes as observed.
				payerMass += hit * (1 - 0.5*end/turns)
			} else {
				progress[filled+1] += hit
			}
		}
	}
	return chance, payerMass
}
