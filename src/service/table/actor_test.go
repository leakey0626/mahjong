package table

import (
	"context"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	"mahjong/src/manager/dal/botprofile"
)

func TestActorBootstrapSequenceAndReplay(t *testing.T) {
	env := newTestEnv(t)
	actor, bootView := env.newActor(100, 2)

	if bootView.TableId != "table-actor" {
		t.Fatalf("unexpected table id %q", bootView.TableId)
	}
	if bootView.MySeat != 0 {
		t.Fatalf("expected host seat 0, got %d", bootView.MySeat)
	}
	if bootView.NextCommandSeq != 1 {
		t.Fatalf("bootstrap must not consume seq, got next %d", bootView.NextCommandSeq)
	}
	if bootView.Seq != 4 {
		t.Fatalf("expected seq 4 after table created and three seats, got %d", bootView.Seq)
	}
	if len(bootView.Events) != 4 {
		t.Fatalf("expected 4 bootstrap events, got %d", len(bootView.Events))
	}
	if len(bootView.Seats) != constant.SeatCount {
		t.Fatalf("expected %d seats, got %d", constant.SeatCount, len(bootView.Seats))
	}
	if bootView.Seats[0].UserId != 100 || bootView.Seats[0].IsBot {
		t.Fatalf("unexpected host seat %+v", bootView.Seats[0])
	}
	if !bootView.Seats[1].IsBot || !bootView.Seats[2].IsBot {
		t.Fatalf("expected bot seats 1 and 2, got %+v %+v", bootView.Seats[1], bootView.Seats[2])
	}
	if bootView.Seats[3].Status != constant.SeatStatusEmpty || bootView.Seats[3].DingqueSuit != constant.Suit(-1) {
		t.Fatalf("unexpected empty seat %+v", bootView.Seats[3])
	}

	created := env.persist.createdParams()
	if len(created) != 3 {
		t.Fatalf("expected host and two bot stints, got %d", len(created))
	}
	if created[0].Stint.UserId != 100 || created[0].Stint.SeatIndex != 0 || created[0].Stint.Entry != 0 {
		t.Fatalf("unexpected host stint %+v", created[0].Stint)
	}
	if created[1].Stint.UserId != botprofile.BotUserId(1) || created[1].Stint.SeatIndex != 1 {
		t.Fatalf("unexpected first bot stint %+v", created[1].Stint)
	}
	if created[2].Stint.UserId != botprofile.BotUserId(2) || created[2].Stint.SeatIndex != 2 {
		t.Fatalf("unexpected second bot stint %+v", created[2].Stint)
	}

	startActor(t, actor)

	addResult, err := submitActor(t, actor, 100, 1, &value.AddBotCommand{BotId: 3})
	requireNoError(t, err)
	if !addResult.Accepted || addResult.View == nil {
		t.Fatalf("expected accepted add bot result, got %+v", addResult)
	}
	if addResult.View.NextCommandSeq != 2 {
		t.Fatalf("expected next seq 2, got %d", addResult.View.NextCommandSeq)
	}
	if addResult.View.Seats[3].IsBot == false {
		t.Fatalf("expected bot at seat 3, got %+v", addResult.View.Seats[3])
	}
	created = env.persist.createdParams()
	if len(created) != 4 {
		t.Fatalf("expected the added bot to create a stint, got %d", len(created))
	}
	if created[3].Stint.UserId != botprofile.BotUserId(3) || created[3].Stint.SeatIndex != 3 {
		t.Fatalf("unexpected added bot stint %+v", created[3].Stint)
	}

	_, err = submitActor(t, actor, 100, 1, &value.EndTableCommand{})
	requireCode(t, err, status_code.StaleSequence)
	replayed, err := submitActor(t, actor, 100, 1, &value.AddBotCommand{BotId: 3})
	requireNoError(t, err)
	if !replayed.Accepted {
		t.Fatalf("expected replayed add bot result to be accepted")
	}
	if replayed.View.TableEnded {
		t.Fatalf("replayed payload must not be executed")
	}
	if replayed.View.Seq != addResult.View.Seq || replayed.View.NextCommandSeq != 2 {
		t.Fatalf("replay view mismatch: %+v vs %+v", replayed.View, addResult.View)
	}

	_, err = submitActor(t, actor, 100, 0, &value.AddBotCommand{BotId: 1})
	requireCode(t, err, status_code.ParamInvalid)

	_, err = submitActor(t, actor, 100, 2, &value.AddBotCommand{BotId: 1})
	requireCode(t, err, status_code.AlreadyExists)

	_, err = submitActor(t, actor, 100, 2, &value.LeaveSeatCommand{})
	requireCode(t, err, status_code.StaleSequence)
	replayedErr, err := submitActor(t, actor, 100, 2, &value.AddBotCommand{BotId: 1})
	requireCode(t, err, status_code.AlreadyExists)
	if replayedErr.Seq != 2 || replayedErr.Accepted {
		t.Fatalf("unexpected replayed failure result %+v", replayedErr)
	}

	_, err = submitActor(t, actor, 100, 3, &value.AddBotCommand{BotId: 99})
	requireCode(t, err, status_code.ParamInvalid)

	hostView := viewActor(t, actor, 100)
	if hostView.NextCommandSeq != 4 {
		t.Fatalf("failed commands must consume seq, got next %d", hostView.NextCommandSeq)
	}

	_, err = submitActor(t, actor, 100, 2, &value.LeaveSeatCommand{})
	requireCode(t, err, status_code.StaleSequence)

	_, err = submitActor(t, actor, 100, 3, &value.AddBotCommand{BotId: 1})
	requireCode(t, err, status_code.StaleSequence)
	replayedFailure, err := submitActor(t, actor, 100, 3, &value.AddBotCommand{BotId: 99})
	requireCode(t, err, status_code.ParamInvalid)
	if replayedFailure.Seq != 3 || replayedFailure.Accepted {
		t.Fatalf("unexpected replayed failure %+v", replayedFailure)
	}
}

