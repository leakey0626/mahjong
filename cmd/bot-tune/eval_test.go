package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"mahjong/src/domain/rule"
	"mahjong/src/service/bot"
	"mahjong/src/service/bot/arena"
)

func TestConfiguredPoolKeyIncludesConfig(t *testing.T) {
	first := bot.DefaultConfig()
	second := first
	second.DefenseWeight += 0.1
	poolA := configuredPool(first)
	poolB := configuredPool(second)
	if poolA.key() == poolB.key() {
		t.Fatalf("different configs share a pool key")
	}
	if poolA.key() != configuredPool(first).key() {
		t.Fatalf("same config produces different pool keys")
	}
	baseKey := poolA.key()
	poolA.deterministic = true
	if poolA.key() == baseKey {
		t.Fatalf("deterministic flag does not affect the pool key")
	}
	poolB.deterministic = true
	if poolA.key() == poolB.key() {
		t.Fatalf("different configs share a deterministic pool key")
	}
}

func TestLoadFullConfigPreservesHistoricalDefaults(t *testing.T) {
	for _, snapshot := range []bot.Config{
		arena.FrozenBalancedV2Config(),
		arena.FrozenBalancedV3Config(),
		arena.FrozenBalancedV4Config(),
		arena.FrozenBalancedV5Config(),
		arena.FrozenBalancedV6Config(),
		arena.FrozenBalancedV7Config(),
		arena.FrozenBalancedV8Config(),
	} {
		t.Run(snapshot.Version, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			data, err := json.Marshal(snapshot)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			config, err := loadFullConfig(path)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := config.Fingerprint(), snapshot.Fingerprint(); got != want {
				t.Fatalf("loaded fingerprint = %s, want %s", got, want)
			}
		})
	}
}

func TestClusterBootstrapWiderThanIID(t *testing.T) {
	const seeds = 40
	perSeed := make([]float64, seeds)
	seatValues := make([]float64, 0, seeds*4)
	for index := range perSeed {
		value := -1.0
		if index%2 == 0 {
			value = 1.0
		}
		perSeed[index] = value
		for seat := 0; seat < 4; seat++ {
			seatValues = append(seatValues, value)
		}
	}
	clusterLow, clusterHigh := clusterBootstrapCI(perSeed, 2000, 7)
	iidLow, iidHigh := bootstrapIIDCI(seatValues, 2000, 7)
	clusterWidth := clusterHigh - clusterLow
	iidWidth := iidHigh - iidLow
	if clusterWidth <= iidWidth*1.5 {
		t.Fatalf("cluster width %.4f not clearly wider than iid width %.4f", clusterWidth, iidWidth)
	}
	if math.Abs((clusterLow+clusterHigh)/2) > 0.05 {
		t.Fatalf("cluster CI center off: [%.4f,%.4f]", clusterLow, clusterHigh)
	}
}

func TestEvaluationEquivalentConfigHasZeroPairedDiff(t *testing.T) {
	rules := rule.NewSichuan()
	runner := newRunner(rules, 2)
	runner.bootstrapIterations = 200
	runner.bootstrapMethod = "seed"
	pool := frozenProductionPool()
	pool.deterministic = true
	config := arena.FrozenProductionConfig()
	config.Budget.Deterministic = true
	evaluation, err := runner.evaluate("equivalence", config, []int64{101, 102, 103, 104}, pool)
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if evaluation.PairedMean != 0 || evaluation.PairedLow != 0 || evaluation.PairedHigh != 0 {
		t.Fatalf("paired diff = %.6f [%.6f,%.6f], want zero", evaluation.PairedMean, evaluation.PairedLow, evaluation.PairedHigh)
	}
	if evaluation.Composite != 0 || evaluation.CompositeLow != 0 || evaluation.CompositeHigh != 0 {
		t.Fatalf("composite diff = %.6f [%.6f,%.6f], want zero", evaluation.Composite, evaluation.CompositeLow, evaluation.CompositeHigh)
	}
	if evaluation.FaultedGames != 0 {
		t.Fatalf("faulted games = %d, want 0", evaluation.FaultedGames)
	}
	if evaluation.Seeds != 4 || evaluation.SeatSamples != 16 {
		t.Fatalf("seeds=%d seat samples=%d, want 4/16", evaluation.Seeds, evaluation.SeatSamples)
	}
	if evaluation.BootstrapMethod != "seed" || evaluation.LatencyMode != "deterministic" {
		t.Fatalf("unexpected metadata: %+v", evaluation)
	}
}

