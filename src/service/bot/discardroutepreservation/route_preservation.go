package discardroutepreservation

import "math/bits"

// When a discard would close off a near-term route, preserve it if the
// ordinary alternative remains equally close and the wait and risk are small.
func (search *discardSearch) preserveDiscardRoute(actions []policyAction, values []policyValue, incumbent int) int {
	if values[incumbent].distance < 1 || values[incumbent].copies <= 0 {
		return incumbent
	}
	if flush := search.preserveFlush(actions, values, incumbent); flush >= 0 {
		return flush
	}
	if triplets := search.preserveTripletPair(actions, values, incumbent); triplets >= 0 {
		return triplets
	}
	return incumbent
}

func (search *discardSearch) comparableRouteDiscard(actions []policyAction, values []policyValue, incumbent, candidate int) bool {
	base, option := values[incumbent], values[candidate]
	if option.distance != base.distance || option.copies <= 0 {
		return false
	}
	// Effective draw mass divided by the number of effective copies gives
	// the geometric mean wait in own turns. Trade at most one such turn.
	delay := search.mass * (1/option.copies - 1/base.copies)
	return delay <= 1 && search.danger(actions[candidate].a)-search.danger(actions[incumbent].a) <= discardSearchReplaceGap
}

func (search *discardSearch) routeHasTime(draws int) bool {
	return draws >= 2 && draws <= maxConcreteRouteDraws && (draws-1)*2*search.circuit <= search.policy.position.wall
}

func (search *discardSearch) preserveFlush(actions []policyAction, values []policyValue, incumbent int) int {
	p := search.policy
	suit := actions[incumbent].a / arenaRankCount
	missingSuit := 0
	for seat, player := range p.position.players {
		if seat != p.position.seat && player.won == 0 && player.voidSuit == suit {
			missingSuit++
		}
	}
	if missingSuit < 2 {
		return -1
	}
	base := p.hand
	base.change(actions[incumbent].a, -1)
	_, baseFlush := arenaLiveStandardRoutes(&base, &p.available)
	best, bestDraws := -1, baseFlush[suit].draws
	for index, action := range actions {
		if action.a/arenaRankCount == suit || !search.comparableRouteDiscard(actions, values, incumbent, index) {
			continue
		}
		hand := p.hand
		hand.change(action.a, -1)
		_, flush := arenaLiveStandardRoutes(&hand, &p.available)
		draws := flush[suit].draws
		if draws > 3 || draws >= baseFlush[suit].draws || !search.routeHasTime(draws) {
			continue
		}
		if best < 0 || draws < bestDraws || (draws == bestDraws && values[index].score > values[best].score) {
			best, bestDraws = index, draws
		}
	}
	return best
}

func (search *discardSearch) preserveTripletPair(actions []policyAction, values []policyValue, incumbent int) int {
	p := search.policy
	pair := actions[incumbent].a
	// After breaking this pair, its one unseen copy can only restore a pair.
	if p.hand.tiles[pair] != 2 || p.available[pair] != 1 || p.shapeSearch.pong[pair] <= 0 {
		return -1
	}
	livePairs := 0
	for tile, count := range p.hand.tiles {
		if count == 2 && p.available[tile] > 0 && tile/arenaRankCount != p.hand.voidSuit {
			livePairs++
		}
	}
	if livePairs < 3 {
		return -1
	}
	base := makeTripletEventRoot(p.hand, pair, p.available).route
	best, bestDraws := -1, base.draws
	bestOffer, bestDanger := 0.0, 0.0
	for index, action := range actions {
		if p.hand.tiles[action.a] != 1 || !search.comparableRouteDiscard(actions, values, incumbent, index) {
			continue
		}
		option := makeTripletEventRoot(p.hand, action.a, p.available).route
		if option.draws >= base.draws || !search.routeHasTime(option.draws) || option.pongTiles&(1<<uint(pair)) == 0 {
			continue
		}
		var offer float64
		for tiles := option.pongTiles; tiles != 0; tiles &= tiles - 1 {
			offer += p.shapeSearch.pong[bits.TrailingZeros32(tiles)]
		}
		danger := search.danger(action.a)
		// Compare immediate opportunities before committing to a longer
		// continuation. Equal opportunities favor the safer discard.
		if best < 0 || option.draws < bestDraws || (option.draws == bestDraws &&
			(offer > bestOffer || (offer == bestOffer && (danger < bestDanger ||
				(danger == bestDanger && values[index].score > values[best].score))))) {
			best, bestDraws, bestOffer, bestDanger = index, option.draws, offer, danger
		}
	}
	return best
}
