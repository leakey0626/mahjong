package table

import (
	"mahjong/src/constant"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

func (a *Actor) handleStartHand(userId int64, now int64) Error {
	if err := a.requireHost(userId); err != nil {
		return err
	}
	return a.startHand(now)
}

func (a *Actor) startHand(now int64) Error {
	if a.table.Hand != nil && a.table.Hand.Phase != constant.HandPhaseEnded {
		return status_code.ActionNotAllowed.ToError("hand already in progress")
	}
	if a.hasPendingLeave() {
		return status_code.ActionNotAllowed.ToError("player is leaving")
	}
	handId := a.deps.NewHandId()
	if err := a.start.Start(a.table, handId, now, a); err != nil {
		return err
	}
	a.autoStartAt = 0
	a.botPending = make(map[string]struct{})
	a.pendingSince = make(map[int]int64)
	return nil
}

func (a *Actor) handleDingque(userId int64, payload *value.DingqueCommand, now int64) Error {
	seatIndex, _, err := a.seatedSeat(userId)
	if err != nil {
		return err
	}
	if payload == nil {
		return status_code.ParamInvalid.ToError("missing dingque payload")
	}
	current := a.table.Hand
	if current == nil || current.Phase != constant.HandPhaseDingque {
		return status_code.ActionNotAllowed.ToError("not in dingque phase")
	}
	if current.Id != payload.HandId {
		return status_code.HandMismatch.ToError("hand id mismatch")
	}
	if now >= current.DingqueDeadline {
		return status_code.ActionNotAllowed.ToError("dingque deadline passed")
	}
	return a.actions.Dingque(a.table, seatIndex, payload.Suit, false, now, a)
}

func (a *Actor) handleDiscard(userId int64, payload *value.DiscardCommand, now int64) Error {
	seatIndex, _, err := a.seatedSeat(userId)
	if err != nil {
		return err
	}
	if payload == nil {
		return status_code.ParamInvalid.ToError("missing discard payload")
	}
	current := a.table.Hand
	if current == nil || current.Phase != constant.HandPhasePlaying {
		return status_code.ActionNotAllowed.ToError("not in playing phase")
	}
	if current.Id != payload.HandId {
		return status_code.HandMismatch.ToError("hand id mismatch")
	}
	if current.ActingSeat != seatIndex {
		return status_code.NotActingPlayer.ToError("seat is not acting")
	}
	if now >= current.Deadline {
		return status_code.ActionNotAllowed.ToError("action deadline passed")
	}
	if payload.ViewSeq < a.stateSeq || payload.ViewSeq > a.bus.Seq() {
		return status_code.StaleView.ToError("stale view sequence")
	}
	return a.actions.Discard(a.table, seatIndex, payload.Tile, false, now, a)
}
