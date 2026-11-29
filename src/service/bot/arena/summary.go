package arena

import (
	"sort"
	"time"

	"mahjong/src/constant"
)

// Summary 聚合多局中指定座位的指标。
type Summary struct {
	Games  int `json:"games"`
	Seats  int `json:"seats"`
	Wins   int `json:"wins"`
	Losses int `json:"losses"`

	SelfDrawWins   int `json:"self_draw_wins"`
	DiscardWins    int `json:"discard_wins"`
	RobKongWins    int `json:"rob_kong_wins"`
	DealtIns       int `json:"dealt_ins"`
	HighFanDealIns int `json:"high_fan_deal_ins"`
	MultiDealIns   int `json:"multi_deal_ins"`
	RobbedKongs    int `json:"robbed_kongs"`
	HuaZhu         int `json:"hua_zhu"`
	Ting           int `json:"ting"`
	Pongs          int `json:"pongs"`
	ExposedKongs   int `json:"exposed_kongs"`
	ConcealedKongs int `json:"concealed_kongs"`
	AddedKongs     int `json:"added_kongs"`
	Fallbacks      int `json:"fallbacks"`
	DecisionCalls  int `json:"decision_calls"`
	DecisionErrors int `json:"decision_errors"`
	DecisionPanics int `json:"decision_panics"`
	HighFanWins    int `json:"high_fan_wins"`

	WinFanHistogram map[int64]int    `json:"win_fan_histogram"`
	FanSources      map[string]int   `json:"fan_sources,omitempty"`
	FanSourceFan    map[string]int64 `json:"fan_source_fan,omitempty"`
	HuChoices       HuChoices        `json:"hu_choices"`

	ScoreTotal        int64 `json:"score_total"`
	KongScoreTotal    int64 `json:"kong_score_total"`
	HuScoreTotal      int64 `json:"hu_score_total"`
	SelfDrawScore     int64 `json:"self_draw_score_total"`
	DealInLoss        int64 `json:"deal_in_loss_total"`
	HighFanDealInLoss int64 `json:"high_fan_deal_in_loss_total"`
	RobbedKongLoss    int64 `json:"robbed_kong_loss_total"`
	HighFanLoss       int64 `json:"high_fan_loss_total"`
	ScoreMin          int64 `json:"score_min"`
	ScoreP01          int64 `json:"score_p01"`
	ScoreP05          int64 `json:"score_p05"`
	DajiaoScoreTotal  int64 `json:"dajiao_score_total"`
	HuazhuScoreTotal  int64 `json:"huazhu_score_total"`

	AvgScore                 float64 `json:"avg_score"`
	WinRate                  float64 `json:"win_rate"`
	SelfDrawRate             float64 `json:"self_draw_rate"`
	DiscardWinRate           float64 `json:"discard_win_rate"`
	RobKongRate              float64 `json:"rob_kong_rate"`
	DealInRate               float64 `json:"deal_in_rate"`
	AvgDealInLoss            float64 `json:"avg_deal_in_loss"`
	HighFanDealInLossPerSeat float64 `json:"high_fan_deal_in_loss_per_seat"`
	HuaZhuRate               float64 `json:"hua_zhu_rate"`
	TingRate                 float64 `json:"ting_rate"`
	AvgWinFan                float64 `json:"avg_win_fan"`
	HighFanWinRate           float64 `json:"high_fan_win_rate"`
	AvgKongScore             float64 `json:"avg_kong_score"`
	AvgDajiao                float64 `json:"avg_dajiao"`
	AvgHuazhu                float64 `json:"avg_huazhu"`
	AvgPongs                 float64 `json:"avg_pongs"`
	AvgExposedKong           float64 `json:"avg_exposed_kongs"`
	AvgHiddenKong            float64 `json:"avg_hidden_kongs"`
	AvgAddedKong             float64 `json:"avg_added_kongs"`

	DecisionMeanMS float64 `json:"decision_mean_ms"`
	DecisionP50MS  float64 `json:"decision_p50_ms"`
	DecisionP95MS  float64 `json:"decision_p95_ms"`
	DecisionP99MS  float64 `json:"decision_p99_ms"`
	ExchangeP95MS  float64 `json:"exchange_p95_ms"`
	ExchangeP99MS  float64 `json:"exchange_p99_ms"`
	DingqueP95MS   float64 `json:"dingque_p95_ms"`
	DingqueP99MS   float64 `json:"dingque_p99_ms"`

	fanTotal  int64
	scores    []int64
	durations []time.Duration
	exchange  []float64
	dingque   []float64
}

