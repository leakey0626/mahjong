package bot

import (
	"math"
	"testing"
)

func TestDefaultConfigValues(t *testing.T) {
	config := DefaultConfig()
	cases := []struct {
		name string
		got  float64
		want float64
	}{
		{"distance", config.Distance, 1.13},
		{"acceptance", config.Acceptance, 0.51},
		{"waits", config.Waits, 0.61},
		{"lookahead", config.Lookahead, 0.36},
		{"fan", config.Fan, 1.05},
		{"pure", config.Pure, 2.1},
		{"defense", config.Defense, 0.26},
		{"pong", config.Pong, -0.19},
		{"kong", config.Kong, 0.6},
		{"void", config.Void, 0.24},
		{"depth", config.Depth, 2.0},
		{"expected", config.Expected, 1.0},
		{"endgame", config.Endgame, 1.02},
		{"project_wait", config.ProjectWait, 0.33},
		{"settlement_points", config.SettlementPoints, 0.0},
		{"pairs", config.Pairs, 0.75},
		{"win_ev", config.WinEV, 1.25},
		{"exchange_gift", config.ExchangeGift, 1.0},
		{"exchange_route", config.ExchangeRoute, 0.11},
		{"exchange_rollout", config.ExchangeRollout, 0.0},
		{"exchange_receiver", config.ExchangeReceiver, 0.0},
		{"triplet_open", config.TripletOpen, 1.02},
		{"triplet_follow", config.TripletFollow, 1.15},
		{"ev_own", config.EVOwn, 1},
		{"ev_claims", config.EVClaims, 1},
		{"ev_advance", config.EVAdvance, 1},
		{"ev_edge", config.EVEdge, 0.82},
		{"ev_risk", config.EVRisk, 1.06},
		{"ev_shape", config.EVShape, 0.83},
		{"ev_min_wall", config.EVMinWall, 8},
		{"ev_max_wall", config.EVMaxWall, 35.0},
		{"ev_model", config.EVModel, 1},
		{"ev_exposure_edge", config.EVExposureEdge, 0.52},
		{"terminal_points", config.TerminalPoints, 1},
		{"early_pong_tempo", config.EarlyPongTempo, 0.42},
		{"early_pong_kong", config.EarlyPongKong, 1.65},
		{"early_pong_fan_gate", config.EarlyPongFanGate, 0.65},
		{"early_pong_closed_guard", config.EarlyPongClosedGuard, 1},
		{"fan_3_wait", config.Fan3Wait, 1.25},
		{"exchange_pairs", config.ExchangePairs, 0.0},
		{"kong_tempo", config.KongTempo, 0.0},
		{"read_threat", config.ReadThreat, 0.0},
		{"read_wall", config.ReadWall, 0.25},
		{"read_release", config.ReadRelease, 0.0},
		{"opening_routes", config.OpeningRoutes, 0.8},
		{"route_lookahead", config.RouteLookahead, 2.0},
		{"route_actions", config.RouteActions, 0.55},
		{"pong_followup", config.PongFollowup, 0.65},
		{"kong_receipts", config.KongReceipts, 1.0},
		{"wait_receipts", config.WaitReceipts, 1.0},
		{"read_stock", config.ReadStock, 1},
		{"value_candidates", config.ValueCandidates, 0.0},
		{"read_avoidance", config.ReadAvoidance, 0.0},
		{"value_candidate_guard", config.ValueCandidateGuard, 0.0},
		{"allow_ron_after_pass", config.AllowRonAfterPass, 1},
		{"self_draw_max_multiplier", config.SelfDrawMaxMultiplier, 4},
		{"self_draw_min_wall", config.SelfDrawMinWall, 40},
		{"self_draw_margin", config.SelfDrawMargin, 1.0},
		{"self_draw_read", config.SelfDrawRead, 0.55},
		{"settlement_model", config.SettlementModel, 1.0},
		{"settlement_scale", config.SettlementScale, 0.7},
		{"settlement_discount", config.SettlementDiscount, 1.25},
		{"pass_threat_margin", config.PassThreatMargin, 0.0},
		{"kong_edge", config.KongEdge, 0.85},
		{"kong_linear", config.KongLinear, 0.0},
		{"kong_replacement", config.KongReplacement, 1.2},
		{"kong_rob", config.KongRob, 0.0},
		{"defense_future", config.DefenseFuture, 0.0},
		{"defense_high_fan", config.DefenseHighFan, 0.0},
		{"threat_posture", config.ThreatPosture, 0.0},
	}
	for _, test := range cases {
		if test.got != test.want {
			t.Fatalf("%s = %v, want %v", test.name, test.got, test.want)
		}
	}
	if config.Version != "arena-v6-kong-k1-w125" {
		t.Fatalf("version = %q, want arena-v6-kong-k1-w125", config.Version)
	}
}

