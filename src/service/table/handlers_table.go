package table

import (
	"context"
	"math/rand/v2"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/log"
	"mahjong/src/kit/status_code"
	"mahjong/src/manager/dal/botprofile"
	"mahjong/src/manager/dal/txn"
)

func (a *Actor) handleJoinSeat(ctx context.Context, userId int64, payload *value.JoinSeatCommand, now int64) Error {
	if a.table.SeatOf(userId) >= 0 {
		return status_code.AlreadyExists.ToError("already seated")
	}
	if a.handActive() {
		return status_code.ActionNotAllowed.ToError("hand in progress")
	}
	seatIndex := -1
	if payload != nil && payload.SeatIndex != nil {
		index := *payload.SeatIndex
		if index < 0 || index >= constant.SeatCount {
			return status_code.SeatNotFound.ToError("invalid seat index")
		}
		if a.table.Seats[index].Occupied() {
			return status_code.SeatOccupied.ToError("seat is occupied")
		}
		seatIndex = index
	} else {
		seatIndex = a.table.FirstEmptySeat()
		if seatIndex < 0 {
			return status_code.SeatOccupied.ToError("table is full")
		}
	}

	stintId := a.deps.NewStintId()
	stint := &entity.Stint{
		Id:        stintId,
		TableId:   a.table.Id,
		UserId:    userId,
		SeatIndex: seatIndex,
		StartTime: now,
		Base:      entity.Base{CreateTime: now, ModifyTime: now},
	}
	if err := a.deps.CreateStint(ctx, txn.StintCreateParam{Stint: stint}); err != nil {
		return err
	}

	a.table.Seats[seatIndex] = &entity.Seat{
		UserId:       userId,
		Status:       constant.SeatStatusActive,
		StintId:      stintId,
		LastActiveAt: now,
	}
	a.Emit(constant.EventKindPlayerSeated, &value.PlayerSeatedEvent{
		SeatIndex: seatIndex,
		UserId:    userId,
	})
	if a.callbacks.OnSeatChanged != nil {
		a.callbacks.OnSeatChanged(userId, a.table.Id, true)
	}
	return nil
}

func (a *Actor) handleLeaveSeat(ctx context.Context, userId int64, now int64) Error {
	seatIndex := a.table.SeatOf(userId)
	if seatIndex < 0 {
		return status_code.SeatNotFound.ToError("not seated")
	}
	if a.table.Seats[seatIndex].PendingLeave {
		return status_code.ActionNotAllowed.ToError("leave already pending")
	}
	if a.handActive() {
		a.markPendingLeave(ctx, seatIndex, now)
		if !a.hasActiveHuman() {
			a.beginClosing(ctx, now)
		}
		return nil
	}
	if a.table.HumanCount() == 1 {
		a.markPendingLeave(ctx, seatIndex, now)
		return nil
	}
	return a.releaseSeat(ctx, seatIndex, now)
}

func (a *Actor) handleEndTable(ctx context.Context, userId int64, now int64) Error {
	if err := a.requireHost(userId); err != nil {
		return err
	}
	a.beginClosing(ctx, now)
	return nil
}

func (a *Actor) beginClosing(ctx context.Context, now int64) {
	if err := a.closeTable(ctx, now); err != nil {
		log.CtxErrorFmt(ctx, "close table %s: %v", a.table.Id, err)
	}
}

func (a *Actor) hasActiveHuman() bool {
	for _, seat := range a.table.Seats {
		if seat.Occupied() && !seat.IsBot && !seat.PendingLeave {
			return true
		}
	}
	return false
}

