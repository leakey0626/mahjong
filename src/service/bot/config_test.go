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
		{"distance", config.Distance, 1.27},
		{"acceptance", config.Acceptance, 0.55},
		{"waits", config.Waits, 0.66},
		{"lookahead", config.Lookahead, 0.36},
		{"fan", config.Fan, 0.88},
		{"pure", config.Pure, 1.03},
		{"defense", config.Defense, 0.36},
		{"pong", config.Pong, -0.19},
		{"kong", config.Kong, 1.16},
		{"void", config.Void, 0.24},
		{"depth", config.Depth, 2.0},
		{"expected", config.Expected, 1.0},
		{"endgame", config.Endgame, 1.02},
		{"project_wait", config.ProjectWait, 0.33},
		{"settlement_points", config.SettlementPoints, 0.60},
		{"pairs", config.Pairs, 0.75},
		{"win_ev", config.WinEV, 0.88},
		{"exchange_gift", config.ExchangeGift, 1.0},
		{"exchange_route", config.ExchangeRoute, 0.0},
		{"exchange_rollout", config.ExchangeRollout, 0.0},
		{"exchange_receiver", config.ExchangeReceiver, 0.0},
		{"triplet_open", config.TripletOpen, 0.85},
		{"triplet_follow", config.TripletFollow, 0.75},
		{"ev_own", config.EVOwn, 1.0},
		{"ev_claims", config.EVClaims, 1.0},
		{"ev_advance", config.EVAdvance, 1.0},
		{"ev_edge", config.EVEdge, 1.06},
		{"ev_risk", config.EVRisk, 1.25},
		{"ev_shape", config.EVShape, 0.62},
		{"ev_min_wall", config.EVMinWall, 8.0},
		{"ev_max_wall", config.EVMaxWall, 35.0},
		{"ev_model", config.EVModel, 1.0},
		{"ev_exposure_edge", config.EVExposureEdge, 0.64},
		{"terminal_points", config.TerminalPoints, 1.0},
	}
	for _, test := range cases {
		if test.got != test.want {
			t.Fatalf("%s = %v, want %v", test.name, test.got, test.want)
		}
	}
	if config.Version != "arena-v3" {
		t.Fatalf("version = %q, want arena-v3", config.Version)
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
