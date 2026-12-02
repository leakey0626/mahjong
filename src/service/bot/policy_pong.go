package bot

import (
	"math"
	"math/bits"
)

func (p *policy) pongFollowupEnabled() bool {
	return p.weights[weightPongFollowup] > 0 && p.weights[weightEVClaims] > 0 && p.active > 0 &&
		p.position.wall > 0 &&
		float64(p.position.wall) >= p.weights[weightEVMinWall] &&
		float64(p.position.wall) <= p.weights[weightEVMaxWall] &&
		p.hand.voidSuit >= 0 && p.voidTiles(&p.hand) == 0
}

func (p *policy) pongFollowupStrength() float64 {
	return math.Min(2.0, p.weights[weightPongFollowup])
}

type policyFollowupCandidate struct {
	discard  policyValue
	priority float64
}

func (p *policy) bestPongFollowup(melded *handState, claimedTile int, compared *bool, legalDiscards uint32) policyValue {
	matches := false
	if p.position.task == policyTaskClaim {
		matches = claimedTile >= 0 && p.claimDiscardTile == claimedTile
	} else {
		matches = p.position.task == policyTaskTurn && p.position.afterPong != 0
	}
	if !p.pongFollowupEnabled() || !matches {
		return p.bestDiscard(melded)
	}

	baseline := policyValue{score: policyWorst, distance: 15, discard: -1}
	var discards [27]policyValue
	count := 0
	for tiles := legalDiscards; tiles != 0; tiles &= tiles - 1 {
		tile := bits.TrailingZeros32(tiles)
		if melded.tiles[tile] == 0 {
			continue
		}
		value := p.discard(melded, tile, false, true)
		discards[count] = value
		count++
		if value.score > baseline.score {
			baseline = value
		}
	}
	if baseline.distance > 1 {
		return baseline
	}

	strength := p.pongFollowupStrength()
	tolerance := 0.40 + 0.55*strength
	alternatives := [4]policyFollowupCandidate{}
	for index := range alternatives {
		alternatives[index].discard.discard = -1
	}
	for index := 0; index < count; index++ {
		option := discards[index]
		if option.discard == baseline.discard || option.distance > 1 || option.copies <= 0 ||
			(baseline.copies > 0 && option.distance > baseline.distance) ||
			baseline.score-option.score > tolerance {
			continue
		}
		hand := *melded
		hand.change(option.discard, -1)
		proposal := policyFollowupCandidate{
			discard:  option,
			priority: option.score + 0.65*p.actionRouteValue(&hand, option.distance),
		}
		for slot := 0; slot < 2; slot++ {
			if proposal.priority > alternatives[slot].priority {
				alternatives[slot], proposal = proposal, alternatives[slot]
			}
		}
	}
	if p.weights[weightValueCandidates] > 0 {
		next := p.nextActiveSeat(p.position.seat)
		minimumSelfDraw := 0.0
		if p.weights[weightValueCandidateGuard] > 0 && baseline.distance == 0 {
			reference := *melded
			reference.change(baseline.discard, -1)
			minimumSelfDraw = p.minimumCandidateSelfDraw(&reference, next)
		}
		extra := newPolicyOpportunityChoices()
		for index := 0; index < count; index++ {
			option := discards[index]
			if option.discard == baseline.discard || option.distance > 1 || option.copies <= 0 ||
				(baseline.copies > 0 && option.distance > baseline.distance) ||
				baseline.score-option.score > tolerance+p.weights[weightValueCandidates] ||
				option.discard == alternatives[0].discard.discard ||
				option.discard == alternatives[1].discard.discard {
				continue
			}
			hand := *melded
			hand.change(option.discard, -1)
			extra.consider(index, p.opportunityRanks(&hand, option, next, option.discard, minimumSelfDraw))
		}
		for choice := 0; choice < 2; choice++ {
			index := extra.indices[choice]
			if index >= 0 && (choice == 0 || index != extra.indices[0]) {
				alternatives[2+choice].discard = discards[index]
			}
		}
	}
	hasAlternative := false
	for _, alternative := range alternatives {
		if alternative.discard.discard >= 0 {
			hasAlternative = true
			break
		}
	}
	if !hasAlternative {
		return baseline
	}
	if compared != nil {
		*compared = true
	}

	p.initializeNetWorld()
	net := func(option policyValue) float64 {
		hand := *melded
		hand.change(option.discard, -1)
		plan := policyNetPlan{
			index: -1, next: p.nextActiveSeat(p.position.seat), riskTile: option.discard,
			ordinary: option, hand: hand,
		}
		return p.planNet(&plan)
	}
	best := net(baseline)
	chosen := baseline
	for _, alternative := range alternatives {
		option := alternative.discard
		if option.discard < 0 {
			continue
		}
		adjusted := net(option) - 0.30/strength - 0.65*(baseline.score-option.score)
		if adjusted > best {
			best = adjusted
			chosen = option
		}
	}
	return chosen
}

