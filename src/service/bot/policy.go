package bot

import (
	"math"
	"math/bits"
	"sort"
)

type policy struct {
	position            *policyPosition
	weights             *weightSet
	hand                handState
	available           arenaCounts
	drawBias            [27]float64
	threat              defenseContext
	claimDiscardTile    int
	active              int
	unseen              int
	releaseRates        [27]float64
	releaseBySeat       [4][27]float64
	netSeats            [4]readyRaceSeat
	netDanger           [27]float64
	opponents           uint32
	forecastTax         float64
	unresolvedCharge    float64
	futureMissCost      float64
	settlementCache     [4]float64
	settlementCacheRead float64
	releaseReady        bool
	randomState         uint32
	deck                [108]int
	deckSize            int
}

func newPolicy(position *policyPosition, events []policyEvent, weights *weightSet) *policy {
	p := &policy{position: position, weights: weights, randomState: 123456789, claimDiscardTile: -1, settlementCacheRead: -1}
	for seat := 0; seat < 4; seat++ {
		p.netSeats[seat] = readyRaceSeat{discardLoss: -1, selfDrawChance: -1, selfDrawTax: -1}
	}
	p.hand.tiles = position.hand
	p.hand.codes = arenaEncode(p.hand.tiles)
	current := position.players[position.seat]
	p.hand.setVoid(current.voidSuit)
	p.hand.melds = current.meldCount
	for meld := 0; meld < current.meldCount; meld++ {
		tile := current.meldTiles[meld]
		if tile >= 0 {
			if current.meldKinds[meld] == int(policyKindPong) {
				p.hand.meldTiles[tile] = 3
			} else {
				p.hand.meldTiles[tile] = 4
			}
			p.hand.meldSuitMask |= 1 << uint(tile/9)
		}
		if current.meldKinds[meld] != int(policyKindConcealedKong) {
			p.hand.exposed++
		}
	}

	p.threat.seat = position.seat
	p.threat.wall = position.wall
	p.threat.turn = position.turn
	p.threat.exchangeRecipient = -1
	if position.exchangeOffset > 0 {
		p.threat.exchangeRecipient = (position.seat + position.exchangeOffset) % 4
		p.threat.exchangeRetained = position.exchangeRetained
	}
	for tile := 0; tile < 27; tile++ {
		p.threat.visible[tile] = position.hand[tile] + position.publicTiles[tile]
		p.available[tile] = max(0, 4-p.threat.visible[tile])
		p.unseen += p.drawStock(tile)
	}
	for seat := 0; seat < 4; seat++ {
		if seat == position.seat {
			continue
		}
		opponent := &p.threat.opponents[seat]
		player := position.players[seat]
		opponent.won = player.won != 0
		opponent.dingque = player.voidSuit
		if player.won == 0 {
			p.active++
		}
		for meld := 0; meld < player.meldCount; meld++ {
			opponent.meldTiles = append(opponent.meldTiles, player.meldTiles[meld])
			if player.meldKinds[meld] != int(policyKindPong) {
				opponent.kongs++
			}
			if player.meldKinds[meld] == int(policyKindConcealedKong) {
				opponent.concealedKongs++
			}
		}
		p.markKnownSingleton(seat, &player, opponent)
	}
	for _, event := range events {
		opponent := &p.threat.opponents[event.seat]
		opponent.discards = append(opponent.discards, defenseDiscard{tile: event.tile, turn: event.turn})
	}
	if position.task == policyTaskClaim && len(events) > 0 {
		last := events[len(events)-1]
		if last.turn >= 0 && last.turn == position.turn && last.seat == position.claimFrom {
			p.claimDiscardTile = last.tile
		}
	}
	for tile := 0; tile < 27; tile++ {
		p.drawBias[tile] = 1
	}
	if p.weights[weightReadThreat] > 0 || p.weights[weightReadWall] > 0 || p.weights[weightReadRelease] > 0 {
		p.threat.readStrength = p.weights[weightReadThreat]
		p.threat.opponents[position.seat].dingque = current.voidSuit
		defenseInferSuits(&p.threat)
		if p.weights[weightReadWall] > 0 {
			var concealed [4]int
			for seat := 0; seat < 4; seat++ {
				concealed[seat] = position.players[seat].concealedCount
			}
			p.drawBias = arenaWallBias(&p.threat, p.available, concealed, p.weights[weightReadWall],
				p.weights[weightReadStock] > 0)
		}
	}
	return p
}

func (p *policy) drawStock(tile int) int {
	retained := 0
	if p.weights[weightReadStock] > 0 {
		retained = p.threat.exchangeRetained[tile]
	}
	return max(0, p.available[tile]-retained)
}

func (p *policy) drawCopies(tile, used int) float64 {
	return float64(max(0, p.drawStock(tile)-used)) * p.drawBias[tile]
}

func (p *policy) observedDrawMass(tile, count int) float64 {
	if tile < 0 {
		return 0
	}
	removed := count
	if p.weights[weightReadStock] > 0 {
		removed = min(count, p.drawStock(tile))
	}
	return float64(removed) * p.drawBias[tile]
}

func (p *policy) upgradeReleaseFraction(seat, tile, used int) float64 {
	excludeRetained := seat != p.threat.exchangeRecipient &&
		(p.weights[weightReadStock] > 0 || p.weights[weightReadRelease] > 0 || p.weights[weightSelfDrawRead] > 0)
	knownElsewhere := 0
	if excludeRetained {
		knownElsewhere = p.threat.exchangeRetained[tile]
	}
	possible := p.available[tile] - knownElsewhere
	if possible > 0 {
		return float64(max(0, possible-used)) / float64(possible)
	}
	return 0
}

func (p *policy) intrinsicThreat(seat int) float64 {
	flush := 0.0
	for _, suit := range p.threat.suits[seat] {
		flush = max(flush, suit.flush)
	}
	return 0.65*max(0, flush-0.30) +
		0.12*float64(min(3, p.threat.opponents[seat].kongs)) +
		0.16*p.threat.tripletChance[seat]
}

func (p *policy) threatPremium(seat int) float64 {
	return p.threat.readStrength * p.intrinsicThreat(seat)
}

func (p *policy) markKnownSingleton(seat int, player *policyPlayer, opponent *defenseOpponent) {
	if seat != p.threat.exchangeRecipient || player.won != 0 || player.meldCount != 4 ||
		player.concealedCount != 1 || opponent.dingque < 0 {
		return
	}
	singleton := -1
	for tile := 0; tile < 27; tile++ {
		if p.threat.exchangeRetained[tile] == 1 {
			singleton = tile
			break
		}
	}
	if singleton < 0 {
		return
	}
	opponent.knownSingleton = singleton
	opponent.knownSingletonSet = true
	var meldTiles arenaCounts
	for meld := 0; meld < player.meldCount; meld++ {
		tile := player.meldTiles[meld]
		if tile < 0 {
			continue
		}
		if player.meldKinds[meld] == int(policyKindPong) {
			meldTiles[tile] = 3
		} else {
			meldTiles[tile] = 4
		}
	}
	if singleton/9 == opponent.dingque || meldTiles[singleton] != 0 {
		return
	}
	var concealed arenaCounts
	concealed[singleton] = 2
	exposed := player.meldCount - opponent.concealedKongs
	opponent.knownWaitPoints = arenaEstimatedMultiplier(arenaBaseFan(concealed, meldTiles, player.meldCount, exposed))
}

