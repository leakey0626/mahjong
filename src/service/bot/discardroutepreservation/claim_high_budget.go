package discardroutepreservation

import (
	"context"
	"math"
	"slices"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/service/bot"
)

const highBudgetPongDiscardRisk = 0.35

func isHighBudgetExposedKong(observation bot.Observation, actions []policyAction) bool {
	window := observation.CurrentClaimWindow
	if observation.Phase != constant.HandPhaseClaiming || observation.WallRemaining <= 0 || window == nil ||
		observation.Seat < 0 || observation.Seat >= len(observation.Won) || observation.Won[observation.Seat] ||
		window.Responded || window.RobKong || !window.Tile.Valid() || window.FromSeat < 0 ||
		window.FromSeat >= len(observation.Won) || window.FromSeat == observation.Seat || observation.Won[window.FromSeat] {
		return false
	}
	kong := false
	for _, action := range actions {
		switch action.kind {
		case policyKindExposedKong:
			kong = true
		case policyKindPass, policyKindPong:
		default:
			return false
		}
	}
	return kong && len(actions) >= 2
}

func (e *Engine) chooseHighBudgetClaim(ctx context.Context, p *policy, observation bot.Observation, actions []policyAction, incumbent int, focus policyKind) int {
	var choices [4]highBudgetDiscard
	if len(actions) < 2 || len(actions) > len(choices) || ctx.Err() != nil {
		return incumbent
	}
	ctx, cancel := highBudgetSearchContext(ctx)
	defer cancel()
	p.shapeSearch.ctx = ctx

	finalists := choices[:len(actions)]
	pongDiscard := -1
	for index, action := range actions {
		finalists[index].index = index
		if action.kind != policyKindPong {
			continue
		}
		// Use the same visible follow-up in every world where this pong succeeds.
		pongDiscard = e.highBudgetPongDiscard(ctx, observation)
		if pongDiscard < 0 || (focus == policyKindPong && !p.shouldRolloutPongPass(action.a, pongDiscard, incumbent == index)) {
			return incumbent
		}
	}
	chosen := highBudgetRollout(ctx, observation, actions, finalists, incumbent,
		func(ctx context.Context, world *highBudgetWorld, action policyAction) (float64, bool) {
			return playHighBudgetClaimWorld(ctx, world, action, pongDiscard)
		})
	switch focus {
	case policyKindHu:
		return highBudgetWinChoice(actions, incumbent, chosen)
	case policyKindExposedKong:
		return highBudgetKongChoice(actions, incumbent, chosen)
	default:
		return chosen
	}
}

func (p *policy) shouldRolloutPongPass(tile, discard int, incumbentPong bool) bool {
	melded := p.hand
	melded.declare(tile, policyKindPong)
	pass := p.evaluate(&p.hand, false)
	pong := p.discard(&melded, discard, false, true)
	pongScore := p.pongActionScore(&melded, tile, pong)
	closeShape := min(pass.distance, pong.distance) <= 2 && math.Abs(pongScore-pass.score) <= 0.65+0.55*p.pongFollowupStrength()
	search := p.newDiscardSearch()
	return closeShape || (incumbentPong && search.danger(discard) >= highBudgetPongDiscardRisk)
}

func (e *Engine) highBudgetPongDiscard(ctx context.Context, observation bot.Observation) int {
	post, ok := highBudgetPostPongObservation(observation)
	if !ok {
		return -1
	}
	followup, err := e.Decide(ctx, post)
	discard, valid := policyTileID(followup.Tile)
	if err != nil || !valid || followup.Kind != bot.TaskKindTurn || followup.ClaimKind != 0 || ctx.Err() != nil {
		return -1
	}
	return discard
}

func highBudgetPostPongObservation(observation bot.Observation) (bot.Observation, bool) {
	window := observation.CurrentClaimWindow
	if window == nil || window.FromSeat < 0 || window.FromSeat >= len(observation.Discards) {
		return bot.Observation{}, false
	}
	river := observation.Discards[window.FromSeat]
	if len(river) == 0 || river[len(river)-1] != window.Tile {
		return bot.Observation{}, false
	}
	tiles := make([]entity.Tile, 0, len(observation.OwnTiles))
	removed := 0
	for _, tile := range observation.OwnTiles {
		if tile == window.Tile && removed < 2 {
			removed++
			continue
		}
		tiles = append(tiles, tile)
	}
	if removed != 2 {
		return bot.Observation{}, false
	}
	observation.Phase = constant.HandPhasePlaying
	observation.TurnSeq = window.TurnSeq + 1
	observation.ActingSeat = observation.Seat
	observation.OwnDrawn = nil
	observation.OwnAfterKong = false
	observation.TurnOptions = nil
	observation.LastDiscard = nil
	observation.CurrentClaimWindow = nil
	observation.OwnTiles = tiles
	observation.TileCounts[observation.Seat] = len(tiles)
	observation.Discards[window.FromSeat] = river[:len(river)-1]
	observation.OwnMelds = append(slices.Clone(observation.OwnMelds), entity.Meld{
		Kind:     constant.MeldKindPong,
		FromSeat: window.FromSeat,
		Tiles:    []entity.Tile{window.Tile, window.Tile, window.Tile},
	})
	observation.Melds[observation.Seat] = observation.OwnMelds
	return observation, true
}
