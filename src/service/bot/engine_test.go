package bot

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

func policyTurnDiscardObservation() Observation {
	own := tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9)
	own = append(own, tilesOf(constant.SuitTiao, 1, 2, 3)...)
	own = append(own, tile(constant.SuitTong, 5))
	own = append(own, tile(constant.SuitTong, 5))
	drawn := tile(constant.SuitTong, 5)
	return Observation{
		Seat:          0,
		Phase:         constant.HandPhasePlaying,
		WallRemaining: 24,
		TurnSeq:       18,
		OwnTiles:      own,
		OwnDrawn:      &drawn,
	}
}

func TestEngineDecidesEveryTask(t *testing.T) {
	engine := NewEngine(DefaultConfig())
	ctx := context.Background()

	exchange := policyExchangeObservation(constant.ExchangeNext)
	decision, err := engine.Decide(ctx, exchange)
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	assertExchangeDecision(t, exchange, decision)

	dingque := Observation{Seat: 0, Phase: constant.HandPhaseDingque, WallRemaining: 55, OwnTiles: mappingHand()}
	decision, err = engine.Decide(ctx, dingque)
	if err != nil || decision.Kind != TaskKindDingque || !decision.Suit.Valid() {
		t.Fatalf("dingque = %+v err %v", decision, err)
	}

	turn := policyTurnDiscardObservation()
	decision, err = engine.Decide(ctx, turn)
	if err != nil || decision.Kind != TaskKindTurn || decision.ClaimKind != 0 {
		t.Fatalf("turn = %+v err %v", decision, err)
	}
	inHand := false
	for _, own := range turn.OwnTiles {
		if own.Equal(decision.Tile) {
			inHand = true
			break
		}
	}
	if !inHand {
		t.Fatalf("turn discarded %v which is not in hand", decision.Tile)
	}

	claim := policyClaimObservation()
	decision, err = engine.Decide(ctx, claim)
	if err != nil || decision.Kind != TaskKindClaim {
		t.Fatalf("claim = %+v err %v", decision, err)
	}
	if decision.ClaimKind != constant.ClaimKindHu && decision.ClaimKind != constant.ClaimKindPass {
		t.Fatalf("claim kind = %d", decision.ClaimKind)
	}
	if !decision.Tile.Equal(claim.CurrentClaimWindow.Tile) {
		t.Fatalf("claim tile = %v, want window tile %v", decision.Tile, claim.CurrentClaimWindow.Tile)
	}
}

func TestEngineRejectsInvalidObservations(t *testing.T) {
	engine := NewEngine(DefaultConfig())
	cases := []struct {
		name           string
		observation    Observation
		wantNoDecision bool
	}{
		{"ended phase", Observation{Seat: 0, Phase: constant.HandPhaseEnded}, true},
		{"claim without window", Observation{Seat: 0, Phase: constant.HandPhaseClaiming}, true},
		{"exchange without triplet", Observation{
			Seat: 0, Phase: constant.HandPhaseExchange,
			OwnTiles: []entity.Tile{tile(constant.SuitWan, 1), tile(constant.SuitWan, 2), tile(constant.SuitTiao, 1)},
		}, true},
		{"dingque invalid seat", Observation{Seat: -1, Phase: constant.HandPhaseDingque}, false},
		{"exchange invalid tile", Observation{
			Seat: 0, Phase: constant.HandPhaseExchange, OwnTiles: []entity.Tile{{}},
		}, false},
		{"claim invalid window tile", Observation{
			Seat: 0, Phase: constant.HandPhaseClaiming,
			CurrentClaimWindow: &ObservedClaimWindow{Tile: entity.Tile{}},
		}, false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := engine.Decide(context.Background(), test.observation)
			if err == nil {
				t.Fatalf("observation was accepted")
			}
			if test.wantNoDecision && !errors.Is(err, ErrNoDecision) {
				t.Fatalf("error = %v, want ErrNoDecision", err)
			}
			if !test.wantNoDecision && errors.Is(err, ErrNoDecision) {
				t.Fatalf("error = %v, do not want ErrNoDecision", err)
			}
		})
	}
}

func TestEngineReturnsContextError(t *testing.T) {
	engine := NewEngine(DefaultConfig())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := engine.Decide(ctx, policyClaimObservation()); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled decision error = %v, want context.Canceled", err)
	}
}

func TestEngineConcurrentDecisions(t *testing.T) {
	engine := NewEngine(DefaultConfig())
	observation := policyClaimObservation()
	want, err := engine.Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("baseline decision: %v", err)
	}
	const workers = 8
	const rounds = 8
	var group sync.WaitGroup
	failures := make(chan error, workers)
	for worker := 0; worker < workers; worker++ {
		group.Add(1)
		go func(worker int) {
			defer group.Done()
			for round := 0; round < rounds; round++ {
				got, err := engine.Decide(context.Background(), observation)
				if err != nil {
					failures <- fmt.Errorf("worker %d round %d: %v", worker, round, err)
					return
				}
				if got != want {
					failures <- fmt.Errorf("worker %d round %d: decision %+v, want %+v", worker, round, got, want)
					return
				}
			}
		}(worker)
	}
	group.Wait()
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
}

func TestEngineDecisionLatency(t *testing.T) {
	engine := NewEngine(DefaultConfig())
	cases := []struct {
		name        string
		observation Observation
	}{
		{"turn", policyTurnDiscardObservation()},
		{"claim", policyClaimObservation()},
		{"exchange", policyExchangeObservation(constant.ExchangeOpposite)},
	}
	const budget = 250 * time.Millisecond
	for _, test := range cases {
		for run := 0; run < 5; run++ {
			start := time.Now()
			if _, err := engine.Decide(context.Background(), test.observation); err != nil {
				t.Fatalf("%s decision: %v", test.name, err)
			}
			if elapsed := time.Since(start); elapsed > budget {
				t.Fatalf("%s decision took %v, budget %v", test.name, elapsed, budget)
			}
		}
	}
}

func BenchmarkSuitTableBuild(b *testing.B) {
	for index := 0; index < b.N; index++ {
		if table := buildArenaSuitTable(); len(table) != arenaSuitStates {
			b.Fatalf("suit table size = %d", len(table))
		}
	}
}

func benchmarkEngineDecide(b *testing.B, observation Observation) {
	engine := NewEngine(DefaultConfig())
	ctx := context.Background()
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		if _, err := engine.Decide(ctx, observation); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEngineDecideExchange(b *testing.B) {
	benchmarkEngineDecide(b, policyExchangeObservation(constant.ExchangeOpposite))
}

func BenchmarkEngineDecideDingque(b *testing.B) {
	benchmarkEngineDecide(b, Observation{Seat: 0, Phase: constant.HandPhaseDingque, WallRemaining: 55, OwnTiles: mappingHand()})
}

func BenchmarkEngineDecideTurn(b *testing.B) {
	benchmarkEngineDecide(b, policyTurnDiscardObservation())
}

func BenchmarkEngineDecideClaim(b *testing.B) {
	benchmarkEngineDecide(b, policyClaimObservation())
}
