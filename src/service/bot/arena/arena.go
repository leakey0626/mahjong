package arena

import (
	"context"
	"fmt"
	"sort"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
	"mahjong/src/service/bot"
	svchand "mahjong/src/service/hand"
)

const (
	defaultTableId         = "arena-table"
	defaultHandId          = "arena-hand"
	defaultStartAt         = int64(1_700_000_000)
	defaultMaxSteps        = 4096
	defaultDecisionTimeout = 5 * time.Second
	deterministicTimeout   = time.Hour
	scoreKindCount         = 8
)

// GameConfig 描述一局无头牌的运行参数；零值字段使用默认值。
type GameConfig struct {
	TableId         string
	HandId          string
	Seed            int64
	StartAt         int64
	MaxSteps        int
	DecisionTimeout time.Duration
	Deterministic   bool
}

// DecisionStats 汇总一个座位的决策调用次数、错误与耗时。
type DecisionStats struct {
	Calls  int     `json:"calls"`
	Errors int     `json:"errors"`
	Panics int     `json:"panics"`
	MeanMS float64 `json:"mean_ms"`
	P50MS  float64 `json:"p50_ms"`
	P95MS  float64 `json:"p95_ms"`

	durations []time.Duration
}

// SeatResult 是一局中一个座位的产出指标。
type SeatResult struct {
	Seat           int                   `json:"seat"`
	Score          int64                 `json:"score"`
	Won            bool                  `json:"won"`
	HuaZhu         bool                  `json:"hua_zhu"`
	Ting           bool                  `json:"ting"`
	TingFanTotal   int64                 `json:"ting_fan_total"`
	Wins           int                   `json:"wins"`
	WinFanTotal    int64                 `json:"win_fan_total"`
	SelfDrawWins   int                   `json:"self_draw_wins"`
	DiscardWins    int                   `json:"discard_wins"`
	RobKongWins    int                   `json:"rob_kong_wins"`
	DealtIn        int                   `json:"dealt_in"`
	RobbedKong     int                   `json:"robbed_kong"`
	Fallbacks      int                   `json:"fallbacks"`
	Pongs          int                   `json:"pongs"`
	ExposedKongs   int                   `json:"exposed_kongs"`
	ConcealedKongs int                   `json:"concealed_kongs"`
	AddedKongs     int                   `json:"added_kongs"`
	Tiles          int                   `json:"tiles"`
	Melds          int                   `json:"melds"`
	ScoreByKind    [scoreKindCount]int64 `json:"score_by_kind"`
	Decisions      DecisionStats         `json:"decisions"`
}

// GameResult 是一局无头牌的完整结果。
type GameResult struct {
	Seed   int64                          `json:"seed"`
	HandId string                         `json:"hand_id"`
	Steps  int                            `json:"steps"`
	Reason constant.HandEndReason         `json:"reason"`
	Seats  [constant.SeatCount]SeatResult `json:"seats"`
	Faults []string                       `json:"faults,omitempty"`
}

// RunGame 使用确定性牌墙与四个决策器跑完一局；决策器为 nil 时使用 Mechanical。
func RunGame(config GameConfig, rules rule.Engine, deciders [constant.SeatCount]bot.Decider) (*GameResult, error) {
	config = normalizeConfig(config)
	if rules == nil {
		rules = rule.NewSichuan()
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		if deciders[seat] == nil {
			deciders[seat] = Mechanical{}
		}
	}

	seed := config.Seed
	settle := svchand.NewSettleService(rules)
	game := &game{
		config: config,
		rules:  rules,
		table:  newTable(config),
		start: svchand.NewStartService(func() (*entity.Wall, svchand.Error) {
			wall := entity.NewWall()
			wall.ShuffleWith(seed)
			return wall, nil
		}),
		deciders: deciders,
		settle:   settle,
		now:      config.StartAt,
	}
	game.actions = svchand.NewActionService(rules, settle)
	if err := game.run(); err != nil {
		return nil, err
	}
	return game.result()
}

func normalizeConfig(config GameConfig) GameConfig {
	if config.TableId == "" {
		config.TableId = defaultTableId
	}
	if config.HandId == "" {
		config.HandId = defaultHandId
	}
	if config.StartAt == 0 {
		config.StartAt = defaultStartAt
	}
	if config.MaxSteps <= 0 {
		config.MaxSteps = defaultMaxSteps
	}
	if config.DecisionTimeout <= 0 {
		if config.Deterministic {
			config.DecisionTimeout = deterministicTimeout
		} else {
			config.DecisionTimeout = defaultDecisionTimeout
		}
	}
	return config
}

