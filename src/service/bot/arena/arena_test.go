package arena_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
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

func TestArenaPhysicalAndLegacyOpenings(t *testing.T) {
	run := func(opening arena.OpeningMode, reverse bool) (*arena.GameResult, [constant.SeatCount]*openingRecorder) {
		t.Helper()
		var recorders [constant.SeatCount]*openingRecorder
		var deciders [constant.SeatCount]bot.Decider
		for seat := range recorders {
			recorders[seat] = &openingRecorder{reverse: reverse}
			deciders[seat] = recorders[seat]
		}
		result, err := arena.RunGame(arena.GameConfig{Seed: 2024, Opening: opening, Deterministic: true}, nil, deciders)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Faults) > 0 {
			t.Fatalf("%s opening faults: %v", opening, result.Faults)
		}
		return result, recorders
	}

	physical, first := run("", false)
	replay, alternate := run(arena.OpeningPhysical, true)
	if physical.Opening != arena.OpeningPhysical || physical.DealerSeat != replay.DealerSeat ||
		physical.OpeningDice != replay.OpeningDice || physical.ExchangeDirection != replay.ExchangeDirection {
		t.Fatalf("physical starts diverge: %+v vs %+v", physical, replay)
	}
	dice := physical.OpeningDice
	if direction, ok := entity.ExchangeDirectionFromTotal(dice[0] + dice[1]); !ok || direction != physical.ExchangeDirection {
		t.Fatalf("invalid dice/direction: %v / %v", dice, physical.ExchangeDirection)
	}

	legacy, old := run(arena.OpeningLegacy, false)
	if legacy.Opening != arena.OpeningLegacy || legacy.DealerSeat != 0 || legacy.OpeningDice != [2]int{} {
		t.Fatalf("legacy opening = %s, dealer %d, dice %v", legacy.Opening, legacy.DealerSeat, legacy.OpeningDice)
	}

	const legacyWall = constant.WallSize - constant.HandSize*constant.SeatCount
	for seat := range first {
		before, after := first[seat].exchange, first[seat].dingque
		wantTiles := constant.HandSize
		if seat == physical.DealerSeat {
			wantTiles++
		}
		if len(before.OwnTiles) != wantTiles || len(after.OwnTiles) != wantTiles ||
			before.WallRemaining != legacyWall-1 || after.WallRemaining != legacyWall-1 {
			t.Fatalf("seat %d physical deal tiles %d/%d, wall %d/%d", seat,
				len(before.OwnTiles), len(after.OwnTiles), before.WallRemaining, after.WallRemaining)
		}
		if before.ExchangeDirection != physical.ExchangeDirection ||
			!slices.Equal(before.OwnTiles, alternate[seat].exchange.OwnTiles) {
			t.Fatalf("seat %d starts from different dealt cards", seat)
		}
		if len(old[seat].exchange.OwnTiles) != 0 || len(old[seat].dingque.OwnTiles) != constant.HandSize ||
			old[seat].dingque.WallRemaining != legacyWall {
			t.Fatalf("seat %d legacy opening unexpectedly exchanged or used physical deal", seat)
		}
	}
}

type openingRecorder struct {
	exchange bot.Observation
	dingque  bot.Observation
	reverse  bool
}

func (r *openingRecorder) Decide(ctx context.Context, observation bot.Observation) (bot.Decision, error) {
	switch observation.Phase {
	case constant.HandPhaseExchange:
		r.exchange = observation
		if r.reverse {
			observation.OwnTiles = slices.Clone(observation.OwnTiles)
			slices.Reverse(observation.OwnTiles)
		}
	case constant.HandPhaseDingque:
		r.dingque = observation
	}
	return (arena.Mechanical{}).Decide(ctx, observation)
}

func TestArenaRecordsDeclinedLegalHu(t *testing.T) {
	var deciders [constant.SeatCount]bot.Decider
	for seat := range deciders {
		deciders[seat] = declineHuDecider{}
	}
	result, err := arena.RunGame(arena.GameConfig{Seed: 6, Deterministic: true}, nil, deciders)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Faults) != 0 {
		t.Fatalf("declining a legal Hu caused faults: %v", result.Faults)
	}
	summary := arena.Summarize([]*arena.GameResult{result}, nil)
	if summary.HuChoices.SelfDraw.Declined == 0 || summary.HuChoices.Discard.Declined == 0 || summary.Wins != 0 {
		t.Fatalf("expected both kinds of Hu to be declined: %+v", summary.HuChoices)
	}
}

type declineHuDecider struct{}

func (declineHuDecider) Decide(ctx context.Context, observation bot.Observation) (bot.Decision, error) {
	decision, err := (arena.Mechanical{}).Decide(ctx, observation)
	if decision.ClaimKind != constant.ClaimKindHu {
		return decision, err
	}
	switch observation.Phase {
	case constant.HandPhasePlaying:
		decision.ClaimKind = 0
	case constant.HandPhaseClaiming:
		decision.ClaimKind = constant.ClaimKindPass
	}
	return decision, err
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
				{
					Seat: 0, Score: 10, Won: true, WinFanTotal: 5, Wins: 1,
					HuChoices: arena.HuChoices{Discard: arena.HuChoiceCount{Taken: 1}},
				},
				{Seat: 1, Score: -10, DealtIn: 1, HighFanLoss: 16},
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
	if all.HighFanWins != 1 || all.HighFanWinRate != 0.25 || all.WinFanHistogram[5] != 1 ||
		all.HighFanLoss != 16 || all.ScoreP05 != -10 || all.ScoreP01 != -10 ||
		all.HuChoices.Discard.Taken != 1 {
		t.Fatalf("all summary high-fan metrics = %+v", all)
	}
	seatZero := arena.Summarize(results, []int{0})
	if seatZero.Seats != 1 || seatZero.AvgScore != 10 || seatZero.AvgWinFan != 5 {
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
