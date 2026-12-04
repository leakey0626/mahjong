package discardroutepreservation

import "math"

type targetNeed struct {
	tile         int
	copies       int
	held         int
	stock        int
	usedDrawable int
	pong         bool
}

const targetProgressSteps = 6

type targetRankProgress struct {
	targetNeed
	drawable int
	draw     float64
	maxRate  float64
	advance  [4]float64
	counts   [5]float64
	ron      targetRonAdjustment
	pinned   targetPinnedProgress
}

// A pong can acquire one pinned copy. That branch keeps a separate count of
// remaining drawable copies. A later draw never consumes a pinned copy.
type targetPinnedProgress struct {
	used    bool
	claim   [4]float64
	advance [4]float64
	counts  [5]float64
	ron     targetRonAdjustment
}

type targetRonAdjustment struct {
	decay      float64
	before     float64
	after      float64
	pending    float64
	correction float64
}

func (s *allShapeSearch) targetCompletion(needs []targetNeed, circuits float64, mayClaim bool) float64 {
	if len(needs) == 0 {
		return 1
	}
	if circuits <= 0 || len(needs) > 14 {
		return 0
	}
	var buffer [14]targetRankProgress
	ranks := buffer[:len(needs)]
	lastCanChange := false
	blockedLast := 0
	for i, need := range needs {
		if need.tile < 0 || need.tile >= len(s.draw) || need.copies < 1 || need.copies > need.stock ||
			need.stock > 4 || need.held < 0 || need.held+need.stock > 4 {
			return 0
		}
		drawable, drawFraction := s.targetDrawableStock(need)
		draw := s.draw[need.tile] * drawFraction
		offerFraction := s.targetStockFraction(need)
		ron := s.ron[need.tile] * offerFraction
		if len(needs) == 1 && need.copies == 1 {
			if mayClaim {
				draw += ron
			}
			return -math.Expm1(-draw * circuits)
		}

		rank := &ranks[i]
		rank.targetNeed, rank.drawable, rank.draw, rank.counts[0] = need, drawable, draw, 1
		var pong float64
		if mayClaim && need.pong {
			pong = s.pong[need.tile] * offerFraction
		}
		base, terminal, ronChanges := rank.prepare(pong, ron, circuits/targetProgressSteps, mayClaim)
		if !terminal {
			return 0
		}
		lastCanChange = lastCanChange || ronChanges
		if !base {
			blockedLast++
			if blockedLast > 1 {
				return 0
			}
		}
	}
	if !lastCanChange {
		probability := 1.0
		for i := range ranks {
			rank := &ranks[i]
			rank.update(circuits, circuits)
			probability *= rank.complete()
		}
		return min(probability, 1)
	}

	// Each rank tracks only its own arrivals. For the final claim we combine the
	// probability that every other rank is complete and this rank is one short.
	// The excess terminal claim hazard drains that otherwise-pending mass.
	step := circuits / targetProgressSteps
	var completed [15]float64
	completed[0] = 1
	for sample := 1; sample <= targetProgressSteps; sample++ {
		clock := step * float64(sample)
		for i := range ranks {
			rank := &ranks[i]
			rank.update(clock, step)
			completed[i+1] = completed[i] * rank.complete()
		}
		after := 1.0
		for i := len(ranks) - 1; i >= 0; i-- {
			rank := &ranks[i]
			otherRanksReady := completed[i] * after
			rank.ron.update(otherRanksReady * rank.counts[rank.copies-1])
			if rank.pinned.used {
				rank.pinned.ron.update(otherRanksReady * rank.pinned.counts[rank.copies-1])
			}
			after *= rank.complete()
		}
	}
	probability := completed[len(ranks)]
	for i := range ranks {
		probability += ranks[i].ron.correction + ranks[i].pinned.ron.correction
	}
	return arenaClamp(probability, 0, 1)
}

func (r *targetRankProgress) prepare(pong, ron, step float64, mayClaim bool) (base, terminal, ronChanges bool) {
	pongAt := max(0, 2-r.held)
	if pongAt >= r.copies {
		pong = 0
	}
	r.pinned.used = r.drawable < r.stock && pong > 0 && pongAt < r.copies-1
	reaches, reachesWithPin := true, false
	for arrived := 0; arrived < r.copies; arrived++ {
		drawWithoutPin := r.remainingDraws(arrived)
		claimRate := 0.0
		if arrived == pongAt {
			claimRate = pong * float64(r.stock-arrived) / float64(r.stock)
			if r.pinned.used && reaches {
				// At the legal pong window, allocate aggregate offer rate by
				// each source's share of remaining copies of this rank.
				r.pinned.claim[arrived] = pong * float64(r.stock-r.drawable) / float64(r.stock)
			}
		}
		r.advance[arrived] = drawWithoutPin + claimRate - r.pinned.claim[arrived]
		baseWithoutPin := r.advance[arrived] + r.pinned.claim[arrived]
		if r.pinned.used {
			r.pinned.advance[arrived] = r.remainingDraws(arrived - 1)
		}
		if pong > 0 {
			r.maxRate = max(r.maxRate, baseWithoutPin, r.pinned.advance[arrived])
		}
		if arrived == r.copies-1 {
			base = reaches && baseWithoutPin > 0 || reachesWithPin && r.pinned.advance[arrived] > 0
			terminal = base
			if mayClaim {
				lastRon := ron * float64(r.stock-arrived) / float64(r.stock)
				if reaches {
					rate := drawWithoutPin + lastRon
					terminal = terminal || rate > 0
					ronChanges = r.ron.prepare(step, baseWithoutPin, rate)
				}
				if reachesWithPin {
					rate := r.pinned.advance[arrived] + lastRon
					terminal = terminal || rate > 0
					ronChanges = r.pinned.ron.prepare(step, r.pinned.advance[arrived], rate) || ronChanges
				}
			}
			break
		}
		reachesWithPin = reachesWithPin && r.pinned.advance[arrived] > 0 || reaches && r.pinned.claim[arrived] > 0
		reaches = reaches && r.advance[arrived] > 0
		if !reaches && !reachesWithPin {
			return false, false, false
		}
	}
	if r.maxRate > 0 {
		for arrived := 0; arrived < r.copies; arrived++ {
			r.advance[arrived] /= r.maxRate
			r.pinned.claim[arrived] /= r.maxRate
			r.pinned.advance[arrived] /= r.maxRate
		}
	}
	return base, terminal, ronChanges
}

