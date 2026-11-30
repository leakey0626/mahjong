package table

import (
	"context"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	"mahjong/src/manager/dal/botprofile"
)

func TestActorRetriesAcceptedCloseUntilCompleted(t *testing.T) {
	env := newTestEnv(t)
	env.deps.Rules = rule.NewSichuan()
	actor, _ := env.newActor(100, 3)
	startLegacyActorHand(t, actor)
	ctx := context.Background()
	env.persist.failNextSettles(2)

	closing, err := actor.handleCommand(ctx, value.Command{Seq: 1, UserId: 100, Payload: &value.EndTableCommand{}})
	requireNoError(t, err)
	if !closing.Accepted || !closing.View.TableClosing || closing.View.TableEnded || closing.View.Hand.Phase != constant.HandPhaseEnded {
		t.Fatalf("expected an accepted close awaiting persistence: %+v", closing)
	}
	_, err = actor.handleCommand(ctx, value.Command{Seq: 2, UserId: 100, Payload: &value.StartHandCommand{}})
	requireCode(t, err, status_code.ActionNotAllowed)

	env.clock.Add(releaseRetryDelaySeconds)
	actor.handleTick(ctx)
	if actor.closed || !actor.table.Closing {
		t.Fatal("table stopped closing after its first retry failed")
	}
	env.clock.Add(releaseRetryDelaySeconds)
	actor.handleTick(ctx)
	if !actor.closed || actor.table.Closing {
		t.Fatal("table stayed open after settlement recovered")
	}
	if len(env.persist.settledParams()) != 1 || len(env.persist.endedParams()) != 1 {
		t.Fatalf("expected one persisted settlement and close")
	}
}

func TestActorClosesPlayingHandWhenLastHumanLeaves(t *testing.T) {
	env := newTestEnv(t)
	env.deps.Rules = rule.NewSichuan()
	actor, _ := env.newActor(100, 3)
	startLegacyActorHand(t, actor)
	ctx := context.Background()
	now := env.clock.Add(constant.DingqueTimeoutSeconds)
	requireNoError(t, actor.actions.DingqueTimeout(actor.table, now, actor))

	result, err := actor.handleCommand(ctx, value.Command{Seq: 1, UserId: 100, Payload: &value.LeaveSeatCommand{}})
	requireNoError(t, err)
	if !result.View.TableEnded || result.View.Hand.Settlement == nil || result.View.Hand.Settlement.Reason != constant.HandEndReasonTableClosed {
		t.Fatalf("last human's departure did not close and settle this hand: %+v", result.View)
	}
	if len(env.persist.settledParams()) != 1 || len(env.persist.endedParams()) != 1 {
		t.Fatalf("expected one persisted settlement and table close")
	}
}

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

func TestActorSettlementPersistsBots(t *testing.T) {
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
	if len(settled[0].Entries) != 3 {
		t.Fatalf("bots must be persisted with humans, got %+v", settled[0].Entries)
	}
	created := env.persist.createdParams()
	expected := []struct {
		userId int64
		delta  int64
		stint  string
	}{
		{userId: 100, delta: -40, stint: created[0].Stint.Id},
		{userId: botprofile.BotUserId(1), delta: -10, stint: created[1].Stint.Id},
		{userId: botprofile.BotUserId(2), delta: 50, stint: created[2].Stint.Id},
	}
	for index, want := range expected {
		entry := settled[0].Entries[index]
		if entry.UserId != want.userId || entry.StintId != want.stint || entry.DeltaCoins != want.delta {
			t.Fatalf("unexpected settlement entry %d: %+v", index, entry)
		}
	}
	entry := settled[0].Entries[0]
	if entry.UserId != 100 || entry.StintId != created[0].Stint.Id || entry.DeltaCoins != -40 {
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
	env.persist.failNextSettles(1)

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

func TestActorSettlementPersistsBotOnlyHand(t *testing.T) {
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

	settled := env.persist.settledParams()
	if len(settled) != 1 || len(settled[0].Entries) != 2 {
		t.Fatalf("bot-only hand must be persisted, got %+v", settled)
	}
	created := env.persist.createdParams()
	for index, entry := range settled[0].Entries {
		if entry.UserId != botprofile.BotUserId(int64(index+1)) || entry.StintId != created[index+1].Stint.Id {
			t.Fatalf("unexpected bot settlement entry %d: %+v", index, entry)
		}
	}
	if actor.hasPendingSettlement() {
		t.Fatalf("bot-only hand must not leave pending settlement")
	}
	if actor.table.Seats[1].Score != -10 || actor.table.Seats[2].Score != 10 {
		t.Fatalf("bot scores must still update in memory")
	}
}
