package bot

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

// Config 是决策策略的全部权重，键名与 arena profile JSON 一致。
type Config struct {
	Version string `json:"version"`

	Distance    float64 `json:"distance"`
	Acceptance  float64 `json:"acceptance"`
	Waits       float64 `json:"waits"`
	Lookahead   float64 `json:"lookahead"`
	Fan         float64 `json:"fan"`
	Pure        float64 `json:"pure"`
	Defense     float64 `json:"defense"`
	Pong        float64 `json:"pong"`
	Kong        float64 `json:"kong"`
	Void        float64 `json:"void"`
	Depth       float64 `json:"depth"`
	Expected    float64 `json:"expected"`
	Endgame     float64 `json:"endgame"`
	ProjectWait float64 `json:"project_wait"`

	SettlementPoints float64 `json:"settlement_points"`
	Pairs            float64 `json:"pairs"`
	WinEV            float64 `json:"win_ev"`

	ExchangeGift     float64 `json:"exchange_gift"`
	ExchangeRoute    float64 `json:"exchange_route"`
	ExchangeRollout  float64 `json:"exchange_rollout"`
	ExchangeReceiver float64 `json:"exchange_receiver"`

	TripletOpen   float64 `json:"triplet_open"`
	TripletFollow float64 `json:"triplet_follow"`

	EVOwn          float64 `json:"ev_own"`
	EVClaims       float64 `json:"ev_claims"`
	EVAdvance      float64 `json:"ev_advance"`
	EVEdge         float64 `json:"ev_edge"`
	EVRisk         float64 `json:"ev_risk"`
	EVShape        float64 `json:"ev_shape"`
	EVMinWall      float64 `json:"ev_min_wall"`
	EVMaxWall      float64 `json:"ev_max_wall"`
	EVModel        float64 `json:"ev_model"`
	EVExposureEdge float64 `json:"ev_exposure_edge"`
	TerminalPoints float64 `json:"terminal_points"`

	EarlyPongTempo       float64 `json:"early_pong_tempo"`
	EarlyPongKong        float64 `json:"early_pong_kong"`
	EarlyPongFanGate     float64 `json:"early_pong_fan_gate"`
	EarlyPongClosedGuard float64 `json:"early_pong_closed_guard"`

	Fan3Wait      float64 `json:"fan_3_wait"`
	ExchangePairs float64 `json:"exchange_pairs"`
	KongTempo     float64 `json:"kong_tempo"`

	ReadThreat  float64 `json:"read_threat"`
	ReadWall    float64 `json:"read_wall"`
	ReadRelease float64 `json:"read_release"`

	OpeningRoutes  float64 `json:"opening_routes"`
	RouteLookahead float64 `json:"route_lookahead"`
	RouteActions   float64 `json:"route_actions"`

	PongFollowup        float64 `json:"pong_followup"`
	KongReceipts        float64 `json:"kong_receipts"`
	WaitReceipts        float64 `json:"wait_receipts"`
	ReadStock           float64 `json:"read_stock"`
	ValueCandidates     float64 `json:"value_candidates"`
	ReadAvoidance       float64 `json:"read_avoidance"`
	ValueCandidateGuard float64 `json:"value_candidate_guard"`

	AllowRonAfterPass     float64 `json:"allow_ron_after_pass"`
	SelfDrawMaxMultiplier float64 `json:"self_draw_max_multiplier"`
	SelfDrawMinWall       float64 `json:"self_draw_min_wall"`
	SelfDrawMargin        float64 `json:"self_draw_margin"`
	SelfDrawRead          float64 `json:"self_draw_read"`

	SettlementModel    float64 `json:"settlement_model"`
	SettlementScale    float64 `json:"settlement_scale"`
	SettlementDiscount float64 `json:"settlement_discount"`

	PassThreatMargin float64 `json:"pass_threat_margin"`
	KongEdge         float64 `json:"kong_edge"`
	KongLinear       float64 `json:"kong_linear"`
	KongReplacement  float64 `json:"kong_replacement"`
	KongRob          float64 `json:"kong_rob"`

	DefenseFuture  float64 `json:"defense_future"`
	DefenseHighFan float64 `json:"defense_high_fan"`
	ThreatPosture  float64 `json:"threat_posture"`
}

