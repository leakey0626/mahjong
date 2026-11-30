package main

import (
	"fmt"
	"log"
	"math/rand"
	"strings"

	"mahjong/src/service/bot"
)

const (
	searchMargin   = 0.05
	searchPatience = 20
	searchSeed     = int64(20240601)
)

type floatParam struct {
	name       string
	values     []float64
	read       func(bot.Config) float64
	write      func(*bot.Config, float64)
	applicable func(bot.Config) bool
}

type toggleParam struct {
	name  string
	read  func(bot.Config) bool
	write func(*bot.Config, bool)
}

func tuningParameters() []floatParam {
	return []floatParam{
		{
			name:   "defense_weight",
			values: []float64{0, 0.15, 0.35, 0.7, 1.0, 1.4, 1.8, 2.2},
			read:   func(config bot.Config) float64 { return config.DefenseWeight },
			write:  func(config *bot.Config, value float64) { config.DefenseWeight = value },
		},
		{
			name:   "fan_weight",
			values: []float64{1, 2, 3, 4, 6, 8},
			read:   func(config bot.Config) float64 { return config.FanWeight },
			write:  func(config *bot.Config, value float64) { config.FanWeight = value },
		},
		{
			name:       "claim_margin",
			values:     []float64{0.35, 0.55, 0.8, 1.2, 2.0, 3.0, 4.0},
			read:       func(config bot.Config) float64 { return config.ClaimMargin },
			write:      func(config *bot.Config, value float64) { config.ClaimMargin = value },
			applicable: func(config bot.Config) bool { return config.EnableClaims },
		},
		{
			name:       "kong_risk_aversion",
			values:     []float64{0, 1, 2},
			read:       func(config bot.Config) float64 { return config.KongRiskAverse },
			write:      func(config *bot.Config, value float64) { config.KongRiskAverse = value },
			applicable: func(config bot.Config) bool { return config.EnableKongs },
		},
		{
			name:   "tenpai_bonus",
			values: []float64{0, 5, 10, 15, 20},
			read:   func(config bot.Config) float64 { return config.TenpaiBonus },
			write:  func(config *bot.Config, value float64) { config.TenpaiBonus = value },
		},
		{
			name:       "wall_low_threshold",
			values:     []float64{4, 6, 8, 10, 12, 16},
			read:       func(config bot.Config) float64 { return float64(config.WallLowThreshold) },
			write:      func(config *bot.Config, value float64) { config.WallLowThreshold = int(value) },
			applicable: func(config bot.Config) bool { return config.EnableEndgameEV },
		},
		{
			name:       "threat_meld_weight",
			values:     []float64{0.03, 0.06, 0.1},
			read:       func(config bot.Config) float64 { return config.ThreatMeldWeight },
			write:      func(config *bot.Config, value float64) { config.ThreatMeldWeight = value },
			applicable: func(config bot.Config) bool { return config.DefenseWeight > 0 },
		},
		{
			name:       "threat_discard_weight",
			values:     []float64{0, 0.015, 0.03},
			read:       func(config bot.Config) float64 { return config.ThreatDiscardWeight },
			write:      func(config *bot.Config, value float64) { config.ThreatDiscardWeight = value },
			applicable: func(config bot.Config) bool { return config.DefenseWeight > 0 },
		},
		{
			name:       "threat_wall_weight",
			values:     []float64{0, 0.1, 0.25},
			read:       func(config bot.Config) float64 { return config.ThreatWallWeight },
			write:      func(config *bot.Config, value float64) { config.ThreatWallWeight = value },
			applicable: func(config bot.Config) bool { return config.DefenseWeight > 0 },
		},
		{
			name:       "threat_multiplier",
			values:     []float64{10, 20, 30},
			read:       func(config bot.Config) float64 { return config.ThreatMultiplier },
			write:      func(config *bot.Config, value float64) { config.ThreatMultiplier = value },
			applicable: func(config bot.Config) bool { return config.DefenseWeight > 0 },
		},
		{
			name:       "claim_tempo_bonus",
			values:     []float64{0, 0.5, 1, 2},
			read:       func(config bot.Config) float64 { return config.ClaimTempoBonus },
			write:      func(config *bot.Config, value float64) { config.ClaimTempoBonus = value },
			applicable: func(config bot.Config) bool { return config.EnableClaims },
		},
		{
			name:   "fan_potential_weight",
			values: []float64{0, 0.5, 1, 2, 4, 6, 8},
			read:   func(config bot.Config) float64 { return config.FanPotentialWeight },
			write:  func(config *bot.Config, value float64) { config.FanPotentialWeight = value },
		},
		{
			name:       "fan_potential_max_shanten",
			values:     []float64{1, 2, 3, 4},
			read:       func(config bot.Config) float64 { return float64(config.FanPotentialMaxShanten) },
			write:      func(config *bot.Config, value float64) { config.FanPotentialMaxShanten = int(value) },
			applicable: func(config bot.Config) bool { return config.FanPotentialWeight > 0 },
		},
		{
			name:   "pattern_payout_weight",
			values: []float64{0, 1, 1.75, 2, 2.25, 3, 4, 6},
			read:   func(config bot.Config) float64 { return config.PatternPayoutWeight },
			write:  func(config *bot.Config, value float64) { config.PatternPayoutWeight = value },
			applicable: func(config bot.Config) bool {
				return config.EnablePatternPayout && config.EnablePatternTargets
			},
		},
		{
			name:   "pattern_payout_cap",
			values: []float64{0, 6, 8, 10, 12, 16},
			read:   func(config bot.Config) float64 { return config.PatternPayoutCap },
			write:  func(config *bot.Config, value float64) { config.PatternPayoutCap = value },
			applicable: func(config bot.Config) bool {
				return config.EnablePatternPayout && config.EnablePatternTargets
			},
		},
		{
			name:   "pattern_payout_min_wall",
			values: []float64{0, 8, 12, 16, 20, 24},
			read:   func(config bot.Config) float64 { return float64(config.PatternPayoutMinWall) },
			write:  func(config *bot.Config, value float64) { config.PatternPayoutMinWall = int(value) },
			applicable: func(config bot.Config) bool {
				return config.EnablePatternPayout && config.EnablePatternTargets
			},
		},
		{
			name:   "pattern_payout_max_shanten",
			values: []float64{1, 2, 3, 4},
			read:   func(config bot.Config) float64 { return float64(config.PatternPayoutMaxShanten) },
			write:  func(config *bot.Config, value float64) { config.PatternPayoutMaxShanten = int(value) },
			applicable: func(config bot.Config) bool {
				return config.EnablePatternPayout && config.EnablePatternTargets
			},
		},
		{
			name:   "pattern_triplet_weight",
			values: []float64{0, 1, 2, 3.5, 4.5, 5},
			read:   func(config bot.Config) float64 { return config.PatternTripletWeight },
			write:  func(config *bot.Config, value float64) { config.PatternTripletWeight = value },
			applicable: func(config bot.Config) bool {
				return config.EnablePatternPayout && config.EnablePatternTargets
			},
		},
		{
			name:   "pattern_seven_pairs_weight",
			values: []float64{0, 0.5, 1, 1.5, 1.55, 2.5},
			read:   func(config bot.Config) float64 { return config.PatternSevenPairsWeight },
			write:  func(config *bot.Config, value float64) { config.PatternSevenPairsWeight = value },
			applicable: func(config bot.Config) bool {
				return config.EnablePatternPayout && config.EnablePatternTargets
			},
		},
		{
			name:   "pattern_jingou_weight",
			values: []float64{0, 0.5, 1, 1.5, 2.5},
			read:   func(config bot.Config) float64 { return config.PatternJingouWeight },
			write:  func(config *bot.Config, value float64) { config.PatternJingouWeight = value },
			applicable: func(config bot.Config) bool {
				return config.EnablePatternPayout && config.EnablePatternTargets
			},
		},
		{
			name:   "pattern_flush_weight",
			values: []float64{0, 0.5, 1, 1.1, 1.45, 1.5, 2},
			read:   func(config bot.Config) float64 { return config.PatternFlushWeight },
			write:  func(config *bot.Config, value float64) { config.PatternFlushWeight = value },
			applicable: func(config bot.Config) bool {
				return config.EnablePatternPayout && config.EnablePatternTargets
			},
		},
		{
			name:       "suit_supply_scale",
			values:     []float64{0, 0.5, 1, 1.5, 2},
			read:       func(config bot.Config) float64 { return config.SuitSupplyScale },
			write:      func(config *bot.Config, value float64) { config.SuitSupplyScale = value },
			applicable: func(config bot.Config) bool { return config.EnableSuitSupply },
		},
		{
			name:       "suit_supply_cap",
			values:     []float64{1, 1.2, 1.6, 2, 3},
			read:       func(config bot.Config) float64 { return config.SuitSupplyCap },
			write:      func(config *bot.Config, value float64) { config.SuitSupplyCap = value },
			applicable: func(config bot.Config) bool { return config.EnableSuitSupply },
		},
		{
			name:   "claim_pattern_pong_bonus",
			values: []float64{0, 1, 2, 4, 6},
			read:   func(config bot.Config) float64 { return config.Claim.PatternPongBonus },
			write:  func(config *bot.Config, value float64) { config.Claim.PatternPongBonus = value },
			applicable: func(config bot.Config) bool {
				return config.EnableClaims && config.EnablePatternPayout
			},
		},
		{
			name:   "wait_payout_weight",
			values: []float64{0, 0.5, 1, 2},
			read:   func(config bot.Config) float64 { return config.WaitPayoutWeight },
			write:  func(config *bot.Config, value float64) { config.WaitPayoutWeight = value },
		},
		{
			name:       "danger_exact_scale",
			values:     []float64{0.5, 1, 2},
			read:       func(config bot.Config) float64 { return config.Danger.ExactScale },
			write:      func(config *bot.Config, value float64) { config.Danger.ExactScale = value },
			applicable: func(config bot.Config) bool { return config.Danger.Model == "exact" },
		},
		{
			name:       "danger_payout_scale",
			values:     []float64{0, 0.1, 0.2, 0.4},
			read:       func(config bot.Config) float64 { return config.Danger.PayoutScale },
			write:      func(config *bot.Config, value float64) { config.Danger.PayoutScale = value },
			applicable: func(config bot.Config) bool { return config.DefenseWeight > 0 },
		},
		{
			name:       "danger_exact_wall_threshold",
			values:     []float64{0, 4, 8, 12},
			read:       func(config bot.Config) float64 { return float64(config.Danger.ExactWallThreshold) },
			write:      func(config *bot.Config, value float64) { config.Danger.ExactWallThreshold = int(value) },
			applicable: func(config bot.Config) bool { return config.DefenseWeight > 0 },
		},
		{
			name:       "race_payer_scale",
			values:     []float64{0.5, 1},
			read:       func(config bot.Config) float64 { return config.Race.PayerScale },
			write:      func(config *bot.Config, value float64) { config.Race.PayerScale = value },
			applicable: func(config bot.Config) bool { return config.Race.Enabled },
		},
		{
			name:       "danger_pong_risk_weight",
			values:     []float64{0, 0.2, 0.4},
			read:       func(config bot.Config) float64 { return config.Danger.PongRiskWeight },
			write:      func(config *bot.Config, value float64) { config.Danger.PongRiskWeight = value },
			applicable: func(config bot.Config) bool { return config.DefenseWeight > 0 },
		},
		{
			name:       "danger_kong_risk_weight",
			values:     []float64{0, 0.6, 1.2},
			read:       func(config bot.Config) float64 { return config.Danger.KongRiskWeight },
			write:      func(config *bot.Config, value float64) { config.Danger.KongRiskWeight = value },
			applicable: func(config bot.Config) bool { return config.DefenseWeight > 0 },
		},
		{
			name:       "danger_discard_same_kind_penalty",
			values:     []float64{0, 0.25, 0.5, 0.75},
			read:       func(config bot.Config) float64 { return config.Danger.DiscardSameKindPenalty },
			write:      func(config *bot.Config, value float64) { config.Danger.DiscardSameKindPenalty = value },
			applicable: func(config bot.Config) bool { return config.Danger.Sampling == "conditioned" },
		},
		{
			name:       "danger_discard_suit_penalty",
			values:     []float64{0, 0.15, 0.3, 0.5},
			read:       func(config bot.Config) float64 { return config.Danger.DiscardSuitPenalty },
			write:      func(config *bot.Config, value float64) { config.Danger.DiscardSuitPenalty = value },
			applicable: func(config bot.Config) bool { return config.Danger.Sampling == "conditioned" },
		},
		{
			name:       "danger_meld_suit_boost",
			values:     []float64{0, 0.25, 0.5, 0.75},
			read:       func(config bot.Config) float64 { return config.Danger.MeldSuitBoost },
			write:      func(config *bot.Config, value float64) { config.Danger.MeldSuitBoost = value },
			applicable: func(config bot.Config) bool { return config.Danger.Sampling == "conditioned" },
		},
		{
			name:       "danger_suji_penalty",
			values:     []float64{0, 0.2, 0.4, 0.6},
			read:       func(config bot.Config) float64 { return config.Danger.SujiPenalty },
			write:      func(config *bot.Config, value float64) { config.Danger.SujiPenalty = value },
			applicable: func(config bot.Config) bool { return config.DefenseWeight > 0 },
		},
		{
			name:       "danger_visible_wall_penalty",
			values:     []float64{0, 0.2, 0.4},
			read:       func(config bot.Config) float64 { return config.Danger.VisibleWallPenalty },
			write:      func(config *bot.Config, value float64) { config.Danger.VisibleWallPenalty = value },
			applicable: func(config bot.Config) bool { return config.DefenseWeight > 0 },
		},
		{
			name:       "danger_progress_weight",
			values:     []float64{0, 0.5, 1, 2},
			read:       func(config bot.Config) float64 { return config.Danger.ProgressWeight },
			write:      func(config *bot.Config, value float64) { config.Danger.ProgressWeight = value },
			applicable: func(config bot.Config) bool { return config.DefenseWeight > 0 },
		},
		{
			name:       "lookahead_tie_window",
			values:     []float64{0.3, 0.5, 1.0},
			read:       func(config bot.Config) float64 { return config.Lookahead.TieWindow },
			write:      func(config *bot.Config, value float64) { config.Lookahead.TieWindow = value },
			applicable: func(config bot.Config) bool { return config.Lookahead.Enabled },
		},
		{
			name:       "lookahead_samples",
			values:     []float64{4, 8, 16},
			read:       func(config bot.Config) float64 { return float64(config.Lookahead.Samples) },
			write:      func(config *bot.Config, value float64) { config.Lookahead.Samples = int(value) },
			applicable: func(config bot.Config) bool { return config.Lookahead.Enabled },
		},
		{
			name:       "lookahead_top_candidates",
			values:     []float64{2, 3},
			read:       func(config bot.Config) float64 { return float64(config.Lookahead.TopCandidates) },
			write:      func(config *bot.Config, value float64) { config.Lookahead.TopCandidates = int(value) },
			applicable: func(config bot.Config) bool { return config.Lookahead.Enabled },
		},
		{
			name:       "endgame_rollouts",
			values:     []float64{4, 8, 16, 32},
			read:       func(config bot.Config) float64 { return float64(config.Endgame.Rollouts) },
			write:      func(config *bot.Config, value float64) { config.Endgame.Rollouts = int(value) },
			applicable: func(config bot.Config) bool { return config.Endgame.Mode == "rollout" },
		},
		{
			name:       "endgame_candidates",
			values:     []float64{1, 2, 3, 4},
			read:       func(config bot.Config) float64 { return float64(config.Endgame.Candidates) },
			write:      func(config *bot.Config, value float64) { config.Endgame.Candidates = int(value) },
			applicable: func(config bot.Config) bool { return config.Endgame.Mode == "rollout" },
		},
		{
			name:       "endgame_danger_weight",
			values:     []float64{0, 0.2, 0.3, 0.5, 1},
			read:       func(config bot.Config) float64 { return config.Endgame.DangerWeight },
			write:      func(config *bot.Config, value float64) { config.Endgame.DangerWeight = value },
			applicable: func(config bot.Config) bool { return config.EnableEndgameEV },
		},
		{
			name:       "pimc_rollouts",
			values:     []float64{4, 8, 16, 32},
			read:       func(config bot.Config) float64 { return float64(config.PIMC.Rollouts) },
			write:      func(config *bot.Config, value float64) { config.PIMC.Rollouts = int(value) },
			applicable: func(config bot.Config) bool { return config.PIMC.Enabled },
		},
		{
			name:       "pimc_depth",
			values:     []float64{8, 16, 24, 32},
			read:       func(config bot.Config) float64 { return float64(config.PIMC.Depth) },
			write:      func(config *bot.Config, value float64) { config.PIMC.Depth = int(value) },
			applicable: func(config bot.Config) bool { return config.PIMC.Enabled },
		},
		{
			name:       "pimc_top_candidates",
			values:     []float64{2, 3},
			read:       func(config bot.Config) float64 { return float64(config.PIMC.TopCandidates) },
			write:      func(config *bot.Config, value float64) { config.PIMC.TopCandidates = int(value) },
			applicable: func(config bot.Config) bool { return config.PIMC.Enabled },
		},
		{
			name:   "kong_top_candidates",
			values: []float64{1, 2, 4, 6},
			read:   func(config bot.Config) float64 { return float64(config.Kong.TopCandidates) },
			write:  func(config *bot.Config, value float64) { config.Kong.TopCandidates = int(value) },
			applicable: func(config bot.Config) bool {
				return config.Kong.FullContinuation || config.Kong.PostKongDanger
			},
		},
		{
			name:   "safety_samples",
			values: []float64{4, 8, 16, 32, 48, 64},
			read:   func(config bot.Config) float64 { return float64(config.Budget.SafetySamples) },
			write:  func(config *bot.Config, value float64) { config.Budget.SafetySamples = int(value) },
		},
		{
			name:   "top_candidates",
			values: []float64{6, 8, 10, 12, 16},
			read:   func(config bot.Config) float64 { return float64(config.Budget.TopCandidates) },
			write:  func(config *bot.Config, value float64) { config.Budget.TopCandidates = int(value) },
		},
		{
			name:       "dingque_samples",
			values:     []float64{8, 16, 24, 48, 96},
			read:       func(config bot.Config) float64 { return float64(config.Budget.DingqueSamples) },
			write:      func(config *bot.Config, value float64) { config.Budget.DingqueSamples = int(value) },
			applicable: func(config bot.Config) bool { return config.EnableDingqueMC },
		},
		{
			name:   "kong_samples",
			values: []float64{4, 8, 16, 24, 32, 48},
			read:   func(config bot.Config) float64 { return float64(config.Budget.KongSamples) },
			write:  func(config *bot.Config, value float64) { config.Budget.KongSamples = int(value) },
		},
		{
			name:       "dingque_horizon",
			values:     []float64{8, 12, 16},
			read:       func(config bot.Config) float64 { return float64(config.Budget.DingqueHorizon) },
			write:      func(config *bot.Config, value float64) { config.Budget.DingqueHorizon = int(value) },
			applicable: func(config bot.Config) bool { return config.EnableDingqueMC },
		},
		{
			name:       "win_policy_min_wall",
			values:     []float64{0, 6, 8, 12, 18},
			read:       func(config bot.Config) float64 { return float64(winPolicyInt(config.WinPolicy, "min_wall")) },
			write:      func(config *bot.Config, value float64) { ensureWinPolicy(config).MinWall = paramIntPtr(int(value)) },
			applicable: func(config bot.Config) bool { return config.WinPolicy != nil },
		},
		{
			name:   "win_policy_max_ron",
			values: []float64{0, 4, 8, 16, 32},
			read:   func(config bot.Config) float64 { return float64(winPolicyRonCap(config.WinPolicy)) },
			write: func(config *bot.Config, value float64) {
				ensureWinPolicy(config).MaxImmediateMultiplierRon = paramInt64Ptr(int64(value))
			},
			applicable: func(config bot.Config) bool { return config.WinPolicy != nil },
		},
		{
			name:   "win_policy_max_self_draw",
			values: []float64{0, 1, 2, 4, 8},
			read:   func(config bot.Config) float64 { return float64(winPolicySelfCap(config.WinPolicy)) },
			write: func(config *bot.Config, value float64) {
				ensureWinPolicy(config).MaxImmediateMultiplierSelfDraw = paramInt64Ptr(int64(value))
			},
			applicable: func(config bot.Config) bool { return config.WinPolicy != nil },
		},
		{
			name:   "win_policy_min_upgrade_multiple",
			values: []float64{0, 1.2, 1.5, 2, 3},
			read:   func(config bot.Config) float64 { return winPolicyFloat(config.WinPolicy, "min_upgrade_multiple") },
			write: func(config *bot.Config, value float64) {
				ensureWinPolicy(config).MinUpgradeMultiple = paramFloat64Ptr(value)
			},
			applicable: func(config bot.Config) bool { return config.WinPolicy != nil },
		},
		{
			name:   "win_policy_min_edge",
			values: []float64{0, 0.2, 0.3, 0.5},
			read:   func(config bot.Config) float64 { return winPolicyFloat(config.WinPolicy, "min_edge") },
			write: func(config *bot.Config, value float64) {
				ensureWinPolicy(config).MinEdge = paramFloat64Ptr(value)
			},
			applicable: func(config bot.Config) bool { return config.WinPolicy != nil },
		},
		{
			name:       "win_policy_rollouts",
			values:     []float64{8, 16, 32, 64, 128},
			read:       func(config bot.Config) float64 { return float64(winPolicyInt(config.WinPolicy, "rollouts")) },
			write:      func(config *bot.Config, value float64) { ensureWinPolicy(config).Rollouts = paramIntPtr(int(value)) },
			applicable: func(config bot.Config) bool { return config.WinPolicy != nil },
		},
		{
			name:   "win_policy_min_upgrade_rate",
			values: []float64{0, 0.05, 0.08, 0.125, 0.25},
			read:   func(config bot.Config) float64 { return winPolicyFloat(config.WinPolicy, "min_upgrade_rate") },
			write: func(config *bot.Config, value float64) {
				ensureWinPolicy(config).MinUpgradeRate = paramFloat64Ptr(value)
			},
			applicable: func(config bot.Config) bool { return config.WinPolicy != nil },
		},
		{
			name:   "win_policy_break_tenpai",
			values: []float64{0, 1, 2, 3},
			read: func(config bot.Config) float64 {
				return float64(winPolicyInt(config.WinPolicy, "break_tenpai_candidates"))
			},
			write: func(config *bot.Config, value float64) {
				ensureWinPolicy(config).BreakTenpaiCandidates = paramIntPtr(int(value))
			},
			applicable: func(config bot.Config) bool { return config.WinPolicy != nil },
		},
	}
}

