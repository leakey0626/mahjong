package bot

import (
	"math"
	"math/bits"
)

func (p *policy) majorRouteDistance(hand *handState, distance int) int {
	draws := arenaUnreachable
	for suit := 0; suit < 3; suit++ {
		if suit != hand.voidSuit && hand.meldSuitMask&^(1<<uint(suit)) == 0 {
			draws = min(draws, arenaPureSuitShanten(hand.tiles, suit, hand.melds)+1)
		}
	}
	if hand.melds == 0 && hand.pairs >= 4 && draws > distance+1 {
		draws = min(draws, arenaLivePairRoutes(hand.tiles, p.available, hand.voidSuit).dragon.draws)
	}
	return draws
}

func (p *policy) routeDrawChance(hand *handState, tile, distance, earlier int) float64 {
	used := arenaIntOf(tile == earlier)
	if tile/9 == hand.voidSuit || p.drawStock(tile) <= used || hand.tiles[tile]+hand.meldTiles[tile] >= 4 {
		return 0
	}
	hand.change(tile, 1)
	improves := hand.distance() < distance
	hand.change(tile, -1)
	if improves {
		return p.drawCopies(tile, used) / math.Max(1.0, float64(p.unseen)-p.observedDrawMass(earlier, 1))
	}
	return 0
}

func (p *policy) routeForecast(next, wall int, probability float64) arenaAdvanceRaceInput {
	actors := p.active + 1
	beforeDraw := 0
	for actor := next; actor != p.position.seat && beforeDraw < p.active; actor = p.nextActiveSeat(actor) {
		beforeDraw++
	}
	ready := 0.0
	for seat := 0; seat < 4; seat++ {
		ready += p.netSeats[seat].ready
	}
	missScale := p.weights[weightEVRisk]
	if p.weights[weightEVModel] > 0 {
		missScale = 1
	}
	checkout := 0.009 + 0.009*ready
	if p.active == 1 {
		checkout = 0.013 + 0.095*ready
	}
	return arenaAdvanceRaceInput{
		cycles:                float64(wall) / float64(actors),
		firstDrawDelay:        float64(beforeDraw) / float64(actors),
		drawProbability:       probability,
		missDiscardCost:       p.futureMissCost * missScale,
		opponentTaxPerCircuit: p.forecastTax,
		checkoutProbability:   checkout,
		unresolvedValue:       -p.unresolvedCharge,
	}
}

func (p *policy) readyRoute(hand *handState, next, wall, draw, earlier int) policyRouteValue {
	majorWin := 0.0
	context := p.readyContext(hand, next, wall, draw, earlier, &majorWin, nil, nil, nil)
	return policyRouteValue{points: arenaReadyQuick(&context), majorWin: majorWin}
}

func (p *policy) routePreference(value policyRouteValue) float64 {
	return value.points + 3*p.weights[weightRouteLookahead]*value.majorWin
}

func (p *policy) drawRoute(hand *handState, distance, next, wall, earlier int) policyRouteValue {
	if distance == 0 {
		return p.readyRoute(hand, next, wall, -1, -1)
	}
	var chance [27]float64
	probability := 0.0
	for tile := 0; tile < 27; tile++ {
		chance[tile] = p.routeDrawChance(hand, tile, distance, earlier)
		probability += chance[tile]
	}
	forecast := p.routeForecast(next, wall, probability)
	if probability == 0 {
		return policyRouteValue{points: arenaAdvanceToTenpai(forecast).netValue}
	}
	preliminary := arenaAdvanceToTenpai(forecast)
	lag := 1 + int(math.Round(preliminary.meanTenpaiDelay*float64(p.active+1)))
	childWall := max(0, wall-lag)
	childNext := p.nextActiveSeat(p.position.seat)
	points := 0.0
	majorWin := 0.0
	success := 0.0
	for draw := 0; draw < 27; draw++ {
		if chance[draw] == 0 {
			continue
		}
		hand.change(draw, 1)
		best := policyRouteValue{points: policyWorst}
		firstDiscard := -1
		firstDiscardScore := policyWorst
		for discard := 0; discard < 27; discard++ {
			if hand.tiles[discard] == 0 || discard == draw {
				continue
			}
			hand.change(discard, -1)
			if hand.distance() == distance-1 {
				if distance == 1 {
					option := p.readyRoute(hand, childNext, childWall, draw, earlier)
					option.points -= p.weights[weightEVRisk] * p.netDanger[discard]
					if p.routePreference(option) > p.routePreference(best) {
						best = option
					}
				} else {
					nextChance := 0.0
					for follow := 0; follow < 27; follow++ {
						nextChance += p.routeDrawChance(hand, follow, 1, draw)
					}
					target := p.majorRouteDistance(hand, 1)
					score := 2.4*nextChance - 0.12*p.netDanger[discard]
					if target <= 2 {
						score += 0.8
					} else if target == 3 {
						score += 0.32
					}
					if score > firstDiscardScore {
						firstDiscardScore = score
						firstDiscard = discard
					}
				}
			}
			hand.change(discard, 1)
		}
		if firstDiscard >= 0 && childWall > 0 {
			hand.change(firstDiscard, -1)
			best = p.drawRoute(hand, 1, childNext, childWall, draw)
			hand.change(firstDiscard, 1)
			best.points -= p.weights[weightEVRisk] * p.netDanger[firstDiscard]
		}
		hand.change(draw, -1)
		if best.points > policyWorst {
			success += chance[draw]
			points += chance[draw] * best.points
			majorWin += chance[draw] * best.majorWin
		}
	}
	forecast.drawProbability = success
	forecast.drawTenpaiValue = 0
	if success > 0 {
		forecast.drawTenpaiValue = points / success
	}
	result := arenaAdvanceToTenpai(forecast)
	major := 0.0
	if success > 0 {
		major = result.drawTenpaiProbability * majorWin / success
	}
	return policyRouteValue{points: result.netValue, majorWin: major}
}

