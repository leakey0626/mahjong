package main

import (
	"math"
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