func (p *policy) decide(actions []policyAction) int {
	if p.position.task == policyTaskExchange {
		return p.exchange(actions)
	}
	if p.position.task == policyTaskDingque {
		best := 0
		score := policyWorst
		for index := 0; index < len(actions); index++ {
			candidate := p.hand
			candidate.setVoid(actions[index].a)
			value := p.opening(&candidate, &p.available) + 0.09*math.Log1p(p.acceptance(&candidate, -2, false, false).copies)
			if value > score {
				score = value
				best = index
			}
		}
		return best
	}

	for index := 0; index < len(actions); index++ {
		if actions[index].kind != policyKindHu {
			continue
		}
		if p.position.task == policyTaskTurn {
			return p.chooseSelfDraw(actions, index)
		}
		if p.position.task != policyTaskClaim || p.position.specialClaim != 0 || p.takeWin(actions[index]) {
			return index
		}
		for other := 0; other < len(actions); other++ {
			if actions[other].kind == policyKindPass {
				return other
			}
		}
		return index
	}

	if p.position.task == policyTaskTurn && p.position.afterPong != 0 && p.pongFollowupEnabled() &&
		allDiscardActions(actions) {
		legalDiscards := uint32(0)
		for index := 0; index < len(actions); index++ {
			legalDiscards |= 1 << uint(actions[index].a)
		}
		compared := false
		p.threat.turn--
		followup := p.bestPongFollowup(&p.hand, -1, &compared, legalDiscards)
		p.threat.turn++
		if compared {
			for index := 0; index < len(actions); index++ {
				if actions[index].a == followup.discard {
					return index
				}
			}
		}
	}

	best := 0
	score := policyWorst
	forecast := p.position.wall > 0 &&
		float64(p.position.wall) >= p.weights[weightEVMinWall] &&
		float64(p.position.wall) <= p.weights[weightEVMaxWall] &&
		((p.position.task == policyTaskTurn && p.weights[weightEVOwn] > 0) ||
			(p.position.task == policyTaskClaim && p.weights[weightEVClaims] > 0))
	lookForRoutes := p.weights[weightRouteLookahead] > 0 && p.position.task == policyTaskTurn &&
		p.position.wall >= 22 && p.active > 0 && p.voidTiles(&p.hand) == 0
	protectReady := p.position.task == policyTaskTurn && p.position.afterKong == 0 && p.active == 3 &&
		p.weights[weightTripletFollow] > 0 && p.hand.distance() <= 0 && p.hasSafeLiveDiscard(actions)
	var plans []policyNetPlan
	pongFollowupCompared := false
	for index := 0; index < len(actions); index++ {
		action := actions[index]
		candidate := p.hand
		value := policyWorst
		switch action.kind {
		case policyKindDiscard:
			ordinary := p.discard(&candidate, action.a, protectReady, false)
			value = ordinary.score
			if (forecast && ordinary.distance <= 1) || (lookForRoutes && ordinary.distance <= 2) {
				candidate.change(action.a, -1)
				plans = append(plans, policyNetPlan{
					index: index, next: p.nextActiveSeat(p.position.seat), riskTile: action.a,
					ordinary: ordinary, hand: candidate,
				})
			}
		case policyKindPass:
			ordinary := p.evaluate(&candidate, false, false)
			value = ordinary.score
			if forecast && ordinary.distance <= 1 && p.position.claimFrom >= 0 {
				plans = append(plans, policyNetPlan{
					index: index, next: p.nextActiveSeat(p.position.claimFrom), riskTile: -1,
					ordinary: ordinary, hand: candidate,
				})
			}
		case policyKindPong:
			candidate.declare(action.a, policyKindPong)
			ordinary := p.bestPongFollowup(&candidate, action.a, &pongFollowupCompared, uint32(1<<27)-1)
			ordinary.score += p.weights[weightPongValue]
			if p.nextActiveSeat(p.position.claimFrom) == p.position.seat {
				ordinary.score -= 0.12
			}
			ordinary.score += p.earlyPongBonus(&candidate, action.a, ordinary)
			ordinary.score += p.routePongAdjustment(&candidate, ordinary)
			value = ordinary.score
			if forecast && ordinary.distance <= 1 && ordinary.discard >= 0 {
				candidate.change(ordinary.discard, -1)
				plans = append(plans, policyNetPlan{
					index: index, next: p.nextActiveSeat(p.position.seat), riskTile: ordinary.discard,
					ordinary: ordinary, hand: candidate,
				})
			}
		case policyKindExposedKong, policyKindConcealedKong, policyKindAddedKong:
			candidate.declare(action.a, action.kind)
			value = p.kong(&candidate, action)
		}
		if value > score {
			score = value
			best = index
		}
	}
	if p.weights[weightTerminalPoints] > 0 && p.position.task == policyTaskTurn && p.position.wall == 0 &&
		allDiscardActions(actions) {
		return p.terminalDiscard(actions, best)
	}
	ordinary := best
	if forecast && len(plans) > 1 {
		ordinary = p.pickNetPlan(best, plans)
	}
	routed := ordinary
	if pongFollowupCompared {
		routed = p.comparePongWithPass(ordinary, actions, plans)
	} else if lookForRoutes {
		routed = p.pickRoutePlan(ordinary, plans)
	}
	if p.weights[weightKongReceipts] > 0 {
		return p.pickKongReceipts(routed, actions)
	}
	return routed
}

func allDiscardActions(actions []policyAction) bool {
	for _, action := range actions {
		if action.kind != policyKindDiscard {
			return false
		}
	}
	return true
}

func (p *policy) hasSafeLiveDiscard(actions []policyAction) bool {
	waitSuit := p.threat.opponents[(p.position.seat+1)%4].dingque
	if waitSuit < 0 {
		return false
	}
	for seat := 0; seat < 4; seat++ {
		if seat == p.position.seat {
			continue
		}
		opponent := &p.threat.opponents[seat]
		cleared := len(opponent.meldTiles) > 0
		if !cleared {
			for _, discard := range opponent.discards {
				if discard.tile/9 != waitSuit {
					cleared = true
					break
				}
			}
		}
		if opponent.dingque != waitSuit || !cleared {
			return false
		}
	}
	for _, action := range actions {
		if action.kind != policyKindDiscard {
			continue
		}
		hand := p.hand
		hand.change(action.a, -1)
		if p.voidTiles(&hand) > 0 || hand.distance() != 0 || defenseDanger(&p.threat, action.a) > 0 {
			continue
		}
		info := p.acceptance(&hand, 0, false, false)
		wallCopies := 0
		for waits := info.mask; waits != 0; waits &= waits - 1 {
			tile := bits.TrailingZeros32(waits)
			if tile/9 == waitSuit {
				wallCopies += p.drawStock(tile)
			}
		}
		if wallCopies >= 2 {
			return true
		}
	}
	return false
}

