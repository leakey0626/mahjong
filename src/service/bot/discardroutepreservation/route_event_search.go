package discardroutepreservation

import "math"

type routeTargetVisitor func(func(*concreteRouteTarget) bool)

const maxConcreteRouteDraws = 6

type routeContinuation struct {
	target   concreteRouteTarget
	advance  int
	priority float64
}

type concreteRouteContinuations struct {
	draws, pongs [27]routeContinuation
	keep         routeContinuation
	hasPong      bool
}

func (choice *routeContinuation) keep(target *concreteRouteTarget, advance int, priority float64) {
	if priority > choice.priority {
		*choice = routeContinuation{target: *target, advance: advance, priority: priority}
	}
}

func advanceRouteNeed(need targetNeed, pong bool) targetNeed {
	need.copies--
	need.stock--
	need.held++
	if pong {
		need.pong = false
	} else {
		need.usedDrawable++
	}
	return need
}

// Each first event keeps a compatible winning target. This permits switching
// targets on the first advance, without using mutually exclusive outs again
// on later steps. Restrict the detailed continuation to one target per event.
func (s *allShapeSearch) eventRouteValue(route liveShapeRoute, fan int, circuits float64, mayClaim bool, visit routeTargetVisitor) float64 {
	if route.draws < 2 || route.draws > maxConcreteRouteDraws {
		return s.routeValue(route, fan, circuits, mayClaim && route.draws == 1)
	}
	probability, usable, hasPong := s.concreteRouteCompletion(circuits, mayClaim, visit)
	if !usable {
		return s.routeValue(route, fan, circuits, false)
	}
	if hasPong {
		pass := *s
		pass.pong = [27]float64{}
		withoutPong, _, _ := pass.concreteRouteCompletion(circuits, mayClaim, visit)
		probability = max(probability, withoutPong)
	}
	return math.Log1p(probability * arenaEstimatedMultiplier(fan))
}

func (s *allShapeSearch) selectRouteContinuations(circuits float64, mayClaim bool, visit routeTargetVisitor,
	weight func(*concreteRouteTarget) float64, choices *concreteRouteContinuations) {
	visit(func(target *concreteRouteTarget) bool {
		if s.ctx != nil && s.ctx.Err() != nil {
			return false
		}
		needs := target.needs[:target.count]
		var strengths [9]float64
		priority := 1.0
		if weight != nil {
			priority = weight(target)
		}
		for i, need := range needs {
			choices.hasPong = choices.hasPong || (mayClaim && need.pong && s.pong[need.tile] > 0)
			strengths[i] = s.routeNeedPriority(need, circuits, mayClaim)
			priority *= strengths[i]
		}
		choices.keep.keep(target, 0, priority)
		for i, need := range needs {
			withoutAdvance := priority / strengths[i]
			if s.draw[need.tile] > 0 {
				value := withoutAdvance * s.routeNeedPriority(advanceRouteNeed(need, false), circuits, mayClaim)
				choices.draws[need.tile].keep(target, i, value)
			}
			if mayClaim && need.pong && need.held >= 2 && s.pong[need.tile] > 0 {
				value := withoutAdvance * s.routeNeedPriority(advanceRouteNeed(need, true), circuits, mayClaim)
				choices.pongs[need.tile].keep(target, i, value)
			}
		}
		return true
	})
}

func (s *allShapeSearch) concreteRouteCompletion(circuits float64, mayClaim bool, visit routeTargetVisitor) (probability float64, usable, hasPong bool) {
	var choices concreteRouteContinuations
	s.selectRouteContinuations(circuits, mayClaim, visit, nil, &choices)
	if choices.keep.priority == 0 || (s.ctx != nil && s.ctx.Err() != nil) {
		return 0, false, false
	}

	total := choices.arrivalRate(s)
	// Keeping the best single target is also an option. In particular, an
	// early offer that leads to a weaker target can be passed.
	best := s.targetCompletion(choices.keep.target.needs[:choices.keep.target.count], circuits, mayClaim)
	if total > 0 {
		chance, wait := routeFirstArrival(total, circuits)
		remaining := circuits - wait
		var points float64
		for tile := range choices.draws {
			if choices.draws[tile].priority > 0 {
				points += s.draw[tile] * choices.draws[tile].completion(s, remaining, mayClaim, false)
			}
			if choices.pongs[tile].priority > 0 {
				points += s.pong[tile] * choices.pongs[tile].completion(s, remaining, mayClaim, true)
			}
		}
		best = max(best, chance*points/total)
	}
	return best, true, choices.hasPong
}

