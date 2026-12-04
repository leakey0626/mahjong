package discardroutepreservation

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

type defenseSuitRead struct {
	retention float64
	flush     float64
}

type defenseContext struct {
	visible           arenaCounts
	exchangeRetained  arenaCounts
	exchangeRecipient int
	seat              int
	wall              int
	turn              int
	opponents         [4]defenseOpponent
	suits             [4][3]defenseSuitRead
	tripletChance     [4]float64
	readStrength      float64
}

type defenseRiskValue struct {
	probability float64
	points      float64
}

func defenseProgress(ctx *defenseContext) float64 {
	return (55.0 - arenaClamp(float64(ctx.wall), 0, 55)) / 55.0
}

func defenseInferSuits(ctx *defenseContext) {
	ctx.suits = [4][3]defenseSuitRead{}
	ctx.tripletChance = [4]float64{}
	var voidCounts [3]int
	for seat := 0; seat < 4; seat++ {
		player := &ctx.opponents[seat]
		if !player.won && player.dingque >= 0 {
			voidCounts[player.dingque]++
		}
	}
	tripletPrior := [5]float64{0, 0.04, 0.14, 0.36, 1.0}
	for seat := 0; seat < 4; seat++ {
		player := &ctx.opponents[seat]
		if seat == ctx.seat || player.won || player.dingque < 0 {
			continue
		}
		var melds [3]int
		var discards [3]int
		var recent [3]int
		recentDiscards := 0
		for index := len(player.discards) - 1; index >= 0; index-- {
			suit := player.discards[index].tile / 9
			if suit == player.dingque {
				continue
			}
			discards[suit]++
			if recentDiscards < 4 {
				recent[suit]++
				recentDiscards++
			}
		}
		for _, tile := range player.meldTiles {
			if tile >= 0 {
				melds[tile/9]++
			}
		}
		meldCount := len(player.meldTiles)
		ctx.tripletChance[seat] = tripletPrior[meldCount]
		for suit := 0; suit < 3; suit++ {
			if suit == player.dingque {
				continue
			}
			other := 3 - suit - player.dingque
			suitDiscards := discards[suit]
			otherDiscards := discards[other]
			river := float64(otherDiscards-suitDiscards) / (3.0 + float64(suitDiscards) + float64(otherDiscards))
			recentRiver := float64(recent[other]-recent[suit]) / (2.0 + float64(recentDiscards))
			meldBias := float64(melds[suit]-melds[other]) / (2.0 + float64(meldCount))
			demand := 0.48*river + 0.20*recentRiver + 0.56*meldBias
			supply := math.Min(1, 0.5*float64(voidCounts[suit]))
			read := &ctx.suits[seat][suit]
			read.retention = arenaClamp(demand+0.20*supply*max(0, demand), -0.6, 1.0)
			if melds[suit] != meldCount {
				continue
			}
			unseenSuit := 0
			for tile := 9 * suit; tile < 9*(suit+1); tile++ {
				heldElsewhere := 0
				if seat != ctx.exchangeRecipient {
					heldElsewhere = ctx.exchangeRetained[tile]
				}
				unseenSuit += max(0, 4-ctx.visible[tile]-heldElsewhere)
			}
			if unseenSuit < 13-3*meldCount {
				continue
			}
			evidence := math.Min(1, 0.25*float64(max(0, otherDiscards+meldCount-1)))
			push := 0.04 + 0.115*float64(meldCount) + 0.11*float64(max(0, otherDiscards-1)) +
				0.18*supply*evidence + 0.13*max(0, read.retention)
			discardsAgainst := 1 + 0.18*float64(suitDiscards) + 0.32*float64(recent[suit])
			read.flush = math.Min(0.90, push/discardsAgainst)
		}
	}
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
	return defenseRiskCapped(ctx, seat, tile, 32.0)
}

func defenseRiskCapped(ctx *defenseContext, seat, tile int, pointCap float64) defenseRiskValue {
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
	tripletFactor := 1.0
	if ctx.readStrength > 0 {
		read := ctx.suits[seat][suit]
		strength := math.Min(1.0, ctx.readStrength)
		probability *= 1 + strength*(0.30*read.retention+0.12*read.flush)
		flushChance += strength * (read.flush - flushChance)
		tripletFactor += strength * 0.38 * ctx.tripletChance[seat]
	}
	closed := melds == opponent.concealedKongs
	rootMultiplier := math.Ldexp(1.0, min(3, opponent.kongs))
	ordinary := 1.15 + 0.14*float64(melds)
	if closed {
		ordinary = 2.0
	}
	points := math.Min(pointCap, ordinary*(1+3*flushChance)*rootMultiplier*tripletFactor)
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