func (p *policy) pickRoutePlan(original int, plans []policyNetPlan) int {
	reference := -1
	for index := range plans {
		if plans[index].index == original {
			reference = index
			break
		}
	}
	if reference < 0 {
		return original
	}
	type routeCandidate struct {
		plan     *policyNetPlan
		priority float64
	}
	candidates := [2]routeCandidate{}
	candidates[0].priority = policyWorst
	candidates[1].priority = policyWorst
	for index := range plans {
		plan := &plans[index]
		distance := plan.ordinary.distance
		if plan.index == original || distance < 1 || distance > plans[reference].ordinary.distance+1 ||
			plan.ordinary.copies <= 0 || plans[reference].ordinary.score-plan.ordinary.score > 2.25 {
			continue
		}
		target := p.majorRouteDistance(&plan.hand, distance)
		if target > distance+1 {
			continue
		}
		priority := plan.ordinary.score + 0.32*float64(distance+1-target)
		candidate := routeCandidate{plan: plan, priority: priority}
		for slot := range candidates {
			if candidate.priority > candidates[slot].priority {
				candidates[slot], candidate = candidate, candidates[slot]
			}
		}
	}
	if candidates[0].plan == nil {
		return original
	}
	p.initializeNetWorld()
	riskWeight := p.weights[weightEVRisk]
	if p.position.afterKong != 0 {
		riskWeight *= 2
	}
	base := p.drawRoute(&plans[reference].hand, plans[reference].ordinary.distance, plans[reference].next, p.position.wall, -1)
	base.points -= riskWeight * p.netDanger[plans[reference].riskTile]
	if plans[reference].ordinary.distance <= 1 {
		base.points = math.Max(base.points, p.planNet(&plans[reference]))
	}
	readyCost := 0.0
	if plans[reference].ordinary.distance == 0 && plans[reference].ordinary.copies > 0 {
		readyCost = 1.7
	}
	best := 0.0
	result := original
	for _, candidate := range candidates {
		if candidate.plan == nil {
			continue
		}
		plan := candidate.plan
		value := p.drawRoute(&plan.hand, plan.ordinary.distance, plan.next, p.position.wall, -1)
		value.points -= riskWeight * p.netDanger[plan.riskTile]
		edge := p.routePreference(value) - p.routePreference(base) - p.weights[weightEVEdge] - readyCost
		if edge > best && value.majorWin > base.majorWin+0.012 && value.points >= base.points {
			best = edge
			result = plan.index
		}
	}
	return result
}

func (p *policy) upgradeDraws(hand *handState, route policyUpgradeRoute, stock *arenaCounts) int {
	switch route.pattern {
	case upgradePatternReady:
		if hand.distance() == 0 {
			return 1
		}
	case upgradePatternFlush:
		if route.suit != hand.voidSuit && hand.meldSuitMask&^(1<<uint(route.suit)) == 0 {
			return arenaPureSuitShanten(hand.tiles, route.suit, hand.melds) + 1
		}
	case upgradePatternTriplets:
		return arenaLiveTripletRoutes(hand.tiles, *stock, hand.melds, hand.voidSuit, hand.meldSuitMask).all.draws
	case upgradePatternSevenPairs:
		if hand.melds == 0 && hand.pairs >= 4 {
			return arenaLivePairRoutes(hand.tiles, *stock, hand.voidSuit).seven.draws
		}
	}
	return arenaUnreachable
}