func (choices *concreteRouteContinuations) arrivalRate(s *allShapeSearch) float64 {
	var rate float64
	for tile := range choices.draws {
		if choices.draws[tile].priority > 0 {
			rate += s.draw[tile]
		}
		if choices.pongs[tile].priority > 0 {
			rate += s.pong[tile]
		}
	}
	return rate
}

func routeFirstArrival(rate, circuits float64) (chance, wait float64) {
	elapsed := rate * circuits
	chance = -math.Expm1(-elapsed)
	wait = circuits * (0.5 - elapsed/12)
	if elapsed >= 1e-4 {
		wait = 1/rate - circuits/math.Expm1(elapsed)
	}
	return chance, wait
}

// Only the best concrete target for a first event is evaluated with the
// progress model. This cheap ranking favors stock that can fill every need.
func (s *allShapeSearch) routeNeedPriority(need targetNeed, circuits float64, mayClaim bool) float64 {
	_, drawFraction := s.targetDrawableStock(need)
	rate := s.draw[need.tile] * drawFraction
	if mayClaim {
		stockFraction := s.targetStockFraction(need)
		if need.pong {
			rate += stockFraction * s.pong[need.tile] / float64(max(1, 3-need.held))
		}
		rate += stockFraction * s.ron[need.tile] * 0.25
	}
	strength := arenaClamp(rate*circuits/float64(max(1, need.copies)), 1e-4, 1)
	priority := 1.0
	for copy := 0; copy < need.copies; copy++ {
		priority *= strength
	}
	return priority
}

func (s *allShapeSearch) targetStockFraction(need targetNeed) float64 {
	return float64(need.stock) / float64(max(1, s.stock[need.tile], need.stock))
}

func (s *allShapeSearch) targetDrawableStock(need targetNeed) (int, float64) {
	initial := s.drawStock[need.tile]
	if !s.initialized {
		initial = max(s.stock[need.tile], need.stock+need.usedDrawable)
	}
	available := min(need.stock, max(0, initial-need.usedDrawable))
	return available, float64(available) / float64(max(1, initial))
}

func (choice *routeContinuation) completion(s *allShapeSearch, circuits float64, mayClaim, pong bool) float64 {
	return choice.afterArrival(s, pong, func(target *concreteRouteTarget) float64 {
		return s.targetCompletion(target.needs[:target.count], circuits, mayClaim)
	})
}

func (choice *routeContinuation) afterArrival(s *allShapeSearch, pong bool, evaluate func(*concreteRouteTarget) float64) float64 {
	target := choice.target
	needs := target.needs[:target.count]
	original := needs[choice.advance]
	need := advanceRouteNeed(original, pong)
	if need.copies == 0 {
		copy(needs[choice.advance:], needs[choice.advance+1:])
		target.count--
		return evaluate(&target)
	}
	needs[choice.advance] = need
	value := evaluate(&target)
	if pong {
		drawable, _ := s.targetDrawableStock(original)
		if drawable > 0 && drawable < original.stock {
			// The offered copy may come from the known exchange or from
			// the other unseen copies. Keep the two draw stocks distinct.
			needs[choice.advance].usedDrawable++
			fromDrawable := evaluate(&target)
			fraction := float64(drawable) / float64(original.stock)
			value += fraction * (fromDrawable - value)
		}
	}
	return value
}
