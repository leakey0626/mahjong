package bot

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"mahjong/src/constant"
	"mahjong/src/domain/rule"
)

// BudgetConfig 控制单次决策里采样与候选枚举的预算。
type BudgetConfig struct {
	SafetySamples   int  `json:"safety_samples"`
	DingqueSamples  int  `json:"dingque_samples"`
	KongSamples     int  `json:"kong_samples"`
	ExchangeSamples int  `json:"exchange_samples,omitempty"`
	TopCandidates   int  `json:"top_candidates"`
	DingqueHorizon  int  `json:"dingque_horizon"`
	DecisionLimitMS int  `json:"decision_limit_ms"`
	Deterministic   bool `json:"deterministic"`
}

// PIMCConfig 控制有限预算的采样 rollout。
type PIMCConfig struct {
	Enabled       bool    `json:"enabled"`
	Rollouts      int     `json:"rollouts"`
	Depth         int     `json:"depth"`
	TopCandidates int     `json:"top_candidates"`
	TieWindow     float64 `json:"tie_window"`
}

// DangerConfig 控制点炮危险模型与隐藏手牌采样。
type DangerConfig struct {
	Model                  string  `json:"model"`
	Sampling               string  `json:"sampling"`
	DiscardSameKindPenalty float64 `json:"discard_same_kind_penalty"`
	DiscardSuitPenalty     float64 `json:"discard_suit_penalty"`
	MeldSuitBoost          float64 `json:"meld_suit_boost"`
	MinSampleWeight        float64 `json:"min_sample_weight"`
	ExactScale             float64 `json:"exact_scale"`
	PongRiskWeight         float64 `json:"pong_risk_weight"`
	KongRiskWeight         float64 `json:"kong_risk_weight"`
	ThreatFeatures         bool    `json:"threat_features"`
	SujiPenalty            float64 `json:"suji_penalty,omitempty"`
	VisibleWallPenalty     float64 `json:"visible_wall_penalty,omitempty"`
	ProgressWeight         float64 `json:"progress_weight,omitempty"`
	PayoutScale            float64 `json:"payout_scale,omitempty"`
	ExactWallThreshold     int     `json:"exact_wall_threshold,omitempty"`
}

// EndgameConfig 控制尾盘决策模式与 rollout 预算。
type EndgameConfig struct {
	Mode           string  `json:"mode"`
	Rollouts       int     `json:"rollouts"`
	Candidates     int     `json:"candidates"`
	SimulateClaims bool    `json:"simulate_claims,omitempty"`
	ActionEV       bool    `json:"action_ev,omitempty"`
	DangerWeight   float64 `json:"danger_weight,omitempty"`
}

// KongConfig 控制杠后补牌、续行估值、杠后危险与抢杠风险。
type KongConfig struct {
	ConditionedReplacement bool `json:"conditioned_replacement"`
	FullContinuation       bool `json:"full_continuation"`
	PostKongDanger         bool `json:"post_kong_danger"`
	ExactRob               bool `json:"exact_rob"`
	TopCandidates          int  `json:"top_candidates"`
}

// ClaimConfig 控制鸣牌估值及鸣牌后的安全性重采样。
type ClaimConfig struct {
	RebuildPostClaim  bool    `json:"rebuild_post_claim"`
	SkippedDrawWeight float64 `json:"skipped_draw_weight,omitempty"`
	PatternPongBonus  float64 `json:"pattern_pong_bonus,omitempty"`
}

// LookaheadConfig 控制近似同分弃牌的一摸续行估值。
type LookaheadConfig struct {
	Enabled          bool    `json:"enabled"`
	TieWindow        float64 `json:"tie_window"`
	Samples          int     `json:"samples"`
	TopCandidates    int     `json:"top_candidates"`
	TieRandomization bool    `json:"tie_randomization"`
}

// RaceConfig 控制剩余付款人数和牌局进度对出牌估值的影响。
type RaceConfig struct {
	Enabled              bool    `json:"enabled"`
	PayerScale           float64 `json:"payer_scale"`
	MeldPressureDiscount float64 `json:"meld_pressure_discount,omitempty"`
}

