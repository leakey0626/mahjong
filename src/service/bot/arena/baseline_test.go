package arena

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"mahjong/src/service/bot"
)

const (
	goldenProductionFingerprint  = goldenBalancedV10Fingerprint
	goldenBalancedV10Fingerprint = "7bb317b7999d39e046172c1b3979544c6468d3087ffee686a4017a361d064b49"
	goldenBalancedV9Fingerprint  = "11fe9f7b695c01f02c75e4d8f91947f9ab4c92df021bd10be9309c496d0988fb"
	goldenHumanLikeFingerprint   = "bcf49efe9566ad984b567a1c9d739f7865f3525519b876d21a738dc227014958"
	goldenBalancedV8Fingerprint  = "fa86540a66fa82311af17ab60a6bf96262f4b03f9f46da33c2648b4a2649bd48"
	goldenBalancedV7Fingerprint  = "29b2bd7361cb7bd6f183e501e3baf6e267da977198f82473f195fda4c9a3109f"
	goldenBalancedV6Fingerprint  = "9f0ed35cc872636c81d42f246ad07b08268eec144783f7f422e05999fe89b1bb"
	goldenBalancedV5Fingerprint  = "dc882269a5424fe6529e6868744fb2b765a78a609a799652eaed319a63b484a3"
	goldenBalancedV4Fingerprint  = "289c6461056f529c4d8e3593770b30ed8d4acca2da90ddbfec40247b7d1b3d24"
	goldenBalancedV3Fingerprint  = "fa34ef3535d05b8d2c61c5f64ee4d7fe8e9798f6c30d4eb0d1cec080f1c035d6"
	goldenBalancedV2Fingerprint  = "51a29326b8eadbefa7a2d5bc8b8488281af87d7db6b7bf67cb73a630e724361d"
	goldenEfficiencyFingerprint  = "6d16e9f7d6246597e9491cccddd661650ee99e181f4cbc98f19cb351fce6ccac"
)

func TestFrozenConfigFingerprints(t *testing.T) {
	production := FrozenProductionConfig()
	balancedV10 := FrozenBalancedV10Config()
	balancedV9 := FrozenBalancedV9Config()
	humanLike := FrozenHumanLikeConfig()
	balancedV8 := FrozenBalancedV8Config()
	balancedV7 := FrozenBalancedV7Config()
	balancedV6 := FrozenBalancedV6Config()
	balancedV5 := FrozenBalancedV5Config()
	balancedV4 := FrozenBalancedV4Config()
	balancedV3 := FrozenBalancedV3Config()
	balancedV2 := FrozenBalancedV2Config()
	efficiency := FrozenEfficiencyConfig()
	if got := production.Fingerprint(); got != goldenProductionFingerprint {
		t.Fatalf("production fingerprint = %s, want %s", got, goldenProductionFingerprint)
	}
	if got := balancedV10.Fingerprint(); got != goldenBalancedV10Fingerprint {
		t.Fatalf("balanced-v10 fingerprint = %s, want %s", got, goldenBalancedV10Fingerprint)
	}
	if got := balancedV9.Fingerprint(); got != goldenBalancedV9Fingerprint {
		t.Fatalf("balanced-v9 fingerprint = %s, want %s", got, goldenBalancedV9Fingerprint)
	}
	if got := humanLike.Fingerprint(); got != goldenHumanLikeFingerprint {
		t.Fatalf("human-like fingerprint = %s, want %s", got, goldenHumanLikeFingerprint)
	}
	if got := balancedV8.Fingerprint(); got != goldenBalancedV8Fingerprint {
		t.Fatalf("balanced-v8 fingerprint = %s, want %s", got, goldenBalancedV8Fingerprint)
	}
	if got := balancedV7.Fingerprint(); got != goldenBalancedV7Fingerprint {
		t.Fatalf("balanced-v7 fingerprint = %s, want %s", got, goldenBalancedV7Fingerprint)
	}
	if got := balancedV6.Fingerprint(); got != goldenBalancedV6Fingerprint {
		t.Fatalf("balanced-v6 fingerprint = %s, want %s", got, goldenBalancedV6Fingerprint)
	}
	if got := balancedV5.Fingerprint(); got != goldenBalancedV5Fingerprint {
		t.Fatalf("balanced-v5 fingerprint = %s, want %s", got, goldenBalancedV5Fingerprint)
	}
	if got := balancedV4.Fingerprint(); got != goldenBalancedV4Fingerprint {
		t.Fatalf("balanced-v4 fingerprint = %s, want %s", got, goldenBalancedV4Fingerprint)
	}
	if got := balancedV3.Fingerprint(); got != goldenBalancedV3Fingerprint {
		t.Fatalf("balanced-v3 fingerprint = %s, want %s", got, goldenBalancedV3Fingerprint)
	}
	if got := balancedV2.Fingerprint(); got != goldenBalancedV2Fingerprint {
		t.Fatalf("balanced-v2 fingerprint = %s, want %s", got, goldenBalancedV2Fingerprint)
	}
	if got := efficiency.Fingerprint(); got != goldenEfficiencyFingerprint {
		t.Fatalf("efficiency fingerprint = %s, want %s", got, goldenEfficiencyFingerprint)
	}

	if balancedV3.Version != "balanced-v3" || balancedV3.DefenseWeight != 1.4 ||
		balancedV3.FanWeight != 4 || balancedV3.ClaimMargin != 2 ||
		!balancedV3.EnableClaims || !balancedV3.EnableKongs || !balancedV3.EnablePreemption ||
		!balancedV3.EnableEndgameEV || balancedV3.Budget.SafetySamples != 16 ||
		balancedV3.FanPotentialWeight != 1 || balancedV3.Endgame.Mode != "rollout" ||
		!balancedV3.Kong.FullContinuation || balancedV3.Budget.DecisionLimitMS != 5000 {
		t.Fatalf("unexpected balancedV3 snapshot: %+v", balancedV3)
	}
	if balancedV2.Version != "balanced-v2" || balancedV2.FanPotentialWeight != 0 ||
		balancedV2.Endgame.Mode != "dict" || balancedV2.Kong.FullContinuation ||
		balancedV2.DefenseWeight != balancedV3.DefenseWeight ||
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
		aggressive.DefenseWeight < balancedV3.DefenseWeight &&
		aggressive.FanWeight > balancedV3.FanWeight &&
		aggressive.ClaimMargin < balancedV3.ClaimMargin &&
		aggressive.FanPotentialWeight > balancedV3.FanPotentialWeight
	if !aggressiveStyle {
		t.Fatalf("unexpected aggressive snapshot: %+v", aggressive)
	}
	defensive := FrozenDefensiveConfig()
	defensiveStyle := defensive.Version == "defensive" &&
		defensive.DefenseWeight > balancedV3.DefenseWeight &&
		defensive.FanWeight < balancedV3.FanWeight &&
		defensive.ClaimMargin > balancedV3.ClaimMargin &&
		defensive.FanPotentialWeight < balancedV3.FanPotentialWeight
	if !defensiveStyle {
		t.Fatalf("unexpected defensive snapshot: %+v", defensive)
	}
}

