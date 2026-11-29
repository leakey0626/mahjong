package arena

import (
	"context"
	"fmt"
	"math/rand"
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
	scoreKindCount         = int(constant.ScoreKindCheckHuazhu) + 1
	highFanThreshold       = 5
)

// OpeningMode controls the deal and opening phases.
type OpeningMode string

const (
	OpeningPhysical OpeningMode = "physical"
	OpeningLegacy   OpeningMode = "legacy"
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
	Opening         OpeningMode
	DealerSeat      *int
}

// DecisionStats 汇总一个座位的决策调用次数、错误与耗时。
type DecisionStats struct {
	Calls  int     `json:"calls"`
	Errors int     `json:"errors"`
	Panics int     `json:"panics"`
	MeanMS float64 `json:"mean_ms"`
	P50MS  float64 `json:"p50_ms"`
	P95MS  float64 `json:"p95_ms"`
	P99MS  float64 `json:"p99_ms"`

	ExchangeMS float64 `json:"exchange_ms,omitempty"`
	DingqueMS  float64 `json:"dingque_ms,omitempty"`

	durations []time.Duration
}

// HuChoiceCount counts responses to legal Hu options, including successful fallbacks.
type HuChoiceCount struct {
	Taken    int `json:"taken"`
	Declined int `json:"declined"`
}

func (c *HuChoiceCount) record(options []entity.ClaimOption, kind constant.ClaimKind) {
	for _, option := range options {
		if option.Kind != constant.ClaimKindHu {
			continue
		}
		if kind == constant.ClaimKindHu {
			c.Taken++
		} else {
			c.Declined++
		}
		return
	}
}

// HuChoices separates self-draw, discard and rob-kong decisions.
type HuChoices struct {
	SelfDraw HuChoiceCount `json:"self_draw"`
	Discard  HuChoiceCount `json:"discard"`
	RobKong  HuChoiceCount `json:"rob_kong"`
}

// SeatResult 是一局中一个座位的产出指标。
type SeatResult struct {
	Seat                      int                       `json:"seat"`
	Score                     int64                     `json:"score"`
	Won                       bool                      `json:"won"`
	HuaZhu                    bool                      `json:"hua_zhu"`
	Ting                      bool                      `json:"ting"`
	TingFanTotal              int64                     `json:"ting_fan_total"`
	Wins                      int                       `json:"wins"`
	WinFanTotal               int64                     `json:"win_fan_total"`
	HighFanLoss               int64                     `json:"high_fan_loss"`
	HuChoices                 HuChoices                 `json:"hu_choices"`
	SelfDrawWins              int                       `json:"self_draw_wins"`
	DiscardWins               int                       `json:"discard_wins"`
	RobKongWins               int                       `json:"rob_kong_wins"`
	DealtIn                   int                       `json:"dealt_in"`
	DealInLoss                int64                     `json:"deal_in_loss"`
	HighFanDealIns            int                       `json:"high_fan_deal_ins"`
	HighFanDealInLoss         int64                     `json:"high_fan_deal_in_loss"`
	HighFanDealInLossByWinner [constant.SeatCount]int64 `json:"high_fan_deal_in_loss_by_winner"`
	MultiDealIns              int                       `json:"multi_deal_ins"`
	RobbedKong                int                       `json:"robbed_kong"`
	RobbedKongLoss            int64                     `json:"robbed_kong_loss"`
	SelfDrawScore             int64                     `json:"self_draw_score"`
	Fallbacks                 int                       `json:"fallbacks"`
	Pongs                     int                       `json:"pongs"`
	ExposedKongs              int                       `json:"exposed_kongs"`
	ConcealedKongs            int                       `json:"concealed_kongs"`
	AddedKongs                int                       `json:"added_kongs"`
	Tiles                     int                       `json:"tiles"`
	Melds                     int                       `json:"melds"`
	FanSources                map[string]int            `json:"fan_sources,omitempty"`
	FanSourceFan              map[string]int64          `json:"fan_source_fan,omitempty"`
	ScoreByKind               [scoreKindCount]int64     `json:"score_by_kind"`
	Decisions                 DecisionStats             `json:"decisions"`
}