// Config 是机器人唯一的均衡策略参数；三只机器人共用同一份配置。
type Config struct {
	Version string `json:"version"`

	DefenseWeight  float64 `json:"defense_weight"`
	FanWeight      float64 `json:"fan_weight"`
	ClaimMargin    float64 `json:"claim_margin"`
	KongRiskAverse float64 `json:"kong_risk_aversion"`
	TenpaiBonus    float64 `json:"tenpai_bonus"`
	// Deprecated: 未参与决策，仅为历史配置与冻结指纹兼容保留。
	EndgameRiskWeight float64 `json:"endgame_risk_weight"`
	WallLowThreshold  int     `json:"wall_low_threshold"`

	EnableClaims         bool `json:"enable_claims"`
	EnableKongs          bool `json:"enable_kongs"`
	EnablePreemption     bool `json:"enable_preemption"`
	EnableEndgameEV      bool `json:"enable_endgame_ev"`
	EnableDingqueMC      bool `json:"enable_dingque_mc"`
	EnableSmartExchange  bool `json:"enable_smart_exchange,omitempty"`
	EnableShapeDingque   bool `json:"enable_shape_dingque,omitempty"`
	EnablePatternTargets bool `json:"enable_pattern_targets,omitempty"`

	ThreatMeldWeight    float64 `json:"threat_meld_weight"`
	ThreatDiscardWeight float64 `json:"threat_discard_weight"`
	ThreatWallWeight    float64 `json:"threat_wall_weight"`
	ThreatCap           float64 `json:"threat_cap"`
	ThreatMultiplier    float64 `json:"threat_multiplier"`
	ClaimTempoBonus     float64 `json:"claim_tempo_bonus"`

	FanPotentialWeight      float64 `json:"fan_potential_weight"`
	FanPotentialMaxShanten  int     `json:"fan_potential_max_shanten"`
	WaitFanMode             string  `json:"wait_fan_mode"`
	WaitPayoutWeight        float64 `json:"wait_payout_weight"`
	EnableCorrectSevenPairs bool    `json:"enable_correct_seven_pairs,omitempty"`
	EnableLiveWaitValue     bool    `json:"enable_live_wait_value,omitempty"`

	EnablePatternPayout     bool    `json:"enable_pattern_payout,omitempty"`
	PatternPayoutWeight     float64 `json:"pattern_payout_weight,omitempty"`
	PatternPayoutMinWall    int     `json:"pattern_payout_min_wall,omitempty"`
	PatternPayoutMaxShanten int     `json:"pattern_payout_max_shanten,omitempty"`
	PatternPayoutCap        float64 `json:"pattern_payout_cap,omitempty"`
	PatternTripletWeight    float64 `json:"pattern_triplet_weight,omitempty"`
	PatternSevenPairsWeight float64 `json:"pattern_seven_pairs_weight,omitempty"`
	PatternJingouWeight     float64 `json:"pattern_jingou_weight,omitempty"`
	PatternFlushWeight      float64 `json:"pattern_flush_weight,omitempty"`
	EnableSuitSupply        bool    `json:"enable_suit_supply,omitempty"`
	SuitSupplyScale         float64 `json:"suit_supply_scale,omitempty"`
	SuitSupplyCap           float64 `json:"suit_supply_cap,omitempty"`

	Budget BudgetConfig `json:"budget"`
	PIMC   PIMCConfig   `json:"pimc"`

	Danger    DangerConfig     `json:"danger"`
	Endgame   EndgameConfig    `json:"endgame"`
	Kong      KongConfig       `json:"kong"`
	Claim     ClaimConfig      `json:"claim"`
	Lookahead LookaheadConfig  `json:"lookahead"`
	Race      RaceConfig       `json:"race"`
	WinPolicy *WinPolicyConfig `json:"win_policy,omitempty"`
}

const defaultConfigVersion = "balanced-v10"

