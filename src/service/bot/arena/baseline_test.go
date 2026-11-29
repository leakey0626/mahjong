package arena

import (
	"testing"
	"time"

	"mahjong/src/service/bot"
)

const (
	goldenProductionFingerprint = "793f90bdecf389d086ef79ddc89edf7695bd1450b4bff0e608eb144bd327434a"
	goldenEfficiencyFingerprint = "080bb8e6279568cc162cfe5f28cf91f6490db4f59acd119d342430aa2ff8be45"
)

func TestFrozenConfigFingerprints(t *testing.T) {
	production := FrozenProductionConfig()
	efficiency := FrozenEfficiencyConfig()
	if got := production.Fingerprint(); got != goldenProductionFingerprint {
		t.Fatalf("production fingerprint = %s, want %s", got, goldenProductionFingerprint)
	}
	if got := efficiency.Fingerprint(); got != goldenEfficiencyFingerprint {
		t.Fatalf("efficiency fingerprint = %s, want %s", got, goldenEfficiencyFingerprint)
	}

	if production.Version != "balanced-v3" || production.DefenseWeight != 1.4 ||
		production.FanWeight != 4 || production.ClaimMargin != 2 ||
		!production.EnableClaims || !production.EnableKongs || !production.EnablePreemption ||
		!production.EnableEndgameEV || production.Budget.SafetySamples != 16 ||
		production.FanPotentialWeight != 1 || production.Endgame.Mode != "rollout" ||
		!production.Kong.FullContinuation {
		t.Fatalf("unexpected production snapshot: %+v", production)
	}
	if efficiency.Version != "efficiency" || efficiency.DefenseWeight != 0 || efficiency.FanWeight != 4 ||
		efficiency.EnableClaims || efficiency.EnableKongs || efficiency.EnablePreemption ||
		!efficiency.EnableEndgameEV || efficiency.EndgameRiskWeight != 0 {
		t.Fatalf("unexpected efficiency snapshot: %+v", efficiency)
	}
	if EfficiencyConfig().Fingerprint() != efficiency.Fingerprint() {
		t.Fatalf("EfficiencyConfig drifted from FrozenEfficiencyConfig")
	}
}

func TestFrozenProductionMatchesDefault(t *testing.T) {
	production := FrozenProductionConfig()
	if got, want := production.Fingerprint(), bot.DefaultConfig().Fingerprint(); got != want {
		t.Fatalf("frozen production drifts from DefaultConfig: %s vs %s", got, want)
	}
}

func TestDeterministicGameTimeout(t *testing.T) {
	if got := normalizeConfig(GameConfig{Deterministic: true}).DecisionTimeout; got != time.Hour {
		t.Fatalf("deterministic timeout = %v, want %v", got, time.Hour)
	}
	if got := normalizeConfig(GameConfig{}).DecisionTimeout; got != 5*time.Second {
		t.Fatalf("default timeout = %v, want 5s", got)
	}
	if got := normalizeConfig(GameConfig{Deterministic: true, DecisionTimeout: time.Second}).DecisionTimeout; got != time.Second {
		t.Fatalf("explicit timeout = %v, want 1s", got)
	}
}