func (a *Actor) handleAddBot(userId int64, payload *value.AddBotCommand, now int64) Error {
	if err := a.requireBotManager(userId); err != nil {
		return err
	}
	if !a.table.Config.EnableBots {
		return status_code.ActionNotAllowed.ToError("bots are disabled")
	}
	if payload == nil || payload.BotId < 1 || payload.BotId > constant.MaxSystemBots {
		return status_code.ParamInvalid.ToError("invalid bot id")
	}
	if a.deps.BotProfiles.ByBotId(payload.BotId) == nil {
		return status_code.ParamInvalid.ToError("unknown bot id")
	}
	botUserId := botprofile.BotUserId(payload.BotId)
	if a.table.SeatOf(botUserId) >= 0 {
		return status_code.AlreadyExists.ToError("bot already seated")
	}
	emptySeats := make([]int, 0, constant.SeatCount)
	for seat, current := range a.table.Seats {
		if !current.Occupied() {
			emptySeats = append(emptySeats, seat)
		}
	}
	if len(emptySeats) == 0 {
		return status_code.SeatOccupied.ToError("table is full")
	}
	seatIndex := emptySeats[rand.IntN(len(emptySeats))]
	a.table.Seats[seatIndex] = &entity.Seat{
		UserId:       botUserId,
		IsBot:        true,
		Status:       constant.SeatStatusActive,
		LastActiveAt: now,
	}
	a.Emit(constant.EventKindPlayerSeated, &value.PlayerSeatedEvent{
		SeatIndex: seatIndex,
		UserId:    botUserId,
		IsBot:     true,
	})
	return nil
}

func (a *Actor) handleRemoveBot(ctx context.Context, userId int64, payload *value.RemoveBotCommand, now int64) Error {
	if err := a.requireBotManager(userId); err != nil {
		return err
	}
	if payload == nil {
		return status_code.ParamInvalid.ToError("missing remove bot payload")
	}
	seatIndex := payload.SeatIndex
	if payload.BotUserId != 0 {
		seatIndex = a.table.SeatOf(payload.BotUserId)
		if seatIndex < 0 {
			return status_code.SeatNotFound.ToError("bot is not seated")
		}
	}
	if seatIndex < 0 || seatIndex >= constant.SeatCount {
		return status_code.SeatNotFound.ToError("invalid seat index")
	}
	current := a.table.Seats[seatIndex]
	if !current.Occupied() || !current.IsBot || a.deps.BotProfiles.ByUserId(current.UserId) == nil {
		return status_code.ActionNotAllowed.ToError("seat is not a bot")
	}
	if current.PendingLeave {
		return nil
	}
	player := a.table.Hand.PlayerAt(seatIndex)
	if a.table.PreHandActive() || (a.handActive() && player != nil && player.UserId == current.UserId) {
		a.markPendingLeave(ctx, seatIndex, now)
		return nil
	}
	return a.releaseSeat(ctx, seatIndex, now)
}

func (a *Actor) requireBotManager(userId int64) Error {
	current := a.table.SeatAt(a.table.SeatOf(userId))
	if !current.Occupied() || current.IsBot || current.PendingLeave {
		return status_code.PermissionDenied.ToError("only seated players can manage bots")
	}
	return nil
}

func (a *Actor) requireHost(userId int64) Error {
	seatIndex := a.table.SeatOf(userId)
	if seatIndex < 0 || seatIndex != a.table.HostSeat || a.table.HostUserId != userId {
		return status_code.PermissionDenied.ToError("host permission required")
	}
	if a.table.Seats[seatIndex].PendingLeave {
		return status_code.ActionNotAllowed.ToError("host is leaving")
	}
	return nil
}

func (a *Actor) seatedSeat(userId int64) (int, *entity.Seat, Error) {
	seatIndex := a.table.SeatOf(userId)
	if seatIndex < 0 {
		return -1, nil, status_code.SeatNotFound.ToError("not seated")
	}
	current := a.table.Seats[seatIndex]
	if current.PendingLeave {
		return -1, nil, status_code.ActionNotAllowed.ToError("player is leaving")
	}
	return seatIndex, current, nil
}