// DefaultConfig 返回当前生产使用的均衡参数。
func DefaultConfig() Config {
	return Config{
		Version:              defaultConfigVersion,
		DefenseWeight:        1.4,
		FanWeight:            4,
		ClaimMargin:          2.0,
		KongRiskAverse:       1.0,
		TenpaiBonus:          5,
		EndgameRiskWeight:    1.0,
		WallLowThreshold:     6,
		EnableClaims:         true,
		EnableKongs:          true,
		EnablePreemption:     true,
		EnableEndgameEV:      true,
		EnableDingqueMC:      false,
		EnableSmartExchange:  true,
		EnableShapeDingque:   true,
		ThreatMeldWeight:     0.06,
		ThreatDiscardWeight:  0,
		ThreatWallWeight:     0,
		ThreatCap:            0.6,
		ThreatMultiplier:     10,
		ClaimTempoBonus:      0,
		EnablePatternTargets: true,

		FanPotentialWeight:      4,
		FanPotentialMaxShanten:  4,
		WaitFanMode:             "max",
		WaitPayoutWeight:        0,
		EnableCorrectSevenPairs: true,
		EnableLiveWaitValue:     true,

		EnablePatternPayout:     true,
		PatternPayoutWeight:     1.75,
		PatternPayoutMinWall:    24,
		PatternPayoutMaxShanten: 2,
		PatternPayoutCap:        8,
		PatternTripletWeight:    4.5,
		PatternSevenPairsWeight: 1.55,
		PatternJingouWeight:     1.0,
		PatternFlushWeight:      1.45,
		EnableSuitSupply:        true,
		SuitSupplyScale:         1,
		SuitSupplyCap:           1.6,

		Budget: BudgetConfig{
			SafetySamples:   16,
			ExchangeSamples: 16,
			DingqueSamples:  24,
			KongSamples:     8,
			TopCandidates:   8,
			DingqueHorizon:  12,
			DecisionLimitMS: 5000,
		},
		PIMC: PIMCConfig{
			Enabled:       false,
			Rollouts:      8,
			Depth:         16,
			TopCandidates: 3,
			TieWindow:     5,
		},
		Danger: DangerConfig{
			Model:              "max",
			Sampling:           "uniform",
			MinSampleWeight:    0.05,
			ExactScale:         2,
			PongRiskWeight:     0.4,
			KongRiskWeight:     1.2,
			PayoutScale:        0.5,
			ExactWallThreshold: 16,
		},
		Endgame: EndgameConfig{
			Mode:       "dict",
			Rollouts:   4,
			Candidates: 2,
		},
		Kong: KongConfig{
			FullContinuation: true,
			TopCandidates:    4,
		},
		Claim: ClaimConfig{
			SkippedDrawWeight: 0.75,
			PatternPongBonus:  4,
		},
		Lookahead: LookaheadConfig{
			Enabled:       false,
			TieWindow:     0.5,
			Samples:       8,
			TopCandidates: 3,
		},
		Race: RaceConfig{
			PayerScale:           1,
			MeldPressureDiscount: 0.5,
		},
		WinPolicy: &WinPolicyConfig{
			MinWall:                        intPtr(18),
			MaxImmediateMultiplierRon:      int64Ptr(1),
			MaxImmediateMultiplierSelfDraw: int64Ptr(2),
			MinUpgradeMultiple:             float64Ptr(2),
			MinEdge:                        float64Ptr(0.5),
			Rollouts:                       intPtr(16),
			MinUpgradeRate:                 float64Ptr(0.125),
			UseLowerBound:                  boolPtr(true),
			BreakTenpaiCandidates:          intPtr(1),
			FanAwareRollout:                boolPtr(true),
		},
	}
}

func intPtr(value int) *int { return &value }

func int64Ptr(value int64) *int64 { return &value }

func float64Ptr(value float64) *float64 { return &value }

func boolPtr(value bool) *bool { return &value }

