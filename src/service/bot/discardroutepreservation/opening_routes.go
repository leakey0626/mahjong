package discardroutepreservation

import "math"

func arenaCanCompletePure(table []uint64, code, melds, draws, firstRank int, stock *[9]int) bool {
	if draws == 0 {
		return true
	}
	for rank := firstRank; rank < 9; rank++ {
		if stock[rank] == 0 {
			continue
		}
		next := code + arenaPowersOfFive[rank]
		if arenaLaneDistance(table[next], melds, 1) == draws-1 {
			stock[rank]--
			complete := arenaCanCompletePure(table, next, melds, draws-1, rank, stock)
			stock[rank]++
			if complete {
				return true
			}
		}
	}
	return false
}

func arenaPureOuts(hand, available arenaCounts, suit, code, melds, draws int) uint32 {
	var stock [9]int
	unconstrained := true
	for rank := 0; rank < 9; rank++ {
		tile := 9*suit + rank
		stock[rank] = arenaClampInt(available[tile], 0, 4-hand[tile])
		unconstrained = unconstrained && stock[rank]+hand[tile] == 4
	}
	table := arenaSuitTable()
	outs := uint32(0)
	for rank := 0; rank < 9; rank++ {
		if stock[rank] == 0 {
			continue
		}
		next := code + arenaPowersOfFive[rank]
		if arenaLaneDistance(table[next], melds, 1) != draws-1 {
			continue
		}
		stock[rank]--
		if unconstrained || arenaCanCompletePure(table, next, melds, draws-1, 0, &stock) {
			outs |= 1 << uint(9*suit+rank)
		}
		stock[rank]++
	}
	return outs
}

func arenaOpeningPotential(draws int, outs uint32, live arenaCounts, distance int, turns, premium float64) float64 {
	gap := max(0, draws-1-distance)
	if draws > 5 || gap > 2 || (draws > 0 && outs == 0) {
		return 0
	}
	relative := [3]float64{1.0, 0.67, 0.24}
	immediacy := [6]float64{1.0, 1.0, 0.86, 0.68, 0.50, 0.32}
	time := arenaClamp((turns-float64(draws))/(2.0*float64(max(1, draws))), 0.0, 1.0)
	width := 1.0
	if draws != 0 {
		width = math.Min(1.15, 0.48+0.065*float64(arenaTripletCopies(outs, live)))
	}
	return premium * relative[gap] * immediacy[draws] * time * width
}

func arenaOpeningRoutePotential(hand, live arenaCounts, codes arenaSuitCodes, voidSuit, melds, meldSuitMask, distance, wall, activeOpponents int) float64 {
	if voidSuit < 0 || distance < 0 || distance > 4 || wall <= 28 {
		return 0
	}
	limit := min(5, distance+3)
	turns := float64(wall) / float64(1+activeOpponents)
	best := 0.0
	mixedPairs := 0
	mixedSingles := 0
	table := arenaSuitTable()
	for suit := 0; suit < 3; suit++ {
		if suit == voidSuit {
			continue
		}
		if melds == 0 {
			pairs := 0
			singles := 0
			for tile := 9 * suit; tile < 9*(suit+1); tile++ {
				pairs += hand[tile] / 2
				singles += hand[tile] % 2
			}
			mixedPairs += pairs
			mixedSingles += singles
			if arenaSevenPairsShanten(pairs, singles) < limit {
				var suitHand arenaCounts
				var suitStock arenaCounts
				for tile := 9 * suit; tile < 9*(suit+1); tile++ {
					suitHand[tile] = hand[tile]
					suitStock[tile] = live[tile]
				}
				route := arenaLivePairRoutes(suitHand, suitStock, -1).seven
				best = math.Max(best, arenaOpeningPotential(route.draws, route.improvingTiles,
					live, distance, turns, 2.20))
			}
		}
		if meldSuitMask != 0 && meldSuitMask != 1<<uint(suit) {
			continue
		}
		draws := arenaLaneDistance(table[codes[suit]], 4-melds, 1)
		if draws <= limit {
			outs := uint32(0)
			if draws != 0 {
				outs = arenaPureOuts(hand, live, suit, codes[suit], 4-melds, draws)
			}
			premium := 0.85
			if melds == 0 {
				premium = 1.30
			}
			best = math.Max(best, arenaOpeningPotential(draws, outs, live, distance, turns, premium))
		}
	}
	if melds == 0 && arenaSevenPairsShanten(mixedPairs, mixedSingles) < limit {
		route := arenaLivePairRoutes(hand, live, voidSuit).dragon
		best = math.Max(best, arenaOpeningPotential(route.draws, route.improvingTiles,
			live, distance, turns, 1.85))
	}
	triplets := arenaLiveTripletRoutes(hand, live, melds, voidSuit, meldSuitMask).pure
	premium := 1.45
	if melds == 0 {
		premium = 1.95
	}
	return math.Max(best, arenaOpeningPotential(triplets.draws, triplets.improvingTiles|triplets.pongTiles,
		live, distance, turns, premium))
}
