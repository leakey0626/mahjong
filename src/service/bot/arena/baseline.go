package arena

import (
	"context"
	"errors"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/service/bot"
)

// Mechanical 是最小基线：最少花色换牌和定缺、有缺打缺、只胡不碰杠。
type Mechanical struct{}

// Decide 实现 bot.Decider 的机械决策。
func (Mechanical) Decide(_ context.Context, observation bot.Observation) (bot.Decision, error) {
	switch observation.Phase {
	case constant.HandPhaseExchange:
		var tiles [constant.ExchangeTileCount]entity.Tile
		if copy(tiles[:], entity.SmallestSuitExchange(observation.OwnTiles)) != len(tiles) {
			return bot.Decision{}, errors.New("mechanical decider has no exchange")
		}
		return bot.Decision{Kind: bot.TaskKindExchange, ExchangeTiles: tiles}, nil
	case constant.HandPhaseDingque:
		return bot.Decision{Kind: bot.TaskKindDingque, Suit: leastCountSuit(observation.OwnTiles)}, nil
	case constant.HandPhasePlaying:
		if observation.ActingSeat != observation.Seat {
			return bot.Decision{}, errors.New("mechanical decider is not acting")
		}
		for _, option := range observation.TurnOptions {
			if option.Kind == constant.ClaimKindHu {
				return bot.Decision{Kind: bot.TaskKindTurn, ClaimKind: constant.ClaimKindHu, Tile: option.Tile}, nil
			}
		}
		tile, ok := mechanicalDiscard(observation)
		if !ok {
			return bot.Decision{}, errors.New("mechanical decider has no discard")
		}
		return bot.Decision{Kind: bot.TaskKindTurn, Tile: tile}, nil
	case constant.HandPhaseClaiming:
		window := observation.CurrentClaimWindow
		if window == nil {
			return bot.Decision{}, errors.New("mechanical decider has no claim window")
		}
		for _, option := range window.MyOptions {
			if option.Kind == constant.ClaimKindHu {
				return bot.Decision{Kind: bot.TaskKindClaim, ClaimKind: constant.ClaimKindHu, Tile: option.Tile}, nil
			}
		}
		return bot.Decision{Kind: bot.TaskKindClaim, ClaimKind: constant.ClaimKindPass, Tile: window.Tile}, nil
	default:
		return bot.Decision{}, errors.New("mechanical decider has no task")
	}
}

// FrozenProductionConfig 返回当前生产参数快照。
func FrozenProductionConfig() bot.Config {
	return bot.DefaultConfig()
}

func mechanicalDiscard(observation bot.Observation) (entity.Tile, bool) {
	if len(observation.OwnTiles) == 0 {
		return entity.Tile{}, false
	}
	if observation.OwnHasDingque {
		for _, current := range observation.OwnTiles {
			if current.Suit == observation.OwnDingqueSuit {
				return current, true
			}
		}
	}
	if observation.OwnDrawn != nil {
		return *observation.OwnDrawn, true
	}
	return observation.OwnTiles[0], true
}

func leastCountSuit(tiles []entity.Tile) constant.Suit {
	best := constant.SuitWan
	bestCount := entity.CountSuit(tiles, best)
	for _, suit := range []constant.Suit{constant.SuitTiao, constant.SuitTong} {
		if count := entity.CountSuit(tiles, suit); count < bestCount {
			best = suit
			bestCount = count
		}
	}
	return best
}