func (p *policy) initializeNetWorld() {
	if p.opponents != 0 {
		return
	}
	p.offeredDiscardRate(0, 0)
	for seat := 0; seat < 4; seat++ {
		if seat == p.position.seat || p.position.players[seat].won != 0 {
			continue
		}
		p.opponents |= 1 << uint(seat)
		p.netSeats[seat].ready = defenseReady(&p.threat, seat)
		p.netSeats[seat].settlementPoints = -1
		if p.weights[weightSettlementModel] > 0 {
			p.netSeats[seat].settlementPoints = p.seatSettlement(seat)
		}
		drawChance := 0.009 + 0.082*p.netSeats[seat].ready
		drawTax := (3.4 + 3.3*p.netSeats[seat].ready) * (1 + p.threatPremium(seat))
		if p.weights[weightEVModel] <= 0 {
			p.netSeats[seat].selfDrawChance = drawChance
		}
		if p.weights[weightEVModel] <= 0 || p.threat.readStrength > 0 {
			p.netSeats[seat].selfDrawTax = drawTax
		}
		p.forecastTax += drawChance * drawTax
		unresolved := 2.25
		if p.weights[weightSettlementModel] > 0 {
			unresolved = p.netSeats[seat].settlementPoints
		}
		p.unresolvedCharge += p.netSeats[seat].ready * unresolved
		missed := 0.0
		for tile := 0; tile < 27; tile++ {
			risk := defenseRiskOf(&p.threat, seat, tile)
			points := risk.probability * risk.points
			p.netDanger[tile] += points
			missed += p.drawCopies(tile, 0) * points
		}
		p.netSeats[seat].discardLoss = 0.56 * missed / float64(max(p.unseen, 1))
		if p.weights[weightEVModel] > 0 {
			p.netSeats[seat].discardLoss *= p.weights[weightEVRisk]
		}
		p.futureMissCost += p.netSeats[seat].discardLoss
	}
}

func (p *policy) readyContext(hand *handState, next, wall, observedTile, precedingTile int,
	majorWin *float64, ronPolicy *readyRonPolicy, upgrade *policyUpgradeRoute, liveUpgrade *bool) readyRaceContext {
	result := readyRaceContext{
		self:      p.position.seat,
		next:      next,
		wall:      wall,
		opponents: p.opponents,
		seats:     p.netSeats,
		wallReady: false,
	}
	drawPoints := 0.0
	majorRate := 0.0
	var ronPoints [4]float64
	observedMass := p.observedDrawMass(observedTile, 1) + p.observedDrawMass(precedingTile, 1)
	if observedTile == precedingTile {
		observedMass = p.observedDrawMass(observedTile, 2)
	}
	remainingUnseen := math.Max(1.0, float64(p.unseen)-observedMass)
	if ronPolicy != nil {
		ronPolicy.unseen = remainingUnseen
		ronPolicy.aggressiveness = p.weights[weightWinEV] * p.weights[weightWaitReceipts]
		ronPolicy.routeActions = p.weights[weightRouteActions]
		ronPolicy.allowAfterPass = p.weights[weightAllowRonAfterPass] > 0
		result.ronPolicy = ronPolicy
	}
	for tile := 0; tile < 27; tile++ {
		if tile/9 == hand.voidSuit || hand.tiles[tile]+hand.meldTiles[tile] >= 4 ||
			(upgrade != nil && !upgrade.accepts(tile)) {
			continue
		}
		hand.change(tile, 1)
		if hand.distance() < 0 && (upgrade == nil || upgrade.complete(hand)) {
			fan := arenaBaseFan(hand.tiles, hand.meldTiles, hand.melds, hand.exposed)
			used := arenaIntOf(tile == observedTile) + arenaIntOf(tile == precedingTile)
			remaining := p.available[tile] - used
			if upgrade != nil && (remaining <= 0 || (upgrade.pattern != upgradePatternReady && fan < 3)) {
				hand.change(tile, -1)
				continue
			}
			multiplier := arenaEstimatedMultiplier(fan)
			result.wallReady = true
			result.settlement = max(result.settlement, multiplier)
			if remaining > 0 {
				copies := p.drawCopies(tile, used)
				draw := copies / remainingUnseen
				result.drawChance += draw
				drawPoints += draw * 2 * multiplier
				if majorWin != nil && fan >= 4 {
					majorRate += draw
				}
				liveFraction := float64(remaining) / float64(p.available[tile])
				offeredDrawMass := p.drawBias[tile]
				if p.weights[weightReadStock] > 0 {
					offeredDrawMass = copies / float64(remaining)
				}
				offer := readyRonOffer{points: multiplier, copyWeight: offeredDrawMass}
				for seat := 0; seat < 4; seat++ {
					fraction := liveFraction
					if upgrade != nil {
						fraction = p.upgradeReleaseFraction(seat, tile, used)
					}
					ron := p.releaseBySeat[seat][tile] * fraction
					result.seats[seat].ronChance += ron
					ronPoints[seat] += ron * multiplier
					if majorWin != nil && fan >= 5 {
						majorRate += ron
					}
					if ronPolicy != nil {
						offer.chance[seat] = ron
					}
				}
				if liveUpgrade != nil && fan >= 3 {
					for _, chance := range offer.chance {
						if draw > 0 || chance > 0 {
							*liveUpgrade = true
							break
						}
					}
				}
				if ronPolicy != nil {
					ronPolicy.liveCopies += copies
					if fan >= 3 {
						ronPolicy.upgradeCopies[0] += copies
					}
					if fan >= 4 {
						ronPolicy.upgradeCopies[1] += copies
					}
					ronPolicy.offers[ronPolicy.count] = offer
					ronPolicy.count++
				}
			}
		}
		hand.change(tile, -1)
	}
	if result.drawChance > 0 {
		result.drawPoints = drawPoints / result.drawChance
	}
	for seat := 0; seat < 4; seat++ {
		if result.seats[seat].ronChance > 0 {
			result.seats[seat].ronPoints = ronPoints[seat] / result.seats[seat].ronChance
		}
	}
	if majorWin != nil {
		totalRate := result.drawChance
		for _, seat := range result.seats {
			totalRate += seat.ronChance
		}
		turns := float64(wall) / float64(p.active+1)
		if totalRate > 0 {
			*majorWin = majorRate / totalRate * -math.Expm1(-totalRate*turns)
		} else {
			*majorWin = 0
		}
	}
	return result
}

func (p *policy) nextReadyValue(hand *handState, childWall, observedTile int) float64 {
	forcedSuit := -1
	if p.voidTiles(hand) > 0 {
		forcedSuit = hand.voidSuit
	}
	best := policyWorst
	for tile := 0; tile < 27; tile++ {
		if hand.tiles[tile] == 0 || (forcedSuit >= 0 && tile/9 != forcedSuit) {
			continue
		}
		hand.change(tile, -1)
		if hand.distance() == 0 {
			context := p.readyContext(hand, p.nextActiveSeat(p.position.seat), childWall, observedTile, -1, nil, nil, nil, nil)
			var ready float64
			if p.weights[weightEVModel] > 0 && p.active == 1 {
				ready = arenaReadyRace(&context)
			} else {
				ready = arenaReadyQuick(&context)
			}
			after := ready - p.weights[weightEVRisk]*p.netDanger[tile]
			best = max(best, after)
		}
		hand.change(tile, 1)
	}
	return best
}