func newTable(config GameConfig) *entity.Table {
	var seats [constant.SeatCount]*entity.Seat
	for seat := 0; seat < constant.SeatCount; seat++ {
		seats[seat] = &entity.Seat{
			UserId:       int64(seat + 1),
			IsBot:        true,
			Status:       constant.SeatStatusActive,
			StintId:      fmt.Sprintf("arena-stint-%d", seat),
			LastActiveAt: config.StartAt,
		}
	}
	return &entity.Table{
		Id:         config.TableId,
		Config:     &entity.TableConfig{EnableBots: true},
		Status:     constant.TableStatusWaiting,
		HostUserId: 1,
		HostSeat:   0,
		Seats:      seats,
		CreatedAt:  config.StartAt,
	}
}

type emitter struct{}

func (emitter) Emit(constant.EventKind, value.EventPayload) {}

type game struct {
	config   GameConfig
	rules    rule.Engine
	table    *entity.Table
	start    *svchand.StartService
	actions  *svchand.ActionService
	settle   *svchand.SettleService
	deciders [constant.SeatCount]bot.Decider
	stats    [constant.SeatCount]DecisionStats
	fallback [constant.SeatCount]int
	faults   []string
	now      int64
	steps    int
}

func (g *game) run() error {
	if err := g.start.Start(g.table, g.config.HandId, g.now, emitter{}); err != nil {
		return fmt.Errorf("start hand: %w", err)
	}
	for {
		current := g.table.Hand
		if current == nil {
			return fmt.Errorf("hand missing")
		}
		if err := checkConservation(current); err != nil {
			return err
		}
		if current.Phase == constant.HandPhaseEnded {
			return nil
		}
		if g.steps >= g.config.MaxSteps {
			return fmt.Errorf("max steps %d exceeded in phase %v", g.config.MaxSteps, current.Phase)
		}
		g.steps++
		g.now++
		var err error
		switch current.Phase {
		case constant.HandPhaseDingque:
			err = g.dingque()
		case constant.HandPhasePlaying:
			err = g.playing()
		case constant.HandPhaseClaiming:
			err = g.claiming()
		default:
			err = fmt.Errorf("unsupported hand phase %v", current.Phase)
		}
		if err != nil {
			return err
		}
	}
}

func (g *game) dingque() error {
	current := g.table.Hand
	for seat := 0; seat < constant.SeatCount; seat++ {
		if current.Phase != constant.HandPhaseDingque {
			return nil
		}
		player := current.PlayerAt(seat)
		if player == nil || player.HasDingque {
			continue
		}
		observation := bot.Observe(g.table, current, seat)
		decision, err := g.decide(seat, observation)
		if err == nil && decision.Kind == bot.TaskKindDingque && decision.Suit.Valid() {
			if applyErr := g.actions.Dingque(g.table, seat, decision.Suit, false, g.now, emitter{}); applyErr == nil {
				continue
			}
		}
		g.fallback[seat]++
		if applyErr := g.actions.AutoDingque(g.table, seat, g.now, emitter{}); applyErr != nil {
			return fmt.Errorf("auto dingque seat %d: %w", seat, applyErr)
		}
	}
	return nil
}

func (g *game) playing() error {
	current := g.table.Hand
	seat := current.ActingSeat
	if seat < 0 || seat >= constant.SeatCount {
		return fmt.Errorf("playing phase without acting seat")
	}
	observation := bot.Observe(g.table, current, seat)
	decision, err := g.decide(seat, observation)
	if err == nil && g.tryTurn(seat, decision) {
		return nil
	}
	g.fallback[seat]++
	return g.fallbackTurn(seat)
}

func (g *game) tryTurn(seat int, decision bot.Decision) bool {
	current := g.table.Hand
	if decision.Kind != bot.TaskKindTurn || !decision.Tile.Valid() {
		return false
	}
	player := current.PlayerAt(seat)
	if player == nil || !hasTile(player.Tiles, decision.Tile) {
		return false
	}
	switch decision.ClaimKind {
	case 0:
		return g.actions.Discard(g.table, seat, decision.Tile, false, g.now, emitter{}) == nil
	case constant.ClaimKindHu, constant.ClaimKindConcealedKong, constant.ClaimKindAddedKong:
		if !optionExists(current.TurnOptions, decision.ClaimKind, decision.Tile) {
			return false
		}
		return g.actions.Claim(g.table, seat, "", decision.ClaimKind, decision.Tile, g.now, emitter{}) == nil
	default:
		return false
	}
}

