package bot

import "math"

type defenseDiscard struct {
	tile int
	turn int
}

type defenseOpponent struct {
	won               bool
	dingque           int
	meldTiles         []int
	discards          []defenseDiscard
	kongs             int
	concealedKongs    int
	knownSingleton    int
	knownWaitPoints   float64
	knownSingletonSet bool
}

type defenseContext struct {
	visible           arenaCounts
	exchangeRetained  arenaCounts
	exchangeRecipient int
	seat              int
	wall              int
	turn              int
	opponents         [4]defenseOpponent
}

type defenseRiskValue struct {
	probability float64
	points      float64
}

func defenseProgress(ctx *defenseContext) float64 {
	return (55.0 - arenaClamp(float64(ctx.wall), 0, 55)) / 55.0
}

func defenseReady(ctx *defenseContext, seat int) float64 {
	opponent := &ctx.opponents[seat]
	if seat == ctx.seat || opponent.won || opponent.dingque < 0 {
		return 0
	}
	if opponent.knownSingletonSet {
		if opponent.knownWaitPoints > 0 {
			return 1
		}
		return 0
	}
	nonDingque := 0
	for _, discard := range opponent.discards {
		if discard.tile/9 != opponent.dingque {
			nonDingque++
		}
	}
	stage := defenseProgress(ctx)
	if nonDingque == 0 && len(opponent.meldTiles) == 0 {
		cleared := len(opponent.discards)
		return arenaClamp((0.015*float64(cleared)+0.11*float64(max(0, cleared-4)))*stage, 0.0, 0.45)
	}
	melds := float64(len(opponent.meldTiles))
	return math.Min(0.94, (0.14+0.45*stage+0.024*float64(min(nonDingque, 6)))*(1+0.27*melds))
}

func defenseRiskOf(ctx *defenseContext, seat, tile int) defenseRiskValue {
	opponent := &ctx.opponents[seat]
	suit := tile / 9
	if seat == ctx.seat || opponent.won || opponent.dingque < 0 || suit == opponent.dingque {
		return defenseRiskValue{}
	}
	if opponent.knownSingletonSet {
		if tile == opponent.knownSingleton && opponent.knownWaitPoints > 0 {
			return defenseRiskValue{probability: 1, points: opponent.knownWaitPoints}
		}
		return defenseRiskValue{}
	}

	rank := tile % 9
	melds := len(opponent.meldTiles)
	remaining := func(target int) int {
		retained := 0
		if seat != ctx.exchangeRecipient {
			retained = ctx.exchangeRetained[target]
		}
		return arenaClampInt(4-ctx.visible[target]-retained, 0, 4)
	}
	same := remaining(tile)
	var latestSuitDiscard [9]int
	for index := range latestSuitDiscard {
		latestSuitDiscard[index] = -100
	}
	sameSuit := 0
	otherSuit := 0
	lastTurn := -100
	for _, discard := range opponent.discards {
		if discard.turn > lastTurn {
			lastTurn = discard.turn
		}
		if discard.tile/9 == suit {
			sameSuit++
			if discard.turn > latestSuitDiscard[discard.tile%9] {
				latestSuitDiscard[discard.tile%9] = discard.turn
			}
		} else if discard.tile/9 != opponent.dingque {
			otherSuit++
		}
	}

	sequenceMass := 0.0
	addSequence := func(left, right, alternative int) {
		if left < 0 || right > 8 {
			return
		}
		weight := 0.72
		if alternative >= 0 && alternative <= 8 {
			if latestSuitDiscard[alternative] < 0 {
				weight = 1.0
			} else {
				weight = 0.43
			}
		}
		sequenceMass += weight * float64(remaining(9*suit+left)) * float64(remaining(9*suit+right)) / 16.0
	}
	if melds < 4 {
		addSequence(rank-2, rank-1, rank-3)
		addSequence(rank-1, rank+1, -1)
		addSequence(rank+1, rank+2, rank+3)
	}
	if same == 0 && sequenceMass == 0 {
		return defenseRiskValue{}
	}

	stage := defenseProgress(ctx)
	var probability float64
	if sameSuit+otherSuit == 0 && melds == 0 {
		cleared := len(opponent.discards)
		probability = 0.0005 + 0.0045*float64(max(0, cleared-3))*stage
	} else {
		base := 0.016 + 0.036*stage
		shape := 0.68*float64(same)/4.0 + 0.18*float64(same)*float64(max(0, same-1))/12.0 + sequenceMass
		shapeFactor := math.Min(1.18, 0.4+0.59*math.Sqrt(shape))
		middle := 0.78 + 0.07*float64(min(rank, 8-rank))
		activity := 0.63 + 0.15*float64(min(otherSuit, 5)) + 0.085*float64(min(sameSuit, 4))
		probability = base * middle * activity * shapeFactor * (1 + 0.44*float64(melds))
	}

	if latestSuitDiscard[rank] >= 0 {
		age := max(0, ctx.turn-latestSuitDiscard[rank])
		probability *= math.Min(0.30, 0.055+0.009*float64(age))
	}
	for fromSeat := 0; fromSeat < 4; fromSeat++ {
		if fromSeat == seat {
			continue
		}
		discards := ctx.opponents[fromSeat].discards
		passed := false
		for index := len(discards) - 1; index >= 0; index-- {
			discard := discards[index]
			if discard.tile == tile && discard.turn > lastTurn && ctx.turn-discard.turn <= 4 {
				passed = true
				break
			}
		}
		if passed {
			probability *= 0.31
			break
		}
	}

	matchingMelds := 0
	for _, meldTile := range opponent.meldTiles {
		if meldTile/9 == suit {
			matchingMelds++
		}
	}
	flushChance := 0.0
	if matchingMelds == melds {
		flushChance = arenaClamp(0.09+0.13*float64(max(0, otherSuit-1))-
			0.035*float64(sameSuit)+0.075*float64(matchingMelds), 0.02, 0.85)
	}
	closed := melds == opponent.concealedKongs
	rootMultiplier := math.Ldexp(1.0, min(3, opponent.kongs))
	ordinary := 1.15 + 0.14*float64(melds)
	if closed {
		ordinary = 2.0
	}
	points := math.Min(32.0, ordinary*(1+3*flushChance)*rootMultiplier)
	return defenseRiskValue{probability: arenaClamp(probability, 0.0, 0.27), points: points}
}

func defenseDanger(ctx *defenseContext, tile int) float64 {
	total := 0.0
	for seat := 0; seat < 4; seat++ {
		estimate := defenseRiskOf(ctx, seat, tile)
		total += estimate.probability * estimate.points
	}
	return total
}