func TestGroupedEvaluationReportsCandidateAndOpponentSeats(t *testing.T) {
	runner := newRunner(rule.NewSichuan(), 2)
	runner.bootstrapIterations = 100
	runner.replaceSeats = []int{0, 1, 2}
	pool, err := resolvePool("eval", "balanced_v3,balanced_v3,balanced_v3,high_fan", "", "")
	if err != nil {
		t.Fatal(err)
	}
	pool.deterministic = true
	config, err := resolveCandidateBase("eval", "balanced_v3", "")
	if err != nil {
		t.Fatal(err)
	}
	evaluation, err := runner.evaluate("grouped", config, []int64{101}, pool)
	if err != nil {
		t.Fatal(err)
	}
	if evaluation.PairedMean != 0 || evaluation.FaultedGames != 0 {
		t.Fatalf("equivalent lineups should have a zero diff and no faults: %+v", evaluation)
	}
	if evaluation.Games != 2 || evaluation.SeatSamples != 3 ||
		evaluation.CandidateGamesPerSeed != 1 || evaluation.CandidateSeatsPerSeed != 3 {
		t.Fatalf("expected two games with three candidate seat samples: %+v", evaluation)
	}
	if evaluation.CandidateOpponents == nil || evaluation.BaselineOpponents == nil ||
		evaluation.CandidateOpponents.Seats != 1 || evaluation.BaselineOpponents.Seats != 1 ||
		evaluation.Candidate.ScoreTotal+evaluation.CandidateOpponents.ScoreTotal != 0 ||
		evaluation.Baseline.ScoreTotal+evaluation.BaselineOpponents.ScoreTotal != 0 {
		t.Fatalf("opponent summaries should partition each lineup's zero-sum result: %+v", evaluation)
	}
	if loss := evaluation.ExternalHighFanDealInLoss; loss == nil ||
		loss.Diff != 0 || loss.Low != 0 || loss.High != 0 {
		t.Fatalf("equivalent lineups should report a zero external high-fan payout difference: %+v", loss)
	}
}

func TestHighFanDealInLossSeparatesExternalPayouts(t *testing.T) {
	var record SeedDiff
	candidate := arena.SeatResult{
		HighFanDealInLoss:         48,
		HighFanDealInLossByWinner: [4]int64{0, 32, 0, 16},
	}
	baseline := arena.SeatResult{
		HighFanDealInLoss:         80,
		HighFanDealInLossByWinner: [4]int64{0, 16, 0, 64},
	}
	record.addHighFanDealInLoss(&candidate, &baseline, []int{3})
	record.addHighFanDealInLoss(&arena.SeatResult{}, &arena.SeatResult{}, []int{3})
	if record.CandidateHighFanDealInLoss != 48 || record.BaselineHighFanDealInLoss != 80 ||
		record.CandidateExternalHighFanDealInLoss != 16 || record.BaselineExternalHighFanDealInLoss != 64 {
		t.Fatalf("unexpected paired payouts: %+v", record)
	}

	runner := newRunner(rule.NewSichuan(), 1)
	loss := runner.pairedLoss([]float64{-24, 0}, 16, 64, 4)
	if loss.Candidate != 4 || loss.Baseline != 16 || loss.Diff != -12 ||
		loss.Low != -24 || loss.High != 0 {
		t.Fatalf("unexpected clustered payout estimate: %+v", loss)
	}
}

func TestConfigOverlaysDoNotShareWinPolicy(t *testing.T) {
	base := arena.FrozenBalancedV3Config()
	base.WinPolicy = &bot.WinPolicyConfig{MinWall: 18}
	firstPath := filepath.Join(t.TempDir(), "first.json")
	secondPath := filepath.Join(t.TempDir(), "second.json")
	if err := os.WriteFile(firstPath, []byte(`{"win_policy":{"min_wall":22}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secondPath, []byte(`{"win_policy":{"min_wall":28}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	first, err := loadConfigInto(firstPath, base)
	if err != nil {
		t.Fatal(err)
	}
	second, err := loadConfigInto(secondPath, base)
	if err != nil {
		t.Fatal(err)
	}
	if base.WinPolicy.MinWall != 18 || first.WinPolicy.MinWall != 22 || second.WinPolicy.MinWall != 28 {
		t.Fatalf("base/first/second min wall = %d/%d/%d",
			base.WinPolicy.MinWall, first.WinPolicy.MinWall, second.WinPolicy.MinWall)
	}
}