func tuningToggles() []toggleParam {
	return []toggleParam{
		{
			name:  "enable_claims",
			read:  func(config bot.Config) bool { return config.EnableClaims },
			write: func(config *bot.Config, value bool) { config.EnableClaims = value },
		},
		{
			name:  "enable_kongs",
			read:  func(config bot.Config) bool { return config.EnableKongs },
			write: func(config *bot.Config, value bool) { config.EnableKongs = value },
		},
		{
			name:  "enable_preemption",
			read:  func(config bot.Config) bool { return config.EnablePreemption },
			write: func(config *bot.Config, value bool) { config.EnablePreemption = value },
		},
		{
			name:  "enable_endgame_ev",
			read:  func(config bot.Config) bool { return config.EnableEndgameEV },
			write: func(config *bot.Config, value bool) { config.EnableEndgameEV = value },
		},
		{
			name:  "enable_dingque_mc",
			read:  func(config bot.Config) bool { return config.EnableDingqueMC },
			write: func(config *bot.Config, value bool) { config.EnableDingqueMC = value },
		},
		{
			name:  "enable_pattern_payout",
			read:  func(config bot.Config) bool { return config.EnablePatternPayout },
			write: func(config *bot.Config, value bool) { config.EnablePatternPayout = value },
		},
		{
			name:  "enable_suit_supply",
			read:  func(config bot.Config) bool { return config.EnableSuitSupply },
			write: func(config *bot.Config, value bool) { config.EnableSuitSupply = value },
		},
		{
			name: "wait_fan_copies",
			read: func(config bot.Config) bool { return config.WaitFanMode == "copies" },
			write: func(config *bot.Config, value bool) {
				if value {
					config.WaitFanMode = "copies"
					return
				}
				config.WaitFanMode = "max"
			},
		},
		{
			name: "danger_exact",
			read: func(config bot.Config) bool { return config.Danger.Model == "exact" },
			write: func(config *bot.Config, value bool) {
				if value {
					config.Danger.Model = "exact"
					return
				}
				config.Danger.Model = "max"
			},
		},
		{
			name: "danger_conditioned",
			read: func(config bot.Config) bool { return config.Danger.Sampling == "conditioned" },
			write: func(config *bot.Config, value bool) {
				if value {
					config.Danger.Sampling = "conditioned"
					return
				}
				config.Danger.Sampling = "uniform"
			},
		},
		{
			name: "endgame_rollout",
			read: func(config bot.Config) bool { return config.Endgame.Mode == "rollout" },
			write: func(config *bot.Config, value bool) {
				if value {
					config.Endgame.Mode = "rollout"
					return
				}
				config.Endgame.Mode = "dict"
			},
		},
		{
			name:  "endgame_simulate_claims",
			read:  func(config bot.Config) bool { return config.Endgame.SimulateClaims },
			write: func(config *bot.Config, value bool) { config.Endgame.SimulateClaims = value },
		},
		{
			name:  "pimc_enabled",
			read:  func(config bot.Config) bool { return config.PIMC.Enabled },
			write: func(config *bot.Config, value bool) { config.PIMC.Enabled = value },
		},
		{
			name:  "danger_threat_features",
			read:  func(config bot.Config) bool { return config.Danger.ThreatFeatures },
			write: func(config *bot.Config, value bool) { config.Danger.ThreatFeatures = value },
		},
		{
			name:  "kong_full_continuation",
			read:  func(config bot.Config) bool { return config.Kong.FullContinuation },
			write: func(config *bot.Config, value bool) { config.Kong.FullContinuation = value },
		},
		{
			name:  "kong_conditioned_replacement",
			read:  func(config bot.Config) bool { return config.Kong.ConditionedReplacement },
			write: func(config *bot.Config, value bool) { config.Kong.ConditionedReplacement = value },
		},
		{
			name:  "kong_post_kong_danger",
			read:  func(config bot.Config) bool { return config.Kong.PostKongDanger },
			write: func(config *bot.Config, value bool) { config.Kong.PostKongDanger = value },
		},
		{
			name:  "kong_exact_rob",
			read:  func(config bot.Config) bool { return config.Kong.ExactRob },
			write: func(config *bot.Config, value bool) { config.Kong.ExactRob = value },
		},
		{
			name:  "claim_rebuild_post_claim",
			read:  func(config bot.Config) bool { return config.Claim.RebuildPostClaim },
			write: func(config *bot.Config, value bool) { config.Claim.RebuildPostClaim = value },
		},
		{
			name:  "race_enabled",
			read:  func(config bot.Config) bool { return config.Race.Enabled },
			write: func(config *bot.Config, value bool) { config.Race.Enabled = value },
		},
		{
			name: "win_policy_enabled",
			read: func(config bot.Config) bool { return config.WinPolicy != nil },
			write: func(config *bot.Config, value bool) {
				if value {
					ensureWinPolicy(config)
					return
				}
				config.WinPolicy = nil
			},
		},
		{
			name: "win_policy_use_lower_bound",
			read: func(config bot.Config) bool {
				if config.WinPolicy == nil || config.WinPolicy.UseLowerBound == nil {
					return true
				}
				return *config.WinPolicy.UseLowerBound
			},
			write: func(config *bot.Config, value bool) {
				ensureWinPolicy(config).UseLowerBound = paramBoolPtr(value)
			},
		},
		{
			name: "win_policy_fan_aware",
			read: func(config bot.Config) bool {
				if config.WinPolicy == nil || config.WinPolicy.FanAwareRollout == nil {
					return false
				}
				return *config.WinPolicy.FanAwareRollout
			},
			write: func(config *bot.Config, value bool) {
				ensureWinPolicy(config).FanAwareRollout = paramBoolPtr(value)
			},
		},
	}
}