func (p *policy) upgradeReady(hand *handState, route policyUpgradeRoute, wall, observed, earlier int) float64 {
	var ronPolicy readyRonPolicy
	liveUpgrade := false
	context := p.readyContext(hand, p.nextActiveSeat(p.position.seat), wall, observed, earlier, nil,
		&ronPolicy, &route, &liveUpgrade)
	if !liveUpgrade {
		return policyWorst
	}
	ronPolicy.aggressiveness = 1
	ronPolicy.routeActions = 0
	ronPolicy.allowAfterPass = p.weights[weightAllowRonAfterPass] > 0
	elapsed := p.position.wall - wall
	circuits := float64(elapsed) / float64(p.active+1)
	midpoint := readyForecasts(&context, elapsed/2)
	now := readyForecasts(&context, elapsed)
	var present [4]float64
	for seats := p.opponents; seats != 0; seats &= seats - 1 {
		seat := bits.TrailingZeros32(seats)
		rate := midpoint[seat]
		present[seat] = math.Exp(-circuits * (rate.selfDraw + float64(p.active-1)*rate.receivesOtherRon))
		context.seats[seat].ready = now[seat].ready
	}
	score := 0.0
	mass := 0.0
	for seats := p.opponents; seats != 0; seats = (seats - 1) & p.opponents {
		probability := 1.0
		for all := p.opponents; all != 0; all &= all - 1 {
			seat := bits.TrailingZeros32(all)
			if seats&(1<<uint(seat)) != 0 {
				probability *= present[seat]
			} else {
				probability *= 1 - present[seat]
			}
		}
		if probability > 0 {
			context.opponents = seats
			context.next = readyNextActive(seats, p.position.seat)
			score += probability * arenaReadyRace(&context)
			mass += probability
		}
	}
	if mass > 0 {
		return score / mass
	}
	return policyWorst
}

func (p *policy) upgradeContinuation(hand *handState, route policyUpgradeRoute, draws int, stock *arenaCounts, wall, earlier int) float64 {
	if wall <= 0 {
		return policyWorst
	}
	if draws == 1 {
		return p.upgradeReady(hand, route, wall, earlier, -1)
	}
	remaining := math.Max(1.0, float64(p.unseen)-p.observedDrawMass(earlier, 1))
	next := p.nextActiveSeat(p.position.seat)
	type advance struct {
		tile   int
		weight float64
		pong   bool
	}
	var advances []advance
	drawProgress := 0.0
	pongProgress := 0.0
	for tile := 0; tile < 27; tile++ {
		if !route.accepts(tile) || tile/9 == hand.voidSuit || stock[tile] <= 0 ||
			hand.tiles[tile]+hand.meldTiles[tile] >= 4 {
			continue
		}
		afterDrawStock := *stock
		afterDrawStock[tile]--
		used := arenaIntOf(tile == earlier)
		if p.drawStock(tile) > used {
			hand.change(tile, 1)
			if p.upgradeDraws(hand, route, &afterDrawStock) == draws-1 {
				chance := p.drawCopies(tile, used) / remaining
				advances = append(advances, advance{tile: tile, weight: chance})
				drawProgress += chance
			}
			hand.change(tile, -1)
		}
		if route.pattern != upgradePatternSevenPairs && hand.melds < 4 && hand.tiles[tile] == 2 &&
			hand.meldTiles[tile] == 0 && p.releaseRates[tile] > 0 {
			melded := *hand
			melded.declare(tile, policyKindPong)
			if p.upgradeDraws(&melded, route, &afterDrawStock) == draws-1 {
				rate := 0.0
				for seats := p.opponents; seats != 0; seats &= seats - 1 {
					seat := bits.TrailingZeros32(seats)
					turnRate := 1.0
					if p.weights[weightEVModel] > 0 {
						turnRate = 1 - 0.14*p.netSeats[seat].ready
					}
					rate += turnRate * p.releaseBySeat[seat][tile] * p.upgradeReleaseFraction(seat, tile, used)
				}
				if rate > 0 {
					advances = append(advances, advance{tile: tile, weight: 0.68 * rate, pong: true})
					pongProgress += 0.68 * rate
				}
			}
		}
	}
	if len(advances) == 0 {
		return policyWorst
	}
	forecast := p.routeForecast(next, wall, drawProgress)
	forecast.pongProbability = -math.Expm1(-pongProgress)
	lag := 1 + int(math.Round(arenaAdvanceToTenpai(forecast).meanTenpaiDelay*float64(p.active+1)))
	childWall := wall - lag
	if childWall <= 0 {
		return policyWorst
	}

	var points [2]float64
	var liveProgress [2]float64
	for _, advance := range advances {
		tile := advance.tile
		afterDrawStock := *stock
		afterDrawStock[tile]--
		child := *hand
		pongIndex := 0
		if advance.pong {
			child.declare(tile, policyKindPong)
			pongIndex = 1
		} else {
			child.change(tile, 1)
		}
		best := policyWorst
		for discard := 0; discard < 27; discard++ {
			if discard == tile || child.tiles[discard] == 0 {
				continue
			}
			child.change(discard, -1)
			if p.upgradeDraws(&child, route, &afterDrawStock) == draws-1 {
				var value float64
				if draws == 2 {
					value = p.upgradeReady(&child, route, childWall, tile, earlier)
				} else {
					value = p.upgradeContinuation(&child, route, draws-1, &afterDrawStock, childWall, tile)
				}
				best = math.Max(best, value-p.weights[weightEVRisk]*p.netDanger[discard])
			}
			child.change(discard, 1)
		}
		if best > policyWorst {
			liveProgress[pongIndex] += advance.weight
			points[pongIndex] += advance.weight * best
		}
	}
	if liveProgress[0]+liveProgress[1] == 0 {
		return policyWorst
	}
	forecast.drawProbability = liveProgress[0]
	forecast.drawTenpaiValue = 0
	if liveProgress[0] > 0 {
		forecast.drawTenpaiValue = points[0] / liveProgress[0]
	}
	forecast.pongProbability = -math.Expm1(-liveProgress[1])
	forecast.pongTenpaiValue = 0
	if liveProgress[1] > 0 {
		forecast.pongTenpaiValue = points[1] / liveProgress[1]
	}
	return arenaAdvanceToTenpai(forecast).netValue
}

