package discardroutepreservation

import "math"

const initiativeArrivals = 2

type initiativeValue struct {
	settlement float64
	highFan    float64
	available  bool
	targeted   bool
}

type initiativeBranch struct {
	points  float64
	highFan float64
}

func (b *initiativeBranch) consider(points, highFan float64) {
	if points > b.points {
		*b = initiativeBranch{points: points, highFan: highFan}
	} else if points == b.points {
		b.highFan = max(b.highFan, highFan)
	}
}

func (search *discardSearch) initiativeRootValue(root *discardSearchRoot, clock discardSettlementClock) initiativeValue {
	p := search.policy
	if p.voidTiles(&root.hand) != 0 || search.mass <= 0 || search.initiativeCanceled() {
		return initiativeValue{}
	}
	ordinaryRoutes := search.discardRouteSettlementWithHighFan(&root.hand, clock, true)
	pairRoutes := emptyDiscardRoutePoints()
	if p.options.expandBigHands && root.hand.melds == 0 {
		pairRoutes.trackHighFan = true
		search.priceDiscardPairRoutes(&root.hand, clock, &pairRoutes)
	}
	pure := search.initiativePureContinuations(&root.hand, clock)

	result := initiativeValue{
		highFan:   search.initiativeHighFanBeforeDraw(&root.hand),
		available: true,
	}
	var extraPoints float64
	for tile, mass := range search.drawMass {
		if mass <= 0 {
			continue
		}
		if search.initiativeCanceled() {
			return initiativeValue{}
		}
		branch := root.branches[tile]
		chosen := initiativeBranch{points: branch.value, highFan: search.initiativeOrdinaryHighFan(root, tile, clock)}
		if branch.count > 0 {
			chosen.consider(ordinaryRoutes.draw[tile], ordinaryRoutes.drawHighFan[tile])
			chosen.consider(pairRoutes.draw[tile], pairRoutes.drawHighFan[tile])
			prior := chosen
			chosen.consider(pure.draw[tile], pure.drawHighFan[tile])
			result.targeted = result.targeted || (pure.drawHighFan[tile] > 0 && pure.draw[tile] >= prior.points)
			extraPoints += mass / search.mass * (chosen.points - branch.value)
		}
		// The first draw is already specified by this branch. Its probability
		// is multiplied once here, after pricing the resulting conditional wait.
		result.highFan += root.survival * mass / search.mass * chosen.highFan
	}
	// Use the net value of the same continuation that supplies highFan.
	result.settlement = root.ordinaryValue + root.survival*extraPoints
	result.highFan = readyProbability(result.highFan)
	return result
}

func (search *discardSearch) initiativeCanceled() bool {
	ctx := search.policy.shapeSearch.ctx
	return ctx != nil && ctx.Err() != nil
}

// initiativePureContinuations conditions every selected plan on the next own
// draw, then permits only self-draw or ron on the final outstanding wait.
func (search *discardSearch) initiativePureContinuations(hand *handState, clock discardSettlementClock) discardRoutePoints {
	result := emptyDiscardRoutePoints()
	if clock.circuits <= 1 || search.initiativeCanceled() {
		return result
	}
	p := search.policy
	s := &p.shapeSearch
	s.initialize(p)
	visitInitiativePureTargets(hand, &p.available, func(target *concreteRouteTarget, fan int) bool {
		if search.initiativeCanceled() {
			return false
		}
		loss := search.routeDiscardLoss(hand, target)
		for i, need := range target.needs[:target.count] {
			if s.draw[need.tile] <= 0 {
				continue
			}
			choice := routeContinuation{target: *target, advance: i}
			value := choice.afterArrival(s, false, func(after *concreteRouteTarget) float64 {
				outcome := s.targetOutcome(after.needs[:after.count], clock.circuits-1, clock.checkoutRate, clock.payerLossRate)
				return clock.points(outcome, fan, 1) - loss
			})
			if value < result.draw[need.tile] {
				continue
			}
			highFan := choice.afterArrival(s, false, func(after *concreteRouteTarget) float64 {
				return initiativeTargetHighFan(s, after, fan, clock, 1)
			})
			if highFan <= 0 {
				continue
			}
			branch := initiativeBranch{points: result.draw[need.tile], highFan: result.drawHighFan[need.tile]}
			branch.consider(value, highFan)
			result.draw[need.tile], result.drawHighFan[need.tile] = branch.points, branch.highFan
		}
		return true
	})
	return result
}