// DefaultConfig 返回 arena "value-attack-selfdraw-v6-kong-k1-w125" 决策参数。
func DefaultConfig() Config {
	return Config{
		Version:               "arena-v6-kong-k1-w125",
		Distance:              1.13,
		Acceptance:            0.51,
		Waits:                 0.61,
		Lookahead:             0.36,
		Fan:                   1.05,
		Pure:                  2.1,
		Defense:               0.26,
		Pong:                  -0.19,
		Kong:                  0.6,
		Void:                  0.24,
		Depth:                 2.0,
		Expected:              1.0,
		Endgame:               1.02,
		ProjectWait:           0.33,
		SettlementPoints:      0.0,
		Pairs:                 0.75,
		WinEV:                 1.25,
		ExchangeGift:          1.0,
		ExchangeRoute:         0.11,
		ExchangeRollout:       0.0,
		ExchangeReceiver:      0.0,
		TripletOpen:           1.02,
		TripletFollow:         1.15,
		EVOwn:                 1,
		EVClaims:              1,
		EVAdvance:             1,
		EVEdge:                0.82,
		EVRisk:                1.06,
		EVShape:               0.83,
		EVMinWall:             8,
		EVMaxWall:             35.0,
		EVModel:               1,
		EVExposureEdge:        0.52,
		TerminalPoints:        1,
		EarlyPongTempo:        0.42,
		EarlyPongKong:         1.65,
		EarlyPongFanGate:      0.65,
		EarlyPongClosedGuard:  1,
		Fan3Wait:              1.25,
		ExchangePairs:         0.0,
		KongTempo:             0.0,
		ReadThreat:            0.0,
		ReadWall:              0.25,
		ReadRelease:           0.0,
		OpeningRoutes:         0.8,
		RouteLookahead:        2.0,
		RouteActions:          0.55,
		PongFollowup:          0.65,
		KongReceipts:          1.0,
		WaitReceipts:          1.0,
		ReadStock:             1,
		ValueCandidates:       0.0,
		ReadAvoidance:         0.0,
		ValueCandidateGuard:   0.0,
		AllowRonAfterPass:     1,
		SelfDrawMaxMultiplier: 4,
		SelfDrawMinWall:       40,
		SelfDrawMargin:        1.0,
		SelfDrawRead:          0.55,
		SettlementModel:       1.0,
		SettlementScale:       0.7,
		SettlementDiscount:    1.25,
		PassThreatMargin:      0.0,
		KongEdge:              0.85,
		KongLinear:            0.0,
		KongReplacement:       1.2,
		KongRob:               0.0,
		DefenseFuture:         0.0,
		DefenseHighFan:        0.0,
		ThreatPosture:         0.0,
	}
}

