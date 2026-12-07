package discardroutepreservation

import (
	"context"
	"math"
	"math/rand/v2"
)

const receivedStockSamples = 256

// estimateReceivedTileStock infers which tiles the sender likely kept from
// which three tiles they sent. Stock contains neither the receiving player's
// hand nor the three copies they know they sent. The result is expressed in
// equivalent unseen copies, so the total stays the same as the input stock.
func estimateReceivedTileStock(ctx context.Context, drawable arenaCounts, received [3]int, retainedCount int) ([27]float64, bool) {
	var masses [27]float64
	if retainedCount < 10 || retainedCount > 11 || ctx.Err() != nil {
		return masses, false
	}
	var given [arenaRankCount]int
	suit := received[0] / arenaRankCount
	for _, tile := range received {
		if tile < 0 || tile >= len(drawable) || tile/arenaRankCount != suit {
			return masses, false
		}
		given[tile%arenaRankCount]++
	}

	var deck [4 * len(drawable)]int
	total := 0
	seed := uint64(retainedCount*3 + suit)
	for tile, copies := range drawable {
		knownGiven := 0
		if tile/arenaRankCount == suit {
			knownGiven = given[tile%arenaRankCount]
		}
		if copies < 0 || copies+knownGiven > 4 {
			return masses, false
		}
		for range copies {
			deck[total] = tile
			total++
		}
		seed = seed*131 + uint64(copies+5*knownGiven+1)
	}
	if total <= retainedCount {
		return masses, false
	}

	rng := rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15))
	var unweighted arenaCounts
	var weighted [27]float64
	var weightSum, weightSquares float64
	for range receivedStockSamples {
		if ctx.Err() != nil {
			return masses, false
		}
		var held arenaCounts
		for index := 0; index < retainedCount; index++ {
			pick := index + rng.IntN(total-index)
			deck[index], deck[pick] = deck[pick], deck[index]
			held[deck[index]]++
		}
		original := held
		for rank, copies := range given {
			original[suit*arenaRankCount+rank] += copies
		}
		likelihood := receivedSuitProbability(&original, suit)
		var ranks [arenaRankCount]int
		copy(ranks[:], original[suit*arenaRankCount:(suit+1)*arenaRankCount])
		likelihood *= receivedTripleProbability(&ranks, &given, len(received))

		weightSum += likelihood
		weightSquares += likelihood * likelihood
		for tile, copies := range held {
			unweighted[tile] += copies
			weighted[tile] += likelihood * float64(copies)
		}
	}
	if weightSum <= 0 {
		return masses, false
	}

	// Compare posterior and neutral estimates from the same deals. Shrink the
	// difference because the sender may use a different exchange policy.
	effectiveSamples := weightSum * weightSum / weightSquares
	if effectiveSamples < 12 {
		return masses, false
	}
	strength := 0.65 * min(1, effectiveSamples/64) * float64(total) / float64(total-retainedCount)
	var massTotal float64
	for tile, copies := range drawable {
		shift := weighted[tile]/weightSum - float64(unweighted[tile])/receivedStockSamples
		masses[tile] = max(0, float64(copies)-strength*shift)
		massTotal += masses[tile]
	}
	for tile := range masses {
		masses[tile] *= float64(total) / massTotal
	}
	return masses, true
}

func receivedSuitProbability(hand *arenaCounts, selected int) float64 {
	var weights [3]float64
	var eligible, total float64
	for suit := range weights {
		size := 0
		cohesion := 0.0
		for rank := range arenaRankCount {
			tile := suit*arenaRankCount + rank
			size += hand[tile]
			if hand[tile] > 1 {
				cohesion += 0.43
			}
			if rank+1 < arenaRankCount && hand[tile] > 0 && hand[tile+1] > 0 {
				cohesion += 0.19
			}
		}
		if size >= 3 {
			eligible++
			weights[suit] = math.Exp((-0.68*float64(size) - cohesion) / 0.55)
			total += weights[suit]
		}
	}
	return 0.85*weights[selected]/total + 0.15/eligible
}

// receivedTripleProbability sums unique picking orders for the observed set.
// A smoothed isolation model gives some probability to a different policy.
func receivedTripleProbability(hand, given *[arenaRankCount]int, remaining int) float64 {
	if remaining == 0 {
		return 1
	}
	var weights [arenaRankCount]float64
	var kinds, total float64
	for rank, copies := range hand {
		if copies == 0 {
			continue
		}
		kinds++
		penalty := 0.62 * float64(arenaIntOf(copies > 1))
		for distance := 1; distance <= 2; distance++ {
			neighborPenalty := 0.40
			if distance == 2 {
				neighborPenalty = 0.22
			}
			if rank >= distance && hand[rank-distance] > 0 {
				penalty += neighborPenalty
			}
			if rank+distance < arenaRankCount && hand[rank+distance] > 0 {
				penalty += neighborPenalty
			}
		}
		weights[rank] = math.Exp(-penalty / 0.48)
		total += weights[rank]
	}

	probability := 0.0
	for rank, copies := range given {
		if copies == 0 {
			continue
		}
		pick := 0.85*weights[rank]/total + 0.15/kinds
		hand[rank]--
		given[rank]--
		probability += pick * receivedTripleProbability(hand, given, remaining-1)
		given[rank]++
		hand[rank]++
	}
	return probability
}
