package table

import (
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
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
	if len(created) != 1 {
		t.Fatalf("expected 1 host stint, got %d", len(created))
	}
	if created[0].Stint.UserId != 100 || created[0].Stint.SeatIndex != 0 || created[0].Stint.Entry != 0 {
		t.Fatalf("unexpected host stint %+v", created[0].Stint)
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
	if len(env.persist.createdParams()) != 1 {
		t.Fatalf("bots must not create stints")
	}

	replayed, err := submitActor(t, actor, 100, 1, &value.EndTableCommand{})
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

	replayedErr, err := submitActor(t, actor, 100, 2, &value.LeaveSeatCommand{})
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

	replayedFailure, err := submitActor(t, actor, 100, 3, &value.AddBotCommand{BotId: 1})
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

	replayed, err := submitActor(t, actor, 100, 1, &value.EndTableCommand{})
	requireNoError(t, err)
	if !replayed.Accepted || replayed.View.TableEnded {
		t.Fatalf("replayed join must not end table: %+v", replayed.View)
	}

	_, err = submitActor(t, actor, 100, 2, &value.EndTableCommand{})
	requireCode(t, err, status_code.PermissionDenied)

	created := env.persist.createdParams()
	if len(created) != 3 {
		t.Fatalf("expected host, joiner and rejoined host stints, got %d", len(created))
	}
	if created[0].Stint.UserId != 100 || created[1].Stint.UserId != 200 || created[2].Stint.UserId != 100 {
		t.Fatalf("unexpected stint owners %+v", created)
	}
	settled := env.persist.settledParams()
	if len(settled) != 1 {
		t.Fatalf("expected one settled stint, got %d", len(settled))
	}
	if settled[0].StintId != created[0].Stint.Id || settled[0].ExitCoins != created[0].Stint.Entry {
		t.Fatalf("unexpected settled stint %+v", settled[0])
	}
}
