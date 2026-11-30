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

// FrozenProductionConfig returns the current production benchmark snapshot.
func FrozenProductionConfig() bot.Config {
	return FrozenBalancedV10Config()
}

// FrozenBalancedV10Config preserves the balanced-v10 strategy for comparisons.
func FrozenBalancedV10Config() bot.Config {
	config := FrozenBalancedV9Config()
	config.Version = "balanced-v10"
	config.EnablePatternPayout = true
	config.PatternPayoutWeight = 1.75
	config.PatternPayoutMinWall = 24
	config.PatternPayoutMaxShanten = 2
	config.PatternPayoutCap = 8
	config.PatternTripletWeight = 4.5
	config.PatternSevenPairsWeight = 1.55
	config.PatternJingouWeight = 1
	config.PatternFlushWeight = 1.45
	config.EnableSuitSupply = true
	config.SuitSupplyScale = 1
	config.SuitSupplyCap = 1.6
	config.Claim.PatternPongBonus = 4
	config.WinPolicy = &bot.WinPolicyConfig{
		MinWall:                        arenaIntPtr(18),
		MaxImmediateMultiplierRon:      arenaInt64Ptr(1),
		MaxImmediateMultiplierSelfDraw: arenaInt64Ptr(2),
		MinUpgradeMultiple:             arenaFloat64Ptr(2),
		MinEdge:                        arenaFloat64Ptr(0.5),
		Rollouts:                       arenaIntPtr(16),
		MinUpgradeRate:                 arenaFloat64Ptr(0.125),
		UseLowerBound:                  arenaBoolPtr(true),
		BreakTenpaiCandidates:          arenaIntPtr(1),
		FanAwareRollout:                arenaBoolPtr(true),
	}
	return config
}

// FrozenBalancedV9Config preserves the balanced-v9 strategy for comparisons.
func FrozenBalancedV9Config() bot.Config {
	config := FrozenBalancedV8Config()
	config.Version = "balanced-v9"
	config.FanWeight = 4
	config.ClaimMargin = 2
	config.FanPotentialWeight = 4
	config.Danger.ExactScale = 2
	config.Danger.PayoutScale = 0.5
	config.Danger.ExactWallThreshold = 16
	config.Endgame.DangerWeight = 0
	config.WinPolicy = nil
	return config
}

// FrozenHumanLikeConfig approximates an aggressive human who protects big hands.
func FrozenHumanLikeConfig() bot.Config {
	config := FrozenBalancedV8Config()
	config.Version = "human-like"
	config.FanWeight = 6
	config.ClaimMargin = 3
	config.FanPotentialWeight = 6
	config.Danger.PayoutScale = 0.1
	config.Endgame.DangerWeight = 0.3
	config.WinPolicy = &bot.WinPolicyConfig{
		MinWall:                        arenaIntPtr(8),
		MaxImmediateMultiplierRon:      arenaInt64Ptr(8),
		MaxImmediateMultiplierSelfDraw: arenaInt64Ptr(4),
		MinUpgradeMultiple:             arenaFloat64Ptr(1.5),
		MinEdge:                        arenaFloat64Ptr(0.3),
		Rollouts:                       arenaIntPtr(16),
		MinUpgradeRate:                 arenaFloat64Ptr(0.10),
		UseLowerBound:                  arenaBoolPtr(true),
		BreakTenpaiCandidates:          arenaIntPtr(1),
		FanAwareRollout:                arenaBoolPtr(true),
	}
	return config
}

func arenaIntPtr(value int) *int { return &value }

func arenaInt64Ptr(value int64) *int64 { return &value }

func arenaFloat64Ptr(value float64) *float64 { return &value }

func arenaBoolPtr(value bool) *bool { return &value }

// FrozenBalancedV8Config preserves the balanced-v8 strategy for comparisons.
func FrozenBalancedV8Config() bot.Config {
	config := FrozenBalancedV7Config()
	config.Version = "balanced-v8"
	config.Endgame.Mode = "dict"
	return config
}

// FrozenBalancedV7Config preserves the balanced-v7 strategy for comparisons.
func FrozenBalancedV7Config() bot.Config {
	config := FrozenBalancedV6Config()
	config.Version = "balanced-v7"
	config.EnableLiveWaitValue = true
	config.Claim.SkippedDrawWeight = 0.75
	config.Race.MeldPressureDiscount = 0.5
	return config
}

// FrozenBalancedV6Config preserves the balanced-v6 strategy for comparisons.
func FrozenBalancedV6Config() bot.Config {
	config := FrozenBalancedV5Config()
	config.Version = "balanced-v6"
	config.FanWeight = 4
	config.EnableShapeDingque = true
	config.FanPotentialMaxShanten = 4
	config.Budget.ExchangeSamples = 16
	return config
}

// FrozenBalancedV5Config preserves the balanced-v5 strategy for comparisons.
func FrozenBalancedV5Config() bot.Config {
	config := FrozenBalancedV4Config()
	config.Version = "balanced-v5"
	config.EnableSmartExchange = true
	config.FanWeight = 10
	config.FanPotentialWeight = 4
	return config
}

