package table

import (
	"context"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	"mahjong/src/manager/dal/botprofile"
)

func TestActorReserveBotSeatSeatsSpectator(t *testing.T) {
	env := newTestEnv(t)
	actor, _ := env.newActor(100, 2)
	startActor(t, actor)

	result, err := submitActor(t, actor, 300, 1, &value.ReserveBotCommand{BotUserId: botprofile.BotUserId(1)})
	requireNoError(t, err)
	if !result.Accepted || result.View.MySeat != 1 {
		t.Fatalf("spectator did not take the reserved seat: %+v", result.View)
	}
	if seat := result.View.Seats[1]; seat.UserId != 300 || seat.IsBot {
		t.Fatalf("unexpected reserved seat %+v", seat)
	}

	created := env.persist.createdParams()
	if len(created) != 4 || created[3].Stint.UserId != 300 || created[3].Stint.SeatIndex != 1 {
		t.Fatalf("spectator stint was not created: %+v", created)
	}
	closed := env.persist.closedParams()
	if len(closed) != 1 || closed[0].StintId != created[1].Stint.Id {
		t.Fatalf("reserved bot stint was not closed: %+v", closed)
	}

	var notice *value.AvatarInteractionEvent
	for _, event := range result.View.Events {
		if payload, ok := event.Payload.(*value.AvatarInteractionEvent); ok {
			notice = payload
		}
	}
	if notice == nil || notice.InteractionKind != "reserve" || notice.TargetUserId != botprofile.BotUserId(1) || notice.SeatIndex != 1 {
		t.Fatalf("unexpected reservation notice %+v", notice)
	}
	if notice.Text != "user-300准备请走团子" || notice.SourceNickname != "user-300" || notice.TargetNickname != "团子" {
		t.Fatalf("unexpected reservation danmaku %+v", notice)
	}
}

func TestActorReserveBotSeatIsFirstComeFirstServed(t *testing.T) {
	env := newTestEnv(t)
	actor, _ := env.newActor(100, 3)
	startLegacyActorHand(t, actor)
	startActor(t, actor)
	botUserId := botprofile.BotUserId(1)

	first, err := submitActor(t, actor, 300, 1, &value.ReserveBotCommand{BotUserId: botUserId})
	requireNoError(t, err)
	if first.View.MySeat != -1 {
		t.Fatalf("spectator joined before the hand ended: %+v", first.View)
	}
	if seat := first.View.Seats[1]; seat.UserId != botUserId || !seat.PendingLeave {
		t.Fatalf("reserved bot left the hand early: %+v", seat)
	}

	_, err = submitActor(t, actor, 400, 1, &value.ReserveBotCommand{BotUserId: botUserId})
	requireCode(t, err, status_code.SeatOccupied)

	now := env.clock.Load()
	_, err = actor.settle.Settle(actor.table, constant.HandEndReasonWallEmpty, now, actor)
	requireNoError(t, err)
	actor.afterMutation(context.Background(), now)

	view := actor.project(context.Background(), 300, 0, now)
	if view.MySeat != 1 || view.Seats[1].UserId != 300 {
		t.Fatalf("reservation was not fulfilled after the hand: %+v", view.Seats)
	}
}

func TestActorReserveBotSeatValidatesTarget(t *testing.T) {
	env := newTestEnv(t)
	actor, _ := env.newActor(100, 1)
	startActor(t, actor)

	_, err := submitActor(t, actor, 100, 1, &value.ReserveBotCommand{SeatIndex: 1})
	requireCode(t, err, status_code.AlreadyExists)

	_, err = submitActor(t, actor, 300, 1, &value.ReserveBotCommand{SeatIndex: 0})
	requireCode(t, err, status_code.ActionNotAllowed)

	_, err = submitActor(t, actor, 300, 2, &value.ReserveBotCommand{BotUserId: 123})
	requireCode(t, err, status_code.SeatNotFound)

	_, err = submitActor(t, actor, 300, 3, &value.ReserveBotCommand{SeatIndex: 3})
	requireCode(t, err, status_code.ActionNotAllowed)
}

func TestActorFillBotsFillsEmptySeats(t *testing.T) {
	env := newTestEnv(t)
	actor, _ := env.newActor(100, 1)
	startActor(t, actor)

	result, err := submitActor(t, actor, 100, 1, &value.FillBotsCommand{})
	requireNoError(t, err)
	seated := make(map[int64]int, constant.SeatCount)
	for seat := 1; seat < constant.SeatCount; seat++ {
		current := result.View.Seats[seat]
		if !current.IsBot || current.Status != constant.SeatStatusActive {
			t.Fatalf("seat %d was not filled by a bot: %+v", seat, current)
		}
		if previous, exists := seated[current.UserId]; exists {
			t.Fatalf("bot at seats %d and %d is the same", previous, seat)
		}
		seated[current.UserId] = seat
	}
	if len(seated) != 3 || seated[botprofile.BotUserId(1)] != 1 {
		t.Fatalf("unexpected filled bots %+v", seated)
	}

	created := env.persist.createdParams()
	if len(created) != 4 {
		t.Fatalf("expected host, seated bot and two filled bot stints, got %d", len(created))
	}

	_, err = submitActor(t, actor, 100, 2, &value.FillBotsCommand{})
	requireCode(t, err, status_code.SeatOccupied)

	_, err = submitActor(t, actor, 300, 1, &value.FillBotsCommand{})
	requireCode(t, err, status_code.PermissionDenied)
}

func TestManagerReserveBotSeatRoutesSpectator(t *testing.T) {
	env := newTestEnv(t)
	manager := startManager(t, env, 2)
	created := createTable(t, manager, 100, 1)

	result, err := submitManager(t, manager, 300, created.TableId, 1, &value.ReserveBotCommand{BotUserId: botprofile.BotUserId(1)})
	requireNoError(t, err)
	if result.View.MySeat != 1 {
		t.Fatalf("spectator did not take the reserved seat: %+v", result.View)
	}
	current := viewManager(t, manager, 300, "")
	if current.TableId != created.TableId || current.MySeat != 1 {
		t.Fatalf("reserved spectator was not routed to the table: %+v", current)
	}

	_, err = submitManager(t, manager, 400, created.TableId, 1, &value.ReserveBotCommand{SeatIndex: 1})
	requireCode(t, err, status_code.ActionNotAllowed)

	seat := 2
	_, err = submitManager(t, manager, 400, created.TableId, 2, &value.JoinSeatCommand{SeatIndex: &seat})
	requireNoError(t, err)
}
