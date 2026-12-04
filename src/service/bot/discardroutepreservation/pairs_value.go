package discardroutepreservation

import (
	"math"
	"math/bits"
)

type arenaPairRoute struct {
	draws            int
	improvingTiles   uint32
	drawCombinations int
}

type arenaPairRoutes struct {
	seven  arenaPairRoute
	dragon arenaPairRoute
}

func arenaMergePairRoute(target *arenaPairRoute, source arenaPairRoute, missing int, tile uint32, combinations int) {
	draws := source.draws + missing
	if draws >= arenaUnreachable || draws > target.draws {
		return
	}
	improving := source.improvingTiles
	if missing > 0 {
		improving |= tile
	}
	ways := source.drawCombinations * combinations
	if draws < target.draws {
		*target = arenaPairRoute{draws: draws, improvingTiles: improving, drawCombinations: ways}
		return
	}
	target.improvingTiles |= improving
	if ways > target.drawCombinations {
		target.drawCombinations = ways
	}
}

var arenaPairWays = [5][5]int{
	{1, 0, 0, 0, 0},
	{1, 1, 0, 0, 0},
	{1, 2, 1, 0, 0},
	{1, 3, 3, 1, 0},
	{1, 4, 6, 4, 1},
}

func arenaPairChoose(copies, needed int) int {
	return arenaPairWays[copies][needed]
}

func arenaPairPotential(route arenaPairRoute, live arenaCounts, distance int, turns, premium float64) float64 {
	if route.draws < 1 || route.draws > 4 || route.draws > distance+3 {
		return 0
	}
	effectiveCopies := 0
	for tiles := route.improvingTiles; tiles != 0; tiles &= tiles - 1 {
		effectiveCopies += arenaClampInt(live[bits.TrailingZeros32(tiles)], 0, 4)
	}
	gap := max(0, route.draws-1-distance)
	relative := [3]float64{1.0, 0.55, 0.22}
	immediate := [5]float64{0.0, 1.0, 0.77, 0.54, 0.36}
	time := arenaClamp((turns+0.25-0.75*float64(route.draws))/(1.6*float64(route.draws)), 0.0, 1.0)
	width := arenaClamp(0.68+0.075*float64(effectiveCopies), 0.68, 1.22)
	depth := 0.65 + 0.35*math.Min(1.0, math.Pow(float64(route.drawCombinations), 1.0/float64(route.draws))/2.0)
	return premium * relative[gap] * immediate[route.draws] * time * width * depth
}

func arenaLivePairRoutes(hand, live arenaCounts, voidSuit int) arenaPairRoutes {
	normal, dragon := arenaLivePairRoutesForTiles(&hand, &live, 0, len(hand), voidSuit)
	seven := normal
	arenaMergePairRoute(&seven, dragon, 0, 0, 1)
	return arenaPairRoutes{seven: seven, dragon: dragon}
}

// Keep the two final lanes separate so the candidate can value the normal and
// dragon patterns independently before considering their single-suit variants.
func arenaLivePairRoutesForTiles(hand, live *arenaCounts, first, end, voidSuit int) (arenaPairRoute, arenaPairRoute) {
	var normal [8]arenaPairRoute
	var dragon [8]arenaPairRoute
	for index := range normal {
		normal[index].draws = arenaUnreachable
		dragon[index].draws = arenaUnreachable
	}
	normal[0] = arenaPairRoute{draws: 0, improvingTiles: 0, drawCombinations: 1}
	for tile := first; tile < end; tile++ {
		if tile/9 == voidSuit {
			continue
		}
		copies := arenaClampInt(live[tile], 0, 4-hand[tile])
		pairMissing := max(0, 2-hand[tile])
		quadMissing := 4 - hand[tile]
		pairWays := arenaPairChoose(copies, pairMissing)
		quadWays := arenaPairChoose(copies, quadMissing)
		mask := uint32(1) << uint(tile)
		for pairs := 7; pairs >= 1; pairs-- {
			if pairWays != 0 {
				arenaMergePairRoute(&normal[pairs], normal[pairs-1], pairMissing, mask, pairWays)
				arenaMergePairRoute(&dragon[pairs], dragon[pairs-1], pairMissing, mask, pairWays)
			}
			if pairs >= 2 && quadWays != 0 {
				arenaMergePairRoute(&dragon[pairs], normal[pairs-2], quadMissing, mask, quadWays)
				arenaMergePairRoute(&dragon[pairs], dragon[pairs-2], quadMissing, mask, quadWays)
			}
		}
	}
	return normal[7], dragon[7]
}

func (route arenaPairRoute) liveShape() liveShapeRoute {
	return liveShapeRoute{draws: route.draws, improvingTiles: route.improvingTiles}
}

func arenaLiveShapePairRoutes(hand *handState, stock *arenaCounts) (normal, dragon liveShapeRoute, pureNormal, pureDragon [3]liveShapeRoute) {
	unreachable := liveShapeRoute{draws: arenaUnreachable}
	normal, dragon = unreachable, unreachable
	for suit := range pureNormal {
		pureNormal[suit], pureDragon[suit] = unreachable, unreachable
	}
	if hand.melds != 0 {
		return normal, dragon, pureNormal, pureDragon
	}

	mixed, mixedDragon := arenaLivePairRoutesForTiles(&hand.tiles, stock, 0, len(hand.tiles), hand.voidSuit)
	for suit := range pureNormal {
		if suit == hand.voidSuit {
			continue
		}
		first := suit * arenaRankCount
		suited, suitedDragon := arenaLivePairRoutesForTiles(&hand.tiles, stock, first, first+arenaRankCount, hand.voidSuit)
		pureNormal[suit], pureDragon[suit] = suited.liveShape(), suitedDragon.liveShape()
	}
	return mixed.liveShape(), mixedDragon.liveShape(), pureNormal, pureDragon
}

func arenaPairsPotential(hand, available arenaCounts, voidSuit, distance, wall, activeOpponents int) float64 {
	if distance < 1 || distance > 3 || wall < 4 || voidSuit < 0 {
		return 0
	}
	pairs := 0
	singles := 0
	for tile := 0; tile < 27; tile++ {
		if tile/9 != voidSuit {
			pairs += hand[tile] / 2
			singles += hand[tile] % 2
		}
	}
	theoretical := arenaSevenPairsShanten(pairs, singles)
	if theoretical > 3 || theoretical > distance+2 {
		return 0
	}
	routes := arenaLivePairRoutes(hand, available, voidSuit)
	turns := float64(wall) / float64(1+activeOpponents)
	return math.Max(arenaPairPotential(routes.seven, available, distance, turns, 0.64),
		arenaPairPotential(routes.dragon, available, distance, turns, 1.69))
}
