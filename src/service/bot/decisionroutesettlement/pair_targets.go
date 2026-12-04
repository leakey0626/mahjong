package decisionroutesettlement

// arenaVisitConcretePairTargets enumerates seven-pair targets with the requested
// dragon status. A suffix table prunes ranks that cannot finish within maxDraws.
func arenaVisitConcretePairTargets(hand *handState, stock *arenaCounts, suit, maxDraws int, dragon bool,
	visit func(*concreteRouteTarget) bool) {
	if hand.melds != 0 || maxDraws < 0 {
		return
	}
	const ranks, pairs = 27, 7
	impossible := maxDraws + 1
	var costs [ranks][2]int
	var suffix [ranks + 1][pairs + 1][2]int
	for units := range suffix[ranks] {
		suffix[ranks][units] = [2]int{impossible, impossible}
	}
	suffix[ranks][0][0] = 0
	for tile := ranks - 1; tile >= 0; tile-- {
		costs[tile] = [2]int{impossible, impossible}
		tileSuit := tile / arenaRankCount
		if tileSuit != hand.voidSuit && (suit < 0 || suit == tileSuit) {
			for i := range costs[tile] {
				missing := max(0, 2*(i+1)-hand.tiles[tile])
				if (i == 0 || dragon) && missing <= stock[tile] {
					costs[tile][i] = min(impossible, missing)
				}
			}
		}
		suffix[tile] = suffix[tile+1]
		for units := 1; units <= pairs; units++ {
			for needsQuad := 0; needsQuad <= 1; needsQuad++ {
				future := &suffix[tile][units][needsQuad]
				*future = min(*future, costs[tile][0]+suffix[tile+1][units-1][needsQuad])
				if units >= 2 {
					*future = min(*future, costs[tile][1]+suffix[tile+1][units-2][0])
				}
			}
		}
	}
	var target concreteRouteTarget
	var walk func(tile, units, needsQuad int) bool
	walk = func(tile, units, needsQuad int) bool {
		if target.draws+suffix[tile][units][needsQuad] > maxDraws {
			return true
		}
		if units == 0 {
			return visit(&target)
		}
		for i, cost := range costs[tile] {
			used := i + 1
			if used > units {
				continue
			}
			nextNeedsQuad := needsQuad
			if used == 2 {
				nextNeedsQuad = 0
			}
			if target.draws+cost+suffix[tile+1][units-used][nextNeedsQuad] > maxDraws {
				continue
			}
			need := targetNeed{tile: tile, copies: cost, held: hand.tiles[tile], stock: stock[tile]}
			if !visitConcreteTargetNeed(&target, need, 2*used, func(*concreteRouteTarget) bool {
				return walk(tile+1, units-used, nextNeedsQuad)
			}) {
				return false
			}
		}
		return walk(tile+1, units, needsQuad)
	}
	walk(0, pairs, arenaIntOf(dragon))
}
