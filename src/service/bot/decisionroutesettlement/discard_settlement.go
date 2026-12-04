package decisionroutesettlement

import (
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
	value float64
	draw  [27]float64
}

type discardSettlementClock struct {
	circuits, checkoutRate, payerLossRate float64
	payers, readyPayers, unresolvedLoss   float64
	tax                                   float64
}

func (search *discardSearch) settlementClock() discardSettlementClock {
	return search.settlementClockAt(search.policy.position.wall)
}

func (search *discardSearch) settlementClockAt(wall int) discardSettlementClock {
	p := search.policy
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
	return search.routeSettlement(hand, clock, maxConcreteRouteDraws, false)
}

func (search *discardSearch) routeSettlement(hand *handState, clock discardSettlementClock, maxDraws int, includePairs bool) discardRoutePoints {
	p := search.policy
	result := discardRoutePoints{value: policyWorst}
	for tile := range result.draw {
		result.draw[tile] = policyWorst
	}
	if clock.circuits <= 0 || p.voidTiles(hand) != 0 {
		return result
	}
	p.shapeSearch.initialize(p)
	canPrice := func(draws int) bool {
		return draws <= maxDraws && canPriceDiscardRoute(draws, clock.circuits)
	}
	_, flush := arenaLiveStandardRoutes(hand, &p.available)
	triplets := arenaLiveTripletRoutes(hand.tiles, p.available, hand.melds, hand.voidSuit, hand.meldSuitMask)
	if canPrice(triplets.all.draws) {
		search.priceDiscardRoute(hand, clock, &result, func(visit func(*concreteRouteTarget) bool) {
			arenaVisitConcreteTripletTargets(hand, &p.available, -1, triplets.all.draws, visit)
		})
	}
	if (includePairs || triplets.pure.draws > triplets.all.draws) && canPrice(triplets.pure.draws) {
		search.priceDiscardRoute(hand, clock, &result, func(visit func(*concreteRouteTarget) bool) {
			for suit := range flush {
				arenaVisitConcreteTripletTargets(hand, &p.available, suit, triplets.pure.draws, visit)
			}
		})
	}
	for suit, route := range flush {
		if canPrice(route.draws) {
			search.priceDiscardRoute(hand, clock, &result, func(visit func(*concreteRouteTarget) bool) {
				arenaVisitConcreteFlushTargets(hand, &p.available, suit, route.draws, visit)
			})
		}
	}
	if includePairs && hand.melds == 0 && hand.pairs >= 4 {
		normal, dragon, pureNormal, pureDragon := arenaLiveShapePairRoutes(hand, &p.available)
		pricePairs := func(suit int, route liveShapeRoute, dragon bool) {
			if canPrice(route.draws) {
				search.priceDiscardRoute(hand, clock, &result, func(visit func(*concreteRouteTarget) bool) {
					arenaVisitConcretePairTargets(hand, &p.available, suit, route.draws, dragon, visit)
				})
			}
		}
		pricePairs(-1, normal, false)
		pricePairs(-1, dragon, true)
		for suit := range pureNormal {
			pricePairs(suit, pureNormal[suit], false)
			pricePairs(suit, pureDragon[suit], true)
		}
	}
	return result
}

func canPriceDiscardRoute(draws int, circuits float64) bool {
	// The one-tile ordinary branch already values each wait with its actual
	// fan. Use targeted plans while the wall can still support several moves.
	return draws >= 2 && draws <= maxConcreteRouteDraws && float64(draws-1) <= circuits
}

func (search *discardSearch) priceDiscardRoute(hand *handState, clock discardSettlementClock, result *discardRoutePoints, visit routeTargetVisitor) {
	s := &search.policy.shapeSearch
	value, hasPong := search.discardPlanSettlement(s, hand, clock, result, visit, true)
	result.value = max(result.value, value)
	if hasPong {
		closed := *s
		closed.pong = [27]float64{}
		withoutPong, _ := search.discardPlanSettlement(&closed, hand, clock, result, visit, false)
		result.value = max(result.value, withoutPong)
	}
}

func (search *discardSearch) discardPlanSettlement(s *allShapeSearch, hand *handState, clock discardSettlementClock,
	result *discardRoutePoints, visit routeTargetVisitor, allowPong bool) (float64, bool) {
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
	best := evaluate(&choices.keep.target, 0)
	if clock.circuits > 1 {
		for tile := range choices.draws {
			if choices.draws[tile].priority == 0 {
				continue
			}
			value := choices.draws[tile].afterArrival(s, false, func(target *concreteRouteTarget) float64 {
				return evaluate(target, 1) - search.routeDiscardLoss(hand, target)
			})
			result.draw[tile] = max(result.draw[tile], value)
		}
	}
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
