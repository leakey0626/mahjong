package table

import (
	"slices"
	"testing"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

func TestAvatarInteractionGiftCooldownAndExpiry(t *testing.T) {
	env := newTestEnv(t)
	env.deps.NowTime = func() time.Time { return time.Unix(env.clock.Load(), 250*int64(time.Millisecond)) }
	manager := startManager(t, env, 0)
	created := createTable(t, manager, 100, 0)
	_, err := submitManager(t, manager, 200, created.TableId, 1, &value.JoinSeatCommand{})
	requireNoError(t, err)
	_, err = submitManager(t, manager, 300, created.TableId, 1, &value.JoinSeatCommand{})
	requireNoError(t, err)

	egg := &value.AvatarInteractionCommand{InteractionKind: "egg", TargetUserId: 200}
	_, err = submitManager(t, manager, 400, created.TableId, 1, egg)
	requireCode(t, err, status_code.SeatNotFound)
	initial := viewManager(t, manager, 100, created.TableId)
	sent, err := submitManager(t, manager, 100, created.TableId, 1, egg)
	requireNoError(t, err)
	if sent.View.AvatarGiftCooldownMS != 5000 || eventCount(sent.View.Events, constant.EventKindAvatarInteraction) != 1 {
		t.Fatalf("unexpected gift response: %+v", sent.View)
	}
	spectator := viewManager(t, manager, 400, created.TableId)
	if spectator.AvatarGiftCooldownMS != 0 {
		t.Fatalf("spectator inherited the sender cooldown: %+v", spectator)
	}
	var broadcast *value.AvatarInteractionEvent
	for _, event := range spectator.Events {
		if event.Seq > initial.Seq && event.Kind == constant.EventKindAvatarInteraction {
			broadcast, _ = event.Payload.(*value.AvatarInteractionEvent)
		}
	}
	if broadcast == nil || broadcast.SourceUserId != 100 || broadcast.TargetUserId != 200 || broadcast.OccurredAtMS != 1000250 || broadcast.TargetNickname != "user-200" {
		t.Fatalf("unexpected spectator broadcast: %+v", broadcast)
	}

	_, err = submitManager(t, manager, 100, created.TableId, 1, egg)
	requireNoError(t, err)
	if view := viewManager(t, manager, 400, created.TableId); eventCount(view.Events, constant.EventKindAvatarInteraction) != 1 {
		t.Fatalf("replaying a gift emitted more events: %+v", view.Events)
	}

	env.clock.Add(4)
	flower := &value.AvatarInteractionCommand{InteractionKind: "flower", TargetUserId: 300}
	blocked, err := submitManager(t, manager, 100, created.TableId, 2, flower)
	requireCode(t, err, status_code.TooManyRequests)
	if blocked.View.AvatarGiftCooldownMS != 1000 || eventCount(viewManager(t, manager, 200, created.TableId).Events, constant.EventKindAvatarInteraction) != 0 {
		t.Fatalf("expired gift was replayed or shared cooldown was lost: %+v", blocked.View)
	}
	env.clock.Add(1)
	_, err = submitManager(t, manager, 100, created.TableId, 3, flower)
	requireNoError(t, err)
}

func TestAvatarQuickReplyDoesNotAdvanceHandState(t *testing.T) {
	env := newTestEnv(t)
	actor, boot := env.newActor(100, 0)
	stateSeq := actor.stateSeq
	for kind, lines := range quickReplies {
		payload := &value.AvatarInteractionCommand{InteractionKind: kind}
		requireNoError(t, actor.handleAvatarInteraction(100, payload))
		view := actor.avatarEventsSince(boot.Seq)
		last := view[len(view)-1].Payload.(*value.AvatarInteractionEvent)
		if last.SourceUserId != 100 || last.TargetUserId != 100 || !slices.Contains(lines, last.Text) {
			t.Fatalf("unexpected reply for %s: %+v", kind, last)
		}
	}
	if actor.stateSeq != stateSeq || actor.bus.Seq() != boot.Seq+9 {
		t.Fatalf("avatar replies must advance only the event cursor, got state=%d, events=%d", actor.stateSeq, actor.bus.Seq())
	}
	requireCode(t, actor.handleAvatarInteraction(100, &value.AvatarInteractionCommand{InteractionKind: "greet", TargetUserId: 100}), status_code.ParamInvalid)
	actor.table.Seats[0].PendingLeave = true
	requireCode(t, actor.handleAvatarInteraction(100, &value.AvatarInteractionCommand{InteractionKind: "greet"}), status_code.ActionNotAllowed)
}

func eventCount(events []value.Event, kind constant.EventKind) int {
	count := 0
	for _, event := range events {
		if event.Kind == kind {
			count++
		}
	}
	return count
}