func TestActorSeatReleaseResetsSequence(t *testing.T) {
	env := newTestEnv(t)
	actor, _ := env.newActor(100, 1)
	startActor(t, actor)

	joinResult, err := submitActor(t, actor, 200, 1, &value.JoinSeatCommand{})
	requireNoError(t, err)
	if !joinResult.Accepted || joinResult.View.MySeat != 2 {
		t.Fatalf("unexpected join result %+v", joinResult.View)
	}

	leaveResult, err := submitActor(t, actor, 100, 1, &value.LeaveSeatCommand{})
	requireNoError(t, err)
	if !leaveResult.Accepted {
		t.Fatalf("expected leave accepted")
	}
	if leaveResult.View.Seats[0].Status != constant.SeatStatusEmpty {
		t.Fatalf("expected host seat released, got %+v", leaveResult.View.Seats[0])
	}
	if leaveResult.View.HostSeat != 2 || leaveResult.View.HostUserId != 200 {
		t.Fatalf("expected host transfer to seat 2, got %+v", leaveResult.View)
	}

	rejoinResult, err := submitActor(t, actor, 100, 1, &value.JoinSeatCommand{})
	requireNoError(t, err)
	if !rejoinResult.Accepted || rejoinResult.View.MySeat != 0 {
		t.Fatalf("expected seq reset allowing rejoin, got %+v", rejoinResult)
	}
	if rejoinResult.View.NextCommandSeq != 2 {
		t.Fatalf("expected next seq 2 after rejoin, got %d", rejoinResult.View.NextCommandSeq)
	}

	_, err = submitActor(t, actor, 100, 1, &value.EndTableCommand{})
	requireCode(t, err, status_code.StaleSequence)
	replayed, err := submitActor(t, actor, 100, 1, &value.JoinSeatCommand{})
	requireNoError(t, err)
	if !replayed.Accepted || replayed.View.TableEnded {
		t.Fatalf("replayed join must not end table: %+v", replayed.View)
	}

	_, err = submitActor(t, actor, 100, 2, &value.EndTableCommand{})
	requireCode(t, err, status_code.PermissionDenied)

	created := env.persist.createdParams()
	if len(created) != 4 {
		t.Fatalf("expected host, bot, joiner and rejoined host stints, got %d", len(created))
	}
	if created[0].Stint.UserId != 100 || created[1].Stint.UserId != botprofile.BotUserId(1) ||
		created[2].Stint.UserId != 200 || created[3].Stint.UserId != 100 {
		t.Fatalf("unexpected stint owners %+v", created)
	}
	closed := env.persist.closedParams()
	if len(closed) != 1 {
		t.Fatalf("expected one closed stint, got %d", len(closed))
	}
	if closed[0].StintId != created[0].Stint.Id {
		t.Fatalf("unexpected closed stint %+v", closed[0])
	}
}