func (p *policy) advanceNet(hand *handState, next int) float64 {
	info := p.acceptance(hand, 1, false, false)
	actors := p.active + 1
	cycles := float64(p.position.wall) / float64(actors)
	timed := p.weights[weightEVModel] > 0
	beforeDraw := 0
	for actor := next; actor != p.position.seat && beforeDraw < p.active; actor = p.nextActiveSeat(actor) {
		beforeDraw++
	}
	ready := 0.0
	for seat := 0; seat < 4; seat++ {
		ready += p.netSeats[seat].ready
	}
	var checkout float64
	if p.active == 1 {
		checkout = 0.013 + 0.095*ready
	} else {
		checkout = 0.009 + 0.009*ready
	}
	missScale := p.weights[weightEVRisk]
	if timed {
		missScale = 1.0
	}
	forecast := arenaAdvanceRaceInput{
		cycles:                cycles,
		firstDrawDelay:        float64(beforeDraw) / float64(actors),
		missDiscardCost:       p.futureMissCost * missScale,
		opponentTaxPerCircuit: p.forecastTax,
		checkoutProbability:   checkout,
		unresolvedValue:       -p.unresolvedCharge,
	}

	productivePongs := uint32(0)
	potentialPongRate := 0.0
	if p.voidTiles(hand) == 0 && p.active > 0 {
		for tile := 0; tile < 27; tile++ {
			if hand.tiles[tile] < 2 || tile/9 == hand.voidSuit || p.available[tile] == 0 ||
				hand.meldTiles[tile] != 0 || p.releaseRates[tile] <= 0 {
				continue
			}
			meld := *hand
			meld.declare(tile, policyKindPong)
			if meld.distance() == 0 {
				productivePongs |= 1 << uint(tile)
				potentialPongRate += 0.68 * p.releaseRates[tile]
			}
		}
	}

	lag := int(arenaClamp(cycles*0.38, 1.0, 2.6) * float64(actors))
	if timed {
		preliminary := forecast
		preliminary.drawProbability = info.copies / float64(max(p.unseen, 1))
		preliminary.pongProbability = -math.Expm1(-potentialPongRate)
		meanDelay := arenaAdvanceToTenpai(preliminary).meanTenpaiDelay
		lag = arenaClampInt(int(math.Round(1+meanDelay*float64(actors))), 1, p.position.wall)
	}
	childWall := max(0, p.position.wall-lag)

	drawChance := 0.0
	drawPoints := 0.0
	for available := info.mask; available != 0; available &= available - 1 {
		tile := bits.TrailingZeros32(available)
		hand.change(tile, 1)
		best := p.nextReadyValue(hand, childWall, tile)
		hand.change(tile, -1)
		if best > policyWorst {
			chance := p.drawCopies(tile, 0) / float64(max(p.unseen, 1))
			drawChance += chance
			drawPoints += chance * best
		}
	}

	forecast.drawProbability = drawChance
	forecast.drawTenpaiValue = 0
	if drawChance > 0 {
		forecast.drawTenpaiValue = drawPoints / drawChance
	}
	var passValue float64
	if timed {
		passValue = arenaAdvanceToTenpai(forecast).netValue
	} else if drawChance > 0 {
		passValue = drawPoints/drawChance - 0.8
	} else {
		passValue = -p.unresolvedCharge
	}

	pongRate := 0.0
	pongPoints := 0.0
	for ; productivePongs != 0; productivePongs &= productivePongs - 1 {
		tile := bits.TrailingZeros32(productivePongs)
		meld := *hand
		meld.declare(tile, policyKindPong)
		best := p.nextReadyValue(&meld, childWall, tile)
		if best > policyWorst && best >= passValue {
			rate := 0.68 * p.releaseRates[tile]
			pongRate += rate
			pongPoints += rate * best
		}
	}
	forecast.pongProbability = -math.Expm1(-pongRate)
	forecast.pongTenpaiValue = 0
	if pongRate > 0 {
		forecast.pongTenpaiValue = pongPoints / pongRate
	}
	return arenaAdvanceToTenpai(forecast).netValue
}

func (p *policy) planNet(plan *policyNetPlan) float64 {
	var expected float64
	if plan.ordinary.distance != 0 {
		expected = p.advanceNet(&plan.hand, plan.next)
	} else if p.weights[weightWaitReceipts] > 0 {
		var ronPolicy readyRonPolicy
		context := p.readyContext(&plan.hand, plan.next, p.position.wall, -1, -1, nil, &ronPolicy, nil, nil)
		expected = arenaReadyRace(&context)
	} else {
		context := p.readyContext(&plan.hand, plan.next, p.position.wall, -1, -1, nil, nil, nil, nil)
		expected = arenaReadyRace(&context)
	}
	if plan.riskTile >= 0 {
		multiplier := 1.0
		if p.position.afterKong != 0 {
			multiplier = 2.0
		}
		expected -= p.weights[weightEVRisk] * p.netDanger[plan.riskTile] * multiplier
	}
	return expected
}

func (p *policy) minimumCandidateSelfDraw(baseline *handState, next int) float64 {
	context := p.readyContext(baseline, next, p.position.wall, -1, -1, nil, nil, nil, nil)
	return 0.90 * context.drawChance * context.drawPoints
}

func (p *policy) opportunityRanks(hand *handState, option policyValue, next, riskTile int, minimumSelfDraw float64) [2]float64 {
	p.initializeNetWorld()
	risk := 0.0
	if riskTile >= 0 {
		multiplier := 1.0
		if p.position.afterKong != 0 {
			multiplier = 2.0
		}
		risk = p.weights[weightEVRisk] * p.netDanger[riskTile] * multiplier
	}
	if option.distance == 0 {
		highFanWin := 0.0
		context := p.readyContext(hand, next, p.position.wall, -1, -1, &highFanWin, nil, nil, nil)
		if minimumSelfDraw > 0 && context.drawChance*context.drawPoints < minimumSelfDraw {
			return [2]float64{policyWorst, policyWorst}
		}
		return [2]float64{arenaReadyQuick(&context) - risk, 3*highFanWin - 0.05*risk}
	}
	width := math.Log1p(option.copies)
	route := p.actionRouteValue(hand, option.distance)
	return [2]float64{-2 + 0.50*width - risk, route - 0.05*risk}
}

