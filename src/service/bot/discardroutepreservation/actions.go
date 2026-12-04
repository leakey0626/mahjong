package discardroutepreservation

import (
	"errors"

	"mahjong/src/constant"
	"mahjong/src/service/bot"
)

func policyTaskOf(phase constant.HandPhase) (policyTask, bool) {
	switch phase {
	case constant.HandPhaseExchange:
		return policyTaskExchange, true
	case constant.HandPhaseDingque:
		return policyTaskDingque, true
	case constant.HandPhasePlaying:
		return policyTaskTurn, true
	case constant.HandPhaseClaiming:
		return policyTaskClaim, true
	default:
		return 0, false
	}
}

func policyActionsFor(observation bot.Observation, task policyTask) ([]policyAction, error) {
	switch task {
	case policyTaskExchange:
		return policyExchangeActions(observation)
	case policyTaskDingque:
		return []policyAction{
			{kind: policyKindDingque, a: 0, b: -1, c: -1},
			{kind: policyKindDingque, a: 1, b: -1, c: -1},
			{kind: policyKindDingque, a: 2, b: -1, c: -1},
		}, nil
	case policyTaskTurn:
		return policyTurnActions(observation)
	case policyTaskClaim:
		return policyClaimActions(observation)
	}
	return nil, bot.ErrNoDecision
}

func policyHandCounts(observation bot.Observation) (arenaCounts, error) {
	var counts arenaCounts
	for _, tile := range observation.OwnTiles {
		id, ok := policyTileID(tile)
		if !ok {
			return arenaCounts{}, errors.New("bot observation has invalid own tile")
		}
		counts[id]++
		if counts[id] > constant.CopiesPerTile {
			return arenaCounts{}, errors.New("bot observation has too many copies of a tile")
		}
	}
	return counts, nil
}

func policyExchangeActions(observation bot.Observation) ([]policyAction, error) {
	counts, err := policyHandCounts(observation)
	if err != nil {
		return nil, err
	}
	var actions []policyAction
	for suit := 0; suit < 3; suit++ {
		var tiles []int
		for rank := 0; rank < 9; rank++ {
			if counts[suit*9+rank] > 0 {
				tiles = append(tiles, suit*9+rank)
			}
		}
		for first := 0; first < len(tiles); first++ {
			for second := first; second < len(tiles); second++ {
				for third := second; third < len(tiles); third++ {
					a, b, c := tiles[first], tiles[second], tiles[third]
					if a == c {
						if counts[a] < 3 {
							continue
						}
					} else if a == b || b == c {
						pair := a
						if b == c {
							pair = b
						}
						if counts[pair] < 2 {
							continue
						}
					}
					actions = append(actions, policyAction{kind: policyKindExchange, a: a, b: b, c: c})
				}
			}
		}
	}
	if len(actions) == 0 {
		return nil, bot.ErrNoDecision
	}
	return actions, nil
}

func policyDrawnTile(observation bot.Observation) int {
	if observation.OwnDrawn == nil {
		return -1
	}
	id, ok := policyTileID(*observation.OwnDrawn)
	if !ok {
		return -1
	}
	return id
}

func policyTurnActions(observation bot.Observation) ([]policyAction, error) {
	counts, err := policyHandCounts(observation)
	if err != nil {
		return nil, err
	}
	drawn := policyDrawnTile(observation)
	var actions []policyAction
	for _, option := range observation.TurnOptions {
		if option.Kind != constant.ClaimKindHu {
			continue
		}
		tile := drawn
		if id, ok := policyTileID(option.Tile); ok {
			tile = id
		}
		actions = append(actions, policyAction{
			kind: policyKindHu, a: tile, b: -1, c: -1, multiplier: int(option.Multiplier),
		})
	}
	for _, option := range observation.TurnOptions {
		if option.Kind != constant.ClaimKindConcealedKong {
			continue
		}
		id, ok := policyTileID(option.Tile)
		if !ok {
			continue
		}
		actions = append(actions, policyAction{kind: policyKindConcealedKong, a: id, b: -1, c: -1})
	}
	for _, option := range observation.TurnOptions {
		if option.Kind != constant.ClaimKindAddedKong {
			continue
		}
		id, ok := policyTileID(option.Tile)
		if !ok {
			continue
		}
		actions = append(actions, policyAction{kind: policyKindAddedKong, a: id, b: -1, c: -1})
	}
	voidSuit := policyVoidSuit(observation.OwnDingqueSuit)
	hasVoid := false
	if voidSuit >= 0 {
		for tile := 0; tile < 27; tile++ {
			if counts[tile] > 0 && tile/9 == voidSuit {
				hasVoid = true
				break
			}
		}
	}
	for tile := 0; tile < 27; tile++ {
		if counts[tile] == 0 || (hasVoid && tile/9 != voidSuit) {
			continue
		}
		actions = append(actions, policyAction{kind: policyKindDiscard, a: tile, b: -1, c: -1})
	}
	if len(actions) == 0 {
		return nil, bot.ErrNoDecision
	}
	return actions, nil
}

