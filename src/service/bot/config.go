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

	Distance         float64 `json:"distance"`
	Acceptance       float64 `json:"acceptance"`
	Waits            float64 `json:"waits"`
	Lookahead        float64 `json:"lookahead"`
	Fan              float64 `json:"fan"`
	Pure             float64 `json:"pure"`
	Defense          float64 `json:"defense"`
	Pong             float64 `json:"pong"`
	Kong             float64 `json:"kong"`
	Void             float64 `json:"void"`
	Depth            float64 `json:"depth"`
	Expected         float64 `json:"expected"`
	Endgame          float64 `json:"endgame"`
	ProjectWait      float64 `json:"project_wait"`
	SettlementPoints float64 `json:"settlement_points"`
	Pairs            float64 `json:"pairs"`
	WinEV            float64 `json:"win_ev"`
	ExchangeGift     float64 `json:"exchange_gift"`
	ExchangeRoute    float64 `json:"exchange_route"`
	ExchangeRollout  float64 `json:"exchange_rollout"`
	ExchangeReceiver float64 `json:"exchange_receiver"`
	TripletOpen      float64 `json:"triplet_open"`
	TripletFollow    float64 `json:"triplet_follow"`
	EVOwn            float64 `json:"ev_own"`
	EVClaims         float64 `json:"ev_claims"`
	EVAdvance        float64 `json:"ev_advance"`
	EVEdge           float64 `json:"ev_edge"`
	EVRisk           float64 `json:"ev_risk"`
	EVShape          float64 `json:"ev_shape"`
	EVMinWall        float64 `json:"ev_min_wall"`
	EVMaxWall        float64 `json:"ev_max_wall"`
	EVModel          float64 `json:"ev_model"`
	EVExposureEdge   float64 `json:"ev_exposure_edge"`
	TerminalPoints   float64 `json:"terminal_points"`
}

// DefaultConfig 返回 arena "中盘净分版" 决策参数。
func DefaultConfig() Config {
	return Config{
		Version:          "arena-v3",
		Distance:         1.27,
		Acceptance:       0.55,
		Waits:            0.66,
		Lookahead:        0.36,
		Fan:              0.88,
		Pure:             1.03,
		Defense:          0.36,
		Pong:             -0.19,
		Kong:             1.16,
		Void:             0.24,
		Depth:            2.0,
		Expected:         1.0,
		Endgame:          1.02,
		ProjectWait:      0.33,
		SettlementPoints: 0.60,
		Pairs:            0.75,
		WinEV:            0.88,
		ExchangeGift:     1.0,
		ExchangeRoute:    0.0,
		ExchangeRollout:  0.0,
		ExchangeReceiver: 0.0,
		TripletOpen:      0.85,
		TripletFollow:    0.75,
		EVOwn:            1.0,
		EVClaims:         1.0,
		EVAdvance:        1.0,
		EVEdge:           1.06,
		EVRisk:           1.25,
		EVShape:          0.62,
		EVMinWall:        8.0,
		EVMaxWall:        35.0,
		EVModel:          1.0,
		EVExposureEdge:   0.64,
		TerminalPoints:   1.0,
	}
}

// Validate 检查权重区间；ev_* 权重非负，墙界不超过 64，其余权重在 [-20,20]。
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
		{"triplet_open", c.TripletOpen, -20, 20},
		{"triplet_follow", c.TripletFollow, -20, 20},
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
