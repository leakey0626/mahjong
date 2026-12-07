package discardroutepreservation

import (
	"context"
	"math"
	"math/bits"
	"sort"
)

const (
	initiativeDeepFirstDraws = 3
	initiativeDeepMissDraws  = 8
)

// initiativeDeepValue replaces the shallow ordinary reply on a fixed, shared
// set of likely first draws. Existing concrete and protected-pair plans remain
// choices on both sides of each comparison.
func (search *discardSearch) initiativeDeepValue(ctx context.Context, root *discardSearchRoot, clock discardSettlementClock, shallow initiativeValue) initiativeValue {
	p := search.policy
	firstWall := p.position.wall - search.circuit
	secondWall := firstWall - search.circuit
	if !shallow.available || search.mass <= 0 || ctx.Err() != nil || search.initiativeCanceled() {
		return shallow
	}
	if secondWall < 0 {
		return initiativeValue{}
	}
	firstDraws := search.initiativeDeepDrawOrder(-1)
	firstDraws = firstDraws[:min(initiativeDeepFirstDraws, len(firstDraws))]
	var canExpand bool
	for _, tile := range firstDraws {
		canExpand = canExpand || root.branches[tile].count > 0
	}
	if !canExpand {
		return shallow
	}

	ordinaryRoutes := search.discardRouteSettlementWithHighFan(&root.hand, clock, true)
	pairRoutes := emptyDiscardRoutePoints()
	if p.options.expandBigHands && root.hand.melds == 0 {
		pairRoutes.trackHighFan = true
		search.priceDiscardPairRoutes(&root.hand, clock, &pairRoutes)
	}
	pure := search.initiativePureContinuations(&root.hand, clock)
	result := shallow
	for _, first := range firstDraws {
		if ctx.Err() != nil || search.initiativeCanceled() {
			return shallow
		}
		branch := root.branches[first]
		if branch.count == 0 {
			// The first draw already wins. Its payout and fan stay fixed.
			continue
		}
		original := initiativeBranch{points: branch.value, highFan: search.initiativeOrdinaryHighFan(root, first, clock)}
		alternate := initiativeBranch{points: policyWorst}
		alternate.consider(ordinaryRoutes.draw[first], ordinaryRoutes.drawHighFan[first])
		alternate.consider(pairRoutes.draw[first], pairRoutes.drawHighFan[first])
		original.consider(alternate.points, alternate.highFan)
		original.consider(pure.draw[first], pure.drawHighFan[first])
		hand := root.hand
		hand.change(first, 1)
		secondDraws := search.initiativeDeepDrawOrder(first)
		for _, reply := range branch.replies[:branch.count] {
			hand.change(reply.tile, -1)
			fallback := initiativeBranch{
				points:  reply.value,
				highFan: search.initiativeDeepWaitMass(&hand, firstWall, first, -1, clock),
			}
			rolled := search.initiativeDeepReply(ctx, &hand, first, firstWall, secondWall, reply.tile, secondDraws, clock, fallback)
			alternate.consider(rolled.points, rolled.highFan)
			hand.change(reply.tile, 1)
		}
		pureFallback := initiativeBranch{points: pure.draw[first], highFan: pure.drawHighFan[first]}
		if pureFallback.highFan > 0 {
			discard := search.initiativeDeepPureReply(ctx, &root.hand, &hand, first, clock, pureFallback)
			if discard >= 0 {
				hand.change(discard, -1)
				pureFallback = search.initiativeDeepReply(ctx, &hand, first, firstWall, secondWall, discard, secondDraws, clock, pureFallback)
				hand.change(discard, 1)
			}
			alternate.consider(pureFallback.points, pureFallback.highFan)
		}
		weight := root.survival * search.drawMass[first] / search.mass
		result.settlement += weight * (alternate.points - original.points)
		result.highFan += weight * (alternate.highFan - original.highFan)
	}
	if ctx.Err() != nil || search.initiativeCanceled() {
		return shallow
	}
	result.highFan = readyProbability(result.highFan)
	return result
}

// Recover the exact reply behind the shallow pure option rather than losing
// that line when its discard was outside the two ordinary replies.
func (search *discardSearch) initiativeDeepPureReply(ctx context.Context, initial, drawn *handState, first int,
	clock discardSettlementClock, shallow initiativeBranch) int {
	if first/9 == drawn.voidSuit {
		return -1
	}
	p := search.policy
	s := &p.shapeSearch
	discard := -1
	visitInitiativePureTargets(initial, &p.available, func(target *concreteRouteTarget, fan int) bool {
		if ctx.Err() != nil || search.initiativeCanceled() {
			return false
		}
		for i, need := range target.needs[:target.count] {
			if need.tile != first || s.draw[first] <= 0 {
				continue
			}
			choice := routeContinuation{target: *target, advance: i}
			loss := search.routeDiscardLoss(initial, target)
			value := choice.afterArrival(s, false, func(after *concreteRouteTarget) float64 {
				outcome := s.targetOutcome(after.needs[:after.count], clock.circuits-1, clock.checkoutRate, clock.payerLossRate)
				return clock.points(outcome, fan, 1) - loss
			})
			if math.Abs(value-shallow.points) > 1e-9 {
				continue
			}
			highFan := choice.afterArrival(s, false, func(after *concreteRouteTarget) float64 {
				return initiativeTargetHighFan(s, after, fan, clock, 1)
			})
			if math.Abs(highFan-shallow.highFan) > 1e-9 {
				continue
			}
			for tile, count := range drawn.tiles {
				wanted := target.terminal[tile/arenaRankCount] >> uint(4*(tile%arenaRankCount))
				if count > bits.OnesCount64(wanted&15) {
					discard = tile
					return false
				}
			}
		}
		return true
	})
	return discard
}