func (p *policy) comparePongWithPass(chosen int, actions []policyAction, plans []policyNetPlan) int {
	if actions[chosen].kind != policyKindPass && actions[chosen].kind != policyKindPong {
		return chosen
	}
	passIndex := -1
	pongIndex := -1
	for index := range plans {
		switch actions[plans[index].index].kind {
		case policyKindPass:
			if passIndex < 0 {
				passIndex = index
			}
		case policyKindPong:
			if pongIndex < 0 {
				pongIndex = index
			}
		}
	}
	if passIndex < 0 || pongIndex < 0 || plans[pongIndex].ordinary.copies <= 0 {
		return chosen
	}
	strength := p.pongFollowupStrength()
	shape := plans[pongIndex].ordinary.score - plans[passIndex].ordinary.score
	if math.Abs(shape) > 0.65+0.55*strength {
		return chosen
	}
	exposure := 0.0
	if plans[passIndex].hand.exposed == 0 && plans[pongIndex].hand.exposed > 0 {
		exposure = p.weights[weightEVExposureEdge]
	}
	readyRisk := 0.0
	if plans[passIndex].ordinary.distance == 0 && plans[passIndex].ordinary.copies > 0 &&
		plans[pongIndex].ordinary.distance > 0 {
		readyRisk = 1.7
	}
	edge := p.planNet(&plans[pongIndex]) - p.planNet(&plans[passIndex]) - exposure - readyRisk
	margin := p.weights[weightEVEdge] + 0.25/strength
	if chosen == plans[passIndex].index && edge > margin+0.60*math.Max(0, -shape) {
		return plans[pongIndex].index
	}
	if chosen == plans[pongIndex].index && edge < -margin-0.60*math.Max(0, shape) {
		return plans[passIndex].index
	}
	return chosen
}

func (p *policy) actionRouteValue(hand *handState, distance int) float64 {
	if distance < 0 || distance > 2 || p.voidTiles(hand) > 0 {
		return 0
	}
	if distance == 0 {
		valuableCopies := 0.0
		info := p.acceptance(hand, 0, false, false)
		for outs := info.mask; outs != 0; outs &= outs - 1 {
			tile := bits.TrailingZeros32(outs)
			hand.change(tile, 1)
			fan := arenaBaseFan(hand.tiles, hand.meldTiles, hand.melds, hand.exposed)
			hand.change(tile, -1)
			factor := 0.0
			if fan >= 5 {
				factor = 1.0
			} else if fan == 4 {
				factor = 0.50
			}
			valuableCopies += p.drawCopies(tile, 0) * factor
		}
		return 0.66 * math.Log1p(valuableCopies)
	}

	hasRoot := false
	for tile := 0; tile < 27 && !hasRoot; tile++ {
		hasRoot = hand.tiles[tile]+hand.meldTiles[tile] == 4
	}
	triplets := arenaLiveTripletRoutes(hand.tiles, p.available, hand.melds, hand.voidSuit, hand.meldSuitMask)
	potential := arenaTripletPotentials(triplets, p.available, distance, p.position.wall, p.active)
	pairs := 0.0
	if hand.melds == 0 {
		pairs = 0.62 * arenaPairsPotential(hand.tiles, p.available, hand.voidSuit, distance, p.position.wall, p.active)
	}
	suitTable := arenaSuitTable()
	livePureDraws := arenaUnreachable
	for suit := 0; suit < 3; suit++ {
		if suit == hand.voidSuit || hand.meldSuitMask&^(1<<uint(suit)) != 0 {
			continue
		}
		draws := arenaLaneDistance(suitTable[hand.codes[suit]], 4-hand.melds, 1)
		if draws < livePureDraws && draws <= distance+3 &&
			(draws == 0 || arenaPureOuts(hand.tiles, p.available, suit, hand.codes[suit], 4-hand.melds, draws) != 0) {
			livePureDraws = draws
		}
	}
	pureValue := [4]float64{1.0, 0.53, 0.16, 0}
	gap := arenaClampInt(livePureDraws-1-distance, 0, 3)
	time := 1.0
	if gap != 0 {
		time = arenaClamp(float64(p.position.wall)/38.0, 0.25, 1.0)
	}
	pureWeight := 0.20
	if hand.melds == 0 || hasRoot {
		pureWeight = 0.46
	}
	pure := pureWeight * pureValue[gap] * time
	allWeight := 0.24
	if hasRoot {
		allWeight = 0.56
	}
	return math.Max(math.Max(pairs, pure), math.Max(0.61*potential.pure, allWeight*potential.all))
}

