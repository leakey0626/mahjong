package table

import (
	"context"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	"mahjong/src/manager/dal/botprofile"
)

func humanBotSettlement(handId string, hostUserId int64) *value.Settlement {
	return &value.Settlement{
		HandId: handId,
		Reason: constant.HandEndReasonWallEmpty,
		Entries: []value.SettlementEntry{
			{SeatIndex: 0, UserId: hostUserId, DeltaCoins: -40},
			{SeatIndex: 1, UserId: botprofile.BotUserId(1), IsBot: true, DeltaCoins: -10},
			{SeatIndex: 2, UserId: botprofile.BotUserId(2), IsBot: true, DeltaCoins: 50, Won: true, FanTotal: 2, Multiplier: 3},
		},
	}
}

func TestActorSettlementPersistFiltersBots(t *testing.T) {
	env := newTestEnv(t)
	actor, _ := env.newActor(100, 2)
	now := env.clock.Load()

	settlement := humanBotSettlement("hand-settle-1", 100)
	actor.Emit(constant.EventKindHandEnded, &value.HandEndedEvent{
		HandId:     settlement.HandId,
		Reason:     settlement.Reason,
		Settlement: settlement,
	})
	actor.captureSettlement(context.Background(), now)

	settled := env.persist.settledParams()
	if len(settled) != 1 {
		t.Fatalf("expected one hand settlement, got %d", len(settled))
	}
	if settled[0].HandId != "hand-settle-1" || settled[0].TableId != actor.table.Id {
		t.Fatalf("unexpected settlement meta %+v", settled[0])
	}
	if len(settled[0].Entries) != 1 {
		t.Fatalf("bots must not be persisted, got %+v", settled[0].Entries)
	}
	hostStint := env.persist.createdParams()[0].Stint
	entry := settled[0].Entries[0]
	if entry.UserId != 100 || entry.StintId != hostStint.Id || entry.DeltaCoins != -40 {
		t.Fatalf("unexpected host settlement entry %+v", entry)
	}

	if actor.table.Seats[0].Score != -40 {
		t.Fatalf("host score = %d, want -40", actor.table.Seats[0].Score)
	}
	if actor.table.Seats[1].Score != -10 || actor.table.Seats[2].Score != 50 {
		t.Fatalf("bot scores = %d/%d, want -10/50", actor.table.Seats[1].Score, actor.table.Seats[2].Score)
	}

	view := actor.project(context.Background(), 100, 0, now)
	if view.MyCoins == nil || *view.MyCoins != -40 {
		t.Fatalf("unexpected my coins %+v", view.MyCoins)
	}
	if view.Seats[0].SessionDelta != -40 || view.Seats[2].SessionDelta != 50 {
		t.Fatalf("unexpected session delta %+v", view.Seats)
	}

	actor.captureSettlement(context.Background(), now+10)
	if attempts := env.persist.attemptParams(); len(attempts) != 1 {
		t.Fatalf("same hand must be captured once, got %d attempts", len(attempts))
	}
}

func TestActorSettlementRetryBlocksStartHand(t *testing.T) {
	env := newTestEnv(t)
	actor, _ := env.newActor(100, 3)
	now := env.clock.Load()
	env.persist.failNextSettles(1)

	settlement := humanBotSettlement("hand-settle-retry", 100)
	actor.Emit(constant.EventKindHandEnded, &value.HandEndedEvent{
		HandId:     settlement.HandId,
		Reason:     settlement.Reason,
		Settlement: settlement,
	})
	actor.captureSettlement(context.Background(), now)

	if !actor.hasPendingSettlement() {
		t.Fatalf("expected pending settlement after failure")
	}
	if len(env.persist.attemptParams()) != 1 || len(env.persist.settledParams()) != 0 {
		t.Fatalf("unexpected persistence calls after failure")
	}
	requireCode(t, actor.startHand(now), status_code.ActionNotAllowed)

	actor.retryPendingSettlements(context.Background(), now, false)
	if !actor.hasPendingSettlement() {
		t.Fatalf("retry must wait for the retry delay")
	}

	actor.retryPendingSettlements(context.Background(), now+settlementRetryDelaySeconds, false)
	if actor.hasPendingSettlement() {
		t.Fatalf("expected pending settlement to succeed on retry")
	}
	if len(env.persist.settledParams()) != 1 {
		t.Fatalf("expected one successful settlement, got %d", len(env.persist.settledParams()))
	}
	if actor.balances[100] != -40 {
		t.Fatalf("unexpected balance %+v", actor.balances)
	}
}

func TestActorCloseTableFailsClosedOnPendingSettlement(t *testing.T) {
	env := newTestEnv(t)
	actor, _ := env.newActor(100, 1)
	now := env.clock.Load()
	env.persist.failNextSettles(2)

	settlement := humanBotSettlement("hand-settle-close", 100)
	actor.Emit(constant.EventKindHandEnded, &value.HandEndedEvent{
		HandId:     settlement.HandId,
		Reason:     settlement.Reason,
		Settlement: settlement,
	})

	err := actor.closeTable(context.Background(), now)
	requireCode(t, err, status_code.InternalError)
	if actor.closed {
		t.Fatalf("table must not close while settlement is unpersisted")
	}
	if len(env.persist.endedParams()) != 0 {
		t.Fatalf("stints must not be closed before settlement is persisted")
	}

	err = actor.closeTable(context.Background(), now+10)
	requireNoError(t, err)
	if !actor.closed {
		t.Fatalf("expected table closed after settlement persisted")
	}
	if len(env.persist.endedParams()) != 1 {
		t.Fatalf("expected one table close, got %d", len(env.persist.endedParams()))
	}
	final := actor.finalViews[100]
	if final == nil || !final.TableEnded || final.MySeat != 0 {
		t.Fatalf("unexpected final view %+v", final)
	}
	if final.MyCoins == nil || *final.MyCoins != -40 {
		t.Fatalf("unexpected final my coins %+v", final.MyCoins)
	}
}

func TestActorSettlementSkipsBotOnlyHand(t *testing.T) {
	env := newTestEnv(t)
	actor, _ := env.newActor(100, 3)
	now := env.clock.Load()

	settlement := &value.Settlement{
		HandId: "hand-bots-only",
		Reason: constant.HandEndReasonWallEmpty,
		Entries: []value.SettlementEntry{
			{SeatIndex: 1, UserId: botprofile.BotUserId(1), IsBot: true, DeltaCoins: -10},
			{SeatIndex: 2, UserId: botprofile.BotUserId(2), IsBot: true, DeltaCoins: 10},
		},
	}
	actor.Emit(constant.EventKindHandEnded, &value.HandEndedEvent{
		HandId:     settlement.HandId,
		Reason:     settlement.Reason,
		Settlement: settlement,
	})
	actor.captureSettlement(context.Background(), now)

	if len(env.persist.attemptParams()) != 0 {
		t.Fatalf("bot-only hand must not touch the database, got %+v", env.persist.attemptParams())
	}
	if actor.hasPendingSettlement() {
		t.Fatalf("bot-only hand must not leave pending settlement")
	}
	if actor.table.Seats[1].Score != -10 || actor.table.Seats[2].Score != 10 {
		t.Fatalf("bot scores must still update in memory")
	}
}
