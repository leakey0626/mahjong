package arena

import (
	"math"
	"strconv"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/service/bot"
)

func TestRunSessionDealerRotationAndRanks(t *testing.T) {
	seed := int64(4242)
	const hands = 4
	dealer := 2
	result, err := RunSession(nil, [constant.SeatCount]bot.Decider{}, SessionConfig{
		Seed:  seed,
		Hands: hands,
		Game:  GameConfig{Opening: OpeningPhysical, Deterministic: true, DealerSeat: &dealer},
	})
	if err != nil {
		t.Fatalf("run session: %v", err)
	}
	if result.Faulted || result.Hands != hands || result.HandsPlayed != hands ||
		len(result.Results) != hands {
		t.Fatalf("unexpected session shape: %+v", result)
	}
	if result.TableId != defaultTableId {
		t.Fatalf("table id = %q, want %q", result.TableId, defaultTableId)
	}
	if result.Results[0].DealerSeat != dealer {
		t.Fatalf("first dealer = %d, want override %d", result.Results[0].DealerSeat, dealer)
	}
	for hand, game := range result.Results {
		if game.Seed != mixSeed(seed, hand) {
			t.Fatalf("hand %d seed = %d, want %d", hand, game.Seed, mixSeed(seed, hand))
		}
		if want := defaultHandId + "-" + strconv.Itoa(hand); game.HandId != want {
			t.Fatalf("hand %d id = %q, want %q", hand, game.HandId, want)
		}
		if hand == 0 {
			continue
		}
		previous := result.Results[hand-1]
		want := previous.DealerSeat
		if previous.FirstWinnerSeat >= 0 && previous.FirstWinnerSeat < constant.SeatCount {
			want = previous.FirstWinnerSeat
		}
		if game.DealerSeat != want {
			t.Fatalf("hand %d dealer = %d, want %d", hand, game.DealerSeat, want)
		}
	}
	var total int64
	for seat := 0; seat < constant.SeatCount; seat++ {
		total += result.Scores[seat]
		var sum int64
		for _, game := range result.Results {
			sum += game.Seats[seat].Score
		}
		if result.Scores[seat] != sum {
			t.Fatalf("seat %d cumulative score = %d, want %d", seat, result.Scores[seat], sum)
		}
		if result.Rank[seat] < 1 || result.Rank[seat] > constant.SeatCount {
			t.Fatalf("seat %d rank = %d", seat, result.Rank[seat])
		}
	}
	if total != 0 {
		t.Fatalf("session scores are not zero-sum: %d", total)
	}
	assertSessionRanking(t, result)
}

func TestRunSessionOpeningDice(t *testing.T) {
	dealer := 3
	preparation := rollOpeningDice(77, "opening-hand", &dealer)
	if preparation.Stage != constant.PreHandDiceComplete || preparation.DealerSeat != dealer {
		t.Fatalf("override preparation = %+v", preparation)
	}
	if len(preparation.Rolls) == 0 {
		t.Fatal("override preparation has no rolls")
	}
	for index, roll := range preparation.Rolls {
		if roll.Stage != constant.PreHandRollExchange || roll.SeatIndex != dealer {
			t.Fatalf("override roll %d = %+v, want exchange roll by dealer %d", index, roll, dealer)
		}
	}
	last := preparation.Rolls[len(preparation.Rolls)-1]
	if direction, ok := entity.ExchangeDirectionFromTotal(last.Dice[0] + last.Dice[1]); !ok ||
		direction != preparation.ExchangeDirection {
		t.Fatalf("override dice %v / direction %v", last.Dice, preparation.ExchangeDirection)
	}

	elected := rollOpeningDice(77, "opening-hand", nil)
	if elected.Stage != constant.PreHandDiceComplete ||
		elected.DealerSeat < 0 || elected.DealerSeat >= constant.SeatCount {
		t.Fatalf("elected preparation = %+v", elected)
	}
	electionRolls := 0
	for _, roll := range elected.Rolls {
		if roll.Stage == constant.PreHandElectDealer {
			electionRolls++
		}
	}
	if electionRolls < constant.SeatCount ||
		elected.Rolls[len(elected.Rolls)-1].Stage != constant.PreHandRollExchange {
		t.Fatalf("elected rolls missing election or exchange: %+v", elected.Rolls)
	}

	outOfRange := 4
	result, err := RunSession(nil, [constant.SeatCount]bot.Decider{}, SessionConfig{
		Seed: 77, Hands: 1,
		Game: GameConfig{Opening: OpeningPhysical, DealerSeat: &outOfRange},
	})
	if err == nil || result == nil || !result.Faulted || result.HandsPlayed != 0 {
		t.Fatalf("out-of-range dealer session = %+v / %v", result, err)
	}
}