func (p *policy) routePongAdjustment(melded *handState, after policyValue) float64 {
	if p.weights[weightRouteActions] <= 0 || after.discard < 0 || p.position.wall <= 8 {
		return 0
	}
	hold := p.hand
	declared := *melded
	declared.change(after.discard, -1)
	distance := hold.distance()
	gain := p.actionRouteValue(&declared, after.distance) - p.actionRouteValue(&hold, distance)
	adjusted := gain
	if gain < 0 && after.distance < distance && after.copies > 0 {
		adjusted = math.Min(0, gain+0.27)
	}
	time := arenaClamp(float64(p.position.wall-8)/18.0, 0.0, 1.0)
	return p.weights[weightRouteActions] * time * arenaClamp(adjusted, -0.80, 0.65)
}

func (p *policy) earlyPongBonus(melded *handState, tile int, after policyValue) float64 {
	phase := arenaClamp(float64(p.position.wall-32)/16.0, 0.0, 1.0)
	if phase == 0 || (p.weights[weightEarlyPongTempo] == 0 && p.weights[weightEarlyPongKong] == 0) ||
		p.position.claimFrom < 0 || p.hand.tiles[tile] != 2 || after.copies <= 0 {
		return 0
	}
	before := p.hand.distance()
	if before <= 0 || after.distance > before {
		return 0
	}
	if p.hand.melds == 0 && (p.weights[weightEarlyPongClosedGuard] >= 2 ||
		(p.weights[weightEarlyPongClosedGuard] > 0 && after.distance == before)) {
		return 0
	}
	if p.weights[weightEarlyPongFanGate] > 0 {
		hand := *melded
		hand.change(after.discard, -1)
		var potential float64
		if after.distance == 0 {
			potential = arenaClamp((p.acceptance(&hand, 0, true, false).fan-1)/3.0, 0.0, 1.0)
		} else {
			potential = p.purity(&hand, after.distance)
			routes := arenaLiveTripletRoutes(hand.tiles, p.available, hand.melds, hand.voidSuit, hand.meldSuitMask)
			if routes.all.draws <= after.distance+1 {
				tripletPotential := 0.60
				if routes.pure.draws <= after.distance+1 {
					tripletPotential = 1.0
				}
				potential = math.Max(potential, tripletPotential)
			}
		}
		if potential < p.weights[weightEarlyPongFanGate] {
			return 0
		}
	}

	skipped := 0
	for seat := p.nextActiveSeat(p.position.claimFrom); seat != p.position.seat && skipped < p.active; seat = p.nextActiveSeat(seat) {
		skipped++
	}
	bonus := p.weights[weightEarlyPongTempo] * float64(skipped)
	if p.available[tile] > p.threat.exchangeRetained[tile] {
		ownDraws := float64(p.position.wall) / float64(p.active+1)
		drawChance := ownDraws * p.drawBias[tile] /
			math.Max(float64(p.position.wall), float64(p.unseen))
		payments := math.Log1p(0.6 * float64(p.active))
		bonus += p.weights[weightEarlyPongKong] * drawChance *
			(p.weights[weightFan] + p.weights[weightKongValue]*payments)
	}
	return phase * bonus
}
