package discardroutepreservation

import (
	"context"
	"math"
	"math/bits"
)

// The reserve uses route value only for admission. All admitted stages are
// compared in settlement points, including the incumbent's ordinary plan.
func settlementTripletRoot(ordinary []policyValue, indices []int) int {
	if len(indices) == 0 {
		return -1
	}
	selected := uint32(0)
	best := ordinary[indices[0]].tripletValue
	for _, index := range indices {
		selected |= 1 << uint(index)
	}
	extra := -1
	for index, value := range ordinary {
		if selected&(1<<uint(index)) == 0 && value.tripletValue > best {
			extra, best = index, value.tripletValue
		}
	}
	return extra
}

// settlementBigHandRoot can admit one stock-backed flush or seven-pairs route
// that the ordinary ranking missed. Admission does not award settlement points.
func (search *discardSearch) settlementBigHandRoot(actions []policyAction, ordinary []policyValue, indices []int) int {
	p := search.policy
	incumbent := ordinary[indices[0]]
	maxDistance := incumbent.distance
	if incumbent.distance > 0 || incumbent.copies <= 0 {
		maxDistance++
	}
	var admitted uint32
	best := 0.0
	for _, index := range indices {
		admitted |= 1 << uint(index)
		best = max(best, ordinary[index].bigHandValue)
	}
	circuits := float64(p.position.wall) / float64(search.circuit)
	extra := -1
	for index, value := range ordinary {
		if admitted&(1<<uint(index)) != 0 || value.distance > maxDistance || value.bigHandValue <= best {
			continue
		}
		if p.shapeSearch.ctx != nil && p.shapeSearch.ctx.Err() != nil {
			return -1
		}
		hand := p.hand
		hand.change(actions[index].a, -1)
		if p.voidTiles(&hand) != 0 {
			continue
		}
		if search.hasNearTermBigHandRoute(&hand, circuits) {
			extra, best = index, value.bigHandValue
		}
	}
	return extra
}

func (search *discardSearch) hasNearTermBigHandRoute(hand *handState, circuits float64) bool {
	p := search.policy
	if hand.melds == 0 {
		for _, route := range concretePairSettlementRoutes(hand, &p.available) {
			if route.priceable(circuits) {
				return true
			}
		}
	}
	_, flushes := arenaLiveStandardRoutes(hand, &p.available)
	for _, flush := range flushes {
		if flush.draws <= maxExpandedBigHandDraws && canPriceDiscardRoute(flush.draws, circuits) {
			return true
		}
	}
	return false
}

// chooseProgressProtectedBigHand treats a two-arrival pair target as a future
// option, after choosing the usual discard with the original settlement model.
func (search *discardSearch) chooseProgressProtectedBigHand(ctx context.Context, actions []policyAction,
	ordinary []policyValue, indices []int, roots []discardSearchRoot, clock discardSettlementClock, baseline int) int {
	progress := ordinary[baseline]
	if search.policy.hand.melds != 0 || (progress.distance == 0 && progress.copies > 0) || ctx.Err() != nil {
		return baseline
	}
	var reference *discardSearchRoot
	for i := range roots {
		if roots[i].index == baseline {
			reference = &roots[i]
			break
		}
	}
	if reference == nil {
		// The legacy finisher can return a candidate outside the initial roots.
		// Leave that decision intact rather than starting a second search.
		return baseline
	}
	if extra := search.settlementBigHandRoot(actions, ordinary, indices); extra >= 0 &&
		keepsBigHandProgress(progress, ordinary[extra]) {
		roots = append(roots, discardSearchRoot{index: extra})
		if !search.priceDiscardRoot(ctx, &roots[len(roots)-1], actions[extra].a, 0, clock) {
			return baseline
		}
	}

	best, bestValue := baseline, search.protectedPairSettlement(reference, clock)+discardSearchReplaceGap
	for i := range roots {
		if ctx.Err() != nil {
			return baseline
		}
		root := &roots[i]
		if root.index == baseline || !keepsBigHandProgress(progress, ordinary[root.index]) ||
			root.ordinaryValue < reference.ordinaryValue-discardSearchReplaceGap {
			continue
		}
		value := search.protectedPairSettlement(root, clock)
		if value > bestValue && value > root.settlementValue+discardSearchReplaceGap {
			best, bestValue = root.index, value
		}
	}
	if ctx.Err() != nil {
		return baseline
	}
	return best
}

