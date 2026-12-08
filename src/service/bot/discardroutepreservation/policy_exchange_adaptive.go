package discardroutepreservation

import (
	"context"
	"math"
)

const (
	adaptiveExchangeInitialSamples = 48
	adaptiveExchangeMaxSamples     = 4096
	adaptiveExchangePairedWidth    = 4.0
	adaptiveExchangePruneGap       = 0.02
	// There are 165 nondecreasing triples among the nine ranks of a suit.
	exchangeTriplesPerSuit = 165
	exchangeDrawKeyCount   = 3 * exchangeTriplesPerSuit
)

type adaptiveExchangeResult struct {
	index        int
	initialIndex int
	samples      int
	evaluations  int
	finalists    int
}

type adaptiveExchangeDraw struct {
	tiles [3]int
	key   int
}

type adaptiveExchangeCandidate struct {
	keep   handState
	index  int
	key    int
	gift   float64
	sum    float64
	byDraw map[int]float64
}

func (candidate *adaptiveExchangeCandidate) value(count int) float64 {
	return candidate.sum/float64(count) - candidate.gift
}

func (p *policy) adaptiveExchange(ctx context.Context, actions []policyAction) int {
	return p.adaptiveExchangeWithStats(ctx, actions).index
}

func (p *policy) adaptiveExchangeWithStats(ctx context.Context, actions []policyAction) adaptiveExchangeResult {
	ctx, cancel := highBudgetSearchContext(ctx)
	defer cancel()
	seen := make(map[int]bool, len(actions))
	candidates := make([]adaptiveExchangeCandidate, 0, len(actions))
	var result adaptiveExchangeResult
	for index, action := range actions {
		key := exchangeActionKey(action)
		if seen[key] {
			continue
		}
		seen[key] = true
		keep := p.hand
		keep.change(action.a, -1)
		keep.change(action.b, -1)
		keep.change(action.c, -1)
		candidates = append(candidates, adaptiveExchangeCandidate{
			keep: keep, index: index, key: key, gift: p.exchangeGiftCost(action),
		})
		if key < exchangeActionKey(actions[result.index]) {
			result.index = index
		}
	}
	result.initialIndex, result.finalists = result.index, len(candidates)
	if len(candidates) <= 1 || ctx.Err() != nil {
		return result
	}

	p.initializeExchangeDeck()
	var occurrences [exchangeDrawKeyCount]int
	var batch []adaptiveExchangeDraw
	for target := adaptiveExchangeInitialSamples; ; target = min(2*target, adaptiveExchangeMaxSamples) {
		batch = batch[:0]
		for sample := result.samples; sample < target; sample++ {
			if ctx.Err() != nil {
				return result
			}
			draw := newAdaptiveExchangeDraw(p.opponentExchange())
			occurrences[draw.key]++
			batch = append(batch, draw)
		}
		leader := 0
		for index := range candidates {
			candidate := &candidates[index]
			evaluations, complete := p.scoreAdaptiveExchangeBatch(ctx, candidate, batch)
			result.evaluations += evaluations
			if !complete {
				return result
			}
			left, right := candidate.value(target), candidates[leader].value(target)
			if left > right || (left == right && candidate.key < candidates[leader].key) {
				leader = index
			}
		}
		result.index, result.samples = candidates[leader].index, target
		if target == adaptiveExchangeInitialSamples {
			result.initialIndex = result.index
		}
		candidates = pruneAdaptiveExchange(candidates, leader, &occurrences, target)
		result.finalists = len(candidates)
		if target == adaptiveExchangeMaxSamples || len(candidates) == 1 || ctx.Err() != nil {
			return result
		}
	}
}

func (p *policy) scoreAdaptiveExchangeBatch(ctx context.Context, candidate *adaptiveExchangeCandidate,
	batch []adaptiveExchangeDraw) (int, bool) {
	if candidate.byDraw == nil {
		candidate.byDraw = make(map[int]float64)
	}
	evaluations := 0
	for _, draw := range batch {
		if ctx.Err() != nil {
			return evaluations, false
		}
		value, found := candidate.byDraw[draw.key]
		if !found {
			value = p.exchangeSampleValue(candidate.keep, draw.tiles)
			candidate.byDraw[draw.key] = value
			evaluations++
		}
		// Include every draw in sequence, including cached repetitions. This
		// also preserves the exact summation order of the first 48 samples.
		candidate.sum += value
	}
	return evaluations, true
}

func newAdaptiveExchangeDraw(tiles [3]int) adaptiveExchangeDraw {
	if tiles[0] > tiles[1] {
		tiles[0], tiles[1] = tiles[1], tiles[0]
	}
	if tiles[1] > tiles[2] {
		tiles[1], tiles[2] = tiles[2], tiles[1]
	}
	if tiles[0] > tiles[1] {
		tiles[0], tiles[1] = tiles[1], tiles[0]
	}
	// a <= b <= c becomes a < b+1 < c+2. The combination rank uses
	// C(a,1) + C(b+1,2) + C(c+2,3) in each suit's 165 keys.
	a, b, c := tiles[0]%arenaRankCount, tiles[1]%arenaRankCount, tiles[2]%arenaRankCount
	key := a + b*(b+1)/2 + c*(c+1)*(c+2)/6 + (tiles[0]/arenaRankCount)*exchangeTriplesPerSuit
	return adaptiveExchangeDraw{tiles: tiles, key: key}
}

func pruneAdaptiveExchange(candidates []adaptiveExchangeCandidate, leader int, occurrences *[exchangeDrawKeyCount]int,
	count int) []adaptiveExchangeCandidate {
	best := candidates[leader]
	bestValue := best.value(count)
	remaining := candidates[:0]
	for _, candidate := range candidates {
		gain := bestValue - candidate.value(count)
		if gain <= adaptiveExchangePruneGap || gain <= adaptiveExchangePruneGap+
			adaptiveExchangePairedWidth*adaptiveExchangePairedError(&best, &candidate, occurrences, count) {
			remaining = append(remaining, candidate)
		}
	}
	return remaining
}

func adaptiveExchangePairedError(left, right *adaptiveExchangeCandidate, occurrences *[exchangeDrawKeyCount]int, count int) float64 {
	var seen, mean, sumSquares float64
	for key, times := range occurrences {
		if times == 0 {
			continue
		}
		difference := left.byDraw[key] - right.byDraw[key]
		weight := float64(times)
		delta := difference - mean
		seen += weight
		mean += weight * delta / seen
		sumSquares += weight * delta * (difference - mean)
	}
	return math.Sqrt(max(0, sumSquares) / (float64(count) * float64(count-1)))
}
