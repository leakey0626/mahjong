package table

import (
	"context"
	"math/rand/v2"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/log"
	"mahjong/src/kit/status_code"
	"mahjong/src/manager/dal/botprofile"
	"mahjong/src/manager/dal/txn"
)

const seatNameLookupTimeout = 300 * time.Millisecond

type seatReservation struct {
	UserId    int64
	BotUserId int64
}

func (a *Actor) seatBot(ctx context.Context, seatIndex int, botId int64, now int64) Error {
	profile := a.deps.BotProfiles.ByBotId(botId)
	if profile == nil {
		return status_code.ParamInvalid.ToError("invalid bot id")
	}
	botUserId := botprofile.BotUserId(botId)
	if a.table.SeatOf(botUserId) >= 0 {
		return status_code.AlreadyExists.ToError("bot already seated")
	}
	if seatIndex < 0 || seatIndex >= constant.SeatCount || a.table.Seats[seatIndex].Occupied() {
		return status_code.SeatOccupied.ToError("seat is occupied")
	}
	stintId := a.deps.NewStintId()
	stint := &entity.Stint{
		Id:        stintId,
		TableId:   a.table.Id,
		UserId:    botUserId,
		SeatIndex: seatIndex,
		StartTime: now,
		Base:      entity.Base{CreateTime: now, ModifyTime: now},
	}
	if err := a.deps.CreateStint(ctx, txn.StintCreateParam{Stint: stint}); err != nil {
		return err
	}
	a.table.Seats[seatIndex] = &entity.Seat{
		UserId:       botUserId,
		IsBot:        true,
		Status:       constant.SeatStatusActive,
		StintId:      stintId,
		LastActiveAt: now,
	}
	a.Emit(constant.EventKindPlayerSeated, &value.PlayerSeatedEvent{
		SeatIndex: seatIndex,
		UserId:    botUserId,
		IsBot:     true,
	})
	return nil
}

func (a *Actor) handleFillBots(ctx context.Context, userId int64, now int64) Error {
	if err := a.requireBotManager(userId); err != nil {
		return err
	}
	if !a.table.Config.EnableBots {
		return status_code.ActionNotAllowed.ToError("bots are disabled")
	}
	emptySeats := a.joinableEmptySeats()
	if len(emptySeats) == 0 {
		return status_code.SeatOccupied.ToError("table is full")
	}
	available := make([]int64, 0, len(a.deps.BotProfiles.List()))
	for _, profile := range a.deps.BotProfiles.List() {
		if a.table.SeatOf(botprofile.BotUserId(profile.BotID)) < 0 {
			available = append(available, profile.BotID)
		}
	}
	if len(available) < len(emptySeats) {
		return status_code.ActionNotAllowed.ToError("not enough system bots")
	}
	rand.Shuffle(len(available), func(i, j int) {
		available[i], available[j] = available[j], available[i]
	})
	rand.Shuffle(len(emptySeats), func(i, j int) {
		emptySeats[i], emptySeats[j] = emptySeats[j], emptySeats[i]
	})
	for index, seatIndex := range emptySeats {
		if err := a.seatBot(ctx, seatIndex, available[index], now); err != nil {
			return err
		}
	}
	return nil
}

