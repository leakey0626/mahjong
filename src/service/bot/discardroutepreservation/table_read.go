package discardroutepreservation

import "math"

func arenaWallBias(context *defenseContext, stock arenaCounts, concealed [4]int, strength float64, useFreeStock bool) [27]float64 {
	var result [27]float64
	for tile := range result {
		result[tile] = 1
	}
	var supply [3]int
	var free arenaCounts
	unseen := 0
	freeTotal := 0
	for tile := 0; tile < 27; tile++ {
		free[tile] = max(0, stock[tile]-context.exchangeRetained[tile])
		supply[tile/9] += free[tile]
		unseen += stock[tile]
		freeTotal += free[tile]
	}
	if context.wall <= 0 || freeTotal < context.wall {
		return result
	}
	const wallRow = 4
	var allocation [5][3]float64
	var capacity [5]float64
	capacity[wallRow] = float64(context.wall)
	totalHidden := 0.0
	for seat := 0; seat < 4; seat++ {
		if seat == context.seat {
			continue
		}
		player := &context.opponents[seat]
		count := concealed[seat]
		if count < 0 {
			count = 13 - 3*len(player.meldTiles)
		}
		pinned := 0
		if seat == context.exchangeRecipient {
			pinned = unseen - freeTotal
		}
		capacity[seat] = float64(max(0, count-pinned))
		totalHidden += capacity[seat]
		cleared := player.won || len(player.meldTiles) > 0
		if !cleared {
			for _, discard := range player.discards {
				if discard.tile/9 != player.dingque {
					cleared = true
					break
				}
			}
		}
		for suit := 0; suit < 3; suit++ {
			if suit == player.dingque {
				if cleared {
					allocation[seat][suit] = 0.04
				} else {
					allocation[seat][suit] = 0.80
				}
			} else {
				allocation[seat][suit] = 1 + 0.78*context.suits[seat][suit].retention
			}
		}
	}
	if totalHidden <= 0 {
		return result
	}
	hiddenScale := float64(freeTotal-context.wall) / totalHidden
	for seat := 0; seat < 4; seat++ {
		capacity[seat] *= hiddenScale
	}
	for suit := 0; suit < 3; suit++ {
		allocation[wallRow][suit] = 1
	}
	for iteration := 0; iteration < 6; iteration++ {
		for seat := 0; seat <= wallRow; seat++ {
			total := allocation[seat][0] + allocation[seat][1] + allocation[seat][2]
			if total > 0 {
				for suit := 0; suit < 3; suit++ {
					allocation[seat][suit] *= capacity[seat] / total
				}
			}
		}
		for suit := 0; suit < 3; suit++ {
			total := 0.0
			for seat := 0; seat <= wallRow; seat++ {
				total += allocation[seat][suit]
			}
			if total > 0 {
				for seat := 0; seat <= wallRow; seat++ {
					allocation[seat][suit] *= float64(supply[suit]) / total
				}
			}
		}
	}
	wallAllocation := allocation[wallRow]
	wallMass := wallAllocation[0] + wallAllocation[1] + wallAllocation[2]
	if wallMass <= 0 {
		return result
	}
	for tile := 0; tile < 27; tile++ {
		suit := tile / 9
		prior := stock[tile]
		scale := unseen
		if useFreeStock {
			prior = free[tile]
			scale = freeTotal
		}
		if prior <= 0 {
			continue
		}
		estimate := 0.0
		if free[tile] > 0 && supply[suit] > 0 {
			estimate = float64(free[tile]) / float64(supply[suit]) * (wallAllocation[suit] / wallMass) * float64(scale) / float64(prior)
		}
		result[tile] = 1 + strength*(estimate-1)
	}
	return result
}

func arenaSequenceSupport(stock arenaCounts, tile int) float64 {
	rank := tile % 9
	suitStart := tile - rank
	best := 0
	lower := max(0, rank-2)
	upper := min(6, rank)
	for left := lower; left <= upper; left++ {
		copies := 1
		for member := left; member < left+3; member++ {
			if member != rank {
				copies *= stock[suitStart+member]
			}
		}
		best = max(best, copies)
	}
	return math.Sqrt(float64(best) / 16.0)
}