func ensureWinPolicy(config *bot.Config) *bot.WinPolicyConfig {
	if config.WinPolicy == nil {
		config.WinPolicy = &bot.WinPolicyConfig{}
	}
	return config.WinPolicy
}

func winPolicyInt(policy *bot.WinPolicyConfig, field string) int {
	if policy == nil {
		return 0
	}
	var value *int
	switch field {
	case "min_wall":
		value = policy.MinWall
	case "rollouts":
		value = policy.Rollouts
	case "break_tenpai_candidates":
		value = policy.BreakTenpaiCandidates
	}
	if value == nil {
		return 0
	}
	return *value
}

func winPolicyFloat(policy *bot.WinPolicyConfig, field string) float64 {
	if policy == nil {
		return 0
	}
	var value *float64
	switch field {
	case "min_upgrade_multiple":
		value = policy.MinUpgradeMultiple
	case "min_edge":
		value = policy.MinEdge
	case "min_upgrade_rate":
		value = policy.MinUpgradeRate
	}
	if value == nil {
		return 0
	}
	return *value
}

func winPolicyRonCap(policy *bot.WinPolicyConfig) int64 {
	if policy == nil {
		return 0
	}
	if policy.MaxImmediateMultiplierRon != nil {
		return *policy.MaxImmediateMultiplierRon
	}
	if policy.MaxImmediateMultiplier != nil {
		return *policy.MaxImmediateMultiplier
	}
	return 0
}