// Validate 校验并收敛参数到安全范围。
func (c *Config) Validate() error {
	if c == nil {
		return errors.New("bot config is nil")
	}
	if c.DefenseWeight < 0 {
		return errors.New("defense weight must not be negative")
	}
	if c.FanWeight < 0 {
		return errors.New("fan weight must not be negative")
	}
	if c.ClaimMargin < 0 || c.ClaimMargin > 10 {
		return errors.New("claim margin out of range")
	}
	if c.KongRiskAverse < 0 {
		return errors.New("kong risk aversion must not be negative")
	}
	if c.TenpaiBonus < 0 {
		return errors.New("tenpai bonus must not be negative")
	}
	if c.EndgameRiskWeight < 0 {
		return errors.New("endgame risk weight must not be negative")
	}
	if c.WallLowThreshold < 0 {
		return errors.New("wall low threshold must not be negative")
	}
	if c.ThreatMeldWeight < 0 || c.ThreatDiscardWeight < 0 || c.ThreatWallWeight < 0 {
		return errors.New("threat weights must not be negative")
	}
	if c.ThreatCap <= 0 || c.ThreatCap > 1 {
		return errors.New("threat cap must be in (0,1]")
	}
	if c.ThreatMultiplier <= 0 {
		return errors.New("threat multiplier must be positive")
	}
	if c.ClaimTempoBonus < 0 {
		return errors.New("claim tempo bonus must not be negative")
	}
	if weight := c.Claim.SkippedDrawWeight; weight < 0 || math.IsNaN(weight) || math.IsInf(weight, 0) {
		return errors.New("skipped draw weight must be finite and nonnegative")
	}
	if bonus := c.Claim.PatternPongBonus; bonus < 0 || bonus > 10 || math.IsNaN(bonus) || math.IsInf(bonus, 0) {
		return errors.New("pattern pong bonus out of range")
	}
	if c.FanPotentialWeight < 0 {
		return errors.New("fan potential weight must not be negative")
	}
	if c.FanPotentialMaxShanten < 0 || c.FanPotentialMaxShanten > 8 {
		return errors.New("fan potential max shanten out of range")
	}
	if c.WaitFanMode != "" && c.WaitFanMode != "max" && c.WaitFanMode != "copies" {
		return errors.New("unknown wait fan mode")
	}
	if c.WaitPayoutWeight < 0 {
		return errors.New("wait payout weight must not be negative")
	}
	if weight := c.PatternPayoutWeight; weight < 0 || weight > 20 || math.IsNaN(weight) || math.IsInf(weight, 0) {
		return errors.New("pattern payout weight out of range")
	}
	if c.PatternPayoutMinWall < 0 || c.PatternPayoutMinWall > constant.WallSize {
		return errors.New("pattern payout min wall out of range")
	}
	if c.PatternPayoutMaxShanten < 0 || c.PatternPayoutMaxShanten > 8 {
		return errors.New("pattern payout max shanten out of range")
	}
	if cap := c.PatternPayoutCap; cap < 0 || cap > 64 || math.IsNaN(cap) || math.IsInf(cap, 0) {
		return errors.New("pattern payout cap out of range")
	}
	for _, weight := range []float64{
		c.PatternTripletWeight,
		c.PatternSevenPairsWeight,
		c.PatternJingouWeight,
		c.PatternFlushWeight,
	} {
		if weight < 0 || weight > 10 || math.IsNaN(weight) || math.IsInf(weight, 0) {
			return errors.New("pattern route weight out of range")
		}
	}
	if c.EnableSuitSupply {
		if scale := c.SuitSupplyScale; scale < 0 || scale > 4 || math.IsNaN(scale) || math.IsInf(scale, 0) {
			return errors.New("suit supply scale out of range")
		}
		if cap := c.SuitSupplyCap; cap < 1 || cap > 4 || math.IsNaN(cap) || math.IsInf(cap, 0) {
			return errors.New("suit supply cap out of range")
		}
	}
	if err := c.Danger.validate(); err != nil {
		return err
	}
	if err := c.Endgame.validate(c.Budget); err != nil {
		return err
	}
	if c.WinPolicy != nil {
		if err := c.WinPolicy.validate(); err != nil {
			return err
		}
	}
	if c.Kong.TopCandidates <= 0 {
		return errors.New("kong top candidates must be positive")
	}
	if c.Lookahead.Enabled {
		if c.Lookahead.TieWindow < 0 {
			return errors.New("lookahead tie window must not be negative")
		}
		if c.Lookahead.Samples <= 0 || c.Lookahead.TopCandidates <= 0 {
			return errors.New("lookahead samples and candidates must be positive")
		}
		if c.Lookahead.TopCandidates > c.Budget.TopCandidates {
			return errors.New("lookahead candidates exceed budget")
		}
	}
	if c.Race.PayerScale < 0 || c.Race.PayerScale > 1 {
		return errors.New("race payer scale out of range")
	}
	if !(c.Race.MeldPressureDiscount >= 0 && c.Race.MeldPressureDiscount <= 1) {
		return errors.New("race meld pressure discount must be in [0,1]")
	}
	if c.Budget.SafetySamples <= 0 || c.Budget.DingqueSamples <= 0 || c.Budget.KongSamples <= 0 {
		return errors.New("sample budgets must be positive")
	}
	if c.Budget.ExchangeSamples < 0 {
		return errors.New("exchange sample budget must not be negative")
	}
	if c.Budget.TopCandidates <= 0 || c.Budget.TopCandidates > tileKindCount {
		return errors.New("top candidates out of range")
	}
	if c.Budget.DingqueHorizon <= 0 {
		return errors.New("dingque horizon must be positive")
	}
	if c.Budget.DecisionLimitMS <= 0 {
		return errors.New("decision limit must be positive")
	}
	if c.PIMC.Enabled {
		if c.PIMC.Rollouts <= 0 || c.PIMC.Depth <= 0 || c.PIMC.TopCandidates <= 0 {
			return errors.New("pimc parameters must be positive")
		}
		if c.PIMC.TieWindow < 0 {
			return errors.New("pimc tie window must not be negative")
		}
		if c.PIMC.TopCandidates > c.Budget.TopCandidates {
			return errors.New("pimc top candidates exceed budget")
		}
	}
	return nil
}