func keepsBigHandProgress(baseline, candidate policyValue) bool {
	if candidate.distance > baseline.distance || (baseline.copies > 0 && candidate.copies <= 0) {
		return false
	}
	return candidate.distance < baseline.distance || candidate.copies+1e-9 >= baseline.copies
}

func (search *discardSearch) protectedPairSettlement(root *discardSearchRoot, clock discardSettlementClock) float64 {
	if search.policy.voidTiles(&root.hand) != 0 {
		return root.settlementValue
	}
	pairs := emptyDiscardRoutePoints()
	search.priceDiscardPairRoutes(&root.hand, clock, &pairs)
	gain := 0.0
	for draw, branch := range root.branches {
		if branch.count == 0 {
			continue
		}
		// A pair route can improve the existing choice only after this draw;
		// it cannot also collect points from the already-priced fallback.
		prior := max(branch.value, root.settlementDraws[draw])
		gain += search.drawMass[draw] / search.mass * max(0, pairs.draw[draw]-prior)
	}
	return max(root.settlementValue, root.branchSettlementValue+root.survival*gain)
}

// Override the established choice only when a concrete route adds expected
// points and the resulting plan beats that choice on the same horizon.
func chooseSettlementDiscard(roots []discardSearchRoot, incumbent int) int {
	reference := -1
	for i := range roots {
		if roots[i].index == incumbent {
			reference = i
			break
		}
	}
	if reference < 0 {
		return incumbent
	}
	best, value := incumbent, roots[reference].settlementValue+discardSearchReplaceGap
	for i := range roots {
		root := &roots[i]
		if root.settlementValue > value && root.settlementValue > root.ordinaryValue+discardSearchReplaceGap {
			best, value = root.index, root.settlementValue
		}
	}
	return best
}

type discardRoutePoints struct {
	value        float64
	draw         [27]float64
	drawHighFan  [27]float64
	trackHighFan bool
}

func emptyDiscardRoutePoints() discardRoutePoints {
	result := discardRoutePoints{value: policyWorst}
	for tile := range result.draw {
		result.draw[tile] = policyWorst
	}
	return result
}

type discardSettlementClock struct {
	circuits, checkoutRate, payerLossRate float64
	payers, readyPayers, unresolvedLoss   float64
	tax                                   float64
}

func (search *discardSearch) settlementClock() discardSettlementClock {
	p := search.policy
	wall := p.position.wall
	forecast := p.routeForecast(search.next, wall, 0)
	context := readyRaceContext{seats: p.netSeats}
	middle, end := readyForecasts(&context, wall/2), readyForecasts(&context, wall)
	clock := discardSettlementClock{
		circuits: forecast.cycles, checkoutRate: -math.Log1p(-forecast.checkoutProbability),
		payers: float64(p.active), tax: forecast.missDiscardCost,
	}
	for seats := p.opponents; seats != 0; seats &= seats - 1 {
		seat := bits.TrailingZeros32(seats)
		middleRate, endRate := middle[seat], end[seat]
		loss := middleRate.selfDraw + float64(p.active-1)*middleRate.receivesOtherRon
		clock.payerLossRate += loss / clock.payers
		activeAtWall := math.Exp(-loss * clock.circuits)
		clock.readyPayers += activeAtWall * (1 - endRate.ready)
		clock.unresolvedLoss += activeAtWall * endRate.ready * endRate.settlementPoints
		clock.tax += math.Exp(-loss*clock.circuits/2) * middleRate.selfDraw * middleRate.selfDrawTax
	}
	return clock
}