func winPolicySelfCap(policy *bot.WinPolicyConfig) int64 {
	if policy == nil {
		return 0
	}
	if policy.MaxImmediateMultiplierSelfDraw != nil {
		return *policy.MaxImmediateMultiplierSelfDraw
	}
	if policy.MaxImmediateMultiplier != nil {
		return *policy.MaxImmediateMultiplier
	}
	return 0
}

func paramIntPtr(value int) *int { return &value }

func paramInt64Ptr(value int64) *int64 { return &value }

func paramFloat64Ptr(value float64) *float64 { return &value }

func paramBoolPtr(value bool) *bool { return &value }

func runSweep(r *runner, base bot.Config, seeds []int64, pool opponentPool) ([]*Evaluation, bot.Config, error) {
	baseEval, err := r.evaluate("sweep/base", base, seeds, pool)
	if err != nil {
		return nil, base, err
	}
	logEval(baseEval)
	evaluations := []*Evaluation{baseEval}
	best := base.Clone()
	for _, param := range tuningParameters() {
		if param.applicable != nil && !param.applicable(base) {
			continue
		}
		baseValue := param.read(base)
		bestValue := baseValue
		bestSelection := r.selectionValue(baseEval)
		for _, value := range param.values {
			if value == baseValue {
				continue
			}
			candidate := base.Clone()
			param.write(&candidate, value)
			if err := candidate.Validate(); err != nil {
				log.Printf("sweep/%s=%g skipped: %v", param.name, value, err)
				continue
			}
			label := fmt.Sprintf("sweep/%s=%g", param.name, value)
			evaluation, evalErr := r.evaluate(label, candidate, seeds, pool)
			if evalErr != nil {
				return evaluations, best, evalErr
			}
			logEval(evaluation)
			evaluations = append(evaluations, evaluation)
			if selection := r.selectionValue(evaluation); selection > bestSelection {
				bestSelection = selection
				bestValue = value
			}
		}
		param.write(&best, bestValue)
	}
	for _, toggle := range tuningToggles() {
		baseValue := toggle.read(base)
		candidate := base.Clone()
		toggle.write(&candidate, !baseValue)
		label := fmt.Sprintf("sweep/%s=%v", toggle.name, !baseValue)
		evaluation, evalErr := r.evaluate(label, candidate, seeds, pool)
		if evalErr != nil {
			return evaluations, best, evalErr
		}
		logEval(evaluation)
		evaluations = append(evaluations, evaluation)
		if r.selectionValue(evaluation) > r.selectionValue(baseEval) {
			toggle.write(&best, !baseValue)
		}
	}
	return evaluations, best, nil
}