// Validate 检查权重区间，范围与 arena profile 加载规则一致。
func (c Config) Validate() error {
	entries := []struct {
		name  string
		value float64
		lower float64
		upper float64
	}{
		{"distance", c.Distance, -20, 20},
		{"acceptance", c.Acceptance, -20, 20},
		{"waits", c.Waits, -20, 20},
		{"lookahead", c.Lookahead, -20, 20},
		{"fan", c.Fan, -20, 20},
		{"pure", c.Pure, -20, 20},
		{"defense", c.Defense, -20, 20},
		{"pong", c.Pong, -20, 20},
		{"kong", c.Kong, -20, 20},
		{"void", c.Void, -20, 20},
		{"depth", c.Depth, -20, 20},
		{"expected", c.Expected, -20, 20},
		{"endgame", c.Endgame, -20, 20},
		{"project_wait", c.ProjectWait, -20, 20},
		{"settlement_points", c.SettlementPoints, -20, 20},
		{"pairs", c.Pairs, -20, 20},
		{"win_ev", c.WinEV, -20, 20},
		{"exchange_gift", c.ExchangeGift, -20, 20},
		{"exchange_route", c.ExchangeRoute, -20, 20},
		{"exchange_rollout", c.ExchangeRollout, -20, 20},
		{"exchange_receiver", c.ExchangeReceiver, -20, 20},
		{"triplet_open", c.TripletOpen, 0, 20},
		{"triplet_follow", c.TripletFollow, 0, 20},
		{"ev_own", c.EVOwn, 0, 20},
		{"ev_claims", c.EVClaims, 0, 20},
		{"ev_advance", c.EVAdvance, 0, 20},
		{"ev_edge", c.EVEdge, 0, 20},
		{"ev_risk", c.EVRisk, 0, 20},
		{"ev_shape", c.EVShape, 0, 20},
		{"ev_min_wall", c.EVMinWall, 0, 64},
		{"ev_max_wall", c.EVMaxWall, 0, 64},
		{"ev_model", c.EVModel, 0, 20},
		{"ev_exposure_edge", c.EVExposureEdge, 0, 20},
		{"terminal_points", c.TerminalPoints, 0, 20},
		{"early_pong_tempo", c.EarlyPongTempo, 0, 20},
		{"early_pong_kong", c.EarlyPongKong, 0, 20},
		{"early_pong_fan_gate", c.EarlyPongFanGate, 0, 1},
		{"early_pong_closed_guard", c.EarlyPongClosedGuard, 0, 2},
		{"fan_3_wait", c.Fan3Wait, 0, 20},
		{"exchange_pairs", c.ExchangePairs, 0, 20},
		{"kong_tempo", c.KongTempo, 0, 20},
		{"read_threat", c.ReadThreat, 0, 1},
		{"read_wall", c.ReadWall, 0, 1},
		{"read_release", c.ReadRelease, 0, 1},
		{"opening_routes", c.OpeningRoutes, 0, 20},
		{"route_lookahead", c.RouteLookahead, 0, 20},
		{"route_actions", c.RouteActions, 0, 20},
		{"pong_followup", c.PongFollowup, 0, 20},
		{"kong_receipts", c.KongReceipts, 0, 20},
		{"wait_receipts", c.WaitReceipts, 0, 20},
		{"read_stock", c.ReadStock, 0, 20},
		{"value_candidates", c.ValueCandidates, 0, 2},
		{"read_avoidance", c.ReadAvoidance, 0, 1},
		{"value_candidate_guard", c.ValueCandidateGuard, 0, 1},
		{"allow_ron_after_pass", c.AllowRonAfterPass, 0, 1},
		{"self_draw_max_multiplier", c.SelfDrawMaxMultiplier, 0, 20},
		{"self_draw_min_wall", c.SelfDrawMinWall, 28, 55},
		{"self_draw_margin", c.SelfDrawMargin, 0, 20},
		{"self_draw_read", c.SelfDrawRead, 0, 1},
		{"settlement_model", c.SettlementModel, 0, 1},
		{"settlement_scale", c.SettlementScale, 0, 20},
		{"settlement_discount", c.SettlementDiscount, 0, 1.5},
		{"pass_threat_margin", c.PassThreatMargin, 0, 20},
		{"kong_edge", c.KongEdge, 0, 2},
		{"kong_linear", c.KongLinear, 0, 5},
		{"kong_replacement", c.KongReplacement, 0, 20},
		{"kong_rob", c.KongRob, 0, 20},
		{"defense_future", c.DefenseFuture, 0, 20},
		{"defense_high_fan", c.DefenseHighFan, 0, 20},
		{"threat_posture", c.ThreatPosture, 0, 20},
	}
	for _, entry := range entries {
		if math.IsNaN(entry.value) || math.IsInf(entry.value, 0) ||
			entry.value < entry.lower || entry.value > entry.upper {
			return fmt.Errorf("bot config %s out of range: %v", entry.name, entry.value)
		}
	}
	if c.EVMinWall > c.EVMaxWall {
		return errors.New("bot config ev_min_wall exceeds ev_max_wall")
	}
	if c.ValueCandidateGuard != 0 && c.ValueCandidateGuard != 1 {
		return errors.New("bot config value_candidate_guard must be 0 or 1")
	}
	if c.AllowRonAfterPass != 0 && c.AllowRonAfterPass != 1 {
		return errors.New("bot config allow_ron_after_pass must be 0 or 1")
	}
	if c.SettlementModel != 0 && c.SettlementModel != 1 {
		return errors.New("bot config settlement_model must be 0 or 1")
	}
	if c.SelfDrawMaxMultiplier != 0 && c.SelfDrawMaxMultiplier != 2 && c.SelfDrawMaxMultiplier != 4 {
		return errors.New("bot config self_draw_max_multiplier must be 0, 2 or 4")
	}
	return nil
}

