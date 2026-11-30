package table

import (
	"context"
	"fmt"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/log"
	"mahjong/src/service/bot"
)

const (
	botDecisionTimeout       = 5500 * time.Millisecond
	releaseRetryDelaySeconds = int64(5)
)

func (a *Actor) handleInternal(ctx context.Context, event internalEvent) {
	switch event.kind {
	case internalKindBotDecision:
		a.handleBotResult(ctx, event)
	case internalKindPreparation:
		a.afterMutation(ctx, a.deps.Now())
	case internalKindActionHint:
		a.handleActionHintResult(event)
	}
}

func (a *Actor) handleTick(ctx context.Context) {
	if a.closed {
		return
	}
	now := a.deps.Now()
	if a.table.Closing {
		if now >= a.closeRetryAt {
			if err := a.closeTable(ctx, now); err != nil {
				log.CtxErrorFmt(ctx, "retry closing table %s: %v", a.table.Id, err)
			}
		}
		return
	}
	a.retryPendingSettlements(ctx, now, false)
	a.applyTimeouts(ctx, now)
	a.scanDisconnect(ctx, now)
	if a.closed {
		return
	}
	a.afterMutation(ctx, now)
}

func (a *Actor) applyTimeouts(ctx context.Context, now int64) {
	current := a.table.Hand
	if current == nil {
		return
	}
	switch current.Phase {
	case constant.HandPhaseDingque:
		if now >= current.DingqueDeadline {
			if err := a.actions.DingqueTimeout(a.table, now, a); err != nil {
				log.CtxErrorFmt(ctx, "auto dingque table %s: %v", a.table.Id, err)
			}
			return
		}
		for seat := 0; seat < constant.SeatCount; seat++ {
			if current.Phase != constant.HandPhaseDingque {
				return
			}
			if !a.pendingDeadlineDue(seat, now) {
				continue
			}
			player := current.Players[seat]
			if player == nil || player.HasDingque {
				continue
			}
			if err := a.actions.AutoDingque(a.table, seat, now, a); err != nil {
				log.CtxErrorFmt(ctx, "auto pending dingque table %s seat %d: %v", a.table.Id, seat, err)
			}
		}
	case constant.HandPhasePlaying:
		seat := current.ActingSeat
		if seat < 0 || seat >= constant.SeatCount {
			return
		}
		if a.pendingDeadlineDue(seat, now) {
			if err := a.actions.AutoDiscard(a.table, seat, now, a); err != nil {
				log.CtxErrorFmt(ctx, "auto pending discard table %s seat %d: %v", a.table.Id, seat, err)
			}
			return
		}
		if now >= current.Deadline || (current.TurnOptionsDeadline > 0 && now >= current.TurnOptionsDeadline) {
			if err := a.actions.ActionTimeout(a.table, now, a); err != nil {
				log.CtxErrorFmt(ctx, "auto action timeout table %s: %v", a.table.Id, err)
			}
		}
	case constant.HandPhaseClaiming:
		if now >= current.Deadline {
			if err := a.actions.ClaimTimeout(a.table, now, a); err != nil {
				log.CtxErrorFmt(ctx, "auto claim timeout table %s: %v", a.table.Id, err)
			}
		}
	}
}

func (a *Actor) pendingDeadlineDue(seat int, now int64) bool {
	since, ok := a.pendingSince[seat]
	if !ok {
		return false
	}
	current := a.table.SeatAt(seat)
	if !current.Occupied() || !current.PendingLeave {
		return false
	}
	delay := int64(a.table.Config.PendingLeaveActionDelaySeconds)
	return now >= since+delay
}

