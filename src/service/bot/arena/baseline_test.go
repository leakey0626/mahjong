package arena

import (
	"testing"
	"time"

	"mahjong/src/service/bot"
)

const (
	goldenProductionFingerprint = "fa34ef3535d05b8d2c61c5f64ee4d7fe8e9798f6c30d4eb0d1cec080f1c035d6"
	goldenBalancedV2Fingerprint = "51a29326b8eadbefa7a2d5bc8b8488281af87d7db6b7bf67cb73a630e724361d"
	goldenEfficiencyFingerprint = "6d16e9f7d6246597e9491cccddd661650ee99e181f4cbc98f19cb351fce6ccac"
)

func TestFrozenConfigFingerprints(t *testing.T) {
	production := FrozenProductionConfig()
	balancedV2 := FrozenBalancedV2Config()
	efficiency := FrozenEfficiencyConfig()
	if got := production.Fingerprint(); got != goldenProductionFingerprint {
		t.Fatalf("production fingerprint = %s, want %s", got, goldenProductionFingerprint)
	}
	if got := balancedV2.Fingerprint(); got != goldenBalancedV2Fingerprint {
		t.Fatalf("balanced-v2 fingerprint = %s, want %s", got, goldenBalancedV2Fingerprint)
	}
	if got := efficiency.Fingerprint(); got != goldenEfficiencyFingerprint {
		t.Fatalf("efficiency fingerprint = %s, want %s", got, goldenEfficiencyFingerprint)
	}

	if production.Version != "balanced-v3" || production.DefenseWeight != 1.4 ||
		production.FanWeight != 4 || production.ClaimMargin != 2 ||
		!production.EnableClaims || !production.EnableKongs || !production.EnablePreemption ||
		!production.EnableEndgameEV || production.Budget.SafetySamples != 16 ||
		production.FanPotentialWeight != 1 || production.Endgame.Mode != "rollout" ||
		!production.Kong.FullContinuation || production.Budget.DecisionLimitMS != 5000 {
		t.Fatalf("unexpected production snapshot: %+v", production)
	}
	if balancedV2.Version != "balanced-v2" || balancedV2.FanPotentialWeight != 0 ||
		balancedV2.Endgame.Mode != "dict" || balancedV2.Kong.FullContinuation ||
		balancedV2.DefenseWeight != production.DefenseWeight ||
		balancedV2.Budget.DecisionLimitMS != 5000 {
		t.Fatalf("unexpected balanced-v2 snapshot: %+v", balancedV2)
	}
	if efficiency.Version != "efficiency" || efficiency.DefenseWeight != 0 || efficiency.FanWeight != 4 ||
		efficiency.EnableClaims || efficiency.EnableKongs || efficiency.EnablePreemption ||
		!efficiency.EnableEndgameEV || efficiency.EndgameRiskWeight != 0 {
		t.Fatalf("unexpected efficiency snapshot: %+v", efficiency)
	}
	if EfficiencyConfig().Fingerprint() != efficiency.Fingerprint() {
		t.Fatalf("EfficiencyConfig drifted from FrozenEfficiencyConfig")
	}
	aggressive := FrozenAggressiveConfig()
	aggressiveStyle := aggressive.Version == "aggressive" &&
		aggressive.DefenseWeight < production.DefenseWeight &&
		aggressive.FanWeight > production.FanWeight &&
		aggressive.ClaimMargin < production.ClaimMargin &&
		aggressive.FanPotentialWeight > production.FanPotentialWeight
	if !aggressiveStyle {
		t.Fatalf("unexpected aggressive snapshot: %+v", aggressive)
	}
	defensive := FrozenDefensiveConfig()
	defensiveStyle := defensive.Version == "defensive" &&
		defensive.DefenseWeight > production.DefenseWeight &&
		defensive.FanWeight < production.FanWeight &&
		defensive.ClaimMargin > production.ClaimMargin &&
		defensive.FanPotentialWeight < production.FanPotentialWeight
	if !defensiveStyle {
		t.Fatalf("unexpected defensive snapshot: %+v", defensive)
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
