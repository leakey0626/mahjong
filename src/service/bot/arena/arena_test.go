package arena_test

import (
	"context"
	"errors"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/rule"
	"mahjong/src/service/bot"
	"mahjong/src/service/bot/arena"
)

func TestArenaMechanicalCompletes(t *testing.T) {
	result, err := arena.RunGame(arena.GameConfig{Seed: 2024}, nil, [constant.SeatCount]bot.Decider{})
	if err != nil {
		t.Fatalf("run mechanical game: %v", err)
	}
	if result.Reason != constant.HandEndReasonWallEmpty && result.Reason != constant.HandEndReasonAllWon {
		t.Fatalf("reason = %v, want wall empty or all won", result.Reason)
	}
	if result.Steps <= 0 {
		t.Fatalf("steps = %d, want positive", result.Steps)
	}
	if len(result.Faults) != 0 {
		t.Fatalf("mechanical game faults: %v", result.Faults)
	}
	var total int64
	calls := 0
	for seat := 0; seat < constant.SeatCount; seat++ {
		current := result.Seats[seat]
		total += current.Score
		calls += current.Decisions.Calls
		if current.Decisions.Panics != 0 || current.Decisions.Errors != 0 {
			t.Fatalf("seat %d decision faults: %+v", seat, current.Decisions)
		}
	}
	if total != 0 {
		t.Fatalf("scores are not zero-sum: %d", total)
	}
	if calls < 4 {
		t.Fatalf("decision calls = %d, want at least 4 dingque calls", calls)
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		if result.Seats[seat].Tiles == 0 && !result.Seats[seat].Won {
			t.Fatalf("seat %d finished without tiles or win", seat)
		}
	}
}

func TestArenaDeterministic(t *testing.T) {
	first, err := arena.RunGame(arena.GameConfig{Seed: 99}, nil, [constant.SeatCount]bot.Decider{})
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	second, err := arena.RunGame(arena.GameConfig{Seed: 99}, nil, [constant.SeatCount]bot.Decider{})
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if first.Steps != second.Steps || first.Reason != second.Reason {
		t.Fatalf("runs diverge: %d/%v vs %d/%v", first.Steps, first.Reason, second.Steps, second.Reason)
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		if first.Seats[seat].Score != second.Seats[seat].Score {
			t.Fatalf("seat %d score diverges: %d vs %d", seat,
				first.Seats[seat].Score, second.Seats[seat].Score)
		}
	}
}

func TestArenaPanicIsolatesToFallback(t *testing.T) {
	var deciders [constant.SeatCount]bot.Decider
	for seat := 0; seat < constant.SeatCount; seat++ {
		deciders[seat] = panicDecider{}
	}
	result, err := arena.RunGame(arena.GameConfig{Seed: 5}, nil, deciders)
	if err != nil {
		t.Fatalf("run panicking game: %v", err)
	}
	panics := 0
	for seat := 0; seat < constant.SeatCount; seat++ {
		panics += result.Seats[seat].Decisions.Panics
		if result.Seats[seat].Fallbacks == 0 {
			t.Fatalf("seat %d has no fallbacks", seat)
		}
	}
	if panics == 0 {
		t.Fatal("expected recorded panics")
	}
	if len(result.Faults) == 0 {
		t.Fatal("expected fallback faults")
	}
}

func TestArenaErrorIsolatesToFallback(t *testing.T) {
	var deciders [constant.SeatCount]bot.Decider
	for seat := 0; seat < constant.SeatCount; seat++ {
		deciders[seat] = errorDecider{}
	}
	result, err := arena.RunGame(arena.GameConfig{Seed: 6}, nil, deciders)
	if err != nil {
		t.Fatalf("run erroring game: %v", err)
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		if result.Seats[seat].Decisions.Errors == 0 {
			t.Fatalf("seat %d recorded no errors", seat)
		}
		if result.Seats[seat].Fallbacks == 0 {
			t.Fatalf("seat %d recorded no fallbacks", seat)
		}
	}
}

func TestArenaBalancedSelfPlay(t *testing.T) {
	if testing.Short() {
		t.Skip("balanced self play is expensive")
	}
	config := fastBalancedConfig()
	var deciders [constant.SeatCount]bot.Decider
	for seat := 0; seat < constant.SeatCount; seat++ {
		deciders[seat] = bot.NewEngine(rule.NewSichuan(), config)
	}
	for _, seed := range []int64{11, 12} {
		result, err := arena.RunGame(arena.GameConfig{Seed: seed}, rule.NewSichuan(), deciders)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if len(result.Faults) != 0 {
			t.Fatalf("seed %d faults: %v", seed, result.Faults)
		}
		var total int64
		for seat := 0; seat < constant.SeatCount; seat++ {
			total += result.Seats[seat].Score
			if result.Seats[seat].Decisions.Calls == 0 {
				t.Fatalf("seat %d made no decisions", seat)
			}
		}
		if total != 0 {
			t.Fatalf("seed %d scores are not zero-sum: %d", seed, total)
		}
	}
}

func TestSummarizeFiltersSeats(t *testing.T) {
	results := []*arena.GameResult{
		{
			Seats: [constant.SeatCount]arena.SeatResult{
				{Seat: 0, Score: 10, Won: true, WinFanTotal: 3, Wins: 1},
				{Seat: 1, Score: -10, DealtIn: 1},
				{Seat: 2, Score: 10, HuaZhu: true},
				{Seat: 3, Score: -10, Ting: true},
			},
		},
	}
	all := arena.Summarize(results, nil)
	if all.Games != 1 || all.Seats != 4 || all.ScoreTotal != 0 {
		t.Fatalf("all summary = %+v", all)
	}
	if all.HuaZhu != 1 || all.WinRate != 0.25 {
		t.Fatalf("all summary rates = %+v", all)
	}
	seatZero := arena.Summarize(results, []int{0})
	if seatZero.Seats != 1 || seatZero.AvgScore != 10 || seatZero.AvgWinFan != 3 {
		t.Fatalf("seat zero summary = %+v", seatZero)
	}
}

func fastBalancedConfig() bot.Config {
	config := bot.DefaultConfig()
	config.Budget.DingqueSamples = 4
	config.Budget.SafetySamples = 4
	config.Budget.KongSamples = 2
	config.Budget.TopCandidates = 3
	config.Budget.DecisionLimitMS = 300
	config.PIMC.Enabled = false
	return config
}

type panicDecider struct{}

func (panicDecider) Decide(context.Context, bot.Observation) (bot.Decision, error) {
	panic("arena panic decider")
}

type errorDecider struct{}

func (errorDecider) Decide(context.Context, bot.Observation) (bot.Decision, error) {
	return bot.Decision{}, errors.New("arena error decider")
}