func (p *policy) pickNetPlan(original int, plans []policyNetPlan) int {
	reference := -1
	for index := range plans {
		if plans[index].index == original {
			reference = index
			break
		}
	}
	advance := p.weights[weightEVAdvance] > 0 &&
		(p.weights[weightEVAdvance] < 1.5 || p.position.task == policyTaskClaim)
	if reference < 0 || plans[reference].ordinary.distance > 1 ||
		(plans[reference].ordinary.distance > 0 && !advance) || p.active == 0 {
		return original
	}
	var candidates []int
	extraWait := -1
	for index := range plans {
		plan := &plans[index]
		if plan.index == original || plan.ordinary.distance > 1 ||
			(!advance && plan.ordinary.distance != 0) {
			continue
		}
		shapeGap := plans[reference].ordinary.score - plan.ordinary.score
		if shapeGap <= p.weights[weightEVShape] {
			candidates = append(candidates, index)
		} else if p.weights[weightWaitReceipts] > 0 && p.position.task == policyTaskTurn &&
			plans[reference].ordinary.distance == 0 && plan.ordinary.distance == 0 && plan.ordinary.copies > 0 &&
			shapeGap <= p.weights[weightEVShape]+0.68*min(1.0, p.weights[weightWaitReceipts]) &&
			(extraWait < 0 || plan.ordinary.score > plans[extraWait].ordinary.score) {
			extraWait = index
		}
	}
	sort.SliceStable(candidates, func(left, right int) bool {
		return plans[candidates[left]].ordinary.score > plans[candidates[right]].ordinary.score
	})
	if len(candidates) > 3 {
		candidates = candidates[:3]
	}
	if extraWait >= 0 {
		candidates = append(candidates, extraWait)
	}
	if p.weights[weightValueCandidates] > 0 {
		tolerance := p.weights[weightEVShape] + p.weights[weightValueCandidates]
		guard := p.weights[weightValueCandidateGuard] > 0
		maxDistance := 1
		if guard && plans[reference].ordinary.copies > 0 {
			maxDistance = plans[reference].ordinary.distance
		}
		minimumSelfDraw := 0.0
		if guard && plans[reference].ordinary.distance == 0 {
			minimumSelfDraw = p.minimumCandidateSelfDraw(&plans[reference].hand, plans[reference].next)
		}
		extra := newPolicyOpportunityChoices()
		for index := range plans {
			plan := &plans[index]
			option := plan.ordinary
			if plan.index == original || option.distance > maxDistance ||
				(!advance && option.distance != 0) || option.copies <= 0 ||
				plans[reference].ordinary.score-option.score > tolerance ||
				policyContainsInt(candidates, index) {
				continue
			}
			ranks := p.opportunityRanks(&plan.hand, option, plan.next, plan.riskTile, minimumSelfDraw)
			extra.consider(index, ranks)
		}
		for _, index := range extra.indices {
			if index >= 0 && !policyContainsInt(candidates, index) {
				candidates = append(candidates, index)
			}
		}
	}
	if len(candidates) == 0 {
		return original
	}
	p.initializeNetWorld()
	base := p.planNet(&plans[reference])
	best := 0.0
	result := original
	for _, index := range candidates {
		candidate := &plans[index]
		readyRisk := 0.0
		if plans[reference].ordinary.distance == 0 && plans[reference].ordinary.copies > 0 &&
			candidate.ordinary.distance > 0 {
			readyRisk = 1.7
		}
		exposureRisk := 0.0
		if plans[reference].hand.exposed == 0 && candidate.hand.exposed > 0 {
			exposureRisk = p.weights[weightEVExposureEdge]
		}
		edge := p.planNet(candidate) - base - p.weights[weightEVEdge] - readyRisk - exposureRisk
		if edge > best {
			best = edge
			result = candidate.index
		}
	}
	return result
}

func policyContainsInt(values []int, target int) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func (p *policy) takeWin(offer policyAction) bool {
	if p.weights[weightWinEV] <= 0 || p.position.wall < 12 || p.active < 2 || offer.multiplier > 4 ||
		offer.multiplier <= 0 || p.position.claimFrom < 0 || p.hand.distance() != 0 {
		return true
	}
	if p.weights[weightWaitReceipts] > 0 {
		p.initializeNetWorld()
		var ronPolicy readyRonPolicy
		next := p.nextActiveSeat(p.position.claimFrom)
		context := p.readyContext(&p.hand, next, p.position.wall, -1, -1, nil, &ronPolicy, nil, nil)
		if ronPolicy.liveCopies < 2 {
			return true
		}
		actors := p.opponents | 1<<uint(p.position.seat)
		readyThreat := 0.0
		costlyThreat := 0.0
		postureThreat := 0.0
		for seats := p.opponents; seats != 0; seats &= seats - 1 {
			seat := bits.TrailingZeros32(seats)
			readyThreat += p.netSeats[seat].ready
			costlyThreat += p.netSeats[seat].ready * p.threatPremium(seat)
			postureThreat += p.netSeats[seat].ready * p.intrinsicThreat(seat)
		}
		threatMargin := (p.weights[weightPassThreatMargin]*costlyThreat +
			p.weights[weightThreatPosture]*postureThreat) / float64(max(1, p.active))
		context.ronLocked = !ronPolicy.allowAfterPass
		beforeDraw := readyBeforeOwnDraw(actors, next, p.position.seat)
		return readyTakeRon(&ronPolicy, float64(offer.multiplier), p.position.wall, p.active, beforeDraw,
			readyThreat, arenaReadyRace(&context), 0, threatMargin)
	}
	var waits [27]arenaWinWait
	count := 0
	upgradeCopies := 0.0
	upgradeFan := 5.0
	if offer.multiplier <= 2 {
		upgradeFan = 4
	}
	info := p.acceptance(&p.hand, 0, false, false)
	for tiles := info.mask; tiles != 0; tiles &= tiles - 1 {
		tile := bits.TrailingZeros32(tiles)
		p.hand.change(tile, 1)
		fan := arenaBaseFan(p.hand.tiles, p.hand.meldTiles, p.hand.melds, p.hand.exposed)
		p.hand.change(tile, -1)
		if p.weights[weightRouteActions] > 0 && float64(fan)+1 >= upgradeFan {
			upgradeCopies += p.drawCopies(tile, 0)
		}
		releaseWeight := p.waitWeight(tile)
		ronOffer := -1.0
		if p.weights[weightReadStock] > 0 {
			ronOffer = 0.58 * p.offeredDiscardRate(tile, 0) / float64(p.active)
		} else if p.weights[weightReadWall] > 0 || p.weights[weightReadRelease] > 0 {
			ronOffer = 0.58 * float64(p.available[tile]) *
				arenaClamp(releaseWeight, 0.4, 1.9) / float64(max(p.unseen, 1))
			if p.weights[weightReadRelease] > 0 {
				estimatedOffer := 0.58 * p.offeredDiscardRate(tile, 0) / float64(p.active)
				ronOffer += 0.5 * p.weights[weightReadRelease] * (estimatedOffer - ronOffer)
			}
		}
		waits[count] = arenaWinWait{
			copies:        p.drawCopies(tile, 0),
			ronMultiplier: arenaEstimatedMultiplier(fan),
			releaseWeight: releaseWeight,
			ronOffer:      ronOffer,
		}
		count++
	}
	readyThreat := 0.0
	costlyThreat := 0.0
	for seat := 0; seat < 4; seat++ {
		ready := defenseReady(&p.threat, seat)
		readyThreat += ready
		costlyThreat += ready * p.threatPremium(seat)
	}
	beforeDraw := 0
	for seat := p.nextActiveSeat(p.position.claimFrom); seat != p.position.seat && beforeDraw < p.active; seat = p.nextActiveSeat(seat) {
		beforeDraw++
	}
	discardRisk := 0.0
	if costlyThreat > 0 {
		discardRisk = 0.04 + 0.22*arenaClamp(readyThreat/float64(p.active), 0.02, 0.93) +
			0.32*costlyThreat/float64(p.active)
	}
	aggressiveness := p.weights[weightWinEV]
	if p.weights[weightRouteActions] > 0 {
		circuits := math.Min(6, max(0, float64(p.position.wall-beforeDraw)/float64(1+p.active)))
		upgradeChance := -math.Expm1(-circuits * upgradeCopies / float64(max(1, p.unseen)))
		required := 0.085 + 0.07*readyThreat/float64(p.active) +
			0.025*float64(arenaIntOf(offer.multiplier > 2))
		shortfall := max(0, required-upgradeChance) / required
		shortWall := arenaClamp(float64(16-p.position.wall)/4.0, 0, 1)
		upside := arenaClamp(0.25*(upgradeChance-required), 0, 0.08)
		aggressiveness *= math.Max(0, 1+p.weights[weightRouteActions]*(upside-0.45*math.Max(shortfall, shortWall)))
	}
	choice := arenaWinChoice{
		wall:                p.position.wall,
		activeOpponents:     p.active,
		offer:               float64(offer.multiplier),
		readyThreat:         readyThreat,
		discardRisk:         discardRisk,
		aggressiveness:      aggressiveness,
		unseenTiles:         p.unseen,
		opponentsBeforeDraw: beforeDraw,
		settlementPayout:    p.settlementPayout(&p.hand),
		allowRonAfterPass:   p.weights[weightAllowRonAfterPass] > 0,
	}
	return takeOfferedRon(choice, waits[:count])
}