func runSearch(r *runner, start bot.Config, seeds []int64, pool opponentPool, iterations int) ([]*Evaluation, bot.Config, error) {
	bestEval, err := r.evaluate("search/base", start, seeds, pool)
	if err != nil {
		return nil, start, err
	}
	logEval(bestEval)
	evaluations := []*Evaluation{bestEval}
	best := start.Clone()
	params := tuningParameters()
	toggles := tuningToggles()
	rng := rand.New(rand.NewSource(searchSeed))
	stall := 0
	for iteration := 0; iteration < iterations; iteration++ {
		candidate := best.Clone()
		changes := 1 + rng.Intn(2)
		names := make([]string, 0, changes)
		for change := 0; change < changes; change++ {
			if rng.Intn(5) == 0 {
				toggle := toggles[rng.Intn(len(toggles))]
				value := !toggle.read(candidate)
				toggle.write(&candidate, value)
				names = append(names, fmt.Sprintf("%s=%v", toggle.name, value))
				continue
			}
			param := params[rng.Intn(len(params))]
			if param.applicable != nil && !param.applicable(candidate) {
				continue
			}
			value := param.values[rng.Intn(len(param.values))]
			param.write(&candidate, value)
			names = append(names, fmt.Sprintf("%s=%g", param.name, value))
		}
		if len(names) == 0 {
			continue
		}
		if err := candidate.Validate(); err != nil {
			continue
		}
		label := "search/" + strings.Join(names, ",")
		evaluation, evalErr := r.evaluate(label, candidate, seeds, pool)
		if evalErr != nil {
			return evaluations, best, evalErr
		}
		logEval(evaluation)
		evaluations = append(evaluations, evaluation)
		if r.selectionValue(evaluation) > r.selectionValue(bestEval)+searchMargin {
			best = candidate
			bestEval = evaluation
			stall = 0
			log.Printf("new best %s %.3f", r.selection, r.selectionValue(evaluation))
			continue
		}
		stall++
		if stall >= searchPatience {
			break
		}
	}
	return evaluations, best, nil
}