func (a *Actor) scanDisconnect(ctx context.Context, now int64) {
	interval := int64(a.table.Config.DisconnectScanIntervalSeconds)
	if interval <= 0 {
		interval = 10
	}
	if now-a.lastDisconnectScan < interval {
		return
	}
	a.lastDisconnectScan = now
	leaveAfter := int64(a.table.Config.DisconnectLeaveSeconds)
	for seat := 0; seat < constant.SeatCount; seat++ {
		current := a.table.Seats[seat]
		if !current.Occupied() || current.IsBot || current.PendingLeave {
			continue
		}
		if current.LastActiveAt <= 0 || now-current.LastActiveAt < leaveAfter {
			continue
		}
		a.markPendingLeave(ctx, seat, now)
	}
}

func (a *Actor) markPendingLeave(ctx context.Context, seatIndex int, now int64) {
	current := a.table.SeatAt(seatIndex)
	if !current.Occupied() || current.PendingLeave {
		return
	}
	current.PendingLeave = true
	if !current.IsBot {
		a.pendingSince[seatIndex] = now
	}
	wasHost := a.table.HostSeat == seatIndex
	a.Emit(constant.EventKindPlayerPendingLeave, &value.PlayerPendingLeaveEvent{
		SeatIndex: seatIndex,
		UserId:    current.UserId,
	})
	if wasHost {
		a.transferHost()
	}
	if a.handActive() {
		return
	}
	if err := a.releaseSeat(ctx, seatIndex, now); err != nil {
		a.releaseRetryAt = now + releaseRetryDelaySeconds
		log.CtxErrorFmt(ctx, "release leaving seat %d table %s: %v", seatIndex, a.table.Id, err)
	}
}

func (a *Actor) afterMutation(ctx context.Context, now int64) {
	defer a.syncActionHints(ctx)
	if a.closed || a.table.Closing {
		return
	}
	a.captureSettlement(ctx, now)
	if !a.handActive() {
		a.botPending = make(map[string]struct{})
		a.releasePendingLeaves(ctx, now)
		a.fulfillSeatReservations(ctx, now)
	}
	if a.closed || a.table.Closing {
		return
	}
	if a.table.HumanCount() == 0 {
		if err := a.closeTable(ctx, now); err != nil {
			log.CtxErrorFmt(ctx, "close empty table %s: %v", a.table.Id, err)
		}
		return
	}
	if current := a.table.Hand; current != nil && current.Phase == constant.HandPhaseClaiming {
		err := a.actions.AutoPassInactiveSeats(a.table, now, a, false)
		if err != nil {
			log.CtxErrorFmt(ctx, "auto pass inactive table %s: %v", a.table.Id, err)
		}
		if a.closed {
			return
		}
	}
	a.advancePreparation(ctx, now)
	a.maybeScheduleBots(ctx)
	a.syncMeta()
}

func (a *Actor) releasePendingLeaves(ctx context.Context, now int64) {
	if now < a.releaseRetryAt {
		return
	}
	for seatIndex := 0; seatIndex < constant.SeatCount; seatIndex++ {
		if a.closed {
			return
		}
		current := a.table.Seats[seatIndex]
		if !current.Occupied() || !current.PendingLeave {
			continue
		}
		if err := a.releaseSeat(ctx, seatIndex, now); err != nil {
			a.releaseRetryAt = now + releaseRetryDelaySeconds
			log.CtxErrorFmt(ctx, "release pending seat %d table %s: %v", seatIndex, a.table.Id, err)
			return
		}
	}
	a.releaseRetryAt = 0
}

func (a *Actor) handActive() bool {
	current := a.table.Hand
	return a.table.PreHandActive() || (current != nil && current.Phase != constant.HandPhaseEnded)
}

func (a *Actor) hasPendingLeave() bool {
	for seat := 0; seat < constant.SeatCount; seat++ {
		current := a.table.Seats[seat]
		if current.Occupied() && !current.IsBot && current.PendingLeave {
			return true
		}
	}
	return false
}

