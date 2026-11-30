package bot

import "math/bits"

type arenaTripletRoute struct {
	draws          int
	improvingTiles uint32
	pongTiles      uint32
}

type arenaTripletRoutes struct {
	all  arenaTripletRoute
	pure arenaTripletRoute
}

type arenaTripletPotentialPair struct {
	all  float64
	pure float64
}

type arenaTripletPool struct {
	triplets [4]uint32
	pairs    [3][5]uint32
}

func (pool *arenaTripletPool) add(tile, held, live int) {
	count := arenaClampInt(held, 0, 4)
	stock := arenaClampInt(live, 0, 4-count)
	toTriplet := max(0, 3-count)
	toPair := max(0, 2-count)
	tripletGroup := 4
	if toTriplet <= stock {
		tripletGroup = toTriplet
	}
	mask := uint32(1) << uint(tile)
	if tripletGroup < 4 {
		pool.triplets[tripletGroup] |= mask
	}
	if toPair <= stock {
		pool.pairs[toPair][tripletGroup] |= mask
	}
}

func arenaMergeTripletRoute(best *arenaTripletRoute, candidate arenaTripletRoute) {
	if candidate.draws < best.draws {
		*best = candidate
		return
	}
	if candidate.draws == best.draws {
		best.improvingTiles |= candidate.improvingTiles
		best.pongTiles |= candidate.pongTiles
	}
}

func arenaBestTripletRoute(pool *arenaTripletPool, neededMelds int) arenaTripletRoute {
	best := arenaTripletRoute{draws: arenaUnreachable}
	var tripletTotals [4]int
	for cost := 0; cost < 4; cost++ {
		tripletTotals[cost] = bits.OnesCount32(pool.triplets[cost])
	}
	for pairCost := 0; pairCost < 3 && pairCost <= best.draws; pairCost++ {
		for pairGroup := 0; pairGroup < 5; pairGroup++ {
			pairTiles := pool.pairs[pairCost][pairGroup]
			if pairTiles == 0 {
				continue
			}
			remaining := neededMelds
			candidate := arenaTripletRoute{draws: pairCost}
			if pairCost > 0 {
				candidate.improvingTiles = pairTiles
			}
			for cost := 0; cost < 4 && remaining > 0; cost++ {
				available := tripletTotals[cost]
				if cost == pairGroup {
					available--
				}
				take := min(remaining, available)
				candidate.draws += cost * take
				remaining -= take
				if take > 0 && cost > 0 {
					singlePair := uint32(0)
					if pairTiles&(pairTiles-1) == 0 {
						singlePair = pairTiles
					}
					contributing := pool.triplets[cost] &^ singlePair
					candidate.improvingTiles |= contributing
					if cost == 1 {
						candidate.pongTiles |= contributing
					}
				}
			}
			if remaining == 0 {
				arenaMergeTripletRoute(&best, candidate)
			}
		}
	}
	return best
}

func arenaTripletCopies(tiles uint32, live arenaCounts) int {
	total := 0
	for ; tiles != 0; tiles &= tiles - 1 {
		total += arenaClampInt(live[bits.TrailingZeros32(tiles)], 0, 4)
	}
	return total
}

func arenaTripletPotential(route arenaTripletRoute, live arenaCounts, distance int, turns, premium float64) float64 {
	gap := max(0, route.draws-1-distance)
	if route.draws > 5 || gap > 2 {
		return 0
	}
	if route.draws == 0 {
		return premium
	}
	relevance := [3]float64{1, 0.62, 0.25}
	immediacy := [6]float64{0, 1, 0.81, 0.60, 0.43, 0.28}
	pongWidth := float64(arenaTripletCopies(route.pongTiles, live))
	width := arenaClamp(0.66+0.075*float64(arenaTripletCopies(route.improvingTiles, live))+0.045*pongWidth,
		0.66, 1.28)
	time := arenaClamp((turns+0.35-0.70*float64(route.draws))/(1.55*float64(route.draws)), 0.0, 1.0)
	return premium * relevance[gap] * immediacy[route.draws] * width * time
}

func arenaLiveTripletRoutes(concealed, available arenaCounts, melds, voidSuit, meldSuitMask int) arenaTripletRoutes {
	result := arenaTripletRoutes{
		all:  arenaTripletRoute{draws: arenaUnreachable},
		pure: arenaTripletRoute{draws: arenaUnreachable},
	}
	if melds < 0 || melds > 4 || (voidSuit >= 0 && voidSuit < 3 && meldSuitMask&(1<<uint(voidSuit)) != 0) {
		return result
	}
	var mixed arenaTripletPool
	var pools [3]arenaTripletPool
	canBePure := melds == 0 || (meldSuitMask != 0 && meldSuitMask&(meldSuitMask-1) == 0)
	for tile := 0; tile < 27; tile++ {
		suit := tile / 9
		if suit == voidSuit {
			continue
		}
		mixed.add(tile, concealed[tile], available[tile])
		if canBePure && (meldSuitMask == 0 || meldSuitMask == 1<<uint(suit)) {
			pools[suit].add(tile, concealed[tile], available[tile])
		}
	}
	result.all = arenaBestTripletRoute(&mixed, 4-melds)
	if canBePure {
		for suit := 0; suit < 3; suit++ {
			if suit != voidSuit && (meldSuitMask == 0 || meldSuitMask == 1<<uint(suit)) {
				arenaMergeTripletRoute(&result.pure, arenaBestTripletRoute(&pools[suit], 4-melds))
			}
		}
	}
	return result
}

func arenaTripletPotentials(routes arenaTripletRoutes, live arenaCounts, distance, wall, activeOpponents int) arenaTripletPotentialPair {
	if wall <= 0 {
		return arenaTripletPotentialPair{}
	}
	turns := float64(wall) / float64(1+max(0, activeOpponents))
	return arenaTripletPotentialPair{
		all:  arenaTripletPotential(routes.all, live, distance, turns, 0.75),
		pure: arenaTripletPotential(routes.pure, live, distance, turns, 1.60),
	}
}

func arenaTripletsPotentialRoutes(routes arenaTripletRoutes, live arenaCounts, distance, wall, activeOpponents int) float64 {
	potential := arenaTripletPotentials(routes, live, distance, wall, activeOpponents)
	return max(potential.all, potential.pure)
}

func arenaTripletsPotential(concealed, available arenaCounts, melds, voidSuit, meldSuitMask, distance, wall, activeOpponents int) float64 {
	if wall <= 0 {
		return 0
	}
	return arenaTripletsPotentialRoutes(arenaLiveTripletRoutes(concealed, available, melds, voidSuit, meldSuitMask),
		available, distance, wall, activeOpponents)
}
