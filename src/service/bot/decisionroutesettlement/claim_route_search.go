package decisionroutesettlement

import (
	"context"
	"mahjong/src/service/bot"
	"math/bits"
)

const (
	claimRouteDiscardLimit = 3
	kongRouteDrawLimit     = 2
)

func (p *policy) chooseClaimRoutes(ctx context.Context, actions []policyAction, chosen int, pongWindow bool) int {
	if ctx.Err() != nil || p.position.wall <= 0 || p.active == 0 ||
		p.hand.voidSuit < 0 || p.voidTiles(&p.hand) != 0 {
		return chosen
	}
	var discards uint32
	pong, kong := false, false
	for _, action := range actions {
		switch action.kind {
		case policyKindHu:
			return chosen
		case policyKindDiscard:
			discards |= 1 << uint(action.a)
		case policyKindPong:
			pong = true
		default:
			kong = kong || policyIsKong(action.kind)
		}
	}

	if p.position.task == policyTaskTurn && !kong &&
		(pongWindow && p.position.afterPong != 0 || p.position.afterKong != 0) {
		followup := p
		if p.position.afterPong != 0 {
			// The claim and the resulting turn see the same completed meld.
			// Price both discards at the turn of the offered tile.
			branch := p.claimRouteWorld()
			branch.threat.turn--
			followup = &branch
		}
		discard, _ := followup.bestClaimRouteDiscard(ctx, &p.hand, discards)
		for index, action := range actions {
			if ctx.Err() == nil && action.kind == policyKindDiscard && action.a == discard {
				return index
			}
		}
		return chosen
	}
	if !pong && !kong {
		return chosen
	}
	if p.position.task == policyTaskClaim && p.position.claimFrom < 0 {
		return chosen
	}

	next := p.nextActiveSeat(p.position.seat)
	pass := policyWorst
	bestDiscard, discardPoints := -1, policyWorst
	if p.position.task == policyTaskClaim {
		pass = p.decisionRoutePoints(&p.hand, p.nextActiveSeat(p.position.claimFrom), p.position.wall, -1)
	} else {
		bestDiscard, discardPoints = p.bestClaimRouteDiscard(ctx, &p.hand, discards)
	}
	var values [27 + 2]float64
	for index, action := range actions {
		if ctx.Err() != nil {
			return chosen
		}
		points := policyWorst
		switch action.kind {
		case policyKindPass:
			points = pass
		case policyKindDiscard:
			if action.a == bestDiscard {
				points = discardPoints
			} else if index == chosen {
				hand := p.hand
				hand.change(action.a, -1)
				points = p.decisionRoutePoints(&hand, next, p.position.wall, action.a)
			}
		case policyKindPong:
			melded := p.hand
			melded.declare(action.a, action.kind)
			_, points = p.bestClaimRouteDiscard(ctx, &melded, 1<<27-1)
		case policyKindExposedKong, policyKindConcealedKong, policyKindAddedKong:
			if p.weights[weightKongReceipts] > 0 {
				points = p.claimRouteKong(ctx, action)
			}
		}
		if points > policyWorst && pass > policyWorst &&
			(action.kind == policyKindPong || action.kind == policyKindExposedKong) {
			// If another player wins on the offer, declaring and passing lead
			// to the same continuation, so only price the unblocked difference.
			points = pass + p.pongUnblockedChance(action.a)*(points-pass)
		}
		values[index] = points
	}
	if ctx.Err() != nil || values[chosen] == policyWorst {
		return chosen
	}
	best := chosen
	bestEdge := 0.0
	for index, points := range values[:len(actions)] {
		margin := max(discardSearchReplaceGap, p.weights[weightEVEdge])
		if policyIsKong(actions[index].kind) || policyIsKong(actions[chosen].kind) {
			margin = max(margin, p.weights[weightKongEdge]/max(0.05, p.weights[weightKongReceipts]))
		}
		if edge := points - values[chosen] - margin; edge > bestEdge {
			best, bestEdge = index, edge
		}
	}
	return best
}

