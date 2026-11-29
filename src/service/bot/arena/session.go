package arena

import (
	"fmt"
	"math"
	"sort"

	"mahjong/src/constant"
	"mahjong/src/domain/rule"
	"mahjong/src/service/bot"
)

// SessionSeedVersion versions the per-hand seed mix used by RunSession.
const SessionSeedVersion = 1

// SessionConfig describes a fixed-length session of independent hands.
type SessionConfig struct {
	Seed  int64
	Hands int
	Game  GameConfig
}

// SessionResult is the cumulative result of one session.
type SessionResult struct {
	Seed        int64                       `json:"seed"`
	TableId     string                      `json:"table_id"`
	Hands       int                         `json:"hands"`
	HandsPlayed int                         `json:"hands_played"`
	Results     []*GameResult               `json:"-"`
	Scores      [constant.SeatCount]int64   `json:"scores"`
	Rank        [constant.SeatCount]int     `json:"rank"`
	FirstShare  [constant.SeatCount]float64 `json:"first_share"`
	Top2Share   [constant.SeatCount]float64 `json:"top2_share"`
	Faulted     bool                        `json:"faulted,omitempty"`
}

// RunSession plays cfg.Hands hands with production dealer rotation.
func RunSession(rules rule.Engine, deciders [constant.SeatCount]bot.Decider, cfg SessionConfig) (*SessionResult, error) {
	if cfg.Hands <= 0 {
		return nil, fmt.Errorf("session hands must be positive")
	}
	if rules == nil {
		rules = rule.NewSichuan()
	}
	tableId := cfg.Game.TableId
	if tableId == "" {
		tableId = defaultTableId
	}
	handId := cfg.Game.HandId
	if handId == "" {
		handId = defaultHandId
	}
	startAt := cfg.Game.StartAt
	if startAt == 0 {
		startAt = defaultStartAt
	}
	session := &SessionResult{
		Seed:    cfg.Seed,
		TableId: tableId,
		Hands:   cfg.Hands,
	}
	var dealer *int
	if cfg.Game.DealerSeat != nil {
		seat := *cfg.Game.DealerSeat
		dealer = &seat
	}
	for hand := 0; hand < cfg.Hands; hand++ {
		game := cfg.Game
		game.TableId = tableId
		game.HandId = fmt.Sprintf("%s-%d", handId, hand)
		game.Seed = mixSeed(cfg.Seed, hand)
		game.StartAt = startAt + int64(hand)
		game.DealerSeat = dealer
		result, err := RunGame(game, rules, deciders)
		if err != nil {
			session.Faulted = true
			return session, fmt.Errorf("session hand %d: %w", hand, err)
		}
		session.Results = append(session.Results, result)
		session.HandsPlayed++
		for seat := 0; seat < constant.SeatCount; seat++ {
			session.Scores[seat] += result.Seats[seat].Score
		}
		next := result.DealerSeat
		if result.FirstWinnerSeat >= 0 && result.FirstWinnerSeat < constant.SeatCount {
			next = result.FirstWinnerSeat
		}
		dealer = &next
	}
	session.finalize()
	return session, nil
}

func mixSeed(seed int64, hand int) int64 {
	x := uint64(seed) ^ uint64(SessionSeedVersion)<<48 ^ (uint64(hand)+1)*0x9e3779b97f4a7c15
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return int64(x)
}

func (s *SessionResult) finalize() {
	type scoreEntry struct {
		seat  int
		score int64
	}
	order := make([]scoreEntry, 0, constant.SeatCount)
	for seat := 0; seat < constant.SeatCount; seat++ {
		order = append(order, scoreEntry{seat: seat, score: s.Scores[seat]})
	}
	sort.SliceStable(order, func(i, j int) bool {
		if order[i].score != order[j].score {
			return order[i].score > order[j].score
		}
		return order[i].seat < order[j].seat
	})
	for index := 0; index < len(order); {
		next := index + 1
		for next < len(order) && order[next].score == order[index].score {
			next++
		}
		rank := index + 1
		share := 1 / float64(next-index)
		for position := index; position < next; position++ {
			seat := order[position].seat
			s.Rank[seat] = rank
			if rank == 1 {
				s.FirstShare[seat] = share
			}
			if rank <= 2 {
				s.Top2Share[seat] = share
			}
		}
		index = next
	}
}

// SessionSummary aggregates session-level outcomes and per-hand metrics.
type SessionSummary struct {
	Sessions   int     `json:"sessions"`
	Hands      int     `json:"hands"`
	MeanScore  float64 `json:"mean_score"`
	ScoreStd   float64 `json:"score_std"`
	ScoreP01   int64   `json:"score_p01"`
	ScoreP05   int64   `json:"score_p05"`
	MeanRank   float64 `json:"mean_rank"`
	FirstShare float64 `json:"first_share"`
	Top2Share  float64 `json:"top2_share"`
	Summary
}

// SummarizeSessions aggregates completed sessions for the requested seats.
func SummarizeSessions(sessions []*SessionResult, seats []int) SessionSummary {
	included := seatFilter(seats)
	var summary SessionSummary
	var hands []*GameResult
	var scores []int64
	var ranks []float64
	var firstShares []float64
	var top2Shares []float64
	for _, session := range sessions {
		if session == nil || session.Faulted {
			continue
		}
		summary.Sessions++
		summary.Hands += len(session.Results)
		hands = append(hands, session.Results...)
		for seat := 0; seat < constant.SeatCount; seat++ {
			if !included[seat] {
				continue
			}
			scores = append(scores, session.Scores[seat])
			ranks = append(ranks, float64(session.Rank[seat]))
			firstShares = append(firstShares, session.FirstShare[seat])
			top2Shares = append(top2Shares, session.Top2Share[seat])
		}
	}
	summary.Summary = Summarize(hands, seats)
	if len(scores) == 0 {
		return summary
	}
	var total int64
	for _, score := range scores {
		total += score
	}
	mean := float64(total) / float64(len(scores))
	var squares float64
	for _, score := range scores {
		delta := float64(score) - mean
		squares += delta * delta
	}
	summary.MeanScore = mean
	if len(scores) > 1 {
		summary.ScoreStd = math.Sqrt(squares / float64(len(scores)-1))
	}
	sortedScores := append([]int64(nil), scores...)
	sort.Slice(sortedScores, func(i, j int) bool { return sortedScores[i] < sortedScores[j] })
	summary.ScoreP01 = sortedScores[(len(sortedScores)+99)/100-1]
	summary.ScoreP05 = sortedScores[(len(sortedScores)*5+99)/100-1]
	summary.MeanRank = meanFloat(ranks)
	summary.FirstShare = meanFloat(firstShares)
	summary.Top2Share = meanFloat(top2Shares)
	return summary
}

func meanFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	var total float64
	for _, value := range values {
		total += value
	}
	return total / float64(len(values))
}