func (clock discardSettlementClock) points(outcome targetWinOutcome, fan int, elapsed float64) float64 {
	winMultiplier := arenaEstimatedMultiplier(fan)
	drawPayers := clock.payers * math.Exp(-clock.payerLossRate*elapsed)
	return outcome.selfDraw*drawPayers*arenaEstimatedMultiplier(fan+1) +
		(outcome.ron+outcome.ready*clock.readyPayers)*winMultiplier -
		max(0, outcome.unresolved-outcome.ready)*clock.unresolvedLoss - outcome.unresolvedCycles*clock.tax
}

func (search *discardSearch) discardRouteSettlement(hand *handState, clock discardSettlementClock) discardRoutePoints {
	return search.discardRouteSettlementWithHighFan(hand, clock, false)
}

func (search *discardSearch) discardRouteSettlementWithHighFan(hand *handState, clock discardSettlementClock, trackHighFan bool) discardRoutePoints {
	p := search.policy
	result := emptyDiscardRoutePoints()
	result.trackHighFan = trackHighFan
	if clock.circuits <= 0 || p.voidTiles(hand) != 0 {
		return result
	}
	p.shapeSearch.initialize(p)
	_, flush := arenaLiveStandardRoutes(hand, &p.available)
	triplets := arenaLiveTripletRoutes(hand.tiles, p.available, hand.melds, hand.voidSuit, hand.meldSuitMask)
	if canPriceDiscardRoute(triplets.all.draws, clock.circuits) {
		search.priceDiscardRoute(hand, clock, &result, func(visit func(*concreteRouteTarget) bool) {
			arenaVisitConcreteTripletTargets(hand, &p.available, -1, triplets.all.draws, visit)
		})
	}
	if triplets.pure.draws > triplets.all.draws && canPriceDiscardRoute(triplets.pure.draws, clock.circuits) {
		search.priceDiscardRoute(hand, clock, &result, func(visit func(*concreteRouteTarget) bool) {
			for suit := range flush {
				arenaVisitConcreteTripletTargets(hand, &p.available, suit, triplets.pure.draws, visit)
			}
		})
	}
	for suit, route := range flush {
		if canPriceDiscardRoute(route.draws, clock.circuits) {
			search.priceDiscardRoute(hand, clock, &result, func(visit func(*concreteRouteTarget) bool) {
				arenaVisitConcreteFlushTargets(hand, &p.available, suit, route.draws, visit)
			})
		}
	}
	return result
}

type pairSettlementRoute struct {
	suit   int
	draws  int
	dragon bool
}

func concretePairSettlementRoutes(hand *handState, stock *arenaCounts) [8]pairSettlementRoute {
	seven, dragon, pureSeven, pureDragon := arenaLiveShapePairRoutes(hand, stock)
	routes := [8]pairSettlementRoute{{suit: -1, draws: seven.draws}, {suit: -1, draws: dragon.draws, dragon: true}}
	for suit := range pureSeven {
		routes[2+suit*2] = pairSettlementRoute{suit: suit, draws: pureSeven[suit].draws}
		routes[3+suit*2] = pairSettlementRoute{suit: suit, draws: pureDragon[suit].draws, dragon: true}
	}
	return routes
}

func (route pairSettlementRoute) priceable(circuits float64) bool {
	return route.draws <= maxExpandedBigHandDraws && canPriceDiscardRoute(route.draws, circuits)
}

func (search *discardSearch) priceDiscardPairRoutes(hand *handState, clock discardSettlementClock, result *discardRoutePoints) {
	s := &search.policy.shapeSearch
	routes := concretePairSettlementRoutes(hand, &search.policy.available)
	for _, route := range routes {
		if s.ctx != nil && s.ctx.Err() != nil {
			return
		}
		if route.draws != 2 || !route.priceable(clock.circuits) {
			continue
		}
		// Complete pair targets only from draws and the final winning discard.
		// Consider the route after the first draw, alongside the other replies.
		search.discardPlanSettlement(s, hand, clock, result, func(visit func(*concreteRouteTarget) bool) {
			arenaVisitConcretePairTargets(hand, &search.policy.available, route.suit, route.dragon, route.draws, visit)
		}, false, true)
	}
}

