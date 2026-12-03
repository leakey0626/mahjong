package bot

import (
	"context"
	"math"
	"math/bits"
)

const (
	tripletSearchMinWall  = 10
	tripletSearchMaxDraws = 3
	tripletSearchEdge     = 0.40
)

type tripletEventRoot struct {
	hand     handState
	route    arenaTripletRoute
	distance int
	discard  int
}

func makeTripletEventRoot(hand handState, discard int, stock arenaCounts) tripletEventRoot {
	if discard >= 0 {
		hand.change(discard, -1)
	}
	return tripletEventRoot{
		hand:     hand,
		route:    arenaLiveTripletRoutes(hand.tiles, stock, hand.melds, hand.voidSuit, hand.meldSuitMask).all,
		distance: hand.distance(),
		discard:  discard,
	}
}

func (root tripletEventRoot) relevant() bool {
	return root.distance <= 2 && root.route.draws <= tripletSearchMaxDraws &&
		(root.route.draws == 1 || root.route.pongTiles != 0)
}

func (p *policy) searchTripletEvents(ctx context.Context, actions []policyAction, incumbent int, trace *DecisionTrace) int {
	if ctx.Err() != nil || p.active == 0 || p.position.wall < tripletSearchMinWall || p.voidTiles(&p.hand) != 0 {
		return incumbent
	}

	hasLivePair := false
	for tile, held := range p.hand.tiles {
		if held == 2 && (p.available[tile] > 0 || tile == p.claimDiscardTile) {
			hasLivePair = true
			break
		}
	}
	if !hasLivePair {
		return incumbent
	}

	var chosen int
	var compared bool
	if p.position.task == policyTaskClaim {
		chosen, compared = p.tripletClaim(ctx, actions, incumbent)
	} else {
		chosen, compared = p.tripletDiscard(ctx, actions, incumbent)
	}
	if ctx.Err() != nil {
		return incumbent
	}
	if trace != nil {
		trace.TripletEventCompared = compared
		trace.TripletEventChanged = chosen != incumbent
	}
	return chosen
}

func (p *policy) tripletDiscard(ctx context.Context, actions []policyAction, incumbent int) (int, bool) {
	baseline := makeTripletEventRoot(p.hand, actions[incumbent].a, p.available)
	if baseline.distance > 2 {
		return incumbent, false
	}
	var challenger tripletEventRoot
	challengerIndex := -1
	for index, action := range actions {
		if index == incumbent {
			continue
		}
		option := makeTripletEventRoot(p.hand, action.a, p.available)
		if !option.challenges(baseline) {
			continue
		}
		if challengerIndex < 0 || p.tripletRootPriority(option) > p.tripletRootPriority(challenger) {
			challenger, challengerIndex = option, index
		}
	}
	if challengerIndex < 0 {
		return incumbent, false
	}
	search := p.newPongLookahead()
	baseValue := search.tripletRootValue(ctx, baseline, search.next)
	if search.tripletRootValue(ctx, challenger, search.next) > baseValue+challenger.edgeOver(baseline) {
		return challengerIndex, true
	}
	return incumbent, true
}

func (root tripletEventRoot) challenges(baseline tripletEventRoot) bool {
	return root.relevant() && root.distance <= baseline.distance+1 &&
		(baseline.distance != 0 || root.distance == 0) && root.route.draws <= baseline.route.draws &&
		root.route != baseline.route
}

func (root tripletEventRoot) edgeOver(baseline tripletEventRoot) float64 {
	if root.distance > baseline.distance {
		return tripletSearchEdge + 0.25
	}
	return tripletSearchEdge
}

func (p *policy) tripletRootPriority(root tripletEventRoot) float64 {
	return -float64(root.route.draws) - 0.20*float64(root.distance) +
		0.08*float64(arenaTripletCopies(root.route.pongTiles, p.available)) +
		0.03*float64(arenaTripletCopies(root.route.improvingTiles, p.available))
}