func (g *game) fallbackTurn(seat int) error {
	current := g.table.Hand
	if current.Phase != constant.HandPhasePlaying || current.ActingSeat != seat {
		return nil
	}
	for _, option := range current.TurnOptions {
		if option.Kind != constant.ClaimKindHu {
			continue
		}
		if err := g.actions.Claim(g.table, seat, "", option.Kind, option.Tile, g.now, emitter{}); err == nil {
			return nil
		}
		break
	}
	if err := g.actions.AutoDiscard(g.table, seat, g.now, emitter{}); err != nil {
		return fmt.Errorf("auto discard seat %d: %w", seat, err)
	}
	return nil
}

func (g *game) claiming() error {
	current := g.table.Hand
	window := current.ClaimWindow
	if window == nil {
		return fmt.Errorf("claiming phase without window")
	}
	windowId := window.Id
	eligible := append([]int(nil), window.Eligible...)
	for _, seat := range eligible {
		current = g.table.Hand
		if current.Phase != constant.HandPhaseClaiming || current.ClaimWindow == nil {
			return nil
		}
		window = current.ClaimWindow
		if window.Id != windowId {
			return fmt.Errorf("claim window changed mid-drive: %s -> %s", windowId, window.Id)
		}
		if _, responded := window.Responses[seat]; responded {
			continue
		}
		observation := bot.Observe(g.table, current, seat)
		decision, err := g.decide(seat, observation)
		if err == nil && g.tryClaim(seat, decision, window) {
			continue
		}
		g.fallback[seat]++
		if err := g.fallbackClaim(seat, window); err != nil {
			return err
		}
	}
	return nil
}

func (g *game) tryClaim(seat int, decision bot.Decision, window *entity.ClaimWindow) bool {
	if decision.Kind != bot.TaskKindClaim || !decision.Tile.Equal(window.Tile) {
		return false
	}
	switch decision.ClaimKind {
	case constant.ClaimKindHu, constant.ClaimKindKong, constant.ClaimKindPong:
		if !optionExists(window.Options[seat], decision.ClaimKind, decision.Tile) {
			return false
		}
		return g.actions.Claim(g.table, seat, window.Id, decision.ClaimKind, decision.Tile, g.now, emitter{}) == nil
	case constant.ClaimKindPass:
		return g.actions.Pass(g.table, seat, window.Id, g.now, emitter{}) == nil
	default:
		return false
	}
}

func (g *game) fallbackClaim(seat int, window *entity.ClaimWindow) error {
	current := g.table.Hand
	if current.Phase != constant.HandPhaseClaiming || current.ClaimWindow == nil ||
		current.ClaimWindow.Id != window.Id {
		return nil
	}
	for _, option := range window.Options[seat] {
		if option.Kind != constant.ClaimKindHu {
			continue
		}
		if err := g.actions.Claim(g.table, seat, window.Id, option.Kind, option.Tile, g.now, emitter{}); err == nil {
			return nil
		}
		break
	}
	if err := g.actions.Pass(g.table, seat, window.Id, g.now, emitter{}); err != nil {
		return fmt.Errorf("fallback pass seat %d: %w", seat, err)
	}
	return nil
}

func (g *game) decide(seat int, observation bot.Observation) (decision bot.Decision, err error) {
	decider := g.deciders[seat]
	stats := &g.stats[seat]
	stats.Calls++
	ctx, cancel := context.WithTimeout(context.Background(), g.config.DecisionTimeout)
	defer cancel()
	start := time.Now()
	defer func() {
		stats.durations = append(stats.durations, time.Since(start))
		if recovered := recover(); recovered != nil {
			stats.Panics++
			decision = bot.Decision{}
			err = fmt.Errorf("bot panic seat %d: %v", seat, recovered)
		}
		if err != nil {
			stats.Errors++
		}
	}()
	return decider.Decide(ctx, observation)
}

