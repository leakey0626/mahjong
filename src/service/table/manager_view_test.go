package table

import (
	"context"
	"testing"
	"time"

	"mahjong/src/domain/value"
)

func TestManagerViewSnapshotAndFinalView(t *testing.T) {
	env := newTestEnv(t)
	manager := startManager(t, env, 2)
	created := createTable(t, manager, 100, 3)
	tableId := created.TableId

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	incremental, err := manager.View(ctx, value.ViewQueryParam{UserId: 100, TableId: tableId})
	requireNoError(t, err)
	if len(incremental.Events) == 0 {
		t.Fatalf("expected incremental events from seq 0")
	}

	snapshot, err := manager.View(ctx, value.ViewQueryParam{UserId: 100, TableId: tableId, Snapshot: true})
	requireNoError(t, err)
	if len(snapshot.Events) != 0 {
		t.Fatalf("snapshot must not replay events, got %d", len(snapshot.Events))
	}
	if snapshot.Seq != incremental.Seq {
		t.Fatalf("snapshot seq %d != incremental seq %d", snapshot.Seq, incremental.Seq)
	}

	_, err = submitManager(t, manager, 100, tableId, 1, &value.EndTableCommand{})
	requireNoError(t, err)

	final, err := manager.View(ctx, value.ViewQueryParam{UserId: 100, TableId: tableId})
	requireNoError(t, err)
	if !final.TableEnded || final.MySeat != 0 {
		t.Fatalf("unexpected final view %+v", final)
	}
	if len(final.Events) == 0 {
		t.Fatalf("final view must deliver the events the viewer has not seen")
	}

	repeated, err := manager.View(ctx, value.ViewQueryParam{UserId: 100, TableId: tableId, SinceSeq: final.Seq})
	requireNoError(t, err)
	if len(repeated.Events) != 0 {
		t.Fatalf("repeated final view must not replay events, got %d", len(repeated.Events))
	}

	lobby, err := manager.View(ctx, value.ViewQueryParam{UserId: 100})
	requireNoError(t, err)
	if lobby.TableId != "" || lobby.TableEnded {
		t.Fatalf("userId-only view must return the lobby, got %+v", lobby)
	}
}