func TestFrozenHighFanConfig(t *testing.T) {
	baseline := FrozenBalancedV3Config()
	highFan := FrozenHighFanConfig()
	if err := highFan.Validate(); err != nil {
		t.Fatal(err)
	}
	if highFan.FanWeight <= baseline.FanWeight || highFan.ClaimMargin <= baseline.ClaimMargin ||
		highFan.FanPotentialWeight <= baseline.FanPotentialWeight ||
		highFan.Budget.SafetySamples > baseline.Budget.SafetySamples {
		t.Fatalf("unexpected high-fan snapshot: %+v", highFan)
	}
}

func TestFrozenProductionMatchesDefault(t *testing.T) {
	production := FrozenProductionConfig()
	if got, want := production.Fingerprint(), bot.DefaultConfig().Fingerprint(); got != want {
		t.Fatalf("frozen production drifts from DefaultConfig: %s vs %s", got, want)
	}
}

func TestFrozenBalancedV10MatchesDefaultJSON(t *testing.T) {
	frozen, err := json.Marshal(FrozenBalancedV10Config())
	if err != nil {
		t.Fatal(err)
	}
	defaults, err := json.Marshal(bot.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(frozen, defaults) {
		t.Fatalf("frozen balanced-v10 drifts from DefaultConfig:\n%s\n%s", frozen, defaults)
	}
}

func TestFrozenBalancedV9OmitsV10Keys(t *testing.T) {
	data, err := json.Marshal(FrozenBalancedV9Config())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"enable_pattern_payout", "pattern_payout_weight", "pattern_payout_min_wall",
		"pattern_payout_max_shanten", "pattern_payout_cap", "pattern_triplet_weight",
		"pattern_seven_pairs_weight", "pattern_jingou_weight", "pattern_flush_weight",
		"enable_suit_supply", "suit_supply_scale", "suit_supply_cap",
		"pattern_pong_bonus", "win_policy",
	} {
		if bytes.Contains(data, []byte(`"`+key+`"`)) {
			t.Fatalf("balanced-v9 serializes v10 key %q: %s", key, data)
		}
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