func (g *game) result() (*GameResult, error) {
	current := g.table.Hand
	settlement := g.settle.LastSettlement(current.Id)
	if settlement == nil {
		return nil, fmt.Errorf("hand %s ended without settlement", current.Id)
	}
	result := &GameResult{
		Seed:   g.config.Seed,
		HandId: current.Id,
		Steps:  g.steps,
		Reason: current.EndReason,
		Faults: append([]string(nil), g.faults...),
	}
	var total int64
	for seat := 0; seat < constant.SeatCount; seat++ {
		seatResult := &result.Seats[seat]
		seatResult.Seat = seat
		seatResult.Decisions = g.stats[seat]
		finalizeStats(&seatResult.Decisions)
		entry := findEntry(settlement, seat)
		if entry != nil {
			seatResult.Score = entry.DeltaCoins
			seatResult.Won = entry.Won
			seatResult.HuaZhu = entry.HuaZhu
			seatResult.Ting = len(entry.Tings) > 0
			seatResult.TingFanTotal = entry.TingFanTotal
			for _, item := range entry.Items {
				if item.Kind >= 0 && int(item.Kind) < scoreKindCount {
					seatResult.ScoreByKind[item.Kind] += item.Amount
				}
			}
		}
		total += seatResult.Score
		player := current.PlayerAt(seat)
		if player != nil {
			seatResult.Tiles = len(player.Tiles)
			seatResult.Melds = len(player.Melds)
			for _, meld := range player.Melds {
				switch meld.Kind {
				case constant.MeldKindPong:
					seatResult.Pongs++
				case constant.MeldKindKongExposed:
					seatResult.ExposedKongs++
				case constant.MeldKindKongConcealed:
					seatResult.ConcealedKongs++
				case constant.MeldKindKongAdded:
					seatResult.AddedKongs++
				}
			}
		}
	}
	if total != 0 {
		return nil, fmt.Errorf("settlement is not zero-sum: total=%d", total)
	}
	for index := range current.Wins {
		win := &current.Wins[index]
		if win.Seat < 0 || win.Seat >= constant.SeatCount {
			continue
		}
		seatResult := &result.Seats[win.Seat]
		seatResult.Wins++
		seatResult.WinFanTotal += win.FanTotal
		switch {
		case win.SelfDraw:
			seatResult.SelfDrawWins++
		case win.RobKong:
			seatResult.RobKongWins++
			if win.FromSeat >= 0 && win.FromSeat < constant.SeatCount {
				result.Seats[win.FromSeat].RobbedKong++
			}
		default:
			seatResult.DiscardWins++
			if win.FromSeat >= 0 && win.FromSeat < constant.SeatCount {
				result.Seats[win.FromSeat].DealtIn++
			}
		}
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		if g.fallback[seat] == 0 {
			continue
		}
		result.Seats[seat].Fallbacks = g.fallback[seat]
		result.Faults = append(result.Faults,
			fmt.Sprintf("seat %d used %d mechanical fallbacks", seat, g.fallback[seat]))
	}
	return result, nil
}

func finalizeStats(stats *DecisionStats) {
	if len(stats.durations) == 0 {
		return
	}
	sorted := append([]time.Duration(nil), stats.durations...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	var total time.Duration
	for _, duration := range sorted {
		total += duration
	}
	stats.MeanMS = float64(total) / float64(time.Millisecond) / float64(len(sorted))
	stats.P50MS = durationMS(percentile(sorted, 50))
	stats.P95MS = durationMS(percentile(sorted, 95))
}

func percentile(sorted []time.Duration, percent int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	index := (len(sorted)*percent+99)/100 - 1
	if index < 0 {
		index = 0
	}
	if index >= len(sorted) {
		index = len(sorted) - 1
	}
	return sorted[index]
}

func durationMS(duration time.Duration) float64 {
	return float64(duration) / float64(time.Millisecond)
}

func findEntry(settlement *value.Settlement, seat int) *value.SettlementEntry {
	if settlement == nil {
		return nil
	}
	for index := range settlement.Entries {
		if settlement.Entries[index].SeatIndex == seat {
			return &settlement.Entries[index]
		}
	}
	return nil
}

func checkConservation(current *entity.Hand) error {
	total := current.Wall.Remaining() + current.TileCount() + current.DiscardCount() +
		current.MeldTileCount() + len(current.WinTiles)
	if total != constant.WallSize {
		return fmt.Errorf("tile conservation broken: wall=%d hands=%d discards=%d melds=%d wins=%d total=%d",
			current.Wall.Remaining(), current.TileCount(), current.DiscardCount(),
			current.MeldTileCount(), len(current.WinTiles), total)
	}
	return nil
}

func hasTile(tiles []entity.Tile, target entity.Tile) bool {
	for _, current := range tiles {
		if current.Equal(target) {
			return true
		}
	}
	return false
}

func optionExists(options []entity.ClaimOption, kind constant.ClaimKind, tile entity.Tile) bool {
	for _, option := range options {
		if option.Kind == kind && option.Tile.Equal(tile) {
			return true
		}
	}
	return false
}
