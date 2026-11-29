package main

import (
	"crypto/sha256"
	"fmt"
	"log"
	"math"
	"math/rand"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/rule"
	"mahjong/src/service/bot"
	"mahjong/src/service/bot/arena"
)

const (
	compositeWinWeight    = 5.0
	compositeDealInWeight = 3.0
	compositeHuaZhuWeight = 10.0
)

type seatSpec struct {
	Name   string
	Config *bot.Config
}

func mechanicalSpec() seatSpec {
	return seatSpec{Name: "mechanical"}
}

func engineSpec(name string, config bot.Config) seatSpec {
	copied := config
	return seatSpec{Name: name, Config: &copied}
}

func (s seatSpec) key() string {
	if s.Config == nil {
		return "mechanical"
	}
	return s.Name + ":" + s.Config.Fingerprint()
}

func (s seatSpec) build(rules rule.Engine, deterministic bool) bot.Decider {
	if s.Config == nil {
		return arena.Mechanical{}
	}
	config := *s.Config
	config.Budget.Deterministic = deterministic
	return bot.NewEngine(rules, config)
}

type opponentPool struct {
	name          string
	specs         [constant.SeatCount]seatSpec
	deterministic bool
}

func (p opponentPool) key() string {
	parts := make([]string, 0, constant.SeatCount+2)
	parts = append(parts, p.name, fmt.Sprintf("det=%t", p.deterministic))
	for _, spec := range p.specs {
		parts = append(parts, spec.key())
	}
	return strings.Join(parts, "|")
}

func (p opponentPool) fingerprint() string {
	sum := sha256.Sum256([]byte(p.key()))
	return fmt.Sprintf("%x", sum)
}

func (p opponentPool) specString() string {
	parts := make([]string, 0, constant.SeatCount)
	for _, spec := range p.specs {
		parts = append(parts, spec.Name)
	}
	return strings.Join(parts, ",")
}

func (p opponentPool) build(rules rule.Engine) [constant.SeatCount]bot.Decider {
	var deciders [constant.SeatCount]bot.Decider
	for seat, spec := range p.specs {
		deciders[seat] = spec.build(rules, p.deterministic)
	}
	return deciders
}

func mechanicalPool() opponentPool {
	return opponentPool{
		name: "mechanical",
		specs: [constant.SeatCount]seatSpec{
			mechanicalSpec(), mechanicalSpec(), mechanicalSpec(), mechanicalSpec(),
		},
	}
}

func frozenEfficiencyPool() opponentPool {
	config := arena.FrozenEfficiencyConfig()
	spec := engineSpec("efficiency", config)
	return opponentPool{
		name:  "efficiency",
		specs: [constant.SeatCount]seatSpec{spec, spec, spec, spec},
	}
}

func frozenProductionPool() opponentPool {
	config := arena.FrozenProductionConfig()
	spec := engineSpec("production", config)
	return opponentPool{
		name:  "production",
		specs: [constant.SeatCount]seatSpec{spec, spec, spec, spec},
	}
}

func frozenBalancedV2Pool() opponentPool {
	config := arena.FrozenBalancedV2Config()
	spec := engineSpec("balanced_v2", config)
	return opponentPool{
		name:  "balanced_v2",
		specs: [constant.SeatCount]seatSpec{spec, spec, spec, spec},
	}
}

func configuredPool(config bot.Config) opponentPool {
	name := "configured:" + config.Fingerprint()[:12]
	spec := engineSpec(name, config)
	return opponentPool{
		name:  name,
		specs: [constant.SeatCount]seatSpec{spec, spec, spec, spec},
	}
}

func leaguePool(name string, specs []seatSpec) (opponentPool, error) {
	if len(specs) != constant.SeatCount {
		return opponentPool{}, fmt.Errorf("league pool needs %d seat specs, got %d", constant.SeatCount, len(specs))
	}
	var fixed [constant.SeatCount]seatSpec
	copy(fixed[:], specs)
	return opponentPool{name: name, specs: fixed}, nil
}

type runner struct {
	rules            rule.Engine
	workers          int
	opening          arena.OpeningMode
	handsPerSeed     int
	mu               sync.Mutex
	baselines        map[string]map[int64]*arena.GameResult
	sessionBaselines map[string]map[int64]*arena.SessionResult

	bootstrapIterations int
	bootstrapMethod     string
	minEffect           float64
	maxP95MS            float64
	maxP99MS            float64
	selection           string
	adoptionEnabled     bool
	progressEvery       int
	replaceSeats        []int
}

func newRunner(rules rule.Engine, workers int) *runner {
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	return &runner{
		rules:               rules,
		workers:             workers,
		opening:             arena.OpeningPhysical,
		baselines:           make(map[string]map[int64]*arena.GameResult),
		sessionBaselines:    make(map[string]map[int64]*arena.SessionResult),
		bootstrapIterations: 1000,
		bootstrapMethod:     "seed",
		selection:           "lower",
	}
}

func (r *runner) selectionValue(evaluation *Evaluation) float64 {
	if r.selection == "composite" {
		return evaluation.Composite
	}
	return evaluation.PairedLow
}