func (p *policy) nextActiveSeat(seat int) int {
	for offset := 1; offset < 4; offset++ {
		next := (seat + offset) % 4
		if p.position.players[next].won == 0 {
			return next
		}
	}
	return seat
}

func (p *policy) waitWeight(tile int) float64 {
	release := [9]float64{1.21, 1.10, 1.04, 0.97, 0.92, 0.97, 1.04, 1.10, 1.21}
	opposingVoid := 0
	for seat := 0; seat < 4; seat++ {
		if seat != p.position.seat && p.position.players[seat].won == 0 &&
			p.position.players[seat].voidSuit == tile/9 {
			opposingVoid++
		}
	}
	stage := arenaClamp((float64(p.position.wall)-8)/42.0, 0.25, 1.0)
	return release[tile%9] * (1 + 0.21*stage*float64(opposingVoid))
}

func (p *policy) acceptance(hand *handState, distance int, estimateFan, project bool) policyAcceptance {
	if distance == -2 {
		distance = hand.distance()
	}
	var result policyAcceptance
	for tile := 0; tile < 27; tile++ {
		if tile/9 == hand.voidSuit || p.available[tile] == 0 || hand.tiles[tile] == 4 {
			continue
		}
		hand.change(tile, 1)
		if hand.distance() < distance {
			copies := p.drawCopies(tile, 0)
			if distance == 0 {
				copies = (float64(p.available[tile]) + 0.76*(copies-float64(p.available[tile]))) * p.waitWeight(tile)
			}
			result.mask |= 1 << uint(tile)
			result.copies += copies
			if estimateFan && distance == 0 {
				fan := arenaBaseFan(hand.tiles, hand.meldTiles, hand.melds, hand.exposed)
				multiplier := arenaEstimatedMultiplier(fan)
				result.fan += copies * float64(fan)
				result.payout += copies * multiplier
				if p.weights[weightFan3Wait] > 0 && fan >= 2 {
					factor := 1.0
					if fan == 2 {
						factor = 0.4
					}
					result.fan3Copies += copies * factor
				}
				if project {
					draw := p.drawCopies(tile, 0) / float64(max(p.unseen, 1))
					discard := p.offeredDiscardRate(tile, 0)
					result.winRate += draw + discard
					result.pointsRate += (draw*2*float64(p.active) + discard) * multiplier
				}
			}
		}
		hand.change(tile, -1)
	}
	if result.copies > 0 {
		result.fan /= result.copies
		result.payout /= result.copies
		if result.payout > 0 && p.weights[weightExpected] > 0 {
			result.fan += p.weights[weightExpected] * (1 + math.Log2(result.payout) - result.fan)
		}
	}
	return result
}

func (p *policy) publicDiscardRisk() [4][27]float64 {
	var loss [4][27]float64
	if p.weights[weightReadAvoidance] <= 0 {
		return loss
	}
	table := p.threat
	table.visible = p.position.publicTiles
	table.exchangeRetained = arenaCounts{}
	table.exchangeRecipient = -1
	for index := range table.opponents {
		table.opponents[index].knownSingleton = -1
		table.opponents[index].knownSingletonSet = false
	}
	self := p.position.players[p.position.seat]
	ourPublic := &table.opponents[p.position.seat]
	ourPublic.dingque = self.voidSuit
	for meld := 0; meld < self.meldCount; meld++ {
		ourPublic.meldTiles = append(ourPublic.meldTiles, self.meldTiles[meld])
		if self.meldKinds[meld] != int(policyKindPong) {
			ourPublic.kongs++
		}
		if self.meldKinds[meld] == int(policyKindConcealedKong) {
			ourPublic.concealedKongs++
		}
	}
	table.seat = -1
	table.readStrength = 1
	defenseInferSuits(&table)
	for actor := 0; actor < 4; actor++ {
		if actor == p.position.seat || table.opponents[actor].won {
			continue
		}
		table.seat = actor
		for tile := 0; tile < 27; tile++ {
			for seat := 0; seat < 4; seat++ {
				risk := defenseRiskOf(&table, seat, tile)
				loss[actor][tile] += risk.probability * risk.points
			}
		}
	}
	return loss
}

func (p *policy) offeredDiscardRate(tile int, readFloor float64) float64 {
	if !p.releaseReady {
		releaseRead := math.Max(p.weights[weightReadRelease], readFloor)
		publicLoss := p.publicDiscardRisk()
		for seat := 0; seat < 4; seat++ {
			opponent := &p.threat.opponents[seat]
			if seat == p.position.seat || opponent.won || opponent.dingque < 0 {
				continue
			}
			var river arenaCounts
			var suitDiscards [3]int
			for _, discard := range opponent.discards {
				river[discard.tile]++
				suitDiscards[discard.tile/9]++
			}
			nonVoid := len(opponent.discards) - suitDiscards[opponent.dingque]
			ready := defenseReady(&p.threat, seat)
			var release [27]float64
			stock := p.available
			if (p.weights[weightReadStock] > 0 || releaseRead > 0) && seat != p.threat.exchangeRecipient {
				for offered := 0; offered < 27; offered++ {
					stock[offered] = max(0, stock[offered]-p.threat.exchangeRetained[offered])
				}
			}
			total := 0.0
			for offered := 0; offered < 27; offered++ {
				suit := offered / 9
				rank := offered % 9
				other := 3 - suit - opponent.dingque
				var weight float64
				if suit == opponent.dingque {
					if nonVoid == 0 {
						weight = 4.2
					} else {
						weight = 1.35
					}
				} else {
					terminal := 1.16 - 0.13*float64(min(rank, 8-rank))
					suitPreference := arenaClamp(1+0.13*float64(suitDiscards[suit]-suitDiscards[other]), 0.48, 1.70)
					riverFactor := 0.88
					if river[offered] != 0 {
						riverFactor = 1.42
					}
					weight = terminal * suitPreference * riverFactor
					if releaseRead > 0 {
						read := p.threat.suits[seat][suit]
						support := arenaSequenceSupport(stock, offered)
						weight *= 1 + releaseRead*(0.56*(0.65-support)-0.48*read.retention)
					}
				}
				if p.weights[weightReadAvoidance] > 0 && (suit != opponent.dingque || nonVoid > 0) {
					weight /= 1 + p.weights[weightReadAvoidance]*(2.3-ready)*publicLoss[seat][offered]
				}
				release[offered] = float64(stock[offered]) * weight
				total += release[offered]
			}
			if total > 0 {
				turnRate := 1 - 0.14*ready
				for offered := 0; offered < 27; offered++ {
					probability := turnRate * release[offered] / total
					if p.weights[weightEVModel] > 0 {
						p.releaseBySeat[seat][offered] = release[offered] / total
					} else {
						p.releaseBySeat[seat][offered] = probability
					}
					p.releaseRates[offered] += probability
				}
			}
		}
		p.releaseReady = true
	}
	return p.releaseRates[tile]
}

