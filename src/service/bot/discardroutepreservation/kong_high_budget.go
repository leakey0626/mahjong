package discardroutepreservation

import (
	"context"

	"mahjong/src/constant"
	"mahjong/src/service/bot"
)

func isHighBudgetTurnKong(observation bot.Observation, actions []policyAction) bool {
	if observation.Phase != constant.HandPhasePlaying || observation.ActingSeat != observation.Seat ||
		observation.Seat < 0 || observation.Seat >= len(observation.Won) || observation.Won[observation.Seat] ||
		observation.OwnDrawn == nil || observation.WallRemaining <= 0 ||
		!observation.OwnHasDingque || !observation.OwnDingqueSuit.Valid() {
		return false
	}
	kong, discard := false, false
	for _, action := range actions {
		switch action.kind {
		case policyKindConcealedKong, policyKindAddedKong:
			kong = true
		case policyKindDiscard:
			discard = true
		default:
			return false
		}
	}
	return kong && discard
}

func (p *policy) chooseHighBudgetTurnKong(ctx context.Context, observation bot.Observation,
	actions []policyAction, incumbent int) int {
	if p.active == 0 || ctx.Err() != nil {
		return incumbent
	}
	ctx, cancel := highBudgetSearchContext(ctx)
	defer cancel()
	p.shapeSearch.ctx = ctx
	finalists := p.highBudgetKongFinalists(ctx, actions, incumbent)
	chosen := highBudgetRollout(ctx, observation, actions, finalists, incumbent, playHighBudgetTurnWorld)
	return highBudgetKongChoice(actions, incumbent, chosen)
}

// A kong review changes whether or what to kong. Keep the current action when
// two alternatives both decline the kong.
func highBudgetKongChoice(actions []policyAction, incumbent, chosen int) int {
	if policyIsKong(actions[incumbent].kind) || policyIsKong(actions[chosen].kind) {
		return chosen
	}
	return incumbent
}

// highBudgetKongFinalists keeps every offered kong and up to two strong
// discards. Compare the discards at the same horizon before spending rollout
// samples. Only the paired complete continuations compare kongs to discards.
func (p *policy) highBudgetKongFinalists(ctx context.Context, actions []policyAction, incumbent int) []highBudgetDiscard {
	search := p.newDiscardSearch()
	if ctx.Err() != nil {
		return nil
	}
	var ordinary [27]policyValue
	var discards []highBudgetDiscard
	finalists := make([]highBudgetDiscard, 0, len(actions))
	bestDistance := arenaUnreachable
	liveReady := false
	for index, action := range actions {
		switch action.kind {
		case policyKindConcealedKong, policyKindAddedKong:
			finalists = append(finalists, highBudgetDiscard{index: index})
		case policyKindDiscard:
			if ctx.Err() != nil {
				return nil
			}
			value := p.discard(&p.hand, action.a, false, false)
			ordinary[index] = value
			discards = append(discards, highBudgetDiscard{index: index})
			bestDistance = min(bestDistance, value.distance)
			liveReady = liveReady || (value.distance == 0 && value.copies > 0)
		}
	}
	var clock discardSettlementClock
	var terminal terminalDiscardForecast
	canDraw := p.position.wall >= search.circuit && search.mass > 0
	if canDraw {
		clock = search.settlementClock()
	} else {
		terminal = p.terminalForecast()
	}
	voidTiles := p.voidTiles(&p.hand)
	shortlist := discards[:0]
	for _, discard := range discards {
		if ctx.Err() != nil {
			return nil
		}
		index := discard.index
		value := ordinary[index]
		if index != incumbent && (value.distance > bestDistance || (liveReady && value.copies <= 0)) {
			continue
		}
		tile := actions[index].a
		voidLeft := voidTiles - arenaIntOf(tile/arenaRankCount == p.hand.voidSuit)
		switch {
		case voidLeft > 0:
			// With dingque still in hand, follow the forced-suit policy score.
			discard.points = value.score
		case canDraw:
			var root discardSearchRoot
			if !search.priceDiscardRoot(ctx, &root, tile, value.shapeBonus, clock) {
				return nil
			}
			discard.points = root.settlementValue
			if p.position.afterKong != 0 {
				discard.points -= search.danger(tile)
			}
		default:
			discard.points = p.terminalDiscardPoints(&p.hand, tile, &terminal)
		}
		shortlist = append(shortlist, discard)
	}
	return append(finalists, shortlistHighBudgetDiscards(shortlist, incumbent, 2)...)
}