func (a *Actor) maybeScheduleBots(ctx context.Context) {
	if a.closed {
		return
	}
	current := a.table.Hand
	if current == nil {
		return
	}
	switch current.Phase {
	case constant.HandPhaseExchange, constant.HandPhaseDingque:
		task, deadline := bot.TaskKindDingque, current.DingqueDeadline
		if current.Phase == constant.HandPhaseExchange {
			task, deadline = bot.TaskKindExchange, current.ExchangeDeadline
		}
		for seat := 0; seat < constant.SeatCount; seat++ {
			player := current.Players[seat]
			if player == nil || !player.IsBot {
				continue
			}
			if current.Phase == constant.HandPhaseExchange && len(player.ExchangeTiles) != 0 ||
				current.Phase == constant.HandPhaseDingque && player.HasDingque {
				continue
			}
			key := fmt.Sprintf("%s|%d|%d|%d", current.Id, task, seat, deadline)
			if _, pending := a.botPending[key]; pending {
				continue
			}
			a.launchBot(ctx, key, seat, current, task, "", deadline)
		}
	case constant.HandPhasePlaying:
		seat := current.ActingSeat
		player := current.PlayerAt(seat)
		if player == nil || !player.IsBot {
			return
		}
		key := fmt.Sprintf("%s|t|%d|%d|%d", current.Id, seat, current.TurnSeq, current.Deadline)
		if _, pending := a.botPending[key]; pending {
			return
		}
		a.launchBot(ctx, key, seat, current, bot.TaskKindTurn, "", current.Deadline)
	case constant.HandPhaseClaiming:
		window := current.ClaimWindow
		if window == nil {
			return
		}
		for _, seat := range window.Eligible {
			player := current.PlayerAt(seat)
			if player == nil || !player.IsBot {
				continue
			}
			if _, responded := window.Responses[seat]; responded {
				continue
			}
			key := fmt.Sprintf("%s|c|%d|%s", current.Id, seat, window.Id)
			if _, pending := a.botPending[key]; pending {
				continue
			}
			a.launchBot(ctx, key, seat, current, bot.TaskKindClaim, window.Id, window.Deadline)
		}
	}
}

func (a *Actor) launchBot(ctx context.Context, key string, seat int, current *entity.Hand, task bot.TaskKind, windowId string, deadline int64) {
	observation := a.botObservation(current, seat)
	a.botPending[key] = struct{}{}
	decider := a.deps.BotDecider
	handId := current.Id
	phase := current.Phase
	turnSeq := current.TurnSeq
	runCtx := a.runCtx
	if runCtx == nil {
		runCtx = ctx
	}
	if runCtx == nil {
		runCtx = context.Background()
	}
	delay := a.deps.BotDelay()
	advanced := a.deps.BotAdvanced
	go func() {
		event := internalEvent{
			kind:     internalKindBotDecision,
			key:      key,
			handId:   handId,
			phase:    phase,
			seat:     seat,
			turnSeq:  turnSeq,
			task:     task,
			windowId: windowId,
			deadline: deadline,
		}
		var (
			decided chan internalEvent
			safety  <-chan time.Time
		)
		if task != bot.TaskKindClaim || advanced {
			decided = make(chan internalEvent, 1)
			timer := time.NewTimer(botDecisionTimeout)
			defer timer.Stop()
			safety = timer.C
			go func(decision internalEvent) {
				decisionCtx, cancel := context.WithTimeout(runCtx, botDecisionTimeout)
				defer cancel()
				decision.decision, decision.err = decideBot(decisionCtx, decider, observation)
				decided <- decision
			}(event)
		}
		if delay > 0 {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-timer.C:
			case <-runCtx.Done():
				return
			case <-a.done:
				return
			}
		}
		if decided != nil {
			select {
			case event = <-decided:
			case <-safety:
				event.err = context.DeadlineExceeded
			case <-runCtx.Done():
				return
			case <-a.done:
				return
			}
		}
		select {
		case a.internals <- event:
		case <-runCtx.Done():
		case <-a.done:
		}
	}()
}