func (d DangerConfig) validate() error {
	switch d.Model {
	case "", "max", "exact":
	default:
		return errors.New("unknown danger model")
	}
	switch d.Sampling {
	case "", "uniform", "conditioned", "informed":
	default:
		return errors.New("unknown danger sampling mode")
	}
	if d.DiscardSameKindPenalty < 0 || d.DiscardSameKindPenalty > 1 ||
		d.DiscardSuitPenalty < 0 || d.DiscardSuitPenalty > 1 {
		return errors.New("danger discard penalties must be in [0,1]")
	}
	if d.MeldSuitBoost < 0 {
		return errors.New("danger meld suit boost must not be negative")
	}
	if d.MinSampleWeight <= 0 || d.MinSampleWeight > 1 {
		return errors.New("danger min sample weight must be in (0,1]")
	}
	if d.ExactScale < 0 || d.PongRiskWeight < 0 || d.KongRiskWeight < 0 {
		return errors.New("danger weights must not be negative")
	}
	if d.SujiPenalty < 0 || d.SujiPenalty > 1 || d.VisibleWallPenalty < 0 || d.VisibleWallPenalty > 1 {
		return errors.New("danger read penalties must be in [0,1]")
	}
	if d.ProgressWeight < 0 {
		return errors.New("danger progress weight must not be negative")
	}
	if d.PayoutScale < 0 || d.PayoutScale > 2 || math.IsNaN(d.PayoutScale) || math.IsInf(d.PayoutScale, 0) {
		return errors.New("danger payout scale must be in [0,2]")
	}
	if d.ExactWallThreshold < 0 || d.ExactWallThreshold > constant.WallSize {
		return errors.New("danger exact wall threshold out of range")
	}
	return nil
}

func (e EndgameConfig) validate(budget BudgetConfig) error {
	switch e.Mode {
	case "", "dict", "rollout":
	default:
		return errors.New("unknown endgame mode")
	}
	if e.ActionEV && e.Mode != "rollout" {
		return errors.New("endgame action EV requires rollout mode")
	}
	if e.DangerWeight < 0 || e.DangerWeight > 5 || math.IsNaN(e.DangerWeight) || math.IsInf(e.DangerWeight, 0) {
		return errors.New("endgame danger weight must be in [0,5]")
	}
	if e.Mode == "rollout" {
		if e.Rollouts <= 0 || e.Candidates <= 0 {
			return errors.New("endgame rollout parameters must be positive")
		}
		if e.Candidates > budget.TopCandidates {
			return errors.New("endgame candidates exceed budget")
		}
	}
	return nil
}

// Engine 是纯后端机器人决策引擎；无可变状态，可被多桌并发共享。
type Engine struct {
	rules  rule.Engine
	config Config
}

// NewEngine 构造机器人决策引擎并收敛参数。
func NewEngine(rules rule.Engine, config Config) *Engine {
	if err := config.Validate(); err != nil {
		config = DefaultConfig()
	}
	return &Engine{rules: rules, config: config.clone()}
}

// Config 返回引擎使用的参数副本。
func (e *Engine) Config() Config {
	return e.config.clone()
}

// Clone 返回配置的深拷贝，修改副本不会影响原配置。
func (c Config) Clone() Config {
	if c.WinPolicy != nil {
		c.WinPolicy = c.WinPolicy.Clone()
	}
	return c
}

func (c Config) clone() Config {
	return c.Clone()
}

// Fingerprint 返回配置内容的稳定哈希，用于基准报告与缓存键。
func (c Config) Fingerprint() string {
	data, err := json.Marshal(c)
	if err != nil {
		return fmt.Sprintf("invalid:%v", err)
	}
	sum := sha256.Sum256(data)
	return fmt.Sprintf("%x", sum)
}