func (p *policy) projectedWait(info policyAcceptance) float64 {
	if info.winRate == 0 {
		return 0
	}
	rounds := float64(p.position.wall) / float64(p.active+1)
	usefulRounds := rounds / (1 + 0.19*rounds*float64(p.active))
	winProbability := -math.Expm1(-info.winRate * usefulRounds)
	return 0.78*math.Log1p(winProbability*info.pointsRate/info.winRate) + 0.43*winProbability
}

func (p *policy) voidTiles(hand *handState) int {
	if hand.voidSuit < 0 {
		return 0
	}
	count := 0
	for rank := 0; rank < 9; rank++ {
		count += hand.tiles[hand.voidSuit*9+rank]
	}
	return count
}

func (p *policy) purity(hand *handState, distance int) float64 {
	minimum := arenaUnreachable
	for suit := 0; suit < 3; suit++ {
		if suit != hand.voidSuit && hand.meldSuitMask&^(1<<uint(suit)) == 0 {
			minimum = min(minimum, arenaPureSuitShanten(hand.tiles, suit, hand.melds))
		}
	}
	gap := minimum - distance
	early := arenaClamp(float64(p.position.wall)/38.0, 0.25, 1.0)
	if gap <= 0 {
		return 1.0
	}
	if gap == 1 {
		return 0.53 * early
	}
	if gap == 2 {
		return 0.16 * early
	}
	return 0
}

func (p *policy) openingRouteBonus(hand *handState, distance int, stock *arenaCounts) float64 {
	if p.weights[weightOpeningRoutes] <= 0 {
		return 0
	}
	stage := arenaClamp((float64(p.position.wall)-28)/20.0, 0.0, 1.0)
	return p.weights[weightOpeningRoutes] * stage *
		arenaOpeningRoutePotential(hand.tiles, *stock, hand.codes, hand.voidSuit, hand.melds, hand.meldSuitMask,
			distance, p.position.wall, p.active)
}

func (p *policy) opening(hand *handState, stock *arenaCounts) float64 {
	distance := hand.distance()
	missing := p.voidTiles(hand)
	shape := 0.0
	for tile := 0; tile < 27; tile++ {
		if tile/9 == hand.voidSuit || hand.tiles[tile] == 0 {
			continue
		}
		rank := tile % 9
		shape += 0.4 + 0.09*float64(min(rank, 8-rank)) + 0.34*float64(arenaIntOf(hand.tiles[tile] > 1))
		if rank < 8 && hand.tiles[tile+1] != 0 {
			shape += 0.26
		}
		if rank < 7 && hand.tiles[tile+2] != 0 {
			shape += 0.12
		}
	}
	score := -p.weights[weightDistance]*float64(distance) - p.weights[weightVoid]*float64(missing) -
		0.32*float64(max(0, missing-distance-1)) + 0.09*shape +
		p.weights[weightPure]*p.purity(hand, distance)
	if stock != nil {
		score += p.openingRouteBonus(hand, distance, stock)
	}
	return score
}

func (p *policy) continuation(hand *handState, distance int, info policyAcceptance) float64 {
	sum := 0.0
	for draws := info.mask; draws != 0; {
		tile := bits.TrailingZeros32(draws)
		draws &= draws - 1
		copies := p.drawCopies(tile, 0)
		if copies <= 0 {
			continue
		}
		p.available[tile]--
		hand.change(tile, 1)
		best := 0.0
		forcedSuit := -1
		if p.voidTiles(hand) > 0 {
			forcedSuit = hand.voidSuit
		}
		for discard := 0; discard < 27; discard++ {
			if discard == tile || hand.tiles[discard] == 0 || (forcedSuit >= 0 && discard/9 != forcedSuit) {
				continue
			}
			hand.change(discard, -1)
			if hand.distance() < distance {
				next := p.acceptance(hand, distance-1, distance == 1, false)
				width := 0.15
				if distance == 1 {
					width = 0.50
				}
				quality := math.Log1p(next.copies*width) + 0.11*next.fan
				if distance == 1 && p.weights[weightFan3Wait] > 0 {
					quality += p.weights[weightFan3Wait] * math.Log1p(0.54*next.fan3Copies)
				}
				best = max(best, quality)
			}
			hand.change(discard, 1)
		}
		hand.change(tile, -1)
		p.available[tile]++
		sum += copies * best
	}
	if info.copies > 0 {
		return sum / info.copies
	}
	return 0
}

func (p *policy) settlementPayout(hand *handState) float64 {
	best := 0.0
	for tile := 0; tile < 27; tile++ {
		if tile/9 == hand.voidSuit || hand.tiles[tile]+hand.meldTiles[tile] >= 4 {
			continue
		}
		hand.change(tile, 1)
		if hand.distance() < 0 {
			fan := arenaBaseFan(hand.tiles, hand.meldTiles, hand.melds, hand.exposed)
			best = max(best, arenaEstimatedMultiplier(fan))
		}
		hand.change(tile, -1)
	}
	return best
}

func (p *policy) seatSettlement(seat int) float64 {
	opponent := &p.threat.opponents[seat]
	if opponent.knownSingletonSet && opponent.knownWaitPoints > 0 {
		return math.Max(2.0, opponent.knownWaitPoints)
	}
	if p.settlementCacheRead != p.threat.readStrength {
		p.settlementCache = [4]float64{}
		p.settlementCacheRead = p.threat.readStrength
	}
	if p.settlementCache[seat] <= 0 {
		best := 0.0
		for tile := 0; tile < 27; tile++ {
			if tile/9 == opponent.dingque {
				continue
			}
			best = math.Max(best, defenseRiskCapped(&p.threat, seat, tile, 64.0).points)
		}
		p.settlementCache[seat] = arenaClamp(p.weights[weightSettlementDiscount]*best, 2.0, 64.0)
	}
	return p.settlementCache[seat]
}

func (p *policy) terminalDiscard(actions []policyAction, ordinary int) int {
	var ready [4]float64
	var settlementLoss [4]float64
	for seat := 0; seat < 4; seat++ {
		ready[seat] = defenseReady(&p.threat, seat)
		if ready[seat] <= 0 {
			continue
		}
		if p.weights[weightSettlementModel] > 0 {
			settlementLoss[seat] = p.seatSettlement(seat)
			continue
		}
		mass := 0.0
		points := 0.0
		for tile := 0; tile < 27; tile++ {
			risk := defenseRiskOf(&p.threat, seat, tile)
			mass += risk.probability
			points += risk.probability * risk.points
		}
		if mass > 0 {
			settlementLoss[seat] = points / mass
		} else {
			settlementLoss[seat] = 1.8 + 2.4*ready[seat]
		}
	}

	ronMultiplier := 1.0
	if p.position.afterKong != 0 {
		ronMultiplier = 2
	}
	net := func(index int) float64 {
		tile := actions[index].a
		p.hand.change(tile, -1)
		payout := 0.0
		if p.voidTiles(&p.hand) == 0 {
			payout = p.settlementPayout(&p.hand)
		}
		p.hand.change(tile, 1)

		value := 0.0
		for seat := 0; seat < 4; seat++ {
			if seat == p.position.seat || p.position.players[seat].won != 0 {
				continue
			}
			risk := defenseRiskOf(&p.threat, seat, tile)
			ron := math.Min(risk.probability, ready[seat])
			value -= ron * risk.points * ronMultiplier
			if payout > 0 {
				value += (1 - ready[seat]) * payout
			} else {
				value -= (ready[seat] - ron) * settlementLoss[seat]
			}
		}
		return value
	}

	best := ordinary
	bestValue := net(best)
	for index := range actions {
		value := net(index)
		if value > bestValue+1e-9 {
			bestValue = value
			best = index
		}
	}
	return best
}