func decideBot(ctx context.Context, decider bot.Decider, observation bot.Observation) (decision bot.Decision, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("bot decision panic: %v", recovered)
		}
	}()
	return decider.Decide(ctx, observation)
}

func (a *Actor) botObservation(current *entity.Hand, seat int) bot.Observation {
	return bot.Observe(a.table, current, seat)
}

func (a *Actor) handleBotResult(ctx context.Context, event internalEvent) {
	delete(a.botPending, event.key)
	if a.closed || a.table.Closing {
		return
	}
	now := a.deps.Now()
	current := a.table.Hand
	if current == nil || current.Id != event.handId || current.Phase != event.phase {
		return
	}
	switch event.phase {
	case constant.HandPhaseExchange:
		if event.task != bot.TaskKindExchange || current.ExchangeDeadline != event.deadline {
			return
		}
		a.handleExchangeResult(ctx, current, event, now)
	case constant.HandPhaseDingque:
		if event.task != bot.TaskKindDingque {
			return
		}
		a.handleDingqueResult(ctx, current, event, now)
	case constant.HandPhasePlaying:
		if event.task != bot.TaskKindTurn {
			return
		}
		if current.ActingSeat != event.seat || current.TurnSeq != event.turnSeq {
			return
		}
		if event.deadline != 0 && current.Deadline != event.deadline {
			return
		}
		a.handleTurnResult(ctx, current, event, now)
	case constant.HandPhaseClaiming:
		if event.task != bot.TaskKindClaim {
			return
		}
		window := current.ClaimWindow
		if window == nil || window.Id != event.windowId || current.TurnSeq != event.turnSeq {
			return
		}
		if event.deadline != 0 && window.Deadline != event.deadline {
			return
		}
		a.handleClaimResult(ctx, current, event, now)
	default:
		return
	}
	a.afterMutation(ctx, now)
}

func (a *Actor) handleExchangeResult(ctx context.Context, current *entity.Hand, event internalEvent, now int64) {
	player := current.PlayerAt(event.seat)
	if player == nil || !player.IsBot || len(player.ExchangeTiles) != 0 {
		return
	}
	if now < current.ExchangeDeadline && event.err == nil && event.decision.Kind == bot.TaskKindExchange {
		if err := a.start.Exchange(a.table, event.seat, event.decision.ExchangeTiles[:], false, now, a); err == nil {
			return
		}
	}
	if err := a.start.AutoExchange(a.table, event.seat, false, now, a); err != nil {
		log.CtxErrorFmt(ctx, "bot fallback exchange table %s: %v", a.table.Id, err)
	}
}

func (a *Actor) handleDingqueResult(ctx context.Context, current *entity.Hand, event internalEvent, now int64) {
	player := current.Players[event.seat]
	if player == nil || !player.IsBot || player.HasDingque {
		return
	}
	if event.err == nil && event.decision.Kind == bot.TaskKindDingque && event.decision.Suit.Valid() {
		if err := a.actions.Dingque(a.table, event.seat, event.decision.Suit, false, now, a); err == nil {
			return
		}
	}
	if err := a.actions.AutoDingque(a.table, event.seat, now, a); err != nil {
		log.CtxErrorFmt(ctx, "bot fallback dingque table %s seat %d: %v", a.table.Id, event.seat, err)
	}
}

func (a *Actor) handleTurnResult(ctx context.Context, current *entity.Hand, event internalEvent, now int64) {
	player := current.PlayerAt(event.seat)
	if player == nil || !player.IsBot {
		return
	}
	if event.err == nil && a.applyTurnDecision(current, event.decision, event.seat, now) {
		return
	}
	if a.deps.BotAdvanced {
		for _, option := range current.TurnOptions {
			if option.Kind != constant.ClaimKindHu {
				continue
			}
			if err := a.actions.Claim(a.table, event.seat, "", option.Kind, option.Tile, now, a); err == nil {
				return
			}
			break
		}
	}
	if err := a.actions.AutoDiscard(a.table, event.seat, now, a); err != nil {
		log.CtxErrorFmt(ctx, "bot fallback discard table %s seat %d: %v", a.table.Id, event.seat, err)
	}
}