func runAblate(r *runner, base bot.Config, seeds []int64, pool opponentPool) ([]*Evaluation, error) {
	variants := []struct {
		name   string
		mutate func(*bot.Config)
	}{
		{"ablate/base", nil},
		{"ablate/defense_off", func(config *bot.Config) { config.DefenseWeight = 0 }},
		{"ablate/claims_off", func(config *bot.Config) { config.EnableClaims = false }},
		{"ablate/kongs_off", func(config *bot.Config) { config.EnableKongs = false }},
		{"ablate/preemption_off", func(config *bot.Config) { config.EnablePreemption = false }},
		{"ablate/endgame_ev_off", func(config *bot.Config) { config.EnableEndgameEV = false }},
		{"ablate/dingque_mc_off", func(config *bot.Config) { config.EnableDingqueMC = false }},
		{"ablate/dingque_mc_on", func(config *bot.Config) { config.EnableDingqueMC = true }},
		{"ablate/pimc_off", func(config *bot.Config) { config.PIMC.Enabled = false }},
		{"ablate/pimc_on", func(config *bot.Config) { config.PIMC.Enabled = true }},
		{"ablate/pimc_wide", func(config *bot.Config) {
			config.PIMC.Enabled = true
			config.PIMC.Rollouts = 16
			config.PIMC.Depth = 24
		}},
		{"ablate/fan_potential_on", func(config *bot.Config) { config.FanPotentialWeight = 1 }},
		{"ablate/wait_payout_on", func(config *bot.Config) { config.WaitPayoutWeight = 1 }},
		{"ablate/wait_fan_copies", func(config *bot.Config) { config.WaitFanMode = "copies" }},
		{"ablate/danger_exact", func(config *bot.Config) { config.Danger.Model = "exact" }},
		{"ablate/danger_conditioned", func(config *bot.Config) {
			config.Danger.Sampling = "conditioned"
			config.Danger.DiscardSameKindPenalty = 0.5
			config.Danger.DiscardSuitPenalty = 0.3
			config.Danger.MeldSuitBoost = 0.5
		}},
		{"ablate/danger_conditioned_reading", func(config *bot.Config) {
			config.Danger.Sampling = "conditioned"
			config.Danger.DiscardSameKindPenalty = 0.5
			config.Danger.DiscardSuitPenalty = 0.3
			config.Danger.MeldSuitBoost = 0.5
			config.Danger.SujiPenalty = 0.4
			config.Danger.VisibleWallPenalty = 0.3
			config.Danger.ProgressWeight = 1
		}},
		{"ablate/danger_threat_features", func(config *bot.Config) { config.Danger.ThreatFeatures = true }},
		{"ablate/danger_suji", func(config *bot.Config) { config.Danger.SujiPenalty = 0.4 }},
		{"ablate/danger_visible_wall", func(config *bot.Config) { config.Danger.VisibleWallPenalty = 0.3 }},
		{"ablate/danger_progress", func(config *bot.Config) { config.Danger.ProgressWeight = 1 }},
		{"ablate/danger_reading", func(config *bot.Config) {
			config.Danger.SujiPenalty = 0.4
			config.Danger.VisibleWallPenalty = 0.3
			config.Danger.ProgressWeight = 1
		}},
		{"ablate/danger_exact_conditioned", func(config *bot.Config) {
			config.Danger.Model = "exact"
			config.Danger.Sampling = "conditioned"
		}},
		{"ablate/race_on", func(config *bot.Config) { config.Race.Enabled = true }},
		{"ablate/lookahead_on", func(config *bot.Config) { config.Lookahead.Enabled = true }},
		{"ablate/lookahead_tie_randomization", func(config *bot.Config) {
			config.Lookahead.Enabled = true
			config.Lookahead.TieRandomization = true
		}},
		{"ablate/kong_conditioned_replacement", func(config *bot.Config) { config.Kong.ConditionedReplacement = true }},
		{"ablate/kong_full_continuation", func(config *bot.Config) { config.Kong.FullContinuation = true }},
		{"ablate/kong_post_kong_danger", func(config *bot.Config) { config.Kong.PostKongDanger = true }},
		{"ablate/kong_exact_rob", func(config *bot.Config) { config.Kong.ExactRob = true }},
		{"ablate/claim_rebuild_post_claim", func(config *bot.Config) { config.Claim.RebuildPostClaim = true }},
		{"ablate/endgame_rollout", func(config *bot.Config) { config.Endgame.Mode = "rollout" }},
		{"ablate/endgame_rollout_wide", func(config *bot.Config) {
			config.Endgame.Mode = "rollout"
			config.Endgame.Rollouts = 16
			config.Endgame.Candidates = 3
		}},
		{"ablate/endgame_claims", func(config *bot.Config) { config.Endgame.SimulateClaims = true }},
		{"ablate/endgame_claims_wide", func(config *bot.Config) {
			config.Endgame.Rollouts = 16
			config.Endgame.Candidates = 3
			config.Endgame.SimulateClaims = true
		}},
		{"ablate/win_policy_off", func(config *bot.Config) { config.WinPolicy = nil }},
		{"ablate/pattern_payout_off", func(config *bot.Config) { config.EnablePatternPayout = false }},
		{"ablate/suit_supply_off", func(config *bot.Config) { config.EnableSuitSupply = false }},
		{"ablate/pattern_triplet_off", func(config *bot.Config) { config.PatternTripletWeight = 0 }},
		{"ablate/pattern_seven_pairs_off", func(config *bot.Config) { config.PatternSevenPairsWeight = 0 }},
		{"ablate/pattern_jingou_off", func(config *bot.Config) { config.PatternJingouWeight = 0 }},
		{"ablate/pattern_flush_off", func(config *bot.Config) { config.PatternFlushWeight = 0 }},
		{"ablate/pattern_pong_bonus_off", func(config *bot.Config) { config.Claim.PatternPongBonus = 0 }},
		{"ablate/pattern_payout_cap_off", func(config *bot.Config) { config.PatternPayoutCap = 0 }},
		{"ablate/pattern_payout_max_shanten_wide", func(config *bot.Config) {
			config.PatternPayoutMaxShanten = 4
		}},
		{"ablate/budget_low", func(config *bot.Config) {
			config.Budget.SafetySamples = 4
			config.Budget.TopCandidates = 3
			config.Budget.DingqueSamples = 8
			config.Budget.KongSamples = 2
		}},
		{"ablate/budget_high", func(config *bot.Config) {
			config.Budget.SafetySamples = 32
			config.Budget.TopCandidates = 8
			config.Budget.DingqueSamples = 48
			config.Budget.KongSamples = 16
		}},
	}
	evaluations := make([]*Evaluation, 0, len(variants))
	for _, variant := range variants {
		candidate := base.Clone()
		if variant.mutate != nil {
			variant.mutate(&candidate)
		}
		evaluation, err := r.evaluate(variant.name, candidate, seeds, pool)
		if err != nil {
			return evaluations, err
		}
		logEval(evaluation)
		evaluations = append(evaluations, evaluation)
	}
	return evaluations, nil
}

