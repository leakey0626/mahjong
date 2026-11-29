package table

import (
	"context"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/log"
	"mahjong/src/kit/status_code"
)

func (a *Actor) handleStartHand(userId int64, now int64) Error {
	seatIndex, seat, err := a.seatedSeat(userId)
	if err != nil {
		return err
	}
	if a.table.PreHandActive() && seat.Ready {
		return nil
	}
	if a.handActive() {
		return status_code.ActionNotAllowed.ToError("hand already in progress")
	}
	if a.hasPendingSettlement() {
		return status_code.ActionNotAllowed.ToError("settlement is being persisted")
	}
	if !seat.Ready {
		seat.Ready = true
		a.Emit(constant.EventKindPlayerReady, &value.PlayerReadyEvent{SeatIndex: seatIndex})
	}
	return nil
}

func (a *Actor) allReady() bool {
	for _, seat := range a.table.Seats {
		if !seat.Occupied() || seat.PendingLeave || (!seat.IsBot && !seat.Ready) {
			return false
		}
	}
	return true
}

func (a *Actor) startHand(now int64) Error {
	if a.handActive() {
		return status_code.ActionNotAllowed.ToError("hand already in progress")
	}
	if a.hasPendingSettlement() {
		return status_code.ActionNotAllowed.ToError("settlement is being persisted")
	}
	if !a.allReady() {
		return status_code.ActionNotAllowed.ToError("four seats must be ready")
	}

	preparation := &entity.PreHand{
		HandId:      a.deps.NewHandId(),
		Stage:       constant.PreHandElectDealer,
		DealerSeat:  -1,
		RollingSeat: 0,
		Round:       1,
		RoundSeats:  []int{0, 1, 2, 3},
		Deadline:    now + constant.DiceTimeoutSeconds,
	}
	if previous := a.table.Hand; previous != nil {
		dealer := previous.DealerSeat
		if len(previous.Wins) > 0 {
			dealer = previous.Wins[0].Seat
		}
		preparation.Stage = constant.PreHandRollExchange
		preparation.DealerSeat = dealer
		preparation.RollingSeat = dealer
		preparation.Round = 0
		preparation.RoundSeats = nil
	}
	a.table.PreHand = preparation
	a.table.Status = constant.TableStatusRunning
	return nil
}

func (a *Actor) handleRollDice(userId int64, payload *value.RollDiceCommand, now int64) Error {
	seatIndex, _, err := a.seatedSeat(userId)
	if err != nil {
		return err
	}
	if payload == nil {
		return status_code.ParamInvalid.ToError("missing roll dice payload")
	}
	current := a.table.PreHand
	if !a.table.PreHandActive() || current.Stage == constant.PreHandDiceComplete {
		return status_code.ActionNotAllowed.ToError("not in dice phase")
	}
	if current.HandId != payload.HandId {
		return status_code.HandMismatch.ToError("hand id mismatch")
	}
	if current.RollingSeat != seatIndex {
		return status_code.NotActingPlayer.ToError("seat is not rolling dice")
	}
	if now >= current.Deadline {
		return status_code.ActionNotAllowed.ToError("dice deadline passed")
	}
	if payload.ViewSeq < a.stateSeq || payload.ViewSeq > a.bus.Seq() {
		return status_code.StaleView.ToError("stale view sequence")
	}
	return a.rollDice(current, now, false)
}

func (a *Actor) rollDice(current *entity.PreHand, now int64, forced bool) Error {
	dice, err := a.deps.RollDice()
	if err != nil {
		return err
	}
	for _, die := range dice {
		if die < 1 || die > 6 {
			return status_code.InternalError.ToError("invalid dice")
		}
	}
	roll := entity.DiceRoll{
		SeatIndex: current.RollingSeat,
		Stage:     current.Stage,
		Round:     current.Round,
		Dice:      dice,
	}
	current.Rolls = append(current.Rolls, roll)
	a.Emit(constant.EventKindDiceRolled, &value.DiceRolledEvent{
		HandId: current.HandId, SeatIndex: roll.SeatIndex, Stage: roll.Stage,
		Round: roll.Round, Dice: roll.Dice, Forced: forced,
	})

	if current.Stage == constant.PreHandRollExchange {
		direction, ok := exchangeDirectionFromTotal(dice[0] + dice[1])
		if !ok {
			current.Deadline = now + constant.DiceTimeoutSeconds
			return nil
		}
		current.ExchangeDirection = direction
		current.Stage = constant.PreHandDiceComplete
		current.RollingSeat = -1
		current.Deadline = 0
		return nil
	}

	current.RoundIndex++
	current.Deadline = now + constant.DiceTimeoutSeconds
	if current.RoundIndex < len(current.RoundSeats) {
		current.RollingSeat = current.RoundSeats[current.RoundIndex]
		return nil
	}

	roundRolls := current.Rolls[len(current.Rolls)-len(current.RoundSeats):]
	highestSeats := highestDiceSeats(roundRolls)
	if len(highestSeats) > 1 {
		current.Round++
		current.RoundSeats = highestSeats
		current.RoundIndex = 0
		current.RollingSeat = highestSeats[0]
		return nil
	}
	current.DealerSeat = highestSeats[0]
	current.RollingSeat = current.DealerSeat
	current.Stage = constant.PreHandRollExchange
	current.Round = 0
	current.RoundSeats = nil
	current.RoundIndex = 0
	return nil
}