func (a *Actor) applyTurnDecision(current *entity.Hand, decision bot.Decision, seat int, now int64) bool {
	if decision.Kind != bot.TaskKindTurn || !decision.Tile.Valid() {
		return false
	}
	player := current.PlayerAt(seat)
	if player == nil || !tileInHand(player.Tiles, decision.Tile) {
		return false
	}
	if !a.deps.BotAdvanced {
		return a.actions.Discard(a.table, seat, decision.Tile, false, now, a) == nil
	}
	switch decision.ClaimKind {
	case 0:
		return a.actions.Discard(a.table, seat, decision.Tile, false, now, a) == nil
	case constant.ClaimKindHu, constant.ClaimKindConcealedKong, constant.ClaimKindAddedKong:
		if !botOptionExists(current.TurnOptions, decision.ClaimKind, decision.Tile) {
			return false
		}
		return a.actions.Claim(a.table, seat, "", decision.ClaimKind, decision.Tile, now, a) == nil
	default:
		return false
	}
}

func (a *Actor) handleClaimResult(ctx context.Context, current *entity.Hand, event internalEvent, now int64) {
	window := current.ClaimWindow
	if window == nil {
		return
	}
	player := current.PlayerAt(event.seat)
	if player == nil || !player.IsBot {
		return
	}
	if !botClaimSeatEligible(window, event.seat) {
		return
	}
	if _, responded := window.Responses[event.seat]; responded {
		return
	}
	if !a.deps.BotAdvanced {
		if err := a.actions.Pass(a.table, event.seat, window.Id, now, a); err != nil {
			log.CtxErrorFmt(ctx, "bot pass table %s seat %d: %v", a.table.Id, event.seat, err)
		}
		return
	}
	if event.err == nil && a.applyClaimDecision(current, event.decision, event.seat, now) {
		return
	}
	for _, option := range window.Options[event.seat] {
		if option.Kind != constant.ClaimKindHu {
			continue
		}
		if err := a.actions.Claim(a.table, event.seat, window.Id, option.Kind, option.Tile, now, a); err == nil {
			return
		}
		break
	}
	if err := a.actions.Pass(a.table, event.seat, window.Id, now, a); err != nil {
		log.CtxErrorFmt(ctx, "bot fallback pass table %s seat %d: %v", a.table.Id, event.seat, err)
	}
}

func (a *Actor) applyClaimDecision(current *entity.Hand, decision bot.Decision, seat int, now int64) bool {
	window := current.ClaimWindow
	if window == nil || decision.Kind != bot.TaskKindClaim {
		return false
	}
	if !decision.Tile.Equal(window.Tile) {
		return false
	}
	switch decision.ClaimKind {
	case constant.ClaimKindHu, constant.ClaimKindKong, constant.ClaimKindPong:
		if !botOptionExists(window.Options[seat], decision.ClaimKind, decision.Tile) {
			return false
		}
		return a.actions.Claim(a.table, seat, window.Id, decision.ClaimKind, decision.Tile, now, a) == nil
	case constant.ClaimKindPass:
		return a.actions.Pass(a.table, seat, window.Id, now, a) == nil
	default:
		return false
	}
}

func botClaimSeatEligible(window *entity.ClaimWindow, seat int) bool {
	for _, eligible := range window.Eligible {
		if eligible == seat {
			return true
		}
	}
	return false
}

func botOptionExists(options []entity.ClaimOption, kind constant.ClaimKind, tile entity.Tile) bool {
	for _, option := range options {
		if option.Kind == kind && option.Tile.Equal(tile) {
			return true
		}
	}
	return false
}

func tileInHand(tiles []entity.Tile, tile entity.Tile) bool {
	for _, current := range tiles {
		if current.Equal(tile) {
			return true
		}
	}
	return false
}