// Summarize 聚合所有局中 seats 指定座位的指标；seats 为空表示全部座位。
func Summarize(results []*GameResult, seats []int) Summary {
	included := seatFilter(seats)
	var summary Summary
	for _, result := range results {
		if result == nil {
			continue
		}
		summary.Games++
		for seat := 0; seat < constant.SeatCount; seat++ {
			if !included[seat] {
				continue
			}
			summary.addSeat(&result.Seats[seat])
		}
	}
	summary.finalize()
	return summary
}

// SummarizeSeats 聚合一组座位结果；games 是这些座位结果来自的局数。
func SummarizeSeats(seats []SeatResult, games int) Summary {
	var summary Summary
	summary.Games = games
	for index := range seats {
		summary.addSeat(&seats[index])
	}
	summary.finalize()
	return summary
}

func seatFilter(seats []int) [constant.SeatCount]bool {
	var included [constant.SeatCount]bool
	if len(seats) == 0 {
		for seat := 0; seat < constant.SeatCount; seat++ {
			included[seat] = true
		}
		return included
	}
	for _, seat := range seats {
		if seat >= 0 && seat < constant.SeatCount {
			included[seat] = true
		}
	}
	return included
}

func (s *Summary) addSeat(seat *SeatResult) {
	s.Seats++
	s.ScoreTotal += seat.Score
	s.scores = append(s.scores, seat.Score)
	if seat.Won {
		s.Wins++
		if s.WinFanHistogram == nil {
			s.WinFanHistogram = make(map[int64]int)
		}
		s.WinFanHistogram[seat.WinFanTotal]++
		if seat.WinFanTotal >= highFanThreshold {
			s.HighFanWins++
		}
	} else {
		s.Losses++
	}
	s.SelfDrawWins += seat.SelfDrawWins
	s.DiscardWins += seat.DiscardWins
	s.RobKongWins += seat.RobKongWins
	s.DealtIns += seat.DealtIn
	s.HighFanDealIns += seat.HighFanDealIns
	s.MultiDealIns += seat.MultiDealIns
	s.DealInLoss += seat.DealInLoss
	s.HighFanDealInLoss += seat.HighFanDealInLoss
	s.RobbedKongLoss += seat.RobbedKongLoss
	s.HighFanLoss += seat.HighFanLoss
	if len(seat.FanSources) > 0 {
		if s.FanSources == nil {
			s.FanSources = make(map[string]int)
			s.FanSourceFan = make(map[string]int64)
		}
		for name, count := range seat.FanSources {
			s.FanSources[name] += count
		}
		for name, fan := range seat.FanSourceFan {
			s.FanSourceFan[name] += fan
		}
	}
	s.HuChoices.SelfDraw.add(seat.HuChoices.SelfDraw)
	s.HuChoices.Discard.add(seat.HuChoices.Discard)
	s.HuChoices.RobKong.add(seat.HuChoices.RobKong)
	s.SelfDrawScore += seat.SelfDrawScore
	s.RobbedKongs += seat.RobbedKong
	if seat.HuaZhu {
		s.HuaZhu++
	}
	if seat.Ting || seat.Won {
		s.Ting++
	}
	s.Pongs += seat.Pongs
	s.ExposedKongs += seat.ExposedKongs
	s.ConcealedKongs += seat.ConcealedKongs
	s.AddedKongs += seat.AddedKongs
	s.Fallbacks += seat.Fallbacks
	s.DecisionCalls += seat.Decisions.Calls
	s.DecisionErrors += seat.Decisions.Errors
	s.DecisionPanics += seat.Decisions.Panics
	s.KongScoreTotal += seat.ScoreByKind[constant.ScoreKindKongExposed] +
		seat.ScoreByKind[constant.ScoreKindKongAdded] + seat.ScoreByKind[constant.ScoreKindKongConcealed]
	s.HuScoreTotal += seat.ScoreByKind[constant.ScoreKindHu] + seat.ScoreByKind[constant.ScoreKindZimo]
	s.DajiaoScoreTotal += seat.ScoreByKind[constant.ScoreKindCheckDajiao]
	s.HuazhuScoreTotal += seat.ScoreByKind[constant.ScoreKindCheckHuazhu]
	s.fanTotal += seat.WinFanTotal
	s.durations = append(s.durations, seat.Decisions.durations...)
	if seat.Decisions.ExchangeMS > 0 {
		s.exchange = append(s.exchange, seat.Decisions.ExchangeMS)
	}
	if seat.Decisions.DingqueMS > 0 {
		s.dingque = append(s.dingque, seat.Decisions.DingqueMS)
	}
}

