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
	botDecisionTimeout       = 5 * time.Second
	releaseRetryDelaySeconds = int64(5)
)

func (a *Actor) handleInternal(ctx context.Context, event internalEvent) {
	switch event.kind {
	case internalKindBotDecision:
		a.handleBotResult(ctx, event)
	}
}

func (a *Actor) handleTick(ctx context.Context) {
	if a.closed {
		return
	}
	now := a.deps.Now()
	a.retryPendingSettlements(ctx, now, false)
	a.applyTimeouts(ctx, now)
	a.scanDisconnect(ctx, now)
	if a.closed {
		return
	}
	a.afterMutation(ctx, now)
	if a.autoStartIfDue(now) {
		a.afterMutation(ctx, now)
	}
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
		if now >= current.Deadline {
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
	a.pendingSince[seatIndex] = now
	wasHost := a.table.HostSeat == seatIndex
	a.Emit(constant.EventKindPlayerPendingLeave, &value.PlayerPendingLeaveEvent{
		SeatIndex: seatIndex,
		UserId:    current.UserId,
	})
	if wasHost {
		a.transferHost()
	}
	if a.table.Hand != nil && a.table.Hand.Phase != constant.HandPhaseEnded {
		return
	}
	if err := a.releaseSeat(ctx, seatIndex, now); err != nil {
		a.releaseRetryAt = now + releaseRetryDelaySeconds
		log.CtxErrorFmt(ctx, "release leaving seat %d table %s: %v", seatIndex, a.table.Id, err)
	}
}

func (a *Actor) afterMutation(ctx context.Context, now int64) {
	if a.closed {
		return
	}
	a.captureSettlement(ctx, now)
	if current := a.table.Hand; current == nil || current.Phase == constant.HandPhaseEnded {
		a.botPending = make(map[string]struct{})
		a.releasePendingLeaves(ctx, now)
	}
	if a.closed {
		return
	}
	if current := a.table.Hand; current != nil && current.Phase == constant.HandPhaseClaiming {
		if err := a.actions.AutoPassInactive(a.table, now, a); err != nil {
			log.CtxErrorFmt(ctx, "auto pass inactive table %s: %v", a.table.Id, err)
		}
		if a.closed {
			return
		}
	}
	a.refreshAutoStart(now)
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
		if !current.Occupied() || current.IsBot || !current.PendingLeave {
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

func (a *Actor) refreshAutoStart(now int64) {
	if a.closed {
		return
	}
	if a.handActive() || !a.table.Full() || a.hasPendingLeave() || a.hasPendingSettlement() {
		a.autoStartAt = 0
		return
	}
	if a.autoStartAt == 0 {
		a.autoStartAt = now + int64(a.table.Config.AutoStartDelaySeconds)
	}
}

func (a *Actor) autoStartIfDue(now int64) bool {
	if a.closed || a.autoStartAt == 0 || now < a.autoStartAt {
		return false
	}
	if a.handActive() || !a.table.Full() || a.hasPendingLeave() || a.hasPendingSettlement() {
		a.autoStartAt = 0
		return false
	}
	if err := a.startHand(now); err != nil {
		a.autoStartAt = 0
		log.CtxErrorFmt(context.Background(), "auto start table %s: %v", a.table.Id, err)
		return false
	}
	return true
}

func (a *Actor) handActive() bool {
	current := a.table.Hand
	return current != nil && current.Phase != constant.HandPhaseEnded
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
	case constant.HandPhaseDingque:
		for seat := 0; seat < constant.SeatCount; seat++ {
			player := current.Players[seat]
			if player == nil || !player.IsBot || player.HasDingque {
				continue
			}
			key := fmt.Sprintf("%s|d|%d|%d", current.Id, seat, current.DingqueDeadline)
			if _, pending := a.botPending[key]; pending {
				continue
			}
			a.launchBot(ctx, key, seat, current, bot.TaskKindDingque)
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
		a.launchBot(ctx, key, seat, current, bot.TaskKindDiscard)
	}
}

func (a *Actor) launchBot(ctx context.Context, key string, seat int, current *entity.Hand, task bot.TaskKind) {
	observation := a.botObservation(current, seat)
	a.botPending[key] = struct{}{}
	decider := a.deps.BotDecider
	handId := current.Id
	phase := current.Phase
	turnSeq := current.TurnSeq
	go func() {
		decisionCtx, cancel := context.WithTimeout(ctx, botDecisionTimeout)
		defer cancel()
		decision, err := decider.Decide(decisionCtx, observation)
		event := internalEvent{
			kind:     internalKindBotDecision,
			key:      key,
			handId:   handId,
			phase:    phase,
			seat:     seat,
			turnSeq:  turnSeq,
			decision: decision,
			err:      err,
		}
		select {
		case a.internals <- event:
		case <-ctx.Done():
		case <-a.done:
		}
	}()
}

func (a *Actor) botObservation(current *entity.Hand, seat int) bot.Observation {
	observation := bot.Observation{
		TableId:       a.table.Id,
		HandId:        current.Id,
		Seat:          seat,
		Phase:         current.Phase,
		WallRemaining: current.Wall.Remaining(),
		ActingSeat:    current.ActingSeat,
		DealerSeat:    current.DealerSeat,
	}
	if player := current.PlayerAt(seat); player != nil {
		observation.UserId = player.UserId
		observation.OwnTiles = append([]entity.Tile{}, player.Tiles...)
		if player.HasDingque {
			observation.DingqueSuit = player.DingqueSuit
		}
	}
	for index := 0; index < constant.SeatCount; index++ {
		observation.Discards[index] = append([]entity.Tile{}, current.Discards[index]...)
	}
	return observation
}

func (a *Actor) handleBotResult(ctx context.Context, event internalEvent) {
	delete(a.botPending, event.key)
	if a.closed {
		return
	}
	now := a.deps.Now()
	current := a.table.Hand
	if current == nil || current.Id != event.handId || current.Phase != event.phase {
		return
	}
	applied := false
	switch event.phase {
	case constant.HandPhaseDingque:
		player := current.Players[event.seat]
		if player == nil || !player.IsBot || player.HasDingque {
			return
		}
		if event.err == nil && event.decision.Kind == bot.TaskKindDingque && event.decision.Suit.Valid() {
			if err := a.actions.Dingque(a.table, event.seat, event.decision.Suit, false, now, a); err == nil {
				applied = true
			}
		}
		if !applied {
			if err := a.actions.AutoDingque(a.table, event.seat, now, a); err != nil {
				log.CtxErrorFmt(ctx, "bot fallback dingque table %s seat %d: %v", a.table.Id, event.seat, err)
			}
		}
	case constant.HandPhasePlaying:
		if current.ActingSeat != event.seat || current.TurnSeq != event.turnSeq {
			return
		}
		player := current.PlayerAt(event.seat)
		if player == nil || !player.IsBot {
			return
		}
		if event.err == nil && event.decision.Kind == bot.TaskKindDiscard &&
			event.decision.Tile.Valid() && tileInHand(player.Tiles, event.decision.Tile) {
			if err := a.actions.Discard(a.table, event.seat, event.decision.Tile, false, now, a); err == nil {
				applied = true
			}
		}
		if !applied {
			if err := a.actions.AutoDiscard(a.table, event.seat, now, a); err != nil {
				log.CtxErrorFmt(ctx, "bot fallback discard table %s seat %d: %v", a.table.Id, event.seat, err)
			}
		}
	default:
		return
	}
	a.afterMutation(ctx, now)
}

func tileInHand(tiles []entity.Tile, tile entity.Tile) bool {
	for _, current := range tiles {
		if current.Equal(tile) {
			return true
		}
	}
	return false
}