func logEval(evaluation *Evaluation) {
	candidate := evaluation.Candidate
	log.Printf("%-52s mean=%7.3f ci=[%7.3f,%7.3f] comp=%7.3f ci=[%7.3f,%7.3f] score=%7.2f base=%7.2f win=%.3f dealin=%.3f pig=%.3f ting=%.3f kong=%6.2f pong=%.2f okong=%.2f fb=%d p95=%.1f p99=%.1fms seeds=%d games=%d faults=%d adopt=%t %.1fs",
		evaluation.Label, evaluation.PairedMean, evaluation.PairedLow, evaluation.PairedHigh,
		evaluation.Composite, evaluation.CompositeLow, evaluation.CompositeHigh,
		candidate.AvgScore, evaluation.Baseline.AvgScore,
		candidate.WinRate, candidate.DealInRate, candidate.HuaZhuRate, candidate.TingRate,
		candidate.AvgKongScore, candidate.AvgPongs, candidate.AvgExposedKong,
		candidate.Fallbacks, candidate.DecisionP95MS, candidate.DecisionP99MS,
		evaluation.Seeds, evaluation.Games, evaluation.FaultedGames, evaluation.Adopt,
		evaluation.ElapsedMS/1000)
	if evaluation.AdoptionReason != "" && !evaluation.Adopt {
		log.Printf("%-52s adoption: %s", evaluation.Label, evaluation.AdoptionReason)
	}
}