func TestActorSeatedPlayerManagesBotsByIdentity(t *testing.T) {
	env := newTestEnv(t)
	actor, _ := env.newActor(100, 1)
	startActor(t, actor)

	add := &value.AddBotCommand{BotId: botprofile.BotIDLittleYellow}
	botUserId := botprofile.BotUserId(add.BotId)
	remove := &value.RemoveBotCommand{BotUserId: botUserId, SeatIndex: 1}
	_, err := submitActor(t, actor, 300, 1, add)
	requireCode(t, err, status_code.PermissionDenied)
	_, err = submitActor(t, actor, 300, 2, remove)
	requireCode(t, err, status_code.PermissionDenied)

	_, err = submitActor(t, actor, 200, 1, &value.JoinSeatCommand{})
	requireNoError(t, err)
	added, err := submitActor(t, actor, 200, 2, add)
	requireNoError(t, err)
	if seat := added.View.Seats[3]; seat.UserId != botUserId || !seat.IsBot ||
		seat.Nickname != "小黄" || seat.Avatar != "thinking-face" {
		t.Fatalf("added seat = %+v", seat)
	}
	removed, err := submitActor(t, actor, 200, 3, remove)
	requireNoError(t, err)
	if removed.View.Seats[3].Status != constant.SeatStatusEmpty || removed.View.Seats[1].UserId != botprofile.BotUserId(1) {
		t.Fatalf("removing by user ID released the wrong seat: %+v", removed.View.Seats)
	}

	_, err = submitActor(t, actor, 200, 4, &value.AddBotCommand{BotId: 2})
	requireNoError(t, err)
	stale, err := submitActor(t, actor, 200, 5, remove)
	requireCode(t, err, status_code.SeatNotFound)
	if seat := stale.View.Seats[3]; seat.UserId != botprofile.BotUserId(2) {
		t.Fatalf("stale removal changed the replacement seat: %+v", seat)
	}
	legacy, err := submitActor(t, actor, 200, 6, &value.RemoveBotCommand{SeatIndex: 3})
	requireNoError(t, err)
	if seat := legacy.View.Seats[3]; seat.Status != constant.SeatStatusEmpty {
		t.Fatalf("legacy removal did not release its seat: %+v", seat)
	}
}

func TestActorBotFinishesHandBeforeLeaving(t *testing.T) {
	env := newTestEnv(t)
	actor, _ := env.newActor(100, 3)
	startLegacyActorHand(t, actor)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	botUserId := botprofile.BotUserId(1)
	now := env.clock.Load()
	beforeRemoveSeq := actor.stateSeq
	command := value.Command{UserId: 100, Seq: 1, Payload: &value.RemoveBotCommand{BotUserId: botUserId}}
	result, err := actor.handleCommand(ctx, command)
	requireNoError(t, err)
	if seat := result.View.Seats[1]; seat.UserId != botUserId || !seat.PendingLeave {
		t.Fatalf("bot did not stay in its seat as pending: %+v", seat)
	}
	if player := actor.table.Hand.PlayerAt(1); player == nil || player.UserId != botUserId || !player.IsBot {
		t.Fatalf("bot lost its active hand: %+v", player)
	}
	if actor.pendingDeadlineDue(1, now+100) || actor.stateSeq != beforeRemoveSeq {
		t.Fatal("pending bot changed action deadlines or invalidated an active view")
	}
	command.Seq++
	repeated, err := actor.handleCommand(ctx, command)
	requireNoError(t, err)
	if len(repeated.View.Events) != 0 {
		t.Fatalf("repeated removal emitted events: %+v", repeated.View.Events)
	}

	_, err = actor.settle.Settle(actor.table, constant.HandEndReasonWallEmpty, now, actor)
	requireNoError(t, err)
	actor.afterMutation(ctx, now)
	view := actor.project(ctx, 100, result.View.Seq, now)
	if seat := view.Seats[1]; seat.Status != constant.SeatStatusEmpty {
		t.Fatalf("bot kept its seat after settlement: %+v", seat)
	}
	var ended, left bool
	for _, event := range view.Events {
		if event.Kind == constant.EventKindHandEnded {
			ended = true
		}
		if payload, ok := event.Payload.(*value.PlayerLeftEvent); ok && payload.UserId == botUserId {
			left = ended && payload.IsBot && payload.SeatIndex == 1
		}
	}
	if !left {
		t.Fatalf("expected bot departure after the end of the hand: %+v", view.Events)
	}
	_, err = actor.handleCommand(ctx, value.Command{UserId: 100, Seq: 3, Payload: &value.AddBotCommand{BotId: 1}})
	requireNoError(t, err)
	if seat := actor.table.Seats[1]; seat.UserId != botUserId || seat.PendingLeave {
		t.Fatalf("bot did not rejoin a clean seat: %+v", seat)
	}
}
