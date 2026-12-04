package decisionroutesettlement

import (
	"math"
	"math/bits"
)

var policyNoKongReceipt = math.Inf(-1)

func policyIsKong(kind policyKind) bool {
	return kind == policyKindExposedKong || kind == policyKindConcealedKong || kind == policyKindAddedKong
}

func (p *policy) kongReadyContinuation(hand *handState, next, wall, observed int, retired uint32) float64 {
	context := p.readyContext(hand, next, wall, observed, -1, nil, nil, nil, nil)
	context.opponents &= ^retired
	return arenaReadyQuick(&context)
}

func (p *policy) kongKeepReceipt(action policyAction) float64 {
	hand := p.hand
	if action.kind == policyKindPass {
		if p.position.claimFrom >= 0 && hand.distance() == 0 {
			return p.kongReadyContinuation(&hand, p.nextActiveSeat(p.position.claimFrom), p.position.wall, -1, 0)
		}
		return policyNoKongReceipt
	}
	discarded := action.a
	if action.kind == policyKindPong {
		hand.declare(action.a, policyKindPong)
		discarded = p.bestPongFollowup(&hand, action.a, nil, uint32(1<<27)-1).discard
	} else if action.kind != policyKindDiscard {
		return policyNoKongReceipt
	}
	if discarded < 0 {
		return policyNoKongReceipt
	}
	hand.change(discarded, -1)
	if hand.distance() != 0 || p.voidTiles(&hand) > 0 {
		return policyNoKongReceipt
	}
	lossFan := 1.0
	if action.kind == policyKindDiscard && p.position.afterKong != 0 {
		lossFan = 2
	}
	return p.kongReadyContinuation(&hand, p.nextActiveSeat(p.position.seat), p.position.wall, -1, 0) -
		lossFan*p.weights[weightEVRisk]*p.netDanger[discarded]
}

func (p *policy) kongReplacementReceipt(hand *handState) float64 {
	remainingWall := p.position.wall - 1
	next := p.nextActiveSeat(p.position.seat)
	mass := 0.0
	expected := 0.0
	for replacement := 0; replacement < 27; replacement++ {
		retained := 0
		if p.weights[weightReadStock] <= 0 {
			retained = p.threat.exchangeRetained[replacement]
		}
		copies := p.drawCopies(replacement, retained)
		if copies <= 0 || hand.tiles[replacement]+hand.meldTiles[replacement] >= 4 {
			continue
		}
		hand.change(replacement, 1)
		points := policyNoKongReceipt
		forced := replacement/9 == hand.voidSuit
		if !forced && hand.distance() < 0 {
			lastTile := 0
			if remainingWall == 0 {
				lastTile = 1
			}
			fan := arenaBaseFan(hand.tiles, hand.meldTiles, hand.melds, hand.exposed) + 2 + lastTile
			points = float64(p.active) * arenaEstimatedMultiplier(fan)
		} else {
			for discarded := 0; discarded < 27; discarded++ {
				if hand.tiles[discarded] == 0 || (forced && discarded != replacement) {
					continue
				}
				hand.change(discarded, -1)
				if hand.distance() == 0 {
					score := p.kongReadyContinuation(hand, next, remainingWall, replacement, 0) -
						2*p.weights[weightEVRisk]*p.netDanger[discarded]
					points = math.Max(points, score)
				}
				hand.change(discarded, 1)
			}
		}
		hand.change(replacement, -1)
		if points == policyNoKongReceipt {
			return policyNoKongReceipt
		}
		expected += copies * points
		mass += copies
	}
	if mass > 0 {
		return expected / mass
	}
	return policyNoKongReceipt
}

func (p *policy) kongReceiptValue(hand *handState, action policyAction) float64 {
	replacement := p.kongReplacementReceipt(hand)
	if replacement == policyNoKongReceipt {
		return policyNoKongReceipt
	}
	return p.kongReceiptWithReplacement(action, replacement, nil)
}

func (p *policy) kongReceiptWithReplacement(action policyAction, replacement float64,
	robbedPoints func(*handState, uint32) float64) float64 {
	if action.kind == policyKindExposedKong {
		return 2 + replacement
	}
	if action.kind == policyKindConcealedKong {
		return 2*float64(p.active) + replacement
	}

	robbed := p.hand
	robbed.change(action.a, -1)
	var risks [4]defenseRiskValue
	for seats := p.opponents; seats != 0; seats &= seats - 1 {
		seat := bits.TrailingZeros32(seats)
		risks[seat] = defenseRiskOf(&p.threat, seat, action.a)
	}
	next := p.nextActiveSeat(p.position.seat)
	expected := 0.0
	for winners := p.opponents; ; winners = (winners - 1) & p.opponents {
		chance := 1.0
		loss := 0.0
		for seats := p.opponents; seats != 0; seats &= seats - 1 {
			seat := bits.TrailingZeros32(seats)
			risk := risks[seat]
			if winners&(1<<uint(seat)) != 0 {
				chance *= risk.probability
				loss += 2 * p.weights[weightEVRisk] * risk.points
			} else {
				chance *= 1 - risk.probability
			}
		}
		if chance > 0 {
			var value float64
			if winners == 0 {
				value = float64(p.active) + replacement
			} else if robbedPoints == nil {
				value = p.kongReadyContinuation(&robbed, next, p.position.wall, -1, winners) - loss
			} else {
				value = robbedPoints(&robbed, winners) - loss
			}
			expected += chance * value
		}
		if winners == 0 {
			break
		}
	}
	return expected
}

