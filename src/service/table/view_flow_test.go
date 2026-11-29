package table

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

func TestManagerViewForwardsSpectatorPerspective(t *testing.T) {
	manager := startManager(t, newTestEnv(t), 2)
	created := createTable(t, manager, 100, 3)
	botSeat := 2
	ctx := context.Background()
	watcher, err := manager.View(ctx, value.ViewQueryParam{
		UserId: 200, TableId: created.TableId, SpectatorSeat: &botSeat,
	})
	requireNoError(t, err)
	if watcher.MySeat != -1 || watcher.SpectatorSeat == nil || *watcher.SpectatorSeat != botSeat {
		t.Fatalf("watcher view did not select the bot seat: %+v", watcher)
	}
	player, err := manager.View(ctx, value.ViewQueryParam{
		UserId: 100, TableId: created.TableId, SpectatorSeat: &botSeat,
	})
	requireNoError(t, err)
	if player.MySeat != 0 || player.SpectatorSeat != nil {
		t.Fatalf("seated player must retain their own perspective: %+v", player)
	}
	_, err = submitManager(t, manager, 200, created.TableId, 1, &value.StartHandCommand{})
	requireCode(t, err, status_code.SeatNotFound)
	_, err = submitManager(t, manager, 100, created.TableId, 1, &value.RemoveBotCommand{SeatIndex: botSeat})
	requireNoError(t, err)
	watcher, err = manager.View(ctx, value.ViewQueryParam{
		UserId: 200, TableId: created.TableId, SpectatorSeat: &botSeat,
	})
	requireNoError(t, err)
	if watcher.SpectatorSeat == nil || *watcher.SpectatorSeat == botSeat || watcher.Seats[*watcher.SpectatorSeat].UserId == 0 {
		t.Fatalf("spectator must move to an occupied seat when their selected seat empties: %+v", watcher)
	}
	_, err = submitManager(t, manager, 100, created.TableId, 2, &value.LeaveSeatCommand{})
	requireNoError(t, err)
	watcher, err = manager.View(ctx, value.ViewQueryParam{
		UserId: 200, TableId: created.TableId, SpectatorSeat: &botSeat,
	})
	requireNoError(t, err)
	if !watcher.TableEnded || watcher.MySeat != -1 || watcher.SpectatorSeat != nil || watcher.Hand != nil {
		t.Fatalf("spectator must receive the closed room status after the last player leaves: %+v", watcher)
	}
}

func TestManagerLoadsProfilesOutsideActor(t *testing.T) {
	env := newTestEnv(t)
	load := env.deps.LoadUsers
	var blockNext atomic.Bool
	entered := make(chan struct{})
	release := make(chan struct{})
	env.deps.LoadUsers = func(ctx context.Context, ids []int64) (map[int64]*entity.User, value.Error) {
		if blockNext.CompareAndSwap(true, false) {
			close(entered)
			<-release
		}
		return load(ctx, ids)
	}
	manager := startManager(t, env, 2)
	created := createTable(t, manager, 100, 0)
	blockNext.Store(true)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_, _ = manager.View(context.Background(), value.ViewQueryParam{UserId: 100, TableId: created.TableId})
	}()
	defer func() {
		close(release)
		<-finished
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("profile query failed to start")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	result, err := manager.Submit(ctx, value.Command{
		UserId: 100, TableId: created.TableId, Seq: 1, Payload: &value.StartHandCommand{},
	})
	requireNoError(t, err)
	if !result.View.Seats[0].Ready {
		t.Fatal("prepare command was blocked by the profile query")
	}
}