func TestRunSessionReplayDeterministic(t *testing.T) {
	seed := int64(909)
	config := SessionConfig{Seed: seed, Hands: 3, Game: GameConfig{Opening: OpeningPhysical, Deterministic: true}}
	first, err := RunSession(nil, [constant.SeatCount]bot.Decider{}, config)
	if err != nil {
		t.Fatal(err)
	}
	second, err := RunSession(nil, [constant.SeatCount]bot.Decider{}, config)
	if err != nil {
		t.Fatal(err)
	}
	if first.Faulted || second.Faulted || first.HandsPlayed != second.HandsPlayed {
		t.Fatalf("replay shape differs: %+v vs %+v", first, second)
	}
	for hand := range first.Results {
		left, right := first.Results[hand], second.Results[hand]
		if left.Seed != right.Seed || left.HandId != right.HandId ||
			left.DealerSeat != right.DealerSeat || left.FirstWinnerSeat != right.FirstWinnerSeat ||
			left.Reason != right.Reason || left.Steps != right.Steps {
			t.Fatalf("hand %d diverges: %+v vs %+v", hand, left, right)
		}
		for seat := 0; seat < constant.SeatCount; seat++ {
			if left.Seats[seat].Score != right.Seats[seat].Score {
				t.Fatalf("hand %d seat %d score diverges: %d vs %d", hand, seat,
					left.Seats[seat].Score, right.Seats[seat].Score)
			}
		}
	}
	if first.Scores != second.Scores {
		t.Fatalf("session scores diverge: %v vs %v", first.Scores, second.Scores)
	}
	assertSessionRanking(t, first)
}

func TestRunSessionMultiWinFirstWinner(t *testing.T) {
	var result GameResult
	result.FirstWinnerSeat = -1
	recordWins(&result, []entity.Win{
		{Seat: -1, FromSeat: 0, At: 7},
		{Seat: 2, FromSeat: 0, At: 7},
		{Seat: 3, FromSeat: 0, At: 7, SelfDraw: false},
	})
	if result.FirstWinnerSeat != 2 {
		t.Fatalf("first winner = %d, want first valid win seat 2", result.FirstWinnerSeat)
	}
	if result.Seats[2].DiscardWins != 1 || result.Seats[3].DiscardWins != 1 {
		t.Fatalf("multi win not recorded: %+v", result.Seats)
	}
}

func TestFanSourcesCounted(t *testing.T) {
	var result GameResult
	result.FirstWinnerSeat = -1
	recordWins(&result, []entity.Win{
		{
			Seat: 0, FromSeat: 1, At: 3, FanTotal: 4, Multiplier: 8, Payers: []int{1},
			Fans: []entity.FanItem{
				{Name: "平胡", Fan: 1},
				{Name: "门清", Fan: 1},
				{Name: "根", Fan: 2},
			},
		},
		{
			Seat: 0, SelfDraw: true, At: 8, FanTotal: 5, Multiplier: 16, Payers: []int{1, 2},
			Fans: []entity.FanItem{
				{Name: "七对", Fan: 2},
				{Name: "清一色", Fan: 2},
				{Name: "自摸", Fan: 1},
			},
		},
	})
	seat := result.Seats[0]
	if seat.FanSources["平胡"] != 1 || seat.FanSources["门清"] != 1 ||
		seat.FanSources["根"] != 1 || seat.FanSources["七对"] != 1 ||
		seat.FanSources["清一色"] != 1 || seat.FanSources["自摸"] != 1 {
		t.Fatalf("fan source counts = %+v", seat.FanSources)
	}
	if seat.FanSourceFan["根"] != 2 || seat.FanSourceFan["清一色"] != 2 ||
		seat.FanSourceFan["平胡"] != 1 || seat.FanSourceFan["自摸"] != 1 {
		t.Fatalf("fan source fan sums = %+v", seat.FanSourceFan)
	}
	result.Seats[0].Won = true
	summary := SummarizeSeats(result.Seats[:], 1)
	if summary.FanSources["根"] != 1 || summary.FanSources["七对"] != 1 ||
		summary.FanSourceFan["根"] != 2 || summary.FanSourceFan["清一色"] != 2 {
		t.Fatalf("summary fan sources = %+v / %+v", summary.FanSources, summary.FanSourceFan)
	}
	if summary.WinFanHistogram[9] != 1 || summary.AvgWinFan != 9 || summary.HighFanWins != 1 {
		t.Fatalf("win fan histogram = %+v", summary.WinFanHistogram)
	}
}