// The same legal continuation is used before declaring Pong and on the
// following discard turn. The static score considers every hand shape and
// narrows the more expensive settlement search to the most viable discards.
func (p *policy) bestClaimRouteDiscard(ctx context.Context, hand *handState, legal uint32) (int, float64) {
	type rankedDiscard struct {
		tile  int
		score float64
	}
	var ranked [claimRouteDiscardLimit]rankedDiscard
	count := 0
	forced := p.voidTiles(hand) > 0
	for tiles := legal; tiles != 0; tiles &= tiles - 1 {
		if ctx.Err() != nil {
			return -1, policyWorst
		}
		tile := bits.TrailingZeros32(tiles)
		if hand.tiles[tile] == 0 || (forced && tile/arenaRankCount != hand.voidSuit) {
			continue
		}
		option := rankedDiscard{tile, p.discard(hand, tile, false, true).score}
		if count < len(ranked) {
			ranked[count] = option
			count++
		} else if option.score > ranked[count-1].score {
			ranked[count-1] = option
		} else {
			continue
		}
		for index := count - 1; index > 0 && ranked[index].score > ranked[index-1].score; index-- {
			ranked[index], ranked[index-1] = ranked[index-1], ranked[index]
		}
	}
	next := p.nextActiveSeat(p.position.seat)
	best, bestPoints := -1, policyWorst
	for _, option := range ranked[:count] {
		if ctx.Err() != nil {
			return -1, policyWorst
		}
		hand.change(option.tile, -1)
		points := p.decisionRoutePoints(hand, next, p.position.wall, option.tile)
		hand.change(option.tile, 1)
		if points > policyWorst && (best < 0 || points > bestPoints+discardSearchReplaceGap) {
			best, bestPoints = option.tile, points
		}
	}
	return best, bestPoints
}

func (p *policy) claimRouteWorld() policy {
	branch := policy{
		position: p.position, weights: p.weights, hand: p.hand, threat: p.threat,
		available: p.available, drawBias: p.drawBias, unseen: p.unseen, active: p.active,
		claimDiscardTile: p.claimDiscardTile, shapeSearch: allShapeSearch{ctx: p.shapeSearch.ctx},
	}
	for seat := range branch.netSeats {
		branch.netSeats[seat].selfDrawTax = -1
	}
	if p.calibratedDanger != nil {
		branch.calibratedDanger = &calibratedDiscardDanger{model: p.calibratedDanger.model}
	}
	return branch
}

func (p *policy) claimRouteKong(ctx context.Context, action policyAction) float64 {
	melded := p.hand
	melded.declare(action.a, action.kind)
	search := p.newDiscardSearch()
	wall := p.position.wall - 1
	type replacementBranch struct {
		draw, discard int
		priority      float64
		copies, value float64
	}
	var upgrades [kongRouteDrawLimit]replacementBranch
	upgradeCount := 0
	expected, mass := 0.0, 0.0
	for draw := range melded.tiles {
		if ctx.Err() != nil {
			return policyWorst
		}
		retained := 0
		if p.weights[weightReadStock] <= 0 {
			retained = p.threat.exchangeRetained[draw]
		}
		copies := p.drawCopies(draw, retained)
		if copies <= 0 || melded.tiles[draw]+melded.meldTiles[draw] >= 4 {
			continue
		}
		branch := search.afterDraw(&melded, draw, wall, -1)
		points := branch.value
		if branch.count == 0 {
			// The ordinary leaf includes self-draw. A winning replacement
			// adds another fan for kan-shang-hua.
			points *= 2
		} else if wall == 0 {
			points = p.kongLastReplacementPoints(&melded, draw)
		} else {
			threat := p.kongReplacementThreat(draw, wall)
			afterKongPoints := func(reply discardSearchReply) float64 {
				// Remove the ordinary leaf's pre-replacement risk. The
				// known draw and the next turn change the actual offer risk.
				return reply.value + search.danger(reply.tile) - 2*p.claimDiscardDanger(&threat, reply.tile)
			}
			reply := branch.replies[0]
			points = afterKongPoints(reply)
			for _, alternate := range branch.replies[1:branch.count] {
				if value := afterKongPoints(alternate); value > points {
					reply, points = alternate, value
				}
			}
			if wall > p.active {
				after := melded
				after.change(draw, 1)
				after.change(reply.tile, -1)
				distance := after.distance()
				if distance > 0 && distance <= 2 {
					option := replacementBranch{draw, reply.tile, copies / float64(distance), copies, points}
					if upgradeCount < len(upgrades) {
						upgrades[upgradeCount] = option
						upgradeCount++
					} else if option.priority > upgrades[upgradeCount-1].priority {
						upgrades[upgradeCount-1] = option
					}
					if upgradeCount == len(upgrades) && upgrades[1].priority > upgrades[0].priority {
						upgrades[0], upgrades[1] = upgrades[1], upgrades[0]
					}
				}
			}
		}
		expected += copies * points
		mass += copies
	}
	if mass <= 0 {
		return policyWorst
	}
	for _, upgrade := range upgrades[:upgradeCount] {
		if ctx.Err() != nil {
			return policyWorst
		}
		branch := p.kongReplacementWorld(upgrade.draw, wall)
		hand := melded
		hand.change(upgrade.draw, 1)
		hand.change(upgrade.discard, -1)
		points := branch.decisionRoutePoints(&hand, search.next, wall, upgrade.discard)
		expected += upgrade.copies * max(0, points-upgrade.value)
	}
	return p.kongReceiptWithReplacement(action, expected/mass, p.claimRouteRobbedKongPoints)
}

