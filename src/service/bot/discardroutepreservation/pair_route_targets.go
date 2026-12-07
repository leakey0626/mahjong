package discardroutepreservation

import "slices"

const (
	sevenPairUnits          = 7
	maxExpandedBigHandDraws = 3
	maxConcretePairTargets  = 32
)

type concretePairTile struct {
	pair targetNeed
	quad targetNeed
}

// arenaVisitConcretePairTargets enumerates closed seven-pairs targets of the
// requested kind. A dragon target contains at least one four-of-a-kind, which
// counts as two pair units. A suit of -1 accepts targets across legal suits.
func arenaVisitConcretePairTargets(hand *handState, stock *arenaCounts, suit int, dragon bool,
	maxDraws int, visit func(*concreteRouteTarget) bool) {
	if hand.melds != 0 || suit < -1 || suit > 2 || (suit >= 0 && suit == hand.voidSuit) ||
		maxDraws < 1 || maxDraws > maxExpandedBigHandDraws {
		return
	}
	var storage [27]concretePairTile
	n := 0
	for tile, held := range hand.tiles {
		tileSuit := tile / arenaRankCount
		if tileSuit == hand.voidSuit || (suit >= 0 && tileSuit != suit) {
			continue
		}
		copies := min(max(0, stock[tile]), 4-held)
		if held+copies < 2 {
			continue
		}
		storage[n] = concretePairTile{
			pair: targetNeed{tile: tile, copies: max(0, 2-held), held: held, stock: copies},
			quad: targetNeed{tile: tile, copies: 4 - held, held: held, stock: copies},
		}
		n++
	}
	tiles := storage[:n]
	slices.SortFunc(tiles, func(a, b concretePairTile) int {
		if a.pair.held != b.pair.held {
			return b.pair.held - a.pair.held
		}
		if a.pair.stock != b.pair.stock {
			return b.pair.stock - a.pair.stock
		}
		return a.pair.tile - b.pair.tile
	})

	// Prune a branch as soon as the remaining tiles cannot supply the exact
	// pair units and dragon requirement within the remaining draws.
	var suffix [28][sevenPairUnits + 1][2]int
	for pairs := range suffix[n] {
		suffix[n][pairs] = [2]int{arenaUnreachable, arenaUnreachable}
	}
	suffix[n][0][0] = 0
	for i := n - 1; i >= 0; i-- {
		tile := tiles[i]
		next := &suffix[i+1]
		suffix[i] = *next
		for pairs := 1; pairs <= sevenPairUnits; pairs++ {
			for needDragon := range suffix[i][pairs] {
				fewest := min(suffix[i][pairs][needDragon], tile.pair.copies+next[pairs-1][needDragon])
				if dragon && pairs >= 2 && tile.quad.copies <= tile.quad.stock {
					fewest = min(fewest, tile.quad.copies+next[pairs-2][0])
				}
				suffix[i][pairs][needDragon] = fewest
			}
		}
	}

	var target concreteRouteTarget
	remainingTargets := maxConcretePairTargets
	var walk func(first, pairs, needDragon int) bool
	walk = func(first, pairs, needDragon int) bool {
		if target.draws+suffix[first][pairs][needDragon] > maxDraws {
			return true
		}
		if pairs == 0 {
			remainingTargets--
			return visit(&target) && remainingTargets > 0
		}
		tile := tiles[first]
		if dragon && pairs >= 2 && tile.quad.copies <= tile.quad.stock {
			if !visitConcreteTargetNeed(&target, tile.quad, 4, func(*concreteRouteTarget) bool {
				return walk(first+1, pairs-2, 0)
			}) {
				return false
			}
		}
		if !visitConcreteTargetNeed(&target, tile.pair, 2, func(*concreteRouteTarget) bool {
			return walk(first+1, pairs-1, needDragon)
		}) {
			return false
		}
		return walk(first+1, pairs, needDragon)
	}
	walk(0, sevenPairUnits, arenaIntOf(dragon))
}