func policyClaimActions(observation bot.Observation) ([]policyAction, error) {
	window := observation.CurrentClaimWindow
	if window == nil {
		return nil, bot.ErrNoDecision
	}
	tile, ok := policyTileID(window.Tile)
	if !ok {
		return nil, errors.New("bot observation has invalid claim tile")
	}
	var actions []policyAction
	for _, option := range window.MyOptions {
		switch option.Kind {
		case constant.ClaimKindHu:
			actions = append(actions, policyAction{
				kind: policyKindHu, a: tile, b: -1, c: -1, multiplier: int(option.Multiplier),
			})
		case constant.ClaimKindKong:
			actions = append(actions, policyAction{kind: policyKindExposedKong, a: tile, b: -1, c: -1})
		case constant.ClaimKindPong:
			actions = append(actions, policyAction{kind: policyKindPong, a: tile, b: -1, c: -1})
		}
	}
	actions = append(actions, policyAction{kind: policyKindPass, a: tile, b: -1, c: -1})
	return actions, nil
}

func policyDecision(observation bot.Observation, task policyTask, actions []policyAction, index int) (bot.Decision, error) {
	if index < 0 || index >= len(actions) {
		return bot.Decision{}, bot.ErrNoDecision
	}
	action := actions[index]
	switch task {
	case policyTaskExchange:
		decision := bot.Decision{Kind: bot.TaskKindExchange}
		ids := [constant.ExchangeTileCount]int{action.a, action.b, action.c}
		for position, id := range ids {
			if id < 0 || id >= 27 {
				return bot.Decision{}, bot.ErrNoDecision
			}
			decision.ExchangeTiles[position] = tileFromPolicyID(id)
		}
		return decision, nil
	case policyTaskDingque:
		if action.a < 0 || action.a >= int(constant.SuitCount) {
			return bot.Decision{}, bot.ErrNoDecision
		}
		return bot.Decision{Kind: bot.TaskKindDingque, Suit: constant.Suit(action.a + 1)}, nil
	case policyTaskTurn:
		if action.a < 0 || action.a >= 27 {
			return bot.Decision{}, bot.ErrNoDecision
		}
		tile := tileFromPolicyID(action.a)
		switch action.kind {
		case policyKindDiscard:
			return bot.Decision{Kind: bot.TaskKindTurn, Tile: tile}, nil
		case policyKindHu:
			return bot.Decision{Kind: bot.TaskKindTurn, ClaimKind: constant.ClaimKindHu, Tile: tile}, nil
		case policyKindConcealedKong:
			return bot.Decision{Kind: bot.TaskKindTurn, ClaimKind: constant.ClaimKindConcealedKong, Tile: tile}, nil
		case policyKindAddedKong:
			return bot.Decision{Kind: bot.TaskKindTurn, ClaimKind: constant.ClaimKindAddedKong, Tile: tile}, nil
		default:
			return bot.Decision{}, bot.ErrNoDecision
		}
	case policyTaskClaim:
		window := observation.CurrentClaimWindow
		if window == nil {
			return bot.Decision{}, bot.ErrNoDecision
		}
		var kind constant.ClaimKind
		switch action.kind {
		case policyKindHu:
			kind = constant.ClaimKindHu
		case policyKindExposedKong:
			kind = constant.ClaimKindKong
		case policyKindPong:
			kind = constant.ClaimKindPong
		case policyKindPass:
			kind = constant.ClaimKindPass
		default:
			return bot.Decision{}, bot.ErrNoDecision
		}
		return bot.Decision{Kind: bot.TaskKindClaim, ClaimKind: kind, Tile: window.Tile}, nil
	}
	return bot.Decision{}, bot.ErrNoDecision
}