// The order depends only on visible stock and the already drawn tile, so all
// finalists receive the same rollout budget and probability ordering.
func (search *discardSearch) initiativeDeepDrawOrder(observed int) []int {
	var chances [27]float64
	tiles := make([]int, 0, len(chances))
	for tile := range chances {
		chances[tile] = search.drawChance(tile, observed, -1)
		if chances[tile] > 0 {
			tiles = append(tiles, tile)
		}
	}
	sort.SliceStable(tiles, func(a, b int) bool { return chances[tiles[a]] > chances[tiles[b]] })
	return tiles
}

// initiativeDeepReply explicitly plays one more own draw and discard. Every
// immediate win is priced, while a bounded set of misses gets a real reply.
// All omitted probability keeps the original continuation, including its
// original risk and settlement. The opponent round is charged only on the
// probability whose continuation is replaced.
func (search *discardSearch) initiativeDeepReply(ctx context.Context, hand *handState, first, firstWall, secondWall, discard int,
	secondDraws []int, clock discardSettlementClock, shallow initiativeBranch) initiativeBranch {
	var draws initiativeBranch
	var covered float64
	misses := 0
	payers := -1.0
	for _, second := range secondDraws {
		if ctx.Err() != nil || search.initiativeCanceled() {
			return shallow
		}
		if hand.tiles[second]+hand.meldTiles[second] >= 4 {
			continue
		}
		hand.change(second, 1)
		wins := second/9 != hand.voidSuit && hand.distance() < 0
		hand.change(second, -1)
		if !wins {
			if misses == initiativeDeepMissDraws {
				continue
			}
			misses++
		}
		chance := search.drawChance(second, first, -1)
		leaf := search.afterSecondDraw(hand, second, secondWall, first, discard, &payers)
		if leaf.count == 0 && !wins {
			continue
		}
		covered += chance
		draws.points += chance * leaf.value
		hand.change(second, 1)
		if wins {
			fan := arenaBaseFan(hand.tiles, hand.meldTiles, hand.melds, hand.exposed) + 1 + arenaIntOf(secondWall == 0)
			if fan >= 5 {
				draws.highFan += chance
			}
		} else {
			reply := leaf.replies[0].tile
			hand.change(reply, -1)
			draws.highFan += chance * search.initiativeDeepWaitMass(hand, secondWall, second, first, clock)
			hand.change(reply, 1)
		}
		hand.change(second, -1)
	}
	if covered == 0 {
		return shallow
	}
	covered = readyProbability(covered)
	before := search.beforeDraw(hand, firstWall, first)
	interveningHighFan := search.initiativeDeepBeforeDrawHighFan(hand, firstWall, first)
	return initiativeBranch{
		points:  (1-covered)*shallow.points + covered*(before.score-search.danger(discard)) + before.survives*draws.points,
		highFan: (1-covered)*shallow.highFan + covered*interveningHighFan + before.survives*draws.highFan,
	}
}

func (search *discardSearch) initiativeDeepWaitMass(hand *handState, wall, observed, preceding int, clock discardSettlementClock) float64 {
	p := search.policy
	if wall <= 0 || hand.distance() != 0 || p.voidTiles(hand) != 0 {
		return 0
	}
	var highFan float64
	wait := p.readyContext(hand, search.next, wall, observed, preceding, &highFan, nil, nil, nil)
	rate := wait.drawChance
	for _, rival := range wait.seats {
		rate += rival.ronChance
	}
	if rate <= 0 {
		return 0
	}
	circuits := float64(wall) / float64(search.circuit)
	return highFan * targetOutcomeExposure(rate+clock.checkoutRate, circuits) / targetOutcomeExposure(rate, circuits)
}

// Match beforeDraw's opponent round, counting only offers with a qualifying
// actual terminal fan. The known first draw is removed from the wait stock.
func (search *discardSearch) initiativeDeepBeforeDrawHighFan(hand *handState, wall, observed int) float64 {
	p := search.policy
	if hand.distance() != 0 || p.voidTiles(hand) != 0 {
		return 0
	}
	var ron readyRonPolicy
	position := p.readyContext(hand, search.next, wall, observed, -1, nil, &ron, nil, nil)
	rates := readyForecasts(&position, p.position.wall-wall)
	survival, highFan := 1.0, 0.0
	seat := search.next
	for turn := 0; turn < p.active && seat != p.position.seat; turn++ {
		var qualifying float64
		for _, offer := range ron.offers[:ron.count] {
			if offer.points >= arenaEstimatedMultiplier(5) {
				qualifying += offer.chance[seat]
			}
		}
		canDiscard := 1 - rates[seat].selfDraw
		highFan += survival * canDiscard * readyProbability(qualifying)
		stepSurvival := 1 - canDiscard*readyProbability(position.seats[seat].ronChance)
		if p.active == 1 {
			stepSurvival -= rates[seat].selfDraw
		}
		survival *= max(0, stepSurvival)
		seat = p.nextActiveSeat(seat)
	}
	return highFan
}