type SeedDiff struct {
	Seed                               int64   `json:"seed"`
	CandidateScore                     int64   `json:"candidate_score"`
	BaselineScore                      int64   `json:"baseline_score"`
	ScoreDiff                          float64 `json:"score_diff"`
	CandidateWins                      int     `json:"candidate_wins"`
	BaselineWins                       int     `json:"baseline_wins"`
	CandidateDealIns                   int     `json:"candidate_deal_ins"`
	BaselineDealIns                    int     `json:"baseline_deal_ins"`
	CandidateHighFanDealInLoss         int64   `json:"candidate_high_fan_deal_in_loss"`
	BaselineHighFanDealInLoss          int64   `json:"baseline_high_fan_deal_in_loss"`
	CandidateExternalHighFanDealInLoss int64   `json:"candidate_external_high_fan_deal_in_loss"`
	BaselineExternalHighFanDealInLoss  int64   `json:"baseline_external_high_fan_deal_in_loss"`
	CandidateHuaZhu                    int     `json:"candidate_hua_zhu"`
	BaselineHuaZhu                     int     `json:"baseline_hua_zhu"`
	CandidateSessionScore              int64   `json:"candidate_session_score,omitempty"`
	BaselineSessionScore               int64   `json:"baseline_session_score,omitempty"`
	CandidateRank                      float64 `json:"candidate_rank,omitempty"`
	BaselineRank                       float64 `json:"baseline_rank,omitempty"`
	CandidateFirstShare                float64 `json:"candidate_first_share,omitempty"`
	BaselineFirstShare                 float64 `json:"baseline_first_share,omitempty"`
	CandidateTop2Share                 float64 `json:"candidate_top2_share,omitempty"`
	BaselineTop2Share                  float64 `json:"baseline_top2_share,omitempty"`
	SessionFaulted                     bool    `json:"session_faulted,omitempty"`
	Composite                          float64 `json:"composite"`
}

// PairedLoss reports paid points per candidate seat per hand. A negative
// difference means the candidate paid less than the baseline did.
type PairedLoss struct {
	Candidate float64 `json:"candidate"`
	Baseline  float64 `json:"baseline"`
	Diff      float64 `json:"diff"`
	Low       float64 `json:"low"`
	High      float64 `json:"high"`
	DiffSD    float64 `json:"diff_sd"`
}

type Evaluation struct {
	Label                     string                `json:"label"`
	Config                    bot.Config            `json:"config"`
	Opponent                  string                `json:"opponent"`
	PoolID                    string                `json:"pool_id"`
	PoolSpec                  string                `json:"pool_spec"`
	PoolFingerprint           string                `json:"pool_fingerprint"`
	CandidateVersion          string                `json:"candidate_version"`
	CandidateFingerprint      string                `json:"candidate_fingerprint"`
	Opening                   string                `json:"opening"`
	Deterministic             bool                  `json:"deterministic"`
	LatencyMode               string                `json:"latency_mode"`
	BootstrapMethod           string                `json:"bootstrap_method"`
	Seeds                     int                   `json:"seeds"`
	Games                     int                   `json:"games"`
	SeatSamples               int                   `json:"seat_samples"`
	FaultedGames              int                   `json:"faulted_games"`
	SessionHands              int                   `json:"session_hands,omitempty"`
	Sessions                  int                   `json:"sessions,omitempty"`
	FaultedSessions           int                   `json:"faulted_sessions,omitempty"`
	Candidate                 arena.Summary         `json:"candidate"`
	Baseline                  arena.Summary         `json:"baseline"`
	CandidateSession          *arena.SessionSummary `json:"candidate_session,omitempty"`
	BaselineSession           *arena.SessionSummary `json:"baseline_session,omitempty"`
	PairedMean                float64               `json:"paired_mean"`
	PairedLow                 float64               `json:"paired_low"`
	PairedHigh                float64               `json:"paired_high"`
	PairedLowIID              float64               `json:"paired_low_iid"`
	PairedHighIID             float64               `json:"paired_high_iid"`
	DiffSD                    float64               `json:"diff_sd"`
	SeedsPositive             int                   `json:"seeds_positive"`
	Composite                 float64               `json:"composite"`
	CompositeLow              float64               `json:"composite_low"`
	CompositeHigh             float64               `json:"composite_high"`
	WinRateDiff               float64               `json:"win_rate_diff"`
	WinRateLow                float64               `json:"win_rate_low"`
	WinRateHigh               float64               `json:"win_rate_high"`
	DealInDiff                float64               `json:"deal_in_diff"`
	DealInLow                 float64               `json:"deal_in_low"`
	DealInHigh                float64               `json:"deal_in_high"`
	HighFanDealInLoss         PairedLoss            `json:"high_fan_deal_in_loss"`
	ExternalHighFanDealInLoss *PairedLoss           `json:"external_high_fan_deal_in_loss,omitempty"`
	HuaZhuDiff                float64               `json:"hua_zhu_diff"`
	HuaZhuLow                 float64               `json:"hua_zhu_low"`
	HuaZhuHigh                float64               `json:"hua_zhu_high"`
	MinDetectableEffect       float64               `json:"min_detectable_effect"`
	ThroughputGamesPerS       float64               `json:"throughput_games_per_sec"`
	Adopt                     bool                  `json:"adopt"`
	AdoptionReason            string                `json:"adoption_reason"`
	ElapsedMS                 float64               `json:"elapsed_ms"`

	ReplaceSeats          []int          `json:"replace_seats,omitempty"`
	CandidateGamesPerSeed int            `json:"candidate_games_per_seed"`
	CandidateSeatsPerSeed int            `json:"candidate_seats_per_seed"`
	CandidateOpponents    *arena.Summary `json:"candidate_opponents,omitempty"`
	BaselineOpponents     *arena.Summary `json:"baseline_opponents,omitempty"`

	SeedDiffs []SeedDiff `json:"-"`
}