func (a *Actor) releaseSeat(ctx context.Context, seatIndex int, now int64) Error {
	current := a.table.Seats[seatIndex]
	if !current.Occupied() {
		return status_code.SeatNotFound.ToError("seat is empty")
	}
	userId := current.UserId
	isBot := current.IsBot
	if !isBot && a.table.HumanCount() == 1 {
		if err := a.closeTable(ctx, now); err != nil {
			return err
		}
		a.table.Seats[seatIndex] = nil
		delete(a.sequences, userId)
		delete(a.results, userId)
		delete(a.lastSeenSeq, userId)
		delete(a.pendingSince, seatIndex)
		return nil
	}
	if current.StintId != "" {
		if err := a.deps.CloseStint(ctx, txn.StintCloseParam{StintId: current.StintId, Now: now}); err != nil {
			return err
		}
	}

	wasHost := a.table.HostSeat == seatIndex
	a.table.Seats[seatIndex] = nil
	delete(a.sequences, userId)
	delete(a.results, userId)
	delete(a.lastSeenSeq, userId)
	delete(a.pendingSince, seatIndex)
	a.Emit(constant.EventKindPlayerLeft, &value.PlayerLeftEvent{
		SeatIndex: seatIndex,
		UserId:    userId,
		IsBot:     isBot,
	})
	if !isBot && a.callbacks.OnSeatChanged != nil {
		a.callbacks.OnSeatChanged(userId, a.table.Id, false)
	}
	if wasHost {
		a.transferHost()
	}
	if a.table.HumanCount() == 0 {
		return a.closeTable(ctx, now)
	}
	return nil
}

func (a *Actor) transferHost() {
	start := a.table.HostSeat
	if start < 0 || start >= constant.SeatCount {
		start = 0
	}
	for offset := 0; offset < constant.SeatCount; offset++ {
		seat := (start + offset) % constant.SeatCount
		current := a.table.Seats[seat]
		if !current.Occupied() || current.IsBot || current.PendingLeave {
			continue
		}
		a.table.HostSeat = seat
		a.table.HostUserId = current.UserId
		a.Emit(constant.EventKindHostChanged, &value.HostChangedEvent{
			SeatIndex: seat,
			UserId:    current.UserId,
		})
		return
	}
	a.table.HostSeat = -1
	a.table.HostUserId = 0
}

func (a *Actor) closeOpenStints(ctx context.Context, now int64) Error {
	ids := make([]string, 0, constant.SeatCount)
	for seat := 0; seat < constant.SeatCount; seat++ {
		current := a.table.Seats[seat]
		if !current.Occupied() || current.IsBot || current.StintId == "" {
			continue
		}
		ids = append(ids, current.StintId)
	}
	if len(ids) == 0 {
		return nil
	}
	closeCtx, cancel := context.WithTimeout(ctx, settlementPersistTimeout)
	defer cancel()
	return a.deps.CloseTable(closeCtx, txn.TableCloseParam{StintIds: ids, Now: now})
}

func (a *Actor) closeTable(ctx context.Context, now int64) Error {
	if a.closed {
		return status_code.TableNotFound.ToError("table closed")
	}
	a.table.Closing = true
	a.clearActionHints()
	a.closeRetryAt = now + releaseRetryDelaySeconds
	a.syncMeta()
	if current := a.table.Hand; current != nil && current.Phase != constant.HandPhaseEnded {
		if _, err := a.settle.Settle(a.table, constant.HandEndReasonTableClosed, now, a); err != nil {
			log.CtxErrorFmt(ctx, "settle table %s on close: %v", a.table.Id, err)
		}
	}
	a.retryPendingSettlements(ctx, now, false)
	a.captureSettlement(ctx, now)
	if a.hasPendingSettlement() {
		a.syncMeta()
		return status_code.InternalError.ToError("settlement is not persisted")
	}
	if err := a.closeOpenStints(ctx, now); err != nil {
		a.syncMeta()
		return err
	}
	if a.table.PreHandActive() {
		a.table.PreHand = nil
	}
	a.table.Closing = false
	a.closed = true
	a.Emit(constant.EventKindTableEnded, &value.TableEndedEvent{})

	finalCtx, cancel := context.WithTimeout(context.Background(), finalViewTimeout)
	a.buildFinalViews(finalCtx, now)
	cancel()

	end := value.TableEndView{
		TableId:        a.table.Id,
		Seq:            a.bus.Seq(),
		NextCommandSeq: a.bus.Seq() + 1,
		ServerTime:     now,
		Status:         a.table.Status,
		Phase:          a.handPhase(),
		TableEnded:     true,
		Views:          a.finalViews,
	}
	if a.callbacks.OnClosed != nil {
		a.callbacks.OnClosed(a.table.Id, end)
	}
	return nil
}