// GameResult 是一局无头牌的完整结果。
type GameResult struct {
	Seed              int64                          `json:"seed"`
	HandId            string                         `json:"hand_id"`
	Opening           OpeningMode                    `json:"opening"`
	DealerSeat        int                            `json:"dealer_seat"`
	OpeningDice       [2]int                         `json:"opening_dice"`
	ExchangeDirection constant.ExchangeDirection     `json:"exchange_direction"`
	FirstWinnerSeat   int                            `json:"first_winner_seat"`
	Steps             int                            `json:"steps"`
	Reason            constant.HandEndReason         `json:"reason"`
	Seats             [constant.SeatCount]SeatResult `json:"seats"`
	Faults            []string                       `json:"faults,omitempty"`
}

// RunGame 使用确定性牌墙与四个决策器跑完一局；决策器为 nil 时使用 Mechanical。
func RunGame(config GameConfig, rules rule.Engine, deciders [constant.SeatCount]bot.Decider) (*GameResult, error) {
	config = normalizeConfig(config)
	if config.Opening != OpeningPhysical && config.Opening != OpeningLegacy {
		return nil, fmt.Errorf("unknown opening mode %q", config.Opening)
	}
	if config.DealerSeat != nil && (*config.DealerSeat < 0 || *config.DealerSeat >= constant.SeatCount) {
		return nil, fmt.Errorf("dealer seat %d out of range", *config.DealerSeat)
	}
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
	if config.Opening == "" {
		config.Opening = OpeningPhysical
	}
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
	table := &entity.Table{
		Id:         config.TableId,
		Config:     &entity.TableConfig{EnableBots: true},
		Status:     constant.TableStatusWaiting,
		HostUserId: 1,
		HostSeat:   0,
		Seats:      seats,
		CreatedAt:  config.StartAt,
	}
	if config.DealerSeat != nil {
		table.DealerSeat = *config.DealerSeat
	}
	return table
}

type emitter struct{}

func (emitter) Emit(constant.EventKind, value.EventPayload) {}

type game struct {
	config    GameConfig
	rules     rule.Engine
	table     *entity.Table
	start     *svchand.StartService
	actions   *svchand.ActionService
	settle    *svchand.SettleService
	deciders  [constant.SeatCount]bot.Decider
	stats     [constant.SeatCount]DecisionStats
	huChoices [constant.SeatCount]HuChoices
	fallback  [constant.SeatCount]int
	faults    []string
	now       int64
	steps     int
}