func (r *runner) evaluate(label string, config bot.Config, seeds []int64, pool opponentPool) (*Evaluation, error) {
	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("%s invalid config: %w", label, err)
	}
	unique := uniqueSeeds(seeds)
	if len(unique) == 0 {
		return nil, fmt.Errorf("%s has no seeds", label)
	}
	candidateConfig := config.Clone()
	candidateConfig.Budget.Deterministic = pool.deterministic
	if err := candidateConfig.Validate(); err != nil {
		return nil, fmt.Errorf("%s invalid candidate runtime config: %w", label, err)
	}
	started := time.Now()
	baselines, err := r.ensureBaselines(pool, unique)
	if err != nil {
		return nil, fmt.Errorf("%s baseline: %w", label, err)
	}
	groups := make([][]int, constant.SeatCount)
	for seat := range groups {
		groups[seat] = []int{seat}
	}
	seatsPerSeed := constant.SeatCount
	var opponentSeats []int
	if len(r.replaceSeats) > 0 {
		groups = [][]int{r.replaceSeats}
		seatsPerSeed = len(r.replaceSeats)
		var replaced [constant.SeatCount]bool
		for _, seat := range r.replaceSeats {
			replaced[seat] = true
		}
		for seat, isReplaced := range replaced {
			if !isReplaced {
				opponentSeats = append(opponentSeats, seat)
			}
		}
	}

	gamesPerSeed := len(groups)
	totalGames := len(unique) * gamesPerSeed
	results := make([]*arena.GameResult, totalGames)
	var completed int64
	err = parallelFor(totalGames, r.workers, func(index int) error {
		seed := unique[index/gamesPerSeed]
		seats := groups[index%gamesPerSeed]
		deciders := pool.build(r.rules)
		for _, seat := range seats {
			deciders[seat] = seatSpec{Name: "candidate", Config: &candidateConfig}.build(r.rules, pool.deterministic)
		}
		result, runErr := arena.RunGame(r.gameConfig(seed, pool.deterministic), r.rules, deciders)
		if runErr != nil {
			return fmt.Errorf("seed %d seats %v: %w", seed, seats, runErr)
		}
		results[index] = result
		if r.progressEvery > 0 {
			done := atomic.AddInt64(&completed, 1)
			if done%int64(r.progressEvery*gamesPerSeed) == 0 {
				log.Printf("%s progress: %d/%d candidate games (%.0fs)", label, done, totalGames,
					time.Since(started).Seconds())
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	seatSamples := len(unique) * seatsPerSeed
	candidateSeats := make([]arena.SeatResult, 0, seatSamples)
	baselineSeats := make([]arena.SeatResult, 0, seatSamples)
	candidateOpponentSeats := make([]arena.SeatResult, 0, len(unique)*len(opponentSeats))
	baselineOpponentSeats := make([]arena.SeatResult, 0, len(unique)*len(opponentSeats))
	seatDiffs := make([]float64, 0, seatSamples)
	seedScore := make([]float64, 0, len(unique))
	seedComposite := make([]float64, 0, len(unique))
	seedWin := make([]float64, 0, len(unique))
	seedDealIn := make([]float64, 0, len(unique))
	seedHighFanDealInLoss := make([]float64, 0, len(unique))
	var seedExternalHighFanDealInLoss []float64
	if len(opponentSeats) > 0 {
		seedExternalHighFanDealInLoss = make([]float64, 0, len(unique))
	}
	var candidateExternalLoss, baselineExternalLoss int64
	seedHuaZhu := make([]float64, 0, len(unique))
	seedDiffs := make([]SeedDiff, 0, len(unique))
	faulted := 0
	for seedIndex, seed := range unique {
		baseline := baselines[seed]
		if baseline == nil {
			return nil, fmt.Errorf("%s missing baseline for seed %d", label, seed)
		}
		if len(baseline.Faults) > 0 {
			faulted++
		}
		record := SeedDiff{Seed: seed}
		for groupIndex, group := range groups {
			result := results[seedIndex*gamesPerSeed+groupIndex]
			if len(result.Faults) > 0 {
				faulted++
			}
			for _, seat := range group {
				candidateSeat := result.Seats[seat]
				baselineSeat := baseline.Seats[seat]
				candidateSeats = append(candidateSeats, candidateSeat)
				baselineSeats = append(baselineSeats, baselineSeat)
				diff := float64(candidateSeat.Score - baselineSeat.Score)
				seatDiffs = append(seatDiffs, diff)
				record.ScoreDiff += diff
				record.CandidateScore += candidateSeat.Score
				record.BaselineScore += baselineSeat.Score
				if candidateSeat.Won {
					record.CandidateWins++
				}
				if baselineSeat.Won {
					record.BaselineWins++
				}
				record.CandidateDealIns += candidateSeat.DealtIn
				record.BaselineDealIns += baselineSeat.DealtIn
				record.addHighFanDealInLoss(&candidateSeat, &baselineSeat, opponentSeats)
				if candidateSeat.HuaZhu {
					record.CandidateHuaZhu++
				}
				if baselineSeat.HuaZhu {
					record.BaselineHuaZhu++
				}
			}
			for _, seat := range opponentSeats {
				candidateOpponentSeats = append(candidateOpponentSeats, result.Seats[seat])
				baselineOpponentSeats = append(baselineOpponentSeats, baseline.Seats[seat])
			}
		}
		seats := float64(seatsPerSeed)
		record.ScoreDiff /= seats
		record.Composite = record.ScoreDiff +
			compositeWinWeight*float64(record.CandidateWins-record.BaselineWins)/seats -
			compositeDealInWeight*float64(record.CandidateDealIns-record.BaselineDealIns)/seats -
			compositeHuaZhuWeight*float64(record.CandidateHuaZhu-record.BaselineHuaZhu)/seats
		seedScore = append(seedScore, record.ScoreDiff)
		seedComposite = append(seedComposite, record.Composite)
		seedWin = append(seedWin, float64(record.CandidateWins-record.BaselineWins)/seats)
		seedDealIn = append(seedDealIn, float64(record.CandidateDealIns-record.BaselineDealIns)/seats)
		seedHighFanDealInLoss = append(seedHighFanDealInLoss, float64(record.CandidateHighFanDealInLoss-record.BaselineHighFanDealInLoss)/seats)
		if len(opponentSeats) > 0 {
			seedExternalHighFanDealInLoss = append(seedExternalHighFanDealInLoss,
				float64(record.CandidateExternalHighFanDealInLoss-record.BaselineExternalHighFanDealInLoss)/seats)
			candidateExternalLoss += record.CandidateExternalHighFanDealInLoss
			baselineExternalLoss += record.BaselineExternalHighFanDealInLoss
		}
		seedHuaZhu = append(seedHuaZhu, float64(record.CandidateHuaZhu-record.BaselineHuaZhu)/seats)
		seedDiffs = append(seedDiffs, record)
	}
	candidateSummary := arena.SummarizeSeats(candidateSeats, len(unique))
	baselineSummary := arena.SummarizeSeats(baselineSeats, len(unique))
	iterations := r.bootstrapIterations
	low, high := clusterBootstrapCI(seedScore, iterations, r.bootstrapSeed())
	lowIID, highIID := bootstrapIIDCI(seatDiffs, iterations, r.bootstrapSeed())
	compositeLow, compositeHigh := clusterBootstrapCI(seedComposite, iterations, r.bootstrapSeed())
	winLow, winHigh := clusterBootstrapCI(seedWin, iterations, r.bootstrapSeed())
	dealInLow, dealInHigh := clusterBootstrapCI(seedDealIn, iterations, r.bootstrapSeed())
	huaZhuLow, huaZhuHigh := clusterBootstrapCI(seedHuaZhu, iterations, r.bootstrapSeed())
	highFanDealInLoss := r.pairedLoss(seedHighFanDealInLoss, candidateSummary.HighFanDealInLoss, baselineSummary.HighFanDealInLoss, seatSamples)
	var externalHighFanDealInLoss *PairedLoss
	if len(opponentSeats) > 0 {
		loss := r.pairedLoss(seedExternalHighFanDealInLoss, candidateExternalLoss, baselineExternalLoss, seatSamples)
		externalHighFanDealInLoss = &loss
	}
	elapsed := time.Since(started)
	evaluation := &Evaluation{
		Label:                     label,
		Config:                    candidateConfig,
		Opponent:                  pool.name,
		PoolID:                    pool.key(),
		PoolSpec:                  pool.specString(),
		PoolFingerprint:           pool.fingerprint(),
		CandidateVersion:          candidateConfig.Version,
		CandidateFingerprint:      candidateConfig.Fingerprint(),
		Opening:                   string(r.opening),
		Deterministic:             pool.deterministic,
		LatencyMode:               latencyMode(pool.deterministic),
		BootstrapMethod:           r.bootstrapMethod,
		Seeds:                     len(unique),
		Games:                     totalGames + len(unique),
		SeatSamples:               seatSamples,
		FaultedGames:              faulted,
		Candidate:                 candidateSummary,
		Baseline:                  baselineSummary,
		PairedMean:                mean(seedScore),
		PairedLow:                 low,
		PairedHigh:                high,
		PairedLowIID:              lowIID,
		PairedHighIID:             highIID,
		DiffSD:                    sampleSD(seedScore),
		SeedsPositive:             positiveCount(seedScore),
		Composite:                 composite(candidateSummary, baselineSummary),
		CompositeLow:              compositeLow,
		CompositeHigh:             compositeHigh,
		WinRateDiff:               mean(seedWin),
		WinRateLow:                winLow,
		WinRateHigh:               winHigh,
		DealInDiff:                mean(seedDealIn),
		DealInLow:                 dealInLow,
		DealInHigh:                dealInHigh,
		HighFanDealInLoss:         highFanDealInLoss,
		ExternalHighFanDealInLoss: externalHighFanDealInLoss,
		HuaZhuDiff:                mean(seedHuaZhu),
		HuaZhuLow:                 huaZhuLow,
		HuaZhuHigh:                huaZhuHigh,
		MinDetectableEffect:       2.8 * sampleSD(seedScore) / math.Sqrt(float64(len(unique))),
		ThroughputGamesPerS:       float64(totalGames+len(unique)) / elapsed.Seconds(),
		ElapsedMS:                 float64(elapsed) / float64(time.Millisecond),

		ReplaceSeats:          append([]int(nil), r.replaceSeats...),
		CandidateGamesPerSeed: gamesPerSeed,
		CandidateSeatsPerSeed: seatsPerSeed,
		SeedDiffs:             seedDiffs,
	}
	if len(opponentSeats) > 0 {
		candidateOpponents := arena.SummarizeSeats(candidateOpponentSeats, len(unique))
		baselineOpponents := arena.SummarizeSeats(baselineOpponentSeats, len(unique))
		evaluation.CandidateOpponents = &candidateOpponents
		evaluation.BaselineOpponents = &baselineOpponents
	}
	if r.adoptionEnabled {
		applyAdoption(evaluation, r.minEffect, r.maxP95MS, r.maxP99MS)
	} else {
		evaluation.AdoptionReason = "adoption gate not applicable"
	}
	return evaluation, nil
}

func (r *runner) runEvaluation(label string, config bot.Config, seeds []int64, pool opponentPool) (*Evaluation, error) {
	if r.handsPerSeed > 0 {
		return r.evaluateSession(label, config, seeds, pool)
	}
	return r.evaluate(label, config, seeds, pool)
}

func (r *runner) evaluateSession(label string, config bot.Config, seeds []int64, pool opponentPool) (*Evaluation, error) {
	if r.handsPerSeed <= 0 {
		return nil, fmt.Errorf("%s session evaluation requires hands per seed", label)
	}
	if len(r.replaceSeats) == 0 {
		return nil, fmt.Errorf("%s session evaluation requires replace seats", label)
	}
	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("%s invalid config: %w", label, err)
	}
	unique := uniqueSeeds(seeds)
	if len(unique) == 0 {
		return nil, fmt.Errorf("%s has no seeds", label)
	}
	candidateConfig := config.Clone()
	candidateConfig.Budget.Deterministic = pool.deterministic
	if err := candidateConfig.Validate(); err != nil {
		return nil, fmt.Errorf("%s invalid candidate runtime config: %w", label, err)
	}
	started := time.Now()
	baselines, err := r.ensureSessionBaselines(pool, unique)
	if err != nil {
		return nil, fmt.Errorf("%s baseline: %w", label, err)
	}
	candidateSpec := seatSpec{Name: "candidate", Config: &candidateConfig}
	candidateSessions := make([]*arena.SessionResult, len(unique))
	var completed int64
	err = parallelFor(len(unique), r.workers, func(index int) error {
		seed := unique[index]
		deciders := pool.build(r.rules)
		for _, seat := range r.replaceSeats {
			deciders[seat] = candidateSpec.build(r.rules, pool.deterministic)
		}
		session, runErr := arena.RunSession(r.rules, deciders, r.sessionConfig(seed, pool.deterministic))
		if runErr != nil {
			log.Printf("%s session seed %d faulted: %v", label, seed, runErr)
		}
		candidateSessions[index] = session
		if r.progressEvery > 0 {
			done := atomic.AddInt64(&completed, 1)
			if done%int64(r.progressEvery) == 0 {
				log.Printf("%s progress: %d/%d sessions (%.0fs)", label, done, len(unique),
					time.Since(started).Seconds())
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	var replaced [constant.SeatCount]bool
	for _, seat := range r.replaceSeats {
		replaced[seat] = true
	}
	var opponentSeats []int
	for seat := 0; seat < constant.SeatCount; seat++ {
		if !replaced[seat] {
			opponentSeats = append(opponentSeats, seat)
		}
	}
	validCandidate := make([]*arena.SessionResult, 0, len(unique))
	validBaseline := make([]*arena.SessionResult, 0, len(unique))
	seedScore := make([]float64, 0, len(unique))
	seedComposite := make([]float64, 0, len(unique))
	seedWin := make([]float64, 0, len(unique))
	seedDealIn := make([]float64, 0, len(unique))
	seedHighFanDealInLoss := make([]float64, 0, len(unique))
	var seedExternalHighFanDealInLoss []float64
	if len(opponentSeats) > 0 {
		seedExternalHighFanDealInLoss = make([]float64, 0, len(unique))
	}
	var candidateExternalLoss, baselineExternalLoss int64
	seedHuaZhu := make([]float64, 0, len(unique))
	seedDiffs := make([]SeedDiff, 0, len(unique))
	faultedSessions := 0
	faultedGames := 0
	seats := float64(len(r.replaceSeats))
	for index, seed := range unique {
		candidate := candidateSessions[index]
		baseline := baselines[seed]
		record := SeedDiff{Seed: seed}
		if candidate == nil || baseline == nil || candidate.Faulted || baseline.Faulted ||
			len(candidate.Results) != len(baseline.Results) {
			record.SessionFaulted = true
			faultedSessions++
			faultedGames += sessionHandsPlayed(candidate) + sessionHandsPlayed(baseline)
			seedDiffs = append(seedDiffs, record)
			continue
		}
		validCandidate = append(validCandidate, candidate)
		validBaseline = append(validBaseline, baseline)
		var candidateSessionScore, baselineSessionScore int64
		for _, seat := range r.replaceSeats {
			candidateSessionScore += candidate.Scores[seat]
			baselineSessionScore += baseline.Scores[seat]
			record.CandidateRank += float64(candidate.Rank[seat])
			record.BaselineRank += float64(baseline.Rank[seat])
			record.CandidateFirstShare += candidate.FirstShare[seat]
			record.BaselineFirstShare += baseline.FirstShare[seat]
			record.CandidateTop2Share += candidate.Top2Share[seat]
			record.BaselineTop2Share += baseline.Top2Share[seat]
		}
		record.CandidateSessionScore = candidateSessionScore
		record.BaselineSessionScore = baselineSessionScore
		record.ScoreDiff = float64(candidateSessionScore-baselineSessionScore) / seats
		record.CandidateRank /= seats
		record.BaselineRank /= seats
		record.CandidateFirstShare /= seats
		record.BaselineFirstShare /= seats
		record.CandidateTop2Share /= seats
		record.BaselineTop2Share /= seats
		for handIndex, candidateHand := range candidate.Results {
			baselineHand := baseline.Results[handIndex]
			for _, seat := range r.replaceSeats {
				candidateSeat := candidateHand.Seats[seat]
				baselineSeat := baselineHand.Seats[seat]
				record.CandidateScore += candidateSeat.Score
				record.BaselineScore += baselineSeat.Score
				if candidateSeat.Won {
					record.CandidateWins++
				}
				if baselineSeat.Won {
					record.BaselineWins++
				}
				record.CandidateDealIns += candidateSeat.DealtIn
				record.BaselineDealIns += baselineSeat.DealtIn
				record.addHighFanDealInLoss(&candidateSeat, &baselineSeat, opponentSeats)
				if candidateSeat.HuaZhu {
					record.CandidateHuaZhu++
				}
				if baselineSeat.HuaZhu {
					record.BaselineHuaZhu++
				}
			}
		}
		denominator := seats * float64(len(candidate.Results))
		record.Composite = record.ScoreDiff +
			compositeWinWeight*float64(record.CandidateWins-record.BaselineWins)/denominator -
			compositeDealInWeight*float64(record.CandidateDealIns-record.BaselineDealIns)/denominator -
			compositeHuaZhuWeight*float64(record.CandidateHuaZhu-record.BaselineHuaZhu)/denominator
		seedScore = append(seedScore, record.ScoreDiff)
		seedComposite = append(seedComposite, record.Composite)
		seedWin = append(seedWin, float64(record.CandidateWins-record.BaselineWins)/denominator)
		seedDealIn = append(seedDealIn, float64(record.CandidateDealIns-record.BaselineDealIns)/denominator)
		seedHighFanDealInLoss = append(seedHighFanDealInLoss,
			float64(record.CandidateHighFanDealInLoss-record.BaselineHighFanDealInLoss)/denominator)
		if len(opponentSeats) > 0 {
			seedExternalHighFanDealInLoss = append(seedExternalHighFanDealInLoss,
				float64(record.CandidateExternalHighFanDealInLoss-record.BaselineExternalHighFanDealInLoss)/denominator)
			candidateExternalLoss += record.CandidateExternalHighFanDealInLoss
			baselineExternalLoss += record.BaselineExternalHighFanDealInLoss
		}
		seedHuaZhu = append(seedHuaZhu, float64(record.CandidateHuaZhu-record.BaselineHuaZhu)/denominator)
		seedDiffs = append(seedDiffs, record)
	}
	candidateSessionSummary := arena.SummarizeSessions(validCandidate, r.replaceSeats)
	baselineSessionSummary := arena.SummarizeSessions(validBaseline, r.replaceSeats)
	candidateSummary := candidateSessionSummary.Summary
	baselineSummary := baselineSessionSummary.Summary
	iterations := r.bootstrapIterations
	low, high := clusterBootstrapCI(seedScore, iterations, r.bootstrapSeed())
	lowIID, highIID := bootstrapIIDCI(seedScore, iterations, r.bootstrapSeed())
	compositeLow, compositeHigh := clusterBootstrapCI(seedComposite, iterations, r.bootstrapSeed())
	winLow, winHigh := clusterBootstrapCI(seedWin, iterations, r.bootstrapSeed())
	dealInLow, dealInHigh := clusterBootstrapCI(seedDealIn, iterations, r.bootstrapSeed())
	huaZhuLow, huaZhuHigh := clusterBootstrapCI(seedHuaZhu, iterations, r.bootstrapSeed())
	seatSamples := candidateSessionSummary.Seats
	highFanDealInLoss := r.pairedLoss(seedHighFanDealInLoss,
		candidateSummary.HighFanDealInLoss, baselineSummary.HighFanDealInLoss, seatSamples)
	var externalHighFanDealInLoss *PairedLoss
	if len(opponentSeats) > 0 {
		loss := r.pairedLoss(seedExternalHighFanDealInLoss, candidateExternalLoss, baselineExternalLoss, seatSamples)
		externalHighFanDealInLoss = &loss
	}
	minDetectableEffect := 0.0
	if len(seedScore) > 0 {
		minDetectableEffect = 2.8 * sampleSD(seedScore) / math.Sqrt(float64(len(seedScore)))
	}
	gameCount := candidateSessionSummary.Games + baselineSessionSummary.Games
	elapsed := time.Since(started)
	evaluation := &Evaluation{
		Label:                     label,
		Config:                    candidateConfig,
		Opponent:                  pool.name,
		PoolID:                    pool.key(),
		PoolSpec:                  pool.specString(),
		PoolFingerprint:           pool.fingerprint(),
		CandidateVersion:          candidateConfig.Version,
		CandidateFingerprint:      candidateConfig.Fingerprint(),
		Opening:                   string(r.opening),
		Deterministic:             pool.deterministic,
		LatencyMode:               latencyMode(pool.deterministic),
		BootstrapMethod:           r.bootstrapMethod,
		Seeds:                     len(unique),
		Games:                     gameCount,
		SeatSamples:               seatSamples,
		FaultedGames:              faultedGames,
		SessionHands:              r.handsPerSeed,
		Sessions:                  len(unique),
		FaultedSessions:           faultedSessions,
		Candidate:                 candidateSummary,
		Baseline:                  baselineSummary,
		CandidateSession:          &candidateSessionSummary,
		BaselineSession:           &baselineSessionSummary,
		PairedMean:                mean(seedScore),
		PairedLow:                 low,
		PairedHigh:                high,
		PairedLowIID:              lowIID,
		PairedHighIID:             highIID,
		DiffSD:                    sampleSD(seedScore),
		SeedsPositive:             positiveCount(seedScore),
		Composite:                 composite(candidateSummary, baselineSummary),
		CompositeLow:              compositeLow,
		CompositeHigh:             compositeHigh,
		WinRateDiff:               mean(seedWin),
		WinRateLow:                winLow,
		WinRateHigh:               winHigh,
		DealInDiff:                mean(seedDealIn),
		DealInLow:                 dealInLow,
		DealInHigh:                dealInHigh,
		HighFanDealInLoss:         highFanDealInLoss,
		ExternalHighFanDealInLoss: externalHighFanDealInLoss,
		HuaZhuDiff:                mean(seedHuaZhu),
		HuaZhuLow:                 huaZhuLow,
		HuaZhuHigh:                huaZhuHigh,
		MinDetectableEffect:       minDetectableEffect,
		ThroughputGamesPerS:       float64(gameCount) / elapsed.Seconds(),
		ElapsedMS:                 float64(elapsed) / float64(time.Millisecond),

		ReplaceSeats:          append([]int(nil), r.replaceSeats...),
		CandidateGamesPerSeed: r.handsPerSeed,
		CandidateSeatsPerSeed: len(r.replaceSeats),
		SeedDiffs:             seedDiffs,
	}
	if len(opponentSeats) > 0 {
		candidateOpponents := arena.SummarizeSessions(validCandidate, opponentSeats).Summary
		baselineOpponents := arena.SummarizeSessions(validBaseline, opponentSeats).Summary
		evaluation.CandidateOpponents = &candidateOpponents
		evaluation.BaselineOpponents = &baselineOpponents
	}
	if r.adoptionEnabled {
		applyAdoption(evaluation, r.minEffect, r.maxP95MS, r.maxP99MS)
	} else {
		evaluation.AdoptionReason = "adoption gate not applicable"
	}
	return evaluation, nil
}

func (r *runner) sessionConfig(seed int64, deterministic bool) arena.SessionConfig {
	return arena.SessionConfig{
		Seed:  seed,
		Hands: r.handsPerSeed,
		Game: arena.GameConfig{
			Opening:       r.opening,
			Deterministic: deterministic,
		},
	}
}

func sessionHandsPlayed(session *arena.SessionResult) int {
	if session == nil || len(session.Results) == 0 {
		return 1
	}
	return len(session.Results)
}

func (r *runner) ensureSessionBaselines(pool opponentPool, seeds []int64) (map[int64]*arena.SessionResult, error) {
	key := fmt.Sprintf("%s|%d|%d|first-winner|%s", r.opening, r.handsPerSeed,
		arena.SessionSeedVersion, pool.key())
	r.mu.Lock()
	cached := r.sessionBaselines[key]
	if cached == nil {
		cached = make(map[int64]*arena.SessionResult)
		r.sessionBaselines[key] = cached
	}
	missing := make([]int64, 0, len(seeds))
	for _, seed := range seeds {
		if _, ok := cached[seed]; !ok {
			missing = append(missing, seed)
		}
	}
	r.mu.Unlock()
	if len(missing) == 0 {
		return cached, nil
	}
	results := make([]*arena.SessionResult, len(missing))
	err := parallelFor(len(missing), r.workers, func(index int) error {
		session, runErr := arena.RunSession(r.rules, pool.build(r.rules),
			r.sessionConfig(missing[index], pool.deterministic))
		if runErr != nil {
			log.Printf("baseline session seed %d faulted: %v", missing[index], runErr)
		}
		results[index] = session
		return nil
	})
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	for index, seed := range missing {
		cached[seed] = results[index]
	}
	r.mu.Unlock()
	return cached, nil
}

// The external split is available for fixed lineups where opponentSeats
// identifies unchanged recipients in both the candidate and baseline games.
func (r *SeedDiff) addHighFanDealInLoss(candidate, baseline *arena.SeatResult, opponentSeats []int) {
	r.CandidateHighFanDealInLoss += candidate.HighFanDealInLoss
	r.BaselineHighFanDealInLoss += baseline.HighFanDealInLoss
	for _, seat := range opponentSeats {
		r.CandidateExternalHighFanDealInLoss += candidate.HighFanDealInLossByWinner[seat]
		r.BaselineExternalHighFanDealInLoss += baseline.HighFanDealInLossByWinner[seat]
	}
}

func (r *runner) pairedLoss(seedDiffs []float64, candidateTotal, baselineTotal int64, seats int) PairedLoss {
	if seats <= 0 {
		seats = 1
	}
	low, high := clusterBootstrapCI(seedDiffs, r.bootstrapIterations, r.bootstrapSeed())
	return PairedLoss{
		Candidate: float64(candidateTotal) / float64(seats),
		Baseline:  float64(baselineTotal) / float64(seats),
		Diff:      mean(seedDiffs),
		Low:       low,
		High:      high,
		DiffSD:    sampleSD(seedDiffs),
	}
}

func (r *runner) bootstrapSeed() int64 {
	return 20240501
}

func applyAdoption(evaluation *Evaluation, minEffect, maxP95MS, maxP99MS float64) {
	var reasons []string
	if evaluation.PairedMean <= minEffect {
		reasons = append(reasons, fmt.Sprintf("paired mean %.4f <= min effect %.4f", evaluation.PairedMean, minEffect))
	}
	if evaluation.PairedLow <= 0 {
		reasons = append(reasons, fmt.Sprintf("cluster low %.4f <= 0", evaluation.PairedLow))
	}
	if evaluation.Seeds < 2000 {
		reasons = append(reasons, fmt.Sprintf("seeds %d < 2000", evaluation.Seeds))
	}
	if evaluation.FaultedGames != 0 {
		reasons = append(reasons, fmt.Sprintf("faulted games %d", evaluation.FaultedGames))
	}
	if evaluation.FaultedSessions != 0 {
		reasons = append(reasons, fmt.Sprintf("faulted sessions %d", evaluation.FaultedSessions))
	}
	if maxP95MS > 0 && evaluation.Candidate.DecisionP95MS > maxP95MS {
		reasons = append(reasons, fmt.Sprintf("p95 %.2fms > %.2fms", evaluation.Candidate.DecisionP95MS, maxP95MS))
	}
	if maxP99MS > 0 && evaluation.Candidate.DecisionP99MS > maxP99MS {
		reasons = append(reasons, fmt.Sprintf("p99 %.2fms > %.2fms", evaluation.Candidate.DecisionP99MS, maxP99MS))
	}
	if len(reasons) > 0 {
		evaluation.Adopt = false
		evaluation.AdoptionReason = strings.Join(reasons, "; ")
		return
	}
	evaluation.Adopt = true
	evaluation.AdoptionReason = "paired held-out cluster CI passes"
}

func latencyMode(deterministic bool) string {
	if deterministic {
		return "deterministic"
	}
	return "wall_clock"
}

func (r *runner) gameConfig(seed int64, deterministic bool) arena.GameConfig {
	return arena.GameConfig{
		Seed:          seed,
		HandId:        benchHandID(seed),
		Opening:       r.opening,
		Deterministic: deterministic,
	}
}

func benchHandID(seed int64) string {
	return fmt.Sprintf("bench-%d", seed)
}

func (r *runner) ensureBaselines(pool opponentPool, seeds []int64) (map[int64]*arena.GameResult, error) {
	key := string(r.opening) + "|" + pool.key()
	r.mu.Lock()
	cached := r.baselines[key]
	if cached == nil {
		cached = make(map[int64]*arena.GameResult)
		r.baselines[key] = cached
	}
	missing := make([]int64, 0, len(seeds))
	for _, seed := range seeds {
		if _, ok := cached[seed]; !ok {
			missing = append(missing, seed)
		}
	}
	r.mu.Unlock()
	if len(missing) == 0 {
		return cached, nil
	}
	results := make([]*arena.GameResult, len(missing))
	err := parallelFor(len(missing), r.workers, func(index int) error {
		result, runErr := arena.RunGame(r.gameConfig(missing[index], pool.deterministic), r.rules, pool.build(r.rules))
		if runErr != nil {
			return fmt.Errorf("baseline seed %d: %w", missing[index], runErr)
		}
		results[index] = result
		return nil
	})
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	for index, seed := range missing {
		cached[seed] = results[index]
	}
	r.mu.Unlock()
	return cached, nil
}

func composite(candidate, baseline arena.Summary) float64 {
	return candidate.AvgScore - baseline.AvgScore +
		compositeWinWeight*(candidate.WinRate-baseline.WinRate) -
		compositeDealInWeight*(candidate.DealInRate-baseline.DealInRate) -
		compositeHuaZhuWeight*(candidate.HuaZhuRate-baseline.HuaZhuRate)
}

func clusterBootstrapCI(perSeed []float64, iterations int, seed int64) (float64, float64) {
	if len(perSeed) == 0 {
		return 0, 0
	}
	rng := rand.New(rand.NewSource(seed))
	means := make([]float64, iterations)
	for index := range means {
		sum := 0.0
		for draw := 0; draw < len(perSeed); draw++ {
			sum += perSeed[rng.Intn(len(perSeed))]
		}
		means[index] = sum / float64(len(perSeed))
	}
	return percentileCI(means)
}

func bootstrapIIDCI(values []float64, iterations int, seed int64) (float64, float64) {
	if len(values) == 0 {
		return 0, 0
	}
	rng := rand.New(rand.NewSource(seed))
	means := make([]float64, iterations)
	for index := range means {
		sum := 0.0
		for draw := 0; draw < len(values); draw++ {
			sum += values[rng.Intn(len(values))]
		}
		means[index] = sum / float64(len(values))
	}
	return percentileCI(means)
}

func percentileCI(samples []float64) (float64, float64) {
	if len(samples) == 0 {
		return 0, 0
	}
	sort.Float64s(samples)
	lowIndex := int(float64(len(samples)) * 0.025)
	highIndex := int(float64(len(samples))*0.975) - 1
	if lowIndex < 0 {
		lowIndex = 0
	}
	if highIndex >= len(samples) {
		highIndex = len(samples) - 1
	}
	return samples[lowIndex], samples[highIndex]
}

func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	total := 0.0
	for _, value := range values {
		total += value
	}
	return total / float64(len(values))
}

func sampleSD(values []float64) float64 {
	if len(values) < 2 {
		return 0
	}
	average := mean(values)
	total := 0.0
	for _, value := range values {
		delta := value - average
		total += delta * delta
	}
	return math.Sqrt(total / float64(len(values)-1))
}

func positiveCount(values []float64) int {
	count := 0
	for _, value := range values {
		if value > 0 {
			count++
		}
	}
	return count
}

func uniqueSeeds(seeds []int64) []int64 {
	seen := make(map[int64]struct{}, len(seeds))
	unique := make([]int64, 0, len(seeds))
	for _, seed := range seeds {
		if _, ok := seen[seed]; ok {
			continue
		}
		seen[seed] = struct{}{}
		unique = append(unique, seed)
	}
	return unique
}

func makeSeeds(count int, offset int64) []int64 {
	if count <= 0 {
		return nil
	}
	seeds := make([]int64, count)
	for index := range seeds {
		seeds[index] = offset + int64(index) + 1
	}
	return seeds
}

func parallelFor(total, workers int, fn func(index int) error) error {
	if total <= 0 {
		return nil
	}
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	if workers > total {
		workers = total
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				if err := fn(index); err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
				}
			}
		}()
	}
	for index := 0; index < total; index++ {
		jobs <- index
	}
	close(jobs)
	wg.Wait()
	return firstErr
}