func (p *policy) evaluate(hand *handState, protectReady, pongContinuation bool) policyValue {
	distance := hand.distance()
	project := distance == 0 && p.position.wall >= 3 && p.weights[weightProjectWait] > 0
	info := p.acceptance(hand, distance, true, project)
	var progress float64
	if distance == 0 {
		progress = p.weights[weightWaits] * math.Log1p(info.copies*0.54)
	} else {
		progress = p.weights[weightAcceptance] * math.Log1p(info.copies*0.16)
	}
	score := -p.weights[weightDistance]*float64(distance) + progress
	if info.copies == 0 {
		if distance == 0 {
			score -= 0.75
		} else {
			score -= 0.4
		}
	}
	if distance > 0 && float64(distance) <= p.weights[weightDepth] && info.copies > 0 && p.weights[weightLookahead] > 0 {
		score += p.weights[weightLookahead] * p.continuation(hand, distance, info)
	}
	if distance == 0 {
		fanBonus := p.weights[weightFan] * (info.fan - 1) * math.Min(1.0, info.copies*0.56)
		score += fanBonus
		if project && info.winRate > 0 {
			score += p.weights[weightProjectWait] * (p.projectedWait(info) - progress - fanBonus)
		}
		if p.weights[weightFan3Wait] > 0 {
			score += p.weights[weightFan3Wait] * math.Log1p(0.54*info.fan3Copies)
		}
	} else {
		score += p.weights[weightPure] * p.purity(hand, distance)
		if !pongContinuation && p.position.task == policyTaskTurn && hand.melds == p.hand.melds {
			score += 0.62 * p.openingRouteBonus(hand, distance, &p.available)
		}
		zeroMelds := float64(arenaIntOf(hand.melds == 0))
		quadPairs := float64(arenaIntOf(hand.melds == 0 && hand.pairs >= 4))
		score += p.weights[weightFan] * (0.57*zeroMelds + 0.23*quadPairs)
		if p.weights[weightPairs] > 0 && hand.melds == 0 {
			score += p.weights[weightPairs] * arenaPairsPotential(hand.tiles, p.available, hand.voidSuit,
				distance, p.position.wall, p.active)
		}
		if p.weights[weightTripletFollow] > 0 && distance > 0 && distance <= 4 {
			route := arenaLiveTripletRoutes(hand.tiles, p.available, hand.melds, hand.voidSuit, hand.meldSuitMask)
			routeWeight := p.weights[weightTripletFollow]
			if protectReady {
				routeWeight *= 0.5
			}
			score += routeWeight * arenaTripletsPotentialRoutes(route, p.available, distance, p.position.wall, p.active)
		}
	}
	score -= p.weights[weightVoid] * 0.85 * float64(p.voidTiles(hand))
	if p.position.wall < 15 && p.weights[weightEndgame] > 0 {
		pressure := arenaClamp(float64(15-p.position.wall)/15.0*p.weights[weightEndgame], 0.0, 1.0)
		payout := 0.0
		if distance == 0 {
			payout = p.settlementPayout(hand)
		}
		var settlement float64
		if p.weights[weightSettlementModel] <= 0 {
			settlement = -p.weights[weightDistance]
			if distance == 0 {
				opponentsNotReady := float64(p.active)
				for seat := 0; seat < 4; seat++ {
					opponentsNotReady -= defenseReady(&p.threat, seat)
				}
				if payout > 0 {
					settlement = 0.26*math.Log1p(opponentsNotReady*payout) + 0.32*progress
					if p.weights[weightSettlementPoints] > 0 {
						payoutPremium := math.Log1p(payout) * (0.36 + 0.18*opponentsNotReady)
						settlement += p.weights[weightSettlementPoints] * payoutPremium
					}
				}
			}
		} else if payout > 0 {
			collect := 0.0
			for seat := 0; seat < 4; seat++ {
				if seat != p.position.seat && p.position.players[seat].won == 0 {
					collect += (1 - defenseReady(&p.threat, seat)) * payout
				}
			}
			settlement = p.weights[weightSettlementScale]*collect + 0.32*progress
		} else {
			charge := 0.0
			for seat := 0; seat < 4; seat++ {
				if seat != p.position.seat && p.position.players[seat].won == 0 {
					charge += defenseReady(&p.threat, seat) * p.seatSettlement(seat)
				}
			}
			settlement = -p.weights[weightSettlementScale] * charge
		}
		score = score*(1-pressure) + settlement*pressure
	}
	return policyValue{score: score, distance: distance, copies: info.copies, discard: -1}
}

func (p *policy) discard(hand *handState, tile int, protectReady, pongContinuation bool) policyValue {
	hand.change(tile, -1)
	result := p.evaluate(hand, protectReady, pongContinuation)
	result.discard = tile
	if p.weights[weightDefenseFuture] > 0 && result.distance > 0 {
		mustVoid := p.voidTiles(hand) > 0
		hasEscape := false
		escape := 0.0
		for alternative := 0; alternative < 27; alternative++ {
			if hand.tiles[alternative] == 0 || (mustVoid && alternative/9 != hand.voidSuit) {
				continue
			}
			risk := defenseDanger(&p.threat, alternative)
			if !hasEscape || risk < escape {
				hasEscape = true
				escape = risk
			}
		}
		if hasEscape {
			result.score -= p.weights[weightDefenseFuture] * escape
		}
	}
	if p.weights[weightDefenseHighFan] > 0 {
		highFan := 0.0
		for seat := 0; seat < 4; seat++ {
			risk := defenseRiskOf(&p.threat, seat, tile)
			highFan += risk.probability * math.Max(0, risk.points-4.0)
		}
		result.score -= p.weights[weightDefenseHighFan] * highFan
	}
	hand.change(tile, 1)
	urgency := arenaClamp(0.73+0.18*float64(result.distance)-0.015*result.copies, 0.52, 1.30)
	if p.weights[weightDefense] > 0 {
		kongRisk := 1.0
		if p.position.afterKong != 0 {
			kongRisk = 2.0
		}
		result.score -= p.weights[weightDefense] * urgency * kongRisk * defenseDanger(&p.threat, tile)
	}
	if !pongContinuation && tile == p.position.drawn {
		result.score += 0.006
	}
	return result
}

func (p *policy) bestDiscard(hand *handState) policyValue {
	best := policyValue{score: policyWorst, distance: 15, discard: -1}
	forcedSuit := -1
	if p.voidTiles(hand) > 0 {
		forcedSuit = hand.voidSuit
	}
	for tile := 0; tile < 27; tile++ {
		if hand.tiles[tile] > 0 && (forcedSuit < 0 || tile/9 == forcedSuit) {
			value := p.discard(hand, tile, false, false)
			if value.score > best.score {
				best = value
			}
		}
	}
	return best
}

func (p *policy) random() uint32 {
	p.randomState ^= p.randomState << 13
	p.randomState ^= p.randomState >> 17
	p.randomState ^= p.randomState << 5
	return p.randomState
}
