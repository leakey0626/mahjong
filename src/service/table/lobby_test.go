package table

import (
	"context"
	"slices"
	"testing"

	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	"mahjong/src/manager/dal/txn"
)

func TestManagerListIncludesOccupiedSeatProfiles(t *testing.T) {
	env := newTestEnv(t)
	loadUsers := env.deps.LoadUsers
	var batches [][]int64
	env.deps.LoadUsers = func(ctx context.Context, ids []int64) (map[int64]*entity.User, value.Error) {
		batches = append(batches, slices.Clone(ids))
		return loadUsers(ctx, ids)
	}
	manager := startManager(t, env, 2)
	open := createTable(t, manager, 100, 1)
	full := createTable(t, manager, 200, 3)
	seat := 3
	_, err := submitManager(t, manager, 300, open.TableId, 1, &value.JoinSeatCommand{SeatIndex: &seat})
	requireNoError(t, err)
	batches = nil

	ctx := context.Background()
	tables, err := manager.List(ctx, 400)
	requireNoError(t, err)
	if len(tables) != 2 || tables[0].TableId != open.TableId || tables[1].TableId != full.TableId ||
		!tables[0].Joinable || tables[1].Joinable || len(tables[0].Players) != 3 || len(tables[1].Players) != 4 {
		t.Fatalf("unexpected lobby tables: %+v", tables)
	}
	if len(batches) != 1 {
		t.Fatalf("expected one profile lookup, got %v", batches)
	}
	slices.Sort(batches[0])
	if !slices.Equal(batches[0], []int64{100, 200, 300}) {
		t.Fatalf("unexpected profile lookup IDs: %v", batches[0])
	}

	bot := open.Seats[1]
	want := []value.TablePlayerSummary{
		{SeatIndex: 0, UserId: 100, Nickname: "user-100", Avatar: "avatar-100"},
		{SeatIndex: 1, UserId: bot.UserId, Nickname: bot.Nickname, Avatar: bot.Avatar, IsBot: true},
		{SeatIndex: 3, UserId: 300, Nickname: "user-300", Avatar: "avatar-300"},
	}
	if !slices.Equal(tables[0].Players, want) || bot.Nickname == "" || bot.Avatar == "" {
		t.Fatalf("unexpected lobby profiles: %+v", tables[0].Players)
	}

	tables[0].Players[0].UserId = 0
	next, err := manager.List(ctx, 400)
	requireNoError(t, err)
	if !slices.Equal(next[0].Players, want) {
		t.Fatalf("a returned list changed the room snapshot: %+v", next[0].Players)
	}
}

func TestManagerListOmitsClosingTables(t *testing.T) {
	env := newTestEnv(t)
	env.deps.CloseTable = func(context.Context, txn.TableCloseParam) value.Error {
		return status_code.InternalError.ToError("close is still being persisted")
	}
	manager := startManager(t, env, 2)
	created := createTable(t, manager, 100, 0)
	closing, err := submitManager(t, manager, 100, created.TableId, 1, &value.EndTableCommand{})
	requireNoError(t, err)
	if !closing.View.TableClosing || closing.View.TableEnded {
		t.Fatalf("expected table awaiting closure: %+v", closing.View)
	}
	tables, err := manager.List(context.Background(), 200)
	requireNoError(t, err)
	if len(tables) != 0 {
		t.Fatalf("closing table still listed: %+v", tables)
	}
}