func (g *game) run() error {
	if g.config.Opening == OpeningPhysical {
		g.table.PreHand = rollOpeningDice(g.config.Seed, g.config.HandId, g.config.DealerSeat)
		if err := g.start.StartExchange(g.table, g.config.HandId, g.now, emitter{}); err != nil {
			return fmt.Errorf("start physical hand: %w", err)
		}
	} else if err := g.start.Start(g.table, g.config.HandId, g.now, emitter{}); err != nil {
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
		case constant.HandPhaseExchange:
			err = g.exchange()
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

// rollOpeningDice reproduces the first-hand dealer and exchange rolls using a
// stream separate from the wall shuffle. Neither depends on the deciders.
func rollOpeningDice(seed int64, handID string, dealerOverride *int) *entity.PreHand {
	const openingSalt = 0x5b862f42
	rng := rand.New(rand.NewSource(seed ^ openingSalt))
	rollDice := func() [2]int {
		return [2]int{rng.Intn(6) + 1, rng.Intn(6) + 1}
	}

	preparation := &entity.PreHand{
		HandId:      handID,
		Stage:       constant.PreHandDiceComplete,
		RollingSeat: -1,
	}
	if dealerOverride != nil {
		preparation.DealerSeat = *dealerOverride
	} else {
		contenders := []int{0, 1, 2, 3}
		for round := 1; ; round++ {
			first := len(preparation.Rolls)
			for _, seat := range contenders {
				preparation.Rolls = append(preparation.Rolls, entity.DiceRoll{
					SeatIndex: seat,
					Stage:     constant.PreHandElectDealer,
					Round:     round,
					Dice:      rollDice(),
				})
			}
			contenders = entity.HighestDiceSeats(preparation.Rolls[first:])
			if len(contenders) == 1 {
				break
			}
		}
		preparation.DealerSeat = contenders[0]
	}
	for {
		dice := rollDice()
		preparation.Rolls = append(preparation.Rolls, entity.DiceRoll{
			SeatIndex: preparation.DealerSeat,
			Stage:     constant.PreHandRollExchange,
			Dice:      dice,
		})
		if direction, ok := entity.ExchangeDirectionFromTotal(dice[0] + dice[1]); ok {
			preparation.ExchangeDirection = direction
			return preparation
		}
	}
}

func (g *game) exchange() error {
	current := g.table.Hand
	for seat := 0; seat < constant.SeatCount && current.Phase == constant.HandPhaseExchange; seat++ {
		player := current.PlayerAt(seat)
		if player == nil || len(player.ExchangeTiles) != 0 {
			continue
		}
		observation := bot.Observe(g.table, current, seat)
		decision, err := g.decide(seat, observation)
		if err == nil && decision.Kind == bot.TaskKindExchange {
			if applyErr := g.start.Exchange(g.table, seat, decision.ExchangeTiles[:], false, g.now, emitter{}); applyErr == nil {
				continue
			}
		}
		g.fallback[seat]++
		if err := g.start.AutoExchange(g.table, seat, false, g.now, emitter{}); err != nil {
			return fmt.Errorf("auto exchange seat %d: %w", seat, err)
		}
	}
	return nil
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
	kind := decision.ClaimKind
	if err != nil || !g.tryTurn(seat, decision) {
		g.fallback[seat]++
		kind, err = g.fallbackTurn(seat)
		if err != nil {
			return err
		}
	}
	g.huChoices[seat].SelfDraw.record(observation.TurnOptions, kind)
	return nil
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

func (g *game) fallbackTurn(seat int) (constant.ClaimKind, error) {
	current := g.table.Hand
	if current.Phase != constant.HandPhasePlaying || current.ActingSeat != seat {
		return 0, nil
	}
	for _, option := range current.TurnOptions {
		if option.Kind != constant.ClaimKindHu {
			continue
		}
		if err := g.actions.Claim(g.table, seat, "", option.Kind, option.Tile, g.now, emitter{}); err == nil {
			return constant.ClaimKindHu, nil
		}
		break
	}
	if err := g.actions.AutoDiscard(g.table, seat, g.now, emitter{}); err != nil {
		return 0, fmt.Errorf("auto discard seat %d: %w", seat, err)
	}
	return 0, nil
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
		kind := decision.ClaimKind
		if err != nil || !g.tryClaim(seat, decision, window) {
			g.fallback[seat]++
			kind, err = g.fallbackClaim(seat, window)
			if err != nil {
				return err
			}
		}
		choices := &g.huChoices[seat].Discard
		if window.RobKong {
			choices = &g.huChoices[seat].RobKong
		}
		choices.record(window.Options[seat], kind)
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

func (g *game) fallbackClaim(seat int, window *entity.ClaimWindow) (constant.ClaimKind, error) {
	current := g.table.Hand
	if current.Phase != constant.HandPhaseClaiming || current.ClaimWindow == nil ||
		current.ClaimWindow.Id != window.Id {
		return constant.ClaimKindPass, nil
	}
	for _, option := range window.Options[seat] {
		if option.Kind != constant.ClaimKindHu {
			continue
		}
		if err := g.actions.Claim(g.table, seat, window.Id, option.Kind, option.Tile, g.now, emitter{}); err == nil {
			return constant.ClaimKindHu, nil
		}
		break
	}
	if err := g.actions.Pass(g.table, seat, window.Id, g.now, emitter{}); err != nil {
		return 0, fmt.Errorf("fallback pass seat %d: %w", seat, err)
	}
	return constant.ClaimKindPass, nil
}

func (g *game) decide(seat int, observation bot.Observation) (decision bot.Decision, err error) {
	decider := g.deciders[seat]
	stats := &g.stats[seat]
	stats.Calls++
	ctx, cancel := context.WithTimeout(context.Background(), g.config.DecisionTimeout)
	defer cancel()
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		stats.durations = append(stats.durations, elapsed)
		switch observation.Phase {
		case constant.HandPhaseExchange:
			stats.ExchangeMS = durationMS(elapsed)
		case constant.HandPhaseDingque:
			stats.DingqueMS = durationMS(elapsed)
		}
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
		Seed:              g.config.Seed,
		HandId:            current.Id,
		Opening:           g.config.Opening,
		DealerSeat:        current.DealerSeat,
		ExchangeDirection: current.ExchangeDirection,
		FirstWinnerSeat:   -1,
		Steps:             g.steps,
		Reason:            current.EndReason,
		Faults:            append([]string(nil), g.faults...),
	}
	if preHand := g.table.PreHand; preHand != nil {
		result.OpeningDice = preHand.Rolls[len(preHand.Rolls)-1].Dice
	}
	var total int64
	for seat := 0; seat < constant.SeatCount; seat++ {
		seatResult := &result.Seats[seat]
		seatResult.Seat = seat
		seatResult.HuChoices = g.huChoices[seat]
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
	recordWins(result, current.Wins)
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

func recordWins(result *GameResult, wins []entity.Win) {
	var discardLossAt [constant.SeatCount]int64
	var discardLossCount [constant.SeatCount]int
	for index := range wins {
		win := &wins[index]
		if win.Seat < 0 || win.Seat >= constant.SeatCount {
			continue
		}
		seatResult := &result.Seats[win.Seat]
		seatResult.Wins++
		seatResult.WinFanTotal += win.FanTotal
		if result.FirstWinnerSeat < 0 {
			result.FirstWinnerSeat = win.Seat
		}
		if len(win.Fans) > 0 {
			if seatResult.FanSources == nil {
				seatResult.FanSources = make(map[string]int)
				seatResult.FanSourceFan = make(map[string]int64)
			}
			for _, item := range win.Fans {
				seatResult.FanSources[item.Name]++
				seatResult.FanSourceFan[item.Name] += item.Fan
			}
		}
		if win.FanTotal >= highFanThreshold {
			for _, payer := range win.Payers {
				result.Seats[payer].HighFanLoss += win.Multiplier
			}
		}
		switch {
		case win.SelfDraw:
			seatResult.SelfDrawWins++
			seatResult.SelfDrawScore += win.Multiplier * int64(len(win.Payers))
			for _, payer := range win.Payers {
				result.Seats[payer].SelfDrawScore -= win.Multiplier
			}
		case win.RobKong:
			seatResult.RobKongWins++
			if win.FromSeat >= 0 && win.FromSeat < constant.SeatCount {
				result.Seats[win.FromSeat].RobbedKong++
				result.Seats[win.FromSeat].RobbedKongLoss += win.Multiplier
			}
		default:
			seatResult.DiscardWins++
			if win.FromSeat >= 0 && win.FromSeat < constant.SeatCount {
				payer := &result.Seats[win.FromSeat]
				payer.DealtIn++
				payer.DealInLoss += win.Multiplier
				if win.FanTotal >= highFanThreshold {
					payer.HighFanDealIns++
					payer.HighFanDealInLoss += win.Multiplier
					payer.HighFanDealInLossByWinner[win.Seat] += win.Multiplier
				}
				// Arena advances its clock after each phase, so all wins
				// from the same discard have the same timestamp.
				if discardLossAt[win.FromSeat] != win.At {
					discardLossAt[win.FromSeat] = win.At
					discardLossCount[win.FromSeat] = 0
				}
				discardLossCount[win.FromSeat]++
				if discardLossCount[win.FromSeat] == 2 {
					payer.MultiDealIns++
				}
			}
		}
	}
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
	stats.P99MS = durationMS(percentile(sorted, 99))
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
