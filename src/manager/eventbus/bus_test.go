package eventbus_test

import (
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/value"
	"mahjong/src/manager/eventbus"
)

func TestBusPublishAssignsMonotonicSeq(t *testing.T) {
	bus := eventbus.New("table-1", 0)
	if got := bus.Seq(); got != 0 {
		t.Fatalf("initial seq = %d, want 0", got)
	}

	first := bus.Publish(constant.EventKindTableCreated, &value.TableCreatedEvent{HostSeat: 0, HostUserId: 7}, 100)
	second := bus.Publish(constant.EventKindPlayerSeated, &value.PlayerSeatedEvent{SeatIndex: 1, UserId: 8}, 101)

	if first.Seq != 1 || second.Seq != 2 {
		t.Fatalf("event seq = %d/%d, want 1/2", first.Seq, second.Seq)
	}
	if bus.Seq() != 2 {
		t.Fatalf("bus seq = %d, want 2", bus.Seq())
	}
	if first.TableId != "table-1" || first.Kind != constant.EventKindTableCreated || first.At != 100 {
		t.Fatalf("unexpected first event: %+v", first)
	}
	if _, ok := first.Payload.(*value.TableCreatedEvent); !ok {
		t.Fatalf("first payload type = %T", first.Payload)
	}
	if _, ok := second.Payload.(*value.PlayerSeatedEvent); !ok {
		t.Fatalf("second payload type = %T", second.Payload)
	}
}

func TestBusSinceFiltersBySeq(t *testing.T) {
	bus := eventbus.New("table-1", 10)
	bus.Publish(constant.EventKindTableCreated, &value.TableCreatedEvent{}, 1)
	bus.Publish(constant.EventKindPlayerSeated, &value.PlayerSeatedEvent{SeatIndex: 1}, 2)
	bus.Publish(constant.EventKindPlayerSeated, &value.PlayerSeatedEvent{SeatIndex: 2}, 3)

	if got := len(bus.Since(0)); got != 3 {
		t.Fatalf("since 0 = %d events, want 3", got)
	}
	if got := bus.Since(-5); len(got) != 3 {
		t.Fatalf("since -5 = %d events, want 3", len(got))
	}
	afterFirst := bus.Since(1)
	if len(afterFirst) != 2 || afterFirst[0].Seq != 2 || afterFirst[1].Seq != 3 {
		t.Fatalf("since 1 = %+v", afterFirst)
	}
	if got := bus.Since(3); len(got) != 0 {
		t.Fatalf("since 3 = %d events, want 0", len(got))
	}

	afterFirst[0].Seq = 999
	if bus.Since(1)[0].Seq != 2 {
		t.Fatal("since result should be a copy")
	}
}

func TestBusEvictsOldestAtCapacity(t *testing.T) {
	bus := eventbus.New("table-1", 2)
	bus.Publish(constant.EventKindTableCreated, &value.TableCreatedEvent{}, 1)
	bus.Publish(constant.EventKindPlayerSeated, &value.PlayerSeatedEvent{SeatIndex: 1}, 2)
	bus.Publish(constant.EventKindPlayerSeated, &value.PlayerSeatedEvent{SeatIndex: 2}, 3)
	bus.Publish(constant.EventKindPlayerLeft, &value.PlayerLeftEvent{SeatIndex: 1}, 4)

	if got := bus.Seq(); got != 4 {
		t.Fatalf("seq after eviction = %d, want 4", got)
	}
	events := bus.Since(0)
	if len(events) != 2 {
		t.Fatalf("retained events = %d, want 2", len(events))
	}
	if events[0].Seq != 3 || events[1].Seq != 4 {
		t.Fatalf("retained seq = %d/%d, want 3/4", events[0].Seq, events[1].Seq)
	}
}