func (p *policy) tripletClaim(ctx context.Context, actions []policyAction, incumbent int) (int, bool) {
	pongIndex, passIndex := -1, -1
	for index, action := range actions {
		switch action.kind {
		case policyKindPong:
			pongIndex = index
		case policyKindPass:
			passIndex = index
		}
	}
	if len(actions) != 2 || pongIndex < 0 || passIndex < 0 || p.position.claimFrom < 0 {
		return incumbent, false
	}
	tile := actions[pongIndex].a
	pass := makeTripletEventRoot(p.hand, -1, p.available)
	melded := p.hand
	melded.declare(tile, policyKindPong)
	// If keeping the shape and every pong continuation are too far from
	// all-triplets, leave this window to the regular claim decision.
	bestRoute := tripletEventRoot{discard: -1}
	for discard, count := range melded.tiles {
		if count == 0 {
			continue
		}
		option := makeTripletEventRoot(melded, discard, p.available)
		if !option.relevant() || option.distance > pass.distance+1 {
			continue
		}
		if bestRoute.discard < 0 || p.tripletRootPriority(option) > p.tripletRootPriority(bestRoute) {
			bestRoute = option
		}
	}
	if bestRoute.discard < 0 || (bestRoute.route.draws >= pass.route.draws && !pass.relevant()) {
		return incumbent, false
	}
	ordinary := p.bestPongFollowup(&melded, tile, nil, uint32(1<<27)-1)
	if ordinary.discard < 0 || pass.distance > 2 || (pass.distance == 0 && ordinary.distance > 0 && bestRoute.distance > 0) {
		return incumbent, false
	}
	search := p.newPongLookahead()
	basePong := makeTripletEventRoot(melded, ordinary.discard, p.available)
	pongValue := search.tripletRootValue(ctx, basePong, search.next)
	if bestRoute.discard != basePong.discard && bestRoute.challenges(basePong) &&
		(pass.distance > 0 || bestRoute.distance == 0) {
		alternative := search.tripletRootValue(ctx, bestRoute, search.next)
		if alternative > pongValue+bestRoute.edgeOver(basePong) {
			pongValue = alternative
		}
	}
	passValue := search.tripletRootValue(ctx, pass, p.nextActiveSeat(p.position.claimFrom))
	edge := (pongValue - passValue) * p.pongUnblockedChance(tile)
	margin := tripletSearchEdge
	if p.hand.melds == 0 {
		margin += 0.25
	}
	if incumbent == passIndex && edge > margin {
		return pongIndex, true
	}
	if incumbent == pongIndex && edge < -tripletSearchEdge {
		return passIndex, true
	}
	return incumbent, true
}

func (search *discardSearch) tripletRootValue(ctx context.Context, root tripletEventRoot, next int) float64 {
	points := search.tripletContinuation(ctx, &root.hand, next, search.policy.position.wall, -1, -1, 2)
	if root.discard >= 0 {
		points -= search.danger(root.discard)
	}
	return points
}

type tripletAdvance struct {
	tile int
	draw float64
	pong float64
}

func (search *discardSearch) tripletContinuation(ctx context.Context, hand *handState, next, wall, observed, previous, depth int) float64 {
	if ctx.Err() != nil {
		return policyWorst
	}
	p := search.policy
	distance := hand.distance()
	if distance == 0 {
		context := p.readyContext(hand, next, wall, observed, previous, nil, nil, nil, nil)
		return arenaReadyQuick(&context)
	}
	if depth == 0 || wall <= p.active {
		fallback := *search
		fallback.next = next
		return fallback.leaf(hand, distance, wall, observed, previous)
	}

	stock := p.available
	if observed >= 0 {
		stock[observed]--
	}
	if previous >= 0 {
		stock[previous]--
	}
	route := arenaLiveTripletRoutes(hand.tiles, stock, hand.melds, hand.voidSuit, hand.meldSuitMask).all
	var advances [27]tripletAdvance
	count := 0
	drawRate, pongRate := 0.0, 0.0
	for tile := range stock {
		if stock[tile] <= 0 || tile/9 == hand.voidSuit || hand.tiles[tile]+hand.meldTiles[tile] >= 4 {
			continue
		}
		var draw, pong float64
		routeAdvance := route.draws <= tripletSearchMaxDraws && route.improvingTiles&(1<<uint(tile)) != 0
		if chance := search.drawChance(tile, observed, previous); chance > 0 {
			hand.change(tile, 1)
			if routeAdvance || hand.distance() < distance {
				draw = chance
			}
			hand.change(tile, -1)
		}
		if hand.melds < 4 && hand.tiles[tile] == 2 && hand.meldTiles[tile] == 0 &&
			route.draws <= tripletSearchMaxDraws && route.pongTiles&(1<<uint(tile)) != 0 {
			pong = p.tripletReleaseRate(tile, observed, previous)
		}
		if draw > 0 || pong > 0 {
			advances[count] = tripletAdvance{tile: tile, draw: draw, pong: pong}
			count++
			drawRate += draw
			pongRate += pong
		}
	}

	forecast := p.routeForecast(next, wall, drawRate)
	preliminary := forecast
	preliminary.pongProbability = -math.Expm1(-pongRate)
	lag := 1 + int(math.Round(arenaAdvanceToTenpai(preliminary).meanTenpaiDelay*float64(search.circuit)))
	childWall := max(0, wall-lag)
	forecast.drawProbability = 0
	var drawPoints float64
	var pongs [27]float64
	for index, advance := range advances[:count] {
		tile := advance.tile
		childStock := stock
		childStock[tile]--
		if advance.draw > 0 {
			child := *hand
			child.change(tile, 1)
			score := search.tripletEventReply(ctx, &child, childStock, tile, observed, childWall, depth-1, distance, route.draws, true)
			if score > policyWorst {
				forecast.drawProbability += advance.draw
				drawPoints += advance.draw * score
			}
		}
		if advance.pong > 0 {
			child := *hand
			child.declare(tile, policyKindPong)
			pongs[index] = search.tripletEventReply(ctx, &child, childStock, tile, observed, childWall, depth-1, distance, route.draws, false)
		}
	}
	if forecast.drawProbability > 0 {
		forecast.drawTenpaiValue = drawPoints / forecast.drawProbability
	}
	waitForDraw := arenaAdvanceToTenpai(forecast).netValue
	var acceptedRate, pongPoints float64
	for index, advance := range advances[:count] {
		if advance.pong > 0 && pongs[index] > policyWorst && pongs[index] > waitForDraw {
			acceptedRate += advance.pong
			pongPoints += advance.pong * pongs[index]
		}
	}
	if acceptedRate == 0 {
		return waitForDraw
	}
	forecast.pongProbability = -math.Expm1(-acceptedRate)
	forecast.pongTenpaiValue = pongPoints / acceptedRate
	return arenaAdvanceToTenpai(forecast).netValue
}