// FrozenBalancedV4Config preserves the previous production strategy for comparisons.
func FrozenBalancedV4Config() bot.Config {
	config := FrozenBalancedV3Config()
	config.Version = "balanced-v4"
	config.EnableCorrectSevenPairs = true
	config.EnablePatternTargets = true
	return config
}

// FrozenBalancedV3Config preserves the production benchmark before later changes.
func FrozenBalancedV3Config() bot.Config {
	return bot.Config{
		Version:             "balanced-v3",
		DefenseWeight:       1.4,
		FanWeight:           4.0,
		ClaimMargin:         2.0,
		KongRiskAverse:      1.0,
		TenpaiBonus:         5,
		EndgameRiskWeight:   1.0,
		WallLowThreshold:    6,
		EnableClaims:        true,
		EnableKongs:         true,
		EnablePreemption:    true,
		EnableEndgameEV:     true,
		EnableDingqueMC:     false,
		ThreatMeldWeight:    0.06,
		ThreatDiscardWeight: 0,
		ThreatWallWeight:    0,
		ThreatCap:           0.6,
		ThreatMultiplier:    10,
		ClaimTempoBonus:     0,

		FanPotentialWeight:     1,
		FanPotentialMaxShanten: 2,
		WaitFanMode:            "max",
		WaitPayoutWeight:       0,

		Budget: bot.BudgetConfig{
			SafetySamples:   16,
			DingqueSamples:  24,
			KongSamples:     8,
			TopCandidates:   8,
			DingqueHorizon:  12,
			DecisionLimitMS: 5000,
		},
		PIMC: bot.PIMCConfig{
			Enabled:       false,
			Rollouts:      8,
			Depth:         16,
			TopCandidates: 3,
			TieWindow:     5,
		},
		Danger: bot.DangerConfig{
			Model:           "max",
			Sampling:        "uniform",
			MinSampleWeight: 0.05,
			ExactScale:      1,
			PongRiskWeight:  0.4,
			KongRiskWeight:  1.2,
		},
		Endgame: bot.EndgameConfig{
			Mode:       "rollout",
			Rollouts:   4,
			Candidates: 2,
		},
		Kong: bot.KongConfig{
			FullContinuation: true,
			TopCandidates:    4,
		},
		Lookahead: bot.LookaheadConfig{
			Enabled:       false,
			TieWindow:     0.5,
			Samples:       8,
			TopCandidates: 3,
		},
		Race: bot.RaceConfig{
			PayerScale: 1,
		},
	}
}

// FrozenBalancedV2Config 返回 balanced-v3 之前的冻结生产快照，作为回归对照。
func FrozenBalancedV2Config() bot.Config {
	config := FrozenBalancedV3Config()
	config.Version = "balanced-v2"
	config.FanPotentialWeight = 0
	config.Endgame.Mode = "dict"
	config.Endgame.Rollouts = 8
	config.Kong.FullContinuation = false
	return config
}

// FrozenAggressiveConfig 返回低防守、重番数与鸣牌的异构对手。
func FrozenAggressiveConfig() bot.Config {
	config := FrozenBalancedV3Config()
	config.Version = "aggressive"
	config.DefenseWeight = 0.5
	config.FanWeight = 6
	config.ClaimMargin = 1
	config.FanPotentialWeight = 2
	config.Endgame.Rollouts = 4
	config.Endgame.Candidates = 2
	return config
}

// FrozenHighFanConfig conserves closed shapes and pursues more valuable hands.
func FrozenHighFanConfig() bot.Config {
	config := FrozenBalancedV3Config()
	config.Version = "high-fan"
	config.DefenseWeight = 0.7
	config.FanWeight = 8
	config.FanPotentialWeight = 4
	config.FanPotentialMaxShanten = 3
	config.ClaimMargin = 4
	config.Budget.SafetySamples = 8
	config.Budget.TopCandidates = 6
	return config
}

// FrozenDefensiveConfig 返回高防守、低鸣牌的异构对手。
func FrozenDefensiveConfig() bot.Config {
	config := FrozenBalancedV3Config()
	config.Version = "defensive"
	config.DefenseWeight = 2.2
	config.FanWeight = 3
	config.ClaimMargin = 3
	config.FanPotentialWeight = 0
	config.Endgame.Rollouts = 8
	config.Endgame.Candidates = 2
	return config
}

// FrozenEfficiencyConfig 返回只比牌效率、关闭防守与鸣牌的冻结对照参数。
func FrozenEfficiencyConfig() bot.Config {
	config := FrozenBalancedV3Config()
	config.Version = "efficiency"
	config.DefenseWeight = 0
	config.EnableClaims = false
	config.EnableKongs = false
	config.EnablePreemption = false
	config.EndgameRiskWeight = 0
	config.FanPotentialWeight = 0
	config.Endgame.Mode = "dict"
	config.Endgame.Rollouts = 8
	config.Kong.FullContinuation = false
	return config
}

// EfficiencyConfig 返回只比牌效率、关闭防守与鸣牌的对照参数。
func EfficiencyConfig() bot.Config {
	return FrozenEfficiencyConfig()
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