func TestConfigWeightsOrder(t *testing.T) {
	config := DefaultConfig()
	fields := []*float64{
		&config.Distance, &config.Acceptance, &config.Waits, &config.Lookahead,
		&config.Fan, &config.Pure, &config.Defense, &config.Pong, &config.Kong,
		&config.Void, &config.Depth, &config.Expected, &config.Endgame,
		&config.ProjectWait, &config.SettlementPoints, &config.Pairs, &config.WinEV,
		&config.ExchangeGift, &config.ExchangeRoute, &config.ExchangeRollout,
		&config.ExchangeReceiver, &config.TripletOpen, &config.TripletFollow,
		&config.EVOwn, &config.EVClaims, &config.EVAdvance, &config.EVEdge,
		&config.EVRisk, &config.EVShape, &config.EVMinWall, &config.EVMaxWall,
		&config.EVModel, &config.EVExposureEdge, &config.TerminalPoints,
		&config.EarlyPongTempo, &config.EarlyPongKong, &config.EarlyPongFanGate,
		&config.EarlyPongClosedGuard, &config.Fan3Wait, &config.ExchangePairs,
		&config.KongTempo, &config.ReadThreat, &config.ReadWall, &config.ReadRelease,
		&config.OpeningRoutes, &config.RouteLookahead, &config.RouteActions,
		&config.PongFollowup, &config.KongReceipts, &config.WaitReceipts,
		&config.ReadStock, &config.ValueCandidates, &config.ReadAvoidance,
		&config.ValueCandidateGuard, &config.AllowRonAfterPass,
		&config.SelfDrawMaxMultiplier, &config.SelfDrawMinWall, &config.SelfDrawMargin,
		&config.SelfDrawRead, &config.SettlementModel, &config.SettlementScale,
		&config.SettlementDiscount, &config.PassThreatMargin, &config.KongEdge,
		&config.KongLinear, &config.KongReplacement, &config.KongRob,
		&config.DefenseFuture, &config.DefenseHighFan, &config.ThreatPosture,
	}
	if len(fields) != int(weightCount) {
		t.Fatalf("config fields = %d, weights = %d", len(fields), weightCount)
	}
	for index, field := range fields {
		*field = float64(index + 1)
	}
	weights := config.weights()
	for index := 0; index < int(weightCount); index++ {
		if weights[index] != float64(index+1) {
			t.Fatalf("weight %d = %v, want %d", index, weights[index], index+1)
		}
	}
}

func TestConfigValidate(t *testing.T) {
	if err := DefaultConfig().Validate(); err != nil {
		t.Fatalf("default config invalid: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*Config)
		valid  bool
	}{
		{"distance upper bound", func(c *Config) { c.Distance = 20 }, true},
		{"distance above bound", func(c *Config) { c.Distance = 20.5 }, false},
		{"negative ordinary weight", func(c *Config) { c.Defense = -19 }, true},
		{"ordinary weight below bound", func(c *Config) { c.Defense = -20.5 }, false},
		{"negative ev weight", func(c *Config) { c.EVEdge = -0.1 }, false},
		{"negative terminal points", func(c *Config) { c.TerminalPoints = -0.1 }, false},
		{"ev wall at 64", func(c *Config) { c.EVMinWall, c.EVMaxWall = 0, 64 }, true},
		{"ev wall above 64", func(c *Config) { c.EVMaxWall = 65 }, false},
		{"ev wall order", func(c *Config) { c.EVMinWall = 30; c.EVMaxWall = 20 }, false},
		{"nan weight", func(c *Config) { c.Fan = math.NaN() }, false},
		{"infinite weight", func(c *Config) { c.Waits = math.Inf(1) }, false},
	}
	for _, test := range cases {
		config := DefaultConfig()
		test.mutate(&config)
		err := config.Validate()
		if test.valid && err != nil {
			t.Fatalf("%s rejected: %v", test.name, err)
		}
		if !test.valid && err == nil {
			t.Fatalf("%s accepted", test.name)
		}
	}
}

func TestConfigCloneAndFingerprint(t *testing.T) {
	config := DefaultConfig()
	clone := config.Clone()
	if clone != config {
		t.Fatalf("clone differs: %+v vs %+v", clone, config)
	}
	clone.Distance = 9
	if config.Distance == 9 {
		t.Fatal("clone shares state with original")
	}
	first := config.Fingerprint()
	if first == "" || first != DefaultConfig().Fingerprint() {
		t.Fatalf("fingerprint is not stable: %q", first)
	}
	changed := DefaultConfig()
	changed.Fan = 0.5
	if changed.Fingerprint() == first {
		t.Fatal("fingerprint ignores fan change")
	}
}

func TestNewEngineFallsBackToDefaultConfig(t *testing.T) {
	engine := NewEngine(Config{Distance: math.NaN(), EVMinWall: 40, EVMaxWall: 10})
	if got := engine.Config(); got != DefaultConfig() {
		t.Fatalf("invalid config was not replaced: %+v", got)
	}
	custom := DefaultConfig()
	custom.Distance = 3
	engine = NewEngine(custom)
	if got := engine.Config(); got.Distance != 3 {
		t.Fatalf("valid config was replaced: %+v", got)
	}
}