func (p *policy) chooseSelfDraw(actions []policyAction, win int) int {
	multiplier := actions[win].multiplier
	if multiplier <= 0 || float64(multiplier) > p.weights[weightSelfDrawMaxMultiplier] ||
		p.position.afterKong != 0 || p.position.drawn < 0 ||
		float64(p.position.wall) < p.weights[weightSelfDrawMinWall] || p.active == 0 ||
		p.voidTiles(&p.hand) > 0 {
		return win
	}

	read := p.weights[weightSelfDrawRead]
	if read > 0 {
		p.threat.readStrength = math.Max(p.threat.readStrength, read)
		p.threat.opponents[p.position.seat].dingque = p.hand.voidSuit
		defenseInferSuits(&p.threat)
		var concealed [4]int
		for seat := 0; seat < 4; seat++ {
			concealed[seat] = p.position.players[seat].concealedCount
		}
		p.drawBias = arenaWallBias(&p.threat, p.available, concealed,
			math.Max(p.weights[weightReadWall], read), p.weights[weightReadStock] > 0)
		p.offeredDiscardRate(0, read)
	}
	p.initializeNetWorld()

	routes := [6]policyUpgradeRoute{
		{pattern: upgradePatternReady, suit: -1},
		{pattern: upgradePatternFlush, suit: 0},
		{pattern: upgradePatternFlush, suit: 1},
		{pattern: upgradePatternFlush, suit: 2},
		{pattern: upgradePatternTriplets, suit: -1},
		{pattern: upgradePatternSevenPairs, suit: -1},
	}
	postureThreat := 0.0
	for seats := p.opponents; seats != 0; seats &= seats - 1 {
		seat := bits.TrailingZeros32(seats)
		postureThreat += p.netSeats[seat].ready * p.intrinsicThreat(seat)
	}
	best := win
	bestPoints := float64(multiplier)*float64(p.active) + p.weights[weightSelfDrawMargin] +
		p.weights[weightThreatPosture]*postureThreat/math.Max(1, float64(p.active))
	for index := 0; index < len(actions); index++ {
		if actions[index].kind != policyKindDiscard {
			continue
		}
		tile := actions[index].a
		hand := p.hand
		hand.change(tile, -1)
		for _, route := range routes {
			draws := p.upgradeDraws(&hand, route, &p.available)
			limit := 2
			if route.pattern == upgradePatternFlush {
				limit = 3
			}
			if draws < 1 || draws > limit {
				continue
			}
			points := p.upgradeContinuation(&hand, route, draws, &p.available, p.position.wall, -1) -
				p.weights[weightEVRisk]*p.netDanger[tile]
			if points > bestPoints {
				best = index
				bestPoints = points
			}
		}
	}
	return best
}
