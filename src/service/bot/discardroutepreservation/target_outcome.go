package discardroutepreservation

import "math"

type targetWinOutcome struct {
	selfDraw         float64
	ron              float64
	ready            float64
	unresolved       float64
	unresolvedCycles float64
}

type targetOutcomeSample struct {
	won      float64
	ready    float64
	drawFlow float64
	ronFlow  float64
}

// targetOutcome gives method-specific win mass and remaining exposure for a
// concrete target. Self-draw mass includes the expected fraction of payers
// still active at the time of the win.
func (s *allShapeSearch) targetOutcome(needs []targetNeed, circuits, checkoutRate, payerLossRate float64) targetWinOutcome {
	if len(needs) == 0 {
		return targetWinOutcome{}
	}
	circuits = max(0, circuits)
	checkoutRate = max(0, checkoutRate)
	payerLossRate = max(0, payerLossRate)
	unresolved := targetWinOutcome{
		unresolved:       math.Exp(-checkoutRate * circuits),
		unresolvedCycles: targetOutcomeExposure(checkoutRate, circuits),
	}
	var buffer [14]targetRankProgress
	var ronRates [14]float64
	if len(needs) > len(buffer) {
		return unresolved
	}
	ranks := buffer[:len(needs)]
	step := circuits / targetProgressSteps
	blockedLast := 0
	for i, need := range needs {
		oneWait := len(needs) == 1 && need.copies == 1
		if need.tile < 0 || need.tile >= len(s.draw) || need.copies < 1 || need.stock < 0 ||
			(!oneWait && need.copies > need.stock) || need.held < 0 || need.held+need.stock > 4 {
			return unresolved
		}
		drawable, drawFraction := s.targetDrawableStock(need)
		draw := s.draw[need.tile] * drawFraction
		offerFraction := s.targetStockFraction(need)
		ron := s.ron[need.tile] * offerFraction
		if oneWait {
			exit := draw + ron + checkoutRate
			exposure := targetOutcomeExposure(exit, circuits)
			unwon := math.Exp(-exit * circuits)
			return targetWinOutcome{
				selfDraw:         draw * targetOutcomeExposure(exit+payerLossRate, circuits),
				ron:              ron * exposure,
				ready:            unwon,
				unresolved:       unwon,
				unresolvedCycles: exposure,
			}
		}
		if step == 0 {
			return unresolved
		}
		pong := 0.0
		if need.pong {
			pong = s.pong[need.tile] * offerFraction
		}
		if !targetCanReachReady(need, drawable, draw, pong) {
			return unresolved
		}
		rank := &ranks[i]
		rank.targetNeed, rank.drawable, rank.draw, rank.counts[0] = need, drawable, draw, 1
		ronRates[i] = ron * (float64(need.stock-need.copies+1) / float64(need.stock))
		base, _, _ := rank.prepare(pong, ron, step, true)
		if !base {
			blockedLast++
			if blockedLast > 1 {
				return unresolved
			}
		}
	}

	checkoutFirst, checkoutLast := targetOutcomeWeights(checkoutRate, step)
	drawFirst, drawLast := targetOutcomeWeights(checkoutRate+payerLossRate, step)
	checkoutStep := math.Exp(-checkoutRate * step)
	drawStep := math.Exp(-(checkoutRate + payerLossRate) * step)
	checkoutSurvival, drawSurvival := 1.0, 1.0
	var result targetWinOutcome
	var previous targetOutcomeSample
	for sample := 1; sample <= targetProgressSteps; sample++ {
		next := targetSampleOutcome(ranks, ronRates[:len(ranks)], step*float64(sample), step)
		next.won = arenaClamp(next.won, previous.won, 1)
		// Normalize the method flows to this interval's CDF increment. This
		// preserves total mass even for a short interval with rare arrivals.
		flowMass := 0.5 * step * (previous.drawFlow + previous.ronFlow + next.drawFlow + next.ronFlow)
		if won := next.won - previous.won; won > 0 && flowMass > 0 {
			scale := won / flowMass
			result.selfDraw += scale * drawSurvival * (drawFirst*previous.drawFlow + drawLast*next.drawFlow)
			result.ron += scale * checkoutSurvival * (checkoutFirst*previous.ronFlow + checkoutLast*next.ronFlow)
		}
		result.unresolvedCycles += checkoutSurvival * (checkoutFirst*(1-previous.won) + checkoutLast*(1-next.won))
		checkoutSurvival *= checkoutStep
		drawSurvival *= drawStep
		previous = next
	}
	result.unresolved = (1 - previous.won) * checkoutSurvival
	result.ready = min(previous.ready*checkoutSurvival, result.unresolved)
	return result
}

func targetCanReachReady(need targetNeed, drawable int, draw, pong float64) bool {
	arrivals := 0
	if draw > 0 {
		arrivals = drawable
	}
	if pong > 0 && need.held+arrivals >= 2 {
		arrivals = min(need.stock, arrivals+1)
	}
	return arrivals >= need.copies-1
}

func targetSampleOutcome(ranks []targetRankProgress, ronRates []float64, clock, step float64) targetOutcomeSample {
	var completed [15]float64
	completed[0] = 1
	for i := range ranks {
		rank := &ranks[i]
		rank.update(clock, step)
		completed[i+1] = completed[i] * rank.complete()
	}
	result := targetOutcomeSample{won: completed[len(ranks)]}
	after := 1.0
	for i := len(ranks) - 1; i >= 0; i-- {
		rank := &ranks[i]
		otherRanksReady := completed[i] * after
		penultimate := rank.copies - 1
		result.update(otherRanksReady*rank.counts[penultimate], rank.remainingDraws(penultimate), ronRates[i], &rank.ron)
		if rank.pinned.used {
			result.update(otherRanksReady*rank.pinned.counts[penultimate], rank.remainingDraws(penultimate-1), ronRates[i], &rank.pinned.ron)
		}
		after *= rank.complete()
	}
	return result
}

func (sample *targetOutcomeSample) update(pending, draw, ron float64, adjustment *targetRonAdjustment) {
	adjustment.update(pending)
	sample.won += adjustment.correction
	ready := max(0, pending-adjustment.correction)
	sample.ready += ready
	sample.drawFlow += ready * draw
	sample.ronFlow += ready * ron
}

func targetOutcomeExposure(rate, time float64) float64 {
	if rate == 0 {
		return time
	}
	return -math.Expm1(-rate*time) / rate
}

// The weights integrate a linear interpolation over one time step against an
// exponential discount starting at the left endpoint.
func targetOutcomeWeights(rate, step float64) (first, last float64) {
	x := rate * step
	if x < 0.001 {
		return step * (0.5 - x/6 + x*x/24), step * (0.5 - x/3 + x*x/8)
	}
	mass := -math.Expm1(-x) / x
	last = step * (mass - math.Exp(-x)) / x
	return step*mass - last, last
}