func (s *Summary) finalize() {
	if s.Seats > 0 {
		seats := float64(s.Seats)
		s.AvgScore = float64(s.ScoreTotal) / seats
		s.WinRate = float64(s.Wins) / seats
		s.HighFanWinRate = float64(s.HighFanWins) / seats
		sort.Slice(s.scores, func(i, j int) bool { return s.scores[i] < s.scores[j] })
		s.ScoreMin = s.scores[0]
		s.ScoreP01 = s.scores[(s.Seats+99)/100-1]
		s.ScoreP05 = s.scores[(s.Seats*5+99)/100-1]
		s.SelfDrawRate = float64(s.SelfDrawWins) / seats
		s.DiscardWinRate = float64(s.DiscardWins) / seats
		s.RobKongRate = float64(s.RobKongWins) / seats
		s.DealInRate = float64(s.DealtIns) / seats
		s.HighFanDealInLossPerSeat = float64(s.HighFanDealInLoss) / seats
		s.HuaZhuRate = float64(s.HuaZhu) / seats
		s.TingRate = float64(s.Ting) / seats
		s.AvgKongScore = float64(s.KongScoreTotal) / seats
		s.AvgDajiao = float64(s.DajiaoScoreTotal) / seats
		s.AvgHuazhu = float64(s.HuazhuScoreTotal) / seats
		s.AvgPongs = float64(s.Pongs) / seats
		s.AvgExposedKong = float64(s.ExposedKongs) / seats
		s.AvgHiddenKong = float64(s.ConcealedKongs) / seats
		s.AvgAddedKong = float64(s.AddedKongs) / seats
	}
	if s.DealtIns > 0 {
		s.AvgDealInLoss = float64(s.DealInLoss) / float64(s.DealtIns)
	}
	if s.Wins > 0 {
		s.AvgWinFan = float64(s.fanTotal) / float64(s.Wins)
	}
	if len(s.durations) > 0 {
		sorted := append([]time.Duration(nil), s.durations...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
		var total time.Duration
		for _, duration := range sorted {
			total += duration
		}
		s.DecisionMeanMS = durationMS(total / time.Duration(len(sorted)))
		s.DecisionP50MS = durationMS(percentile(sorted, 50))
		s.DecisionP95MS = durationMS(percentile(sorted, 95))
		s.DecisionP99MS = durationMS(percentile(sorted, 99))
	}
	s.ExchangeP95MS, s.ExchangeP99MS = openingPercentiles(s.exchange)
	s.DingqueP95MS, s.DingqueP99MS = openingPercentiles(s.dingque)
}

func openingPercentiles(values []float64) (float64, float64) {
	if len(values) == 0 {
		return 0, 0
	}
	sort.Float64s(values)
	return values[(len(values)*95+99)/100-1], values[(len(values)*99+99)/100-1]
}

func (c *HuChoiceCount) add(other HuChoiceCount) {
	c.Taken += other.Taken
	c.Declined += other.Declined
}