func (p *policy) claimRouteRobbedKongPoints(hand *handState, winners uint32) float64 {
	if hand.distance() == 0 {
		next := p.nextActiveSeat(p.position.seat)
		return p.kongReadyContinuation(hand, next, p.position.wall, -1, winners)
	}
	branch := p.claimRouteWorld()
	branch.active -= bits.OnesCount32(winners)
	if branch.active <= 0 {
		return 0
	}
	position := *p.position
	for seats := winners; seats != 0; seats &= seats - 1 {
		seat := bits.TrailingZeros32(seats)
		position.players[seat].won = 1
		branch.threat.opponents[seat].won = true
	}
	branch.position = &position
	if strength := p.weights[weightReadWall]; strength > 0 {
		branch.updateWallBias(strength)
	}
	next := branch.nextActiveSeat(position.seat)
	return branch.decisionRoutePoints(hand, next, position.wall, -1)
}

func (p *policy) kongLastReplacementPoints(hand *handState, draw int) float64 {
	branch := p.kongReplacementWorld(draw, 0)
	drawn := *hand
	drawn.change(draw, 1)
	forced := branch.voidTiles(&drawn) > 0
	forecast := branch.terminalForecast()
	best := policyWorst
	for tile, count := range drawn.tiles {
		if count > 0 && (!forced || tile/arenaRankCount == drawn.voidSuit) {
			best = max(best, branch.terminalDiscardPoints(&drawn, tile, &forecast))
		}
	}
	return best
}

func (p *policy) kongReplacementWorld(draw, wall int) policy {
	branch := p.claimRouteWorld()
	position := *p.position
	position.wall, position.drawn, position.afterKong = wall, draw, 1
	position.turn++
	branch.position = &position
	branch.threat = p.kongReplacementThreat(draw, wall)
	branch.available[draw]--
	branch.unseen--
	if strength := p.weights[weightReadWall]; strength > 0 {
		branch.updateWallBias(strength)
	}
	return branch
}

func (p *policy) kongReplacementThreat(draw, wall int) defenseContext {
	threat := p.threat
	threat.wall = wall
	threat.turn++
	threat.visible[draw]++
	if threat.readStrength > 0 {
		defenseInferSuits(&threat)
	}
	return threat
}

func (p *policy) claimDiscardDanger(threat *defenseContext, tile int) float64 {
	points := 0.0
	for seat := range threat.opponents {
		risk := defenseRiskOf(threat, seat, tile)
		if p.calibratedDanger == nil {
			points += risk.probability * risk.points
		} else {
			forecast := bot.DiscardDefenseForecast{Probability: risk.probability, Points: risk.points}
			points += p.calibratedDanger.model.ExpectedLoss(threat.wall, forecast)
		}
	}
	return p.weights[weightEVRisk] * points
}