func (r *targetRankProgress) remainingDraws(arrived int) float64 {
	if r.drawable == 0 {
		return 0
	}
	remaining := min(r.drawable, max(0, r.drawable-arrived))
	return r.draw * (float64(remaining) / float64(r.drawable))
}

func (r *targetRankProgress) complete() float64 {
	return r.counts[r.copies] + r.pinned.counts[r.copies]
}

// Integrate the terminal claim adjustment with linearly interpolated pending
// probability and exact exponential discount within each short time step.
func (r *targetRonAdjustment) prepare(step, base, terminal float64) bool {
	if terminal == base {
		return false
	}
	x := terminal * step
	r.decay = math.Exp(-x)
	change := (terminal - base) * step
	if x < 0.001 {
		r.before = change * (0.5 - x/3 + x*x/8)
		r.after = change * (0.5 - x/6 + x*x/24)
		return true
	}
	mass := -math.Expm1(-x) / x
	r.after = change * (1 - mass) / x
	r.before = change*mass - r.after
	return true
}

func (r *targetRonAdjustment) update(pending float64) {
	r.correction = r.decay*r.correction + r.before*r.pending + r.after*pending
	r.pending = pending
}

func (r *targetRankProgress) update(clock, step float64) {
	if r.copies == 1 {
		rate := max(r.draw, r.maxRate)
		r.counts[0] = math.Exp(-rate * clock)
		r.counts[1] = -math.Expm1(-rate * clock)
		return
	}
	if r.maxRate == 0 {
		// The unseen copies each have an independent draw clock. Only need the
		// mass below the last missing copy and the mass at/above completion.
		if r.drawable == 0 {
			return
		}
		q := math.Exp(-r.draw * clock / float64(r.drawable))
		p := -math.Expm1(-r.draw * clock / float64(r.drawable))
		var hit, miss [5]float64
		hit[0], miss[0] = 1, 1
		for count := 1; count <= r.drawable; count++ {
			hit[count], miss[count] = hit[count-1]*p, miss[count-1]*q
		}
		if r.copies-1 <= r.drawable {
			r.counts[r.copies-1] = float64(arenaPairChoose(r.drawable, r.copies-1)) * hit[r.copies-1] * miss[r.drawable-r.copies+1]
		}
		r.counts[r.copies] = 0
		for count := r.copies; count <= r.drawable; count++ {
			r.counts[r.copies] += float64(arenaPairChoose(r.drawable, count)) * hit[count] * miss[r.drawable-count]
		}
		return
	}

	// Model one legal pong as a faster stage once two copies are held. Uniformization
	// advances this at-most-four-stage process without subtracting small tails.
	mean := r.maxRate * step
	mass := math.Exp(-mean)
	current, pinned := r.counts, r.pinned.counts
	var next, nextPinned [5]float64
	for count := 0; count <= r.copies; count++ {
		next[count] = mass * current[count]
		nextPinned[count] = mass * pinned[count]
	}
	for events := 1; ; events++ {
		if r.pinned.used {
			pinned[r.copies] += pinned[r.copies-1]*r.pinned.advance[r.copies-1] + current[r.copies-1]*r.pinned.claim[r.copies-1]
			for count := r.copies - 1; count > 0; count-- {
				pinned[count] = pinned[count]*(1-r.pinned.advance[count]) +
					pinned[count-1]*r.pinned.advance[count-1] + current[count-1]*r.pinned.claim[count-1]
			}
		}
		current[r.copies] += current[r.copies-1] * r.advance[r.copies-1]
		for count := r.copies - 1; count > 0; count-- {
			stay := max(0, 1-r.advance[count]-r.pinned.claim[count])
			current[count] = current[count]*stay + current[count-1]*r.advance[count-1]
		}
		current[0] *= max(0, 1-r.advance[0]-r.pinned.claim[0])
		mass *= mean / float64(events)
		for count := 0; count <= r.copies; count++ {
			next[count] += mass * current[count]
			nextPinned[count] += mass * pinned[count]
		}
		if events >= r.copies && float64(events) > mean && mass < 1e-13 {
			break
		}
	}
	r.counts, r.pinned.counts = next, nextPinned
}