func (a *Actor) handleReserveBotSeat(ctx context.Context, userId int64, payload *value.ReserveBotCommand, now int64) Error {
	if a.table.SeatOf(userId) >= 0 {
		return status_code.AlreadyExists.ToError("already seated")
	}
	if payload == nil {
		return status_code.ParamInvalid.ToError("missing reserve bot payload")
	}
	if !a.table.Config.EnableBots {
		return status_code.ActionNotAllowed.ToError("bots are disabled")
	}
	if a.reservationSeatOf(userId) >= 0 {
		return status_code.AlreadyExists.ToError("already reserved a seat")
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
	if _, reserved := a.seatReservations[seatIndex]; reserved {
		return status_code.SeatOccupied.ToError("seat is reserved")
	}
	a.seatReservations[seatIndex] = &seatReservation{UserId: userId, BotUserId: current.UserId}
	a.emitReservationNotice(ctx, userId, current.UserId, seatIndex)
	a.markPendingLeave(ctx, seatIndex, now)
	return nil
}

func (a *Actor) fulfillSeatReservations(ctx context.Context, now int64) {
	if len(a.seatReservations) == 0 || a.handActive() || a.closed || a.table.Closing {
		return
	}
	for seatIndex, reservation := range a.seatReservations {
		current := a.table.Seats[seatIndex]
		if current.Occupied() && current.IsBot && current.UserId == reservation.BotUserId {
			continue
		}
		if current.Occupied() {
			delete(a.seatReservations, seatIndex)
			if a.callbacks.OnSeatChanged != nil {
				a.callbacks.OnSeatChanged(reservation.UserId, a.table.Id, false)
			}
			continue
		}
		if a.table.SeatOf(reservation.UserId) >= 0 {
			delete(a.seatReservations, seatIndex)
			continue
		}
		if err := a.seatReservedSpectator(ctx, seatIndex, reservation.UserId, now); err != nil {
			log.CtxErrorFmt(ctx, "seat reserved spectator table %s seat %d: %v", a.table.Id, seatIndex, err)
			continue
		}
		delete(a.seatReservations, seatIndex)
	}
}

func (a *Actor) seatReservedSpectator(ctx context.Context, seatIndex int, userId int64, now int64) Error {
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

func (a *Actor) emitReservationNotice(ctx context.Context, userId int64, botUserId int64, seatIndex int) {
	source := a.displayName(ctx, userId)
	target := a.displayName(ctx, botUserId)
	if target == "" {
		target = "机器人"
	}
	text := "准备请走" + target
	if source != "" {
		text = source + text
	}
	a.bus.Publish(constant.EventKindAvatarInteraction, &value.AvatarInteractionEvent{
		InteractionKind: "reserve",
		SourceUserId:    userId,
		TargetUserId:    botUserId,
		SourceNickname:  source,
		TargetNickname:  target,
		SeatIndex:       seatIndex,
		OccurredAtMS:    a.deps.NowTime().UnixMilli(),
		Text:            text,
	}, a.deps.Now())
}

func (a *Actor) displayName(ctx context.Context, userId int64) string {
	if profile := a.deps.BotProfiles.ByUserId(userId); profile != nil {
		return profile.Name
	}
	a.projector.usersMu.RLock()
	user := a.projector.users[userId]
	a.projector.usersMu.RUnlock()
	if user != nil {
		return user.Nickname
	}
	lookupCtx, cancel := context.WithTimeout(ctx, seatNameLookupTimeout)
	defer cancel()
	users, err := a.deps.LoadUsers(lookupCtx, []int64{userId})
	if err != nil || users == nil {
		return ""
	}
	if user := users[userId]; user != nil {
		return user.Nickname
	}
	return ""
}

func (a *Actor) reservationSeatOf(userId int64) int {
	for seat, reservation := range a.seatReservations {
		if reservation.UserId == userId {
			return seat
		}
	}
	return -1
}

func (a *Actor) isReservedSeat(seatIndex int) bool {
	_, reserved := a.seatReservations[seatIndex]
	return reserved
}

func (a *Actor) firstJoinableSeat() int {
	for seat := 0; seat < constant.SeatCount; seat++ {
		if a.joinableSeat(seat) {
			return seat
		}
	}
	return -1
}

func (a *Actor) joinableSeat(seat int) bool {
	return !a.table.Seats[seat].Occupied() && !a.isReservedSeat(seat)
}

func (a *Actor) joinableEmptySeats() []int {
	result := make([]int, 0, constant.SeatCount)
	for seat := 0; seat < constant.SeatCount; seat++ {
		if a.joinableSeat(seat) {
			result = append(result, seat)
		}
	}
	return result
}