func (search *discardSearch) tripletEventReply(ctx context.Context, hand *handState, stock arenaCounts, tile, previous, wall, depth, beforeDistance, beforeTriplets int, selfDraw bool) float64 {
	p := search.policy
	if selfDraw && hand.distance() < 0 {
		fan := arenaBaseFan(hand.tiles, hand.meldTiles, hand.melds, hand.exposed) + 1
		return arenaEstimatedMultiplier(fan+arenaIntOf(wall == 0)) * float64(p.active)
	}
	bestValue := policyWorst
	bestNonReadyTile, bestPriority := -1, policyWorst
	for discard, count := range hand.tiles {
		if ctx.Err() != nil {
			return policyWorst
		}
		if count == 0 || discard == tile {
			continue
		}
		hand.change(discard, -1)
		distance := hand.distance()
		if distance == 0 {
			points := search.tripletContinuation(ctx, hand, search.next, wall, tile, previous, depth)
			bestValue = max(bestValue, points-search.danger(discard))
		} else if wall > 0 && distance <= beforeDistance {
			route := arenaLiveTripletRoutes(hand.tiles, stock, hand.melds, hand.voidSuit, hand.meldSuitMask).all
			if distance < beforeDistance || route.draws < beforeTriplets {
				priority := -1.25*float64(distance) - 0.25*float64(route.draws) +
					0.10*float64(arenaTripletCopies(route.pongTiles, stock)) - 0.20*search.danger(discard)
				if priority > bestPriority {
					bestPriority, bestNonReadyTile = priority, discard
				}
			}
		}
		hand.change(discard, 1)
	}
	if bestNonReadyTile >= 0 {
		hand.change(bestNonReadyTile, -1)
		points := search.tripletContinuation(ctx, hand, search.next, wall, tile, previous, depth)
		hand.change(bestNonReadyTile, 1)
		bestValue = max(bestValue, points-search.danger(bestNonReadyTile))
	}
	return bestValue
}

func (p *policy) tripletReleaseRate(tile, observed, previous int) float64 {
	used := arenaIntOf(tile == observed) + arenaIntOf(tile == previous)
	rate := 0.0
	for seats := p.opponents; seats != 0; seats &= seats - 1 {
		source := bits.TrailingZeros32(seats)
		release := p.releaseBySeat[source][tile] * p.upgradeReleaseFraction(source, tile, used)
		if release == 0 {
			continue
		}
		unblocked := 1.0
		for others := p.opponents &^ (1 << uint(source)); others != 0; others &= others - 1 {
			seat := bits.TrailingZeros32(others)
			unblocked *= 1 - readyProbability(defenseRiskOf(&p.threat, seat, tile).probability)
		}
		rate += release * unblocked * (1 - 0.14*p.netSeats[source].ready)
	}
	return 0.68 * rate
}