func exchangeDirectionFromTotal(total int) (constant.ExchangeDirection, bool) {
	switch total {
	case 1, 3, 7, 11:
		return constant.ExchangeOpposite, true
	case 2, 6, 10:
		return constant.ExchangeNext, true
	case 4, 8, 12:
		return constant.ExchangePrevious, true
	default:
		return 0, false
	}
}

func highestDiceSeats(rolls []entity.DiceRoll) []int {
	maximum := 0
	seats := make([]int, 0, len(rolls))
	for _, roll := range rolls {
		sum := roll.Dice[0] + roll.Dice[1]
		if sum > maximum {
			maximum = sum
			seats = seats[:0]
		}
		if sum == maximum {
			seats = append(seats, roll.SeatIndex)
		}
	}
	return seats
}

func (a *Actor) handleExchange(userId int64, payload *value.ExchangeCommand, now int64) Error {
	seatIndex, _, err := a.seatedSeat(userId)
	if err != nil {
		return err
	}
	if payload == nil {
		return status_code.ParamInvalid.ToError("missing exchange payload")
	}
	current := a.table.Hand
	if current == nil || current.Phase != constant.HandPhaseExchange {
		return status_code.ActionNotAllowed.ToError("not in exchange phase")
	}
	if current.Id != payload.HandId {
		return status_code.HandMismatch.ToError("hand id mismatch")
	}
	if now >= current.ExchangeDeadline {
		return status_code.ActionNotAllowed.ToError("exchange deadline passed")
	}
	// Every seat can submit against the initial deal or a later view of that exchange.
	if payload.ViewSeq < a.exchangeViewSeq || payload.ViewSeq > a.bus.Seq() {
		return status_code.StaleView.ToError("stale view sequence")
	}
	return a.start.Exchange(a.table, seatIndex, payload.Tiles, false, now, a)
}

func (a *Actor) advancePreparation(ctx context.Context, now int64) {
	if !a.handActive() {
		if a.allReady() && !a.hasPendingSettlement() {
			if err := a.startHand(now); err != nil {
				log.CtxErrorFmt(ctx, "prepare hand table %s: %v", a.table.Id, err)
			}
		}
		return
	}
	if a.table.PreHandActive() {
		current := a.table.PreHand
		if current.Stage != constant.PreHandDiceComplete {
			seat := current.RollingSeat
			roller := a.table.SeatAt(seat)
			if roller.IsBot || now >= current.Deadline || a.pendingDeadlineDue(seat, now) {
				if err := a.rollDice(current, now, !roller.IsBot); err != nil {
					log.CtxErrorFmt(ctx, "roll dice table %s seat %d: %v", a.table.Id, seat, err)
				}
			}
		}
		if current.Stage == constant.PreHandDiceComplete && now >= current.Deadline {
			if err := a.start.StartExchange(a.table, current.HandId, now, a); err != nil {
				current.Deadline = now + 1
				log.CtxErrorFmt(ctx, "deal hand table %s: %v", a.table.Id, err)
				return
			}
			a.exchangeViewSeq = a.stateSeq
			for _, seat := range a.table.Seats {
				seat.Ready = false
			}
		}
	}
	current := a.table.Hand
	if current == nil || current.Phase != constant.HandPhaseExchange {
		return
	}
	for seat := 0; seat < constant.SeatCount && current.Phase == constant.HandPhaseExchange; seat++ {
		player := current.PlayerAt(seat)
		if len(player.ExchangeTiles) != 0 {
			continue
		}
		if player.IsBot || now >= current.ExchangeDeadline || a.pendingDeadlineDue(seat, now) {
			if err := a.start.AutoExchange(a.table, seat, !player.IsBot, now, a); err != nil {
				log.CtxErrorFmt(ctx, "auto exchange table %s seat %d: %v", a.table.Id, seat, err)
			}
		}
	}
}