// A four-fan shape qualifies only on self-draw; the final arrival determines
// which winning methods actually meet the five-fan threshold.
func visitInitiativePureTargets(hand *handState, stock *arenaCounts, visit func(*concreteRouteTarget, int) bool) {
	stopped := false
	filter := func(target *concreteRouteTarget) bool {
		if target.draws == initiativeArrivals {
			if fan := target.terminalFan(hand); fan >= 4 {
				stopped = !visit(target, fan)
			}
		}
		return !stopped
	}
	for suit := range 3 {
		if !initiativeCanReachSuit(hand, suit) {
			continue
		}
		// The full suit table also visits all-triplet decompositions.
		arenaVisitConcreteFlushTargets(hand, stock, suit, initiativeArrivals, filter)
		if stopped {
			return
		}
	}
}

func initiativeTargetHighFan(s *allShapeSearch, target *concreteRouteTarget, fan int, clock discardSettlementClock, elapsed float64) float64 {
	if fan < 4 {
		return 0
	}
	// Loss of a payer reduces the payout, not the probability that we win.
	outcome := s.targetOutcome(target.needs[:target.count], clock.circuits-elapsed, clock.checkoutRate, 0)
	if fan == 4 {
		return outcome.selfDraw
	}
	return readyProbability(outcome.selfDraw + outcome.ron)
}

func (search *discardSearch) initiativeOrdinaryHighFan(root *discardSearchRoot, tile int, clock discardSettlementClock) float64 {
	p := search.policy
	hand := root.hand
	hand.change(tile, 1)
	branch := root.branches[tile]
	wall := p.position.wall - search.circuit
	if branch.count == 0 {
		if tile/9 == hand.voidSuit || hand.distance() >= 0 {
			return 0
		}
		fan := arenaBaseFan(hand.tiles, hand.meldTiles, hand.melds, hand.exposed) + 1 + arenaIntOf(wall == 0)
		return float64(arenaIntOf(fan >= 5))
	}
	hand.change(branch.replies[0].tile, -1)
	if wall <= 0 || hand.distance() != 0 || p.voidTiles(&hand) != 0 {
		// The ordinary multi-step fallback estimates strength without a
		// concrete terminal shape; it is not an observed high-fan route.
		return 0
	}
	var highFan float64
	wait := p.readyContext(&hand, search.next, wall, tile, -1, &highFan, nil, nil, nil)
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

func (search *discardSearch) initiativeHighFanBeforeDraw(hand *handState) float64 {
	p := search.policy
	if hand.distance() != 0 {
		return 0
	}
	var ron readyRonPolicy
	position := p.readyContext(hand, search.next, p.position.wall, -1, -1, nil, &ron, nil, nil)
	rates := readyForecasts(&position, 0)
	survival, highFan := 1.0, 0.0
	seat := search.next
	for turn := 0; turn < p.active && seat != p.position.seat; turn++ {
		var qualified float64
		for _, offer := range ron.offers[:ron.count] {
			if offer.points >= arenaEstimatedMultiplier(5) {
				qualified += offer.chance[seat]
			}
		}
		canDiscard := 1 - rates[seat].selfDraw
		highFan += survival * canDiscard * readyProbability(qualified)
		survival *= 1 - canDiscard*readyProbability(position.seats[seat].ronChance)
		if p.active == 1 {
			survival = math.Max(0, survival-rates[seat].selfDraw)
		}
		seat = p.nextActiveSeat(seat)
	}
	return highFan
}