func canPriceDiscardRoute(draws int, circuits float64) bool {
	// The one-tile ordinary branch already values each wait with its actual
	// fan. Use targeted plans while the wall can still support several moves.
	return draws >= 2 && draws <= maxConcreteRouteDraws && float64(draws-1) <= circuits
}

func (search *discardSearch) priceDiscardRoute(hand *handState, clock discardSettlementClock, result *discardRoutePoints, visit routeTargetVisitor) {
	s := &search.policy.shapeSearch
	value, hasPong := search.discardPlanSettlement(s, hand, clock, result, visit, true, false)
	result.value = max(result.value, value)
	if hasPong {
		closed := *s
		closed.pong = [27]float64{}
		withoutPong, _ := search.discardPlanSettlement(&closed, hand, clock, result, visit, false, false)
		result.value = max(result.value, withoutPong)
	}
}

func (search *discardSearch) discardPlanSettlement(s *allShapeSearch, hand *handState, clock discardSettlementClock,
	result *discardRoutePoints, visit routeTargetVisitor, allowPong, afterDrawOnly bool) (float64, bool) {
	var choices concreteRouteContinuations
	s.selectRouteContinuations(clock.circuits, true, visit, func(target *concreteRouteTarget) float64 {
		return arenaEstimatedMultiplier(target.terminalFan(hand))
	}, &choices)
	if choices.keep.priority == 0 || (s.ctx != nil && s.ctx.Err() != nil) {
		return policyWorst, false
	}
	// Price the no-pong plan separately. An open plan with possible claims
	// uses the exposed receipt, even if it can occasionally finish closed.
	exposure := arenaIntOf(allowPong && choices.hasPong && hand.melds == 0)
	evaluate := func(target *concreteRouteTarget, elapsed float64) float64 {
		outcome := s.targetOutcome(target.needs[:target.count], clock.circuits-elapsed, clock.checkoutRate, clock.payerLossRate)
		return clock.points(outcome, target.terminalFan(hand)-exposure, elapsed)
	}
	if clock.circuits > 1 {
		for tile := range choices.draws {
			if choices.draws[tile].priority == 0 {
				continue
			}
			value := choices.draws[tile].afterArrival(s, false, func(target *concreteRouteTarget) float64 {
				return evaluate(target, 1) - search.routeDiscardLoss(hand, target)
			})
			if result.trackHighFan && value >= result.draw[tile] {
				highFan := choices.draws[tile].afterArrival(s, false, func(target *concreteRouteTarget) float64 {
					return initiativeTargetHighFan(s, target, target.terminalFan(hand)-exposure, clock, 1)
				})
				if value > result.draw[tile] {
					result.drawHighFan[tile] = highFan
				} else {
					result.drawHighFan[tile] = max(result.drawHighFan[tile], highFan)
				}
			}
			result.draw[tile] = max(result.draw[tile], value)
		}
	}
	if afterDrawOnly {
		return policyWorst, choices.hasPong
	}
	best := evaluate(&choices.keep.target, 0)
	rate := choices.arrivalRate(s)
	if rate > 0 {
		total := rate + clock.checkoutRate
		chance, wait := routeFirstArrival(total, clock.circuits)
		var continuation float64
		after := func(target *concreteRouteTarget) float64 { return evaluate(target, wait) }
		for tile := range choices.draws {
			if choices.draws[tile].priority > 0 {
				continuation += s.draw[tile] * choices.draws[tile].afterArrival(s, false, after)
			}
			if choices.pongs[tile].priority > 0 {
				continuation += s.pong[tile] * choices.pongs[tile].afterArrival(s, true, after)
			}
		}
		branch := chance*(continuation-clock.tax)/total - (1-chance)*clock.unresolvedLoss
		best = max(best, branch)
	}
	return best, choices.hasPong
}

func (search *discardSearch) routeDiscardLoss(hand *handState, target *concreteRouteTarget) float64 {
	loss := math.Inf(1)
	for tile, count := range hand.tiles {
		mask := target.terminal[tile/arenaRankCount] >> uint(4*(tile%arenaRankCount))
		if count > bits.OnesCount64(mask&15) {
			loss = min(loss, search.danger(tile))
		}
	}
	return loss
}