func (p *policy) pickKongReceipts(original int, actions []policyAction) int {
	if p.position.wall <= 0 || p.active == 0 || p.voidTiles(&p.hand) > 0 {
		return original
	}
	type kongEntry struct {
		index int
		hand  handState
	}
	var kongs []kongEntry
	for index := range actions {
		action := actions[index]
		if !policyIsKong(action.kind) {
			continue
		}
		hand := p.hand
		hand.declare(action.a, action.kind)
		if hand.distance() == 0 {
			kongs = append(kongs, kongEntry{index: index, hand: hand})
		}
	}
	if len(kongs) == 0 {
		return original
	}

	p.initializeNetWorld()
	keepKong := policyIsKong(actions[original].kind)
	edge := math.Max(0.20, p.weights[weightKongEdge]/math.Max(0.05, p.weights[weightKongReceipts]))
	reference := policyNoKongReceipt
	if !keepKong {
		reference = p.kongKeepReceipt(actions[original])
	}
	if !keepKong && reference == policyNoKongReceipt {
		return original
	}
	preferred := policyNoKongReceipt
	result := original
	for _, entry := range kongs {
		value := p.kongReceiptValue(&entry.hand, actions[entry.index])
		if entry.index == original {
			reference = value
		} else if value > preferred {
			preferred = value
			result = entry.index
		}
	}
	if keepKong {
		for index := range actions {
			if policyIsKong(actions[index].kind) {
				continue
			}
			value := p.kongKeepReceipt(actions[index])
			if value > preferred {
				preferred = value
				result = index
			}
		}
	}
	if reference != policyNoKongReceipt && preferred > reference+edge {
		return result
	}
	return original
}

func (p *policy) kong(hand *handState, action policyAction) float64 {
	value := p.evaluate(hand, false)
	refundRisk := arenaClamp((float64(p.position.wall)+8.0)/(5+9*float64(value.distance)), 0.10, 1.0)
	payments := 2.0
	switch action.kind {
	case policyKindConcealedKong:
		payments = 2 * float64(p.active)
	case policyKindAddedKong:
		payments = float64(p.active)
	}
	robDanger := 0.0
	if action.kind == policyKindAddedKong {
		robDanger = defenseDanger(&p.threat, action.a)
		payments -= p.weights[weightDefense] * 1.6 * robDanger
	}
	transfer := max(0.0, payments) * refundRisk * 0.6
	score := value.score +
		p.weights[weightKongValue]*math.Log1p(transfer) +
		0.13*float64(arenaIntOf(p.position.wall > 0))
	continuation := p.weights[weightKongReplacement] > 0 || p.weights[weightRouteActions] > 0
	if !continuation || p.position.wall <= 0 || p.active == 0 {
		return score
	}
	replacement := 0.0
	if value.copies > 0 && p.voidTiles(hand) == 0 {
		live := math.Min(1.0, 5*value.copies/float64(max(p.unseen, 1)))
		earlyDraw := 0.0
		if action.kind == policyKindExposedKong {
			earlyDraw = 0.10
		}
		replacement = (0.32 + 0.48*live + earlyDraw) / (1 + 0.22*float64(max(value.distance, 0)))
		if p.hand.melds == 0 && arenaSevenPairsShanten(p.hand.pairs, p.hand.singles) <= 1 {
			replacement *= 0.40
		}
	}
	routeAdjustment := 0.0
	if p.weights[weightRouteActions] > 0 {
		after := 0.0
		if replacement > 0 {
			after = p.actionRouteValue(hand, value.distance)
		}
		before := 0.0
		if p.hand.melds == 0 && p.hand.pairs >= 4 && p.voidTiles(&p.hand) == 0 {
			before = 0.62 * arenaPairsPotential(p.hand.tiles, p.available, p.hand.voidSuit,
				max(1, p.hand.distance()), p.position.wall, p.active)
		}
		gain := 0.55 * replacement * after
		robScale := 1.0
		if replacement > 0 {
			robScale = 0.65
		}
		robLoss := p.weights[weightDefense] * 1.35 * robDanger
		loss := 0.60*math.Max(0, before-after) + robScale*robLoss
		routeAdjustment = p.weights[weightRouteActions] * arenaClamp(gain-loss, -1.2, 0.48)
	}
	return score + p.weights[weightKongReplacement]*replacement + routeAdjustment
}