func TestSummarizeSessions(t *testing.T) {
	first := syntheticSession(10, 0, -5, -5)
	second := syntheticSession(-5, 5, 0, 0)
	faulted := syntheticSession(-100, 100, 0, 0)
	faulted.Faulted = true

	summary := SummarizeSessions([]*SessionResult{first, second, faulted}, []int{0, 1})
	if summary.Sessions != 2 || summary.Hands != 0 {
		t.Fatalf("session counts = %+v", summary)
	}
	if math.Abs(summary.MeanScore-2.5) > 1e-9 {
		t.Fatalf("mean score = %v, want 2.5", summary.MeanScore)
	}
	if math.Abs(summary.ScoreStd-6.454972243679028) > 1e-9 {
		t.Fatalf("score std = %v", summary.ScoreStd)
	}
	if summary.ScoreP01 != -5 || summary.ScoreP05 != -5 {
		t.Fatalf("score percentiles = %d/%d", summary.ScoreP01, summary.ScoreP05)
	}
	if math.Abs(summary.MeanRank-2.0) > 1e-9 {
		t.Fatalf("mean rank = %v, want 2", summary.MeanRank)
	}
	if math.Abs(summary.FirstShare-0.5) > 1e-9 {
		t.Fatalf("first share = %v, want 0.5", summary.FirstShare)
	}
	if math.Abs(summary.Top2Share-0.75) > 1e-9 {
		t.Fatalf("top2 share = %v, want 0.75", summary.Top2Share)
	}

	if first.Rank != [constant.SeatCount]int{1, 2, 3, 3} ||
		first.FirstShare != [constant.SeatCount]float64{1, 0, 0, 0} ||
		first.Top2Share != [constant.SeatCount]float64{1, 1, 0, 0} {
		t.Fatalf("first session ranking = %+v / %+v / %+v", first.Rank, first.FirstShare, first.Top2Share)
	}
	if second.Rank != [constant.SeatCount]int{4, 1, 2, 2} ||
		second.Top2Share[2] != 0.5 || second.Top2Share[3] != 0.5 {
		t.Fatalf("second session ranking = %+v / %+v", second.Rank, second.Top2Share)
	}

	empty := SummarizeSessions([]*SessionResult{faulted}, nil)
	if empty.Sessions != 0 || empty.MeanScore != 0 || empty.MeanRank != 0 || empty.FirstShare != 0 {
		t.Fatalf("faulted-only summary = %+v", empty)
	}
}

func TestRunSessionFaults(t *testing.T) {
	if result, err := RunSession(nil, [constant.SeatCount]bot.Decider{}, SessionConfig{Seed: 1, Hands: 0}); err == nil || result != nil {
		t.Fatalf("zero-hand session = %+v / %v", result, err)
	}
	result, err := RunSession(nil, [constant.SeatCount]bot.Decider{}, SessionConfig{
		Seed: 1, Hands: 2,
		Game: GameConfig{Opening: OpeningPhysical, MaxSteps: 1},
	})
	if err == nil || result == nil || !result.Faulted || result.HandsPlayed != 0 ||
		len(result.Results) != 0 {
		t.Fatalf("max-step session = %+v / %v", result, err)
	}
}

func syntheticSession(score0, score1, score2, score3 int64) *SessionResult {
	session := &SessionResult{
		Scores: [constant.SeatCount]int64{score0, score1, score2, score3},
	}
	session.finalize()
	return session
}

func assertSessionRanking(t *testing.T, session *SessionResult) {
	t.Helper()
	var firstShare float64
	for seat := 0; seat < constant.SeatCount; seat++ {
		rank, group := 1, 0
		for other := 0; other < constant.SeatCount; other++ {
			if session.Scores[other] > session.Scores[seat] {
				rank++
			}
			if session.Scores[other] == session.Scores[seat] {
				group++
			}
		}
		wantFirst, wantTop2 := 0.0, 0.0
		if rank == 1 {
			wantFirst = 1 / float64(group)
		}
		if rank <= 2 {
			wantTop2 = 1 / float64(group)
		}
		if session.Rank[seat] != rank || math.Abs(session.FirstShare[seat]-wantFirst) > 1e-9 ||
			math.Abs(session.Top2Share[seat]-wantTop2) > 1e-9 {
			t.Fatalf("seat %d (%d) rank/share = %d/%v/%v, want %d/%v/%v", seat,
				session.Scores[seat], session.Rank[seat], session.FirstShare[seat],
				session.Top2Share[seat], rank, wantFirst, wantTop2)
		}
		firstShare += session.FirstShare[seat]
	}
	if math.Abs(firstShare-1) > 1e-9 {
		t.Fatalf("first share total = %v, want 1", firstShare)
	}
}