func (c Config) weights() weightSet {
	var weights weightSet
	weights[weightDistance] = c.Distance
	weights[weightAcceptance] = c.Acceptance
	weights[weightWaits] = c.Waits
	weights[weightLookahead] = c.Lookahead
	weights[weightFan] = c.Fan
	weights[weightPure] = c.Pure
	weights[weightDefense] = c.Defense
	weights[weightPongValue] = c.Pong
	weights[weightKongValue] = c.Kong
	weights[weightVoid] = c.Void
	weights[weightDepth] = c.Depth
	weights[weightExpected] = c.Expected
	weights[weightEndgame] = c.Endgame
	weights[weightProjectWait] = c.ProjectWait
	weights[weightSettlementPoints] = c.SettlementPoints
	weights[weightPairs] = c.Pairs
	weights[weightWinEV] = c.WinEV
	weights[weightExchangeGift] = c.ExchangeGift
	weights[weightExchangeRoute] = c.ExchangeRoute
	weights[weightExchangeRollout] = c.ExchangeRollout
	weights[weightExchangeReceiver] = c.ExchangeReceiver
	weights[weightTripletOpen] = c.TripletOpen
	weights[weightTripletFollow] = c.TripletFollow
	weights[weightEVOwn] = c.EVOwn
	weights[weightEVClaims] = c.EVClaims
	weights[weightEVAdvance] = c.EVAdvance
	weights[weightEVEdge] = c.EVEdge
	weights[weightEVRisk] = c.EVRisk
	weights[weightEVShape] = c.EVShape
	weights[weightEVMinWall] = c.EVMinWall
	weights[weightEVMaxWall] = c.EVMaxWall
	weights[weightEVModel] = c.EVModel
	weights[weightEVExposureEdge] = c.EVExposureEdge
	weights[weightTerminalPoints] = c.TerminalPoints
	weights[weightEarlyPongTempo] = c.EarlyPongTempo
	weights[weightEarlyPongKong] = c.EarlyPongKong
	weights[weightEarlyPongFanGate] = c.EarlyPongFanGate
	weights[weightEarlyPongClosedGuard] = c.EarlyPongClosedGuard
	weights[weightFan3Wait] = c.Fan3Wait
	weights[weightExchangePairs] = c.ExchangePairs
	weights[weightKongTempo] = c.KongTempo
	weights[weightReadThreat] = c.ReadThreat
	weights[weightReadWall] = c.ReadWall
	weights[weightReadRelease] = c.ReadRelease
	weights[weightOpeningRoutes] = c.OpeningRoutes
	weights[weightRouteLookahead] = c.RouteLookahead
	weights[weightRouteActions] = c.RouteActions
	weights[weightPongFollowup] = c.PongFollowup
	weights[weightKongReceipts] = c.KongReceipts
	weights[weightWaitReceipts] = c.WaitReceipts
	weights[weightReadStock] = c.ReadStock
	weights[weightValueCandidates] = c.ValueCandidates
	weights[weightReadAvoidance] = c.ReadAvoidance
	weights[weightValueCandidateGuard] = c.ValueCandidateGuard
	weights[weightAllowRonAfterPass] = c.AllowRonAfterPass
	weights[weightSelfDrawMaxMultiplier] = c.SelfDrawMaxMultiplier
	weights[weightSelfDrawMinWall] = c.SelfDrawMinWall
	weights[weightSelfDrawMargin] = c.SelfDrawMargin
	weights[weightSelfDrawRead] = c.SelfDrawRead
	weights[weightSettlementModel] = c.SettlementModel
	weights[weightSettlementScale] = c.SettlementScale
	weights[weightSettlementDiscount] = c.SettlementDiscount
	weights[weightPassThreatMargin] = c.PassThreatMargin
	weights[weightKongEdge] = c.KongEdge
	weights[weightKongLinear] = c.KongLinear
	weights[weightKongReplacement] = c.KongReplacement
	weights[weightKongRob] = c.KongRob
	weights[weightDefenseFuture] = c.DefenseFuture
	weights[weightDefenseHighFan] = c.DefenseHighFan
	weights[weightThreatPosture] = c.ThreatPosture
	return weights
}

// Clone 返回配置副本。
func (c Config) Clone() Config {
	return c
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
