package table

import (
	"context"
	"testing"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

func TestManagerRoutesClosesAndTombstones(t *testing.T) {
	env := newTestEnv(t)
	manager := startManager(t, env, 2)

	firstView := createTable(t, manager, 100, 3)
	if firstView.TableId == "" {
		t.Fatalf("expected table id")
	}
	if firstView.MySeat != 0 || firstView.NextCommandSeq != 1 {
		t.Fatalf("unexpected host view %+v", firstView)
	}
	if firstView.Seq != 5 || len(firstView.Seats) != constant.SeatCount {
		t.Fatalf("expected four seated seats and seq 5, got %+v", firstView)
	}

	secondView := createTable(t, manager, 200, 3)
	if secondView.TableId == "" || secondView.TableId == firstView.TableId {
		t.Fatalf("expected distinct second table, got %q", secondView.TableId)
	}

	createCtx, createCancel := context.WithTimeout(context.Background(), 2*time.Second)
	_, createErr := manager.Create(createCtx, 300, value.CreateTableOptions{BotCount: 0})
	createCancel()
	requireCode(t, createErr, status_code.TooManyRequests)

	_, err := submitManager(t, manager, 200, firstView.TableId, 1, &value.LeaveSeatCommand{})
	requireCode(t, err, status_code.SeatNotFound)
	_, err = submitManager(t, manager, 100, secondView.TableId, 1, &value.LeaveSeatCommand{})
	requireCode(t, err, status_code.SeatNotFound)
	_, err = submitManager(t, manager, 200, firstView.TableId, 2, &value.JoinSeatCommand{})
	requireCode(t, err, status_code.AlreadyExists)

	observerView := viewManager(t, manager, 200, firstView.TableId)
	if observerView.MySeat != -1 || observerView.TableId != firstView.TableId || observerView.TableEnded {
		t.Fatalf("unexpected observer view %+v", observerView)
	}

	listCtx, listCancel := context.WithTimeout(context.Background(), 2*time.Second)
	tables, listErr := manager.List(listCtx, 100)
	listCancel()
	requireNoError(t, listErr)
	if len(tables) != 2 {
		t.Fatalf("expected 2 tables, got %d", len(tables))
	}

	endResult, err := submitManager(t, manager, 100, firstView.TableId, 1, &value.EndTableCommand{})
	requireNoError(t, err)
	if !endResult.Accepted || endResult.View == nil || !endResult.View.TableEnded {
		t.Fatalf("expected ended table response, got %+v", endResult)
	}

	ended := env.persist.endedParams()
	if len(ended) != 1 || len(ended[0].StintIds) != 1 {
		t.Fatalf("expected one table close with one stint, got %+v", ended)
	}
	created := env.persist.createdParams()
	if len(created) != 2 {
		t.Fatalf("expected two host stints, got %d", len(created))
	}
	if ended[0].StintIds[0] != created[0].Stint.Id {
		t.Fatalf("unexpected closed stint %+v", ended[0].StintIds[0])
	}

	final := viewManager(t, manager, 100, firstView.TableId)
	if !final.TableEnded || final.TableId != firstView.TableId || final.MySeat != 0 {
		t.Fatalf("unexpected final view %+v", final)
	}

	tombstone := viewManager(t, manager, 200, firstView.TableId)
	if !tombstone.TableEnded || tombstone.TableId != firstView.TableId || tombstone.MySeat != -1 {
		t.Fatalf("unexpected tombstone view %+v", tombstone)
	}

	lobby := viewManager(t, manager, 100, "")
	if lobby.TableId != "" || lobby.TableEnded || lobby.NextCommandSeq != 1 || lobby.MySeat != -1 {
		t.Fatalf("unexpected lobby view %+v", lobby)
	}

	_, err = submitManager(t, manager, 100, firstView.TableId, 2, &value.LeaveSeatCommand{})
	requireCode(t, err, status_code.TableNotFound)

	listCtx, listCancel = context.WithTimeout(context.Background(), 2*time.Second)
	tables, listErr = manager.List(listCtx, 100)
	listCancel()
	requireNoError(t, listErr)
	if len(tables) != 1 || tables[0].TableId != secondView.TableId {
		t.Fatalf("expected only second table, got %+v", tables)
	}
}

func TestManagerBotHandAndPendingLeaveClosesTable(t *testing.T) {
	env := newTestEnv(t)
	rolls := [][2]int{{6, 6}, {1, 2}, {2, 2}, {2, 3}, {3, 3}}
	env.deps.RollDice = func() ([2]int, value.Error) {
		dice := rolls[0]
		rolls = rolls[1:]
		return dice, nil
	}
	manager := startManager(t, env, 4)

	created := createTable(t, manager, 100, 3)
	tableId := created.TableId

	manager.mu.Lock()
	currentRoom := manager.rooms[tableId]
	manager.mu.Unlock()
	if currentRoom == nil {
		t.Fatalf("expected registered room")
	}
	actor := currentRoom.actor

	ready, err := submitManager(t, manager, 100, tableId, 1, &value.StartHandCommand{})
	requireNoError(t, err)
	if !ready.Accepted || ready.View.Hand != nil || ready.View.PreHand.RollingSeat != 0 {
		t.Fatalf("expected first dealer roll after host becomes ready, got %+v", ready)
	}
	preHandId := ready.HandId
	_, err = submitManager(t, manager, 100, tableId, 2, &value.RollDiceCommand{HandId: preHandId, ViewSeq: ready.View.Seq})
	requireNoError(t, err)

	var current *value.TableView
	waitUntil(t, 2*time.Second, "bots finish electing dealer", func() bool {
		current = viewManager(t, manager, 100, tableId)
		return current.PreHand.Stage == constant.PreHandRollExchange && current.PreHand.RollingSeat == 0
	})
	dealt, err := submitManager(t, manager, 100, tableId, 3, &value.RollDiceCommand{HandId: preHandId, ViewSeq: current.Seq})
	requireNoError(t, err)
	if dealt.View.Hand.Phase != constant.HandPhaseExchange || dealt.View.Hand.WallRemaining != constant.WallSize-constant.HandSize*constant.SeatCount-1 {
		t.Fatalf("expected physical deal in exchange phase, got %+v", dealt.View.Hand)
	}
	swapped, err := submitManager(t, manager, 100, tableId, 4, &value.ExchangeCommand{
		HandId: preHandId, ViewSeq: dealt.View.Seq, Tiles: exchangeTilesForTest(t, dealt.View.Hand.MyTiles),
	})
	requireNoError(t, err)
	if swapped.View.Hand.Phase != constant.HandPhaseDingque {
		t.Fatalf("expected dingque phase, got %d", swapped.View.Hand.Phase)
	}

	dingqueResult, err := submitManager(t, manager, 100, tableId, 5, &value.DingqueCommand{
		HandId: preHandId,
		Suit:   constant.SuitWan,
	})
	requireNoError(t, err)
	if !dingqueResult.Accepted {
		t.Fatalf("expected dingque accepted")
	}

	leaveResult, err := submitManager(t, manager, 100, tableId, 6, &value.LeaveSeatCommand{})
	requireNoError(t, err)
	if !leaveResult.Accepted || leaveResult.View == nil || leaveResult.View.Hand == nil {
		t.Fatalf("unexpected leave result %+v", leaveResult)
	}
	if !leaveResult.View.Seats[0].PendingLeave {
		t.Fatalf("expected pending leave for host, got %+v", leaveResult.View.Seats[0])
	}

	env.clock.Add(5)

	waitUntil(t, 10*time.Second, "table closure after pending leave", func() bool {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		tables, listErr := manager.List(ctx, 100)
		return listErr == nil && len(tables) == 0
	})

	select {
	case <-actor.done:
	case <-time.After(5 * time.Second):
		t.Fatalf("actor did not stop after table closure")
	}

	currentHand := actor.table.Hand
	if currentHand == nil {
		t.Fatalf("expected finished hand")
	}
	if currentHand.Phase != constant.HandPhaseEnded {
		t.Fatalf("expected ended hand, got phase %d", currentHand.Phase)
	}
	if currentHand.EndReason != constant.HandEndReasonWallEmpty {
		t.Fatalf("expected wall empty reason, got %d", currentHand.EndReason)
	}
	if remaining := currentHand.Wall.Remaining(); remaining != 0 {
		t.Fatalf("expected empty wall, got %d", remaining)
	}
	expectedDiscards := constant.WallSize - constant.HandSize*constant.SeatCount
	if currentHand.DiscardCount() != expectedDiscards {
		t.Fatalf("expected %d discards, got %d", expectedDiscards, currentHand.DiscardCount())
	}
	if currentHand.TileCount() != constant.HandSize*constant.SeatCount {
		t.Fatalf("expected %d hand tiles, got %d", constant.HandSize*constant.SeatCount, currentHand.TileCount())
	}
	if total := currentHand.TileCount() + currentHand.DiscardCount() + currentHand.Wall.Remaining(); total != constant.WallSize {
		t.Fatalf("tile conservation broken: %d", total)
	}
	if actor.table.Status != constant.TableStatusWaiting {
		t.Fatalf("expected waiting table status, got %d", actor.table.Status)
	}
	if actor.table.Seats[0].Occupied() {
		t.Fatalf("expected host seat released")
	}
	settlement := actor.settle.LastSettlement(currentHand.Id)
	if settlement == nil || settlement.HandId != currentHand.Id || settlement.Reason != constant.HandEndReasonWallEmpty {
		t.Fatalf("unexpected settlement %+v", settlement)
	}

	hostStints := env.persist.createdParams()
	if len(hostStints) != 1 {
		t.Fatalf("expected one host stint, got %d", len(hostStints))
	}
	if settled := env.persist.settledParams(); len(settled) != 0 {
		t.Fatalf("stub rules must not persist settlements, got %+v", settled)
	}
	ended := env.persist.endedParams()
	if len(ended) != 1 || len(ended[0].StintIds) != 1 || ended[0].StintIds[0] != hostStints[0].Stint.Id {
		t.Fatalf("unexpected table close %+v", ended)
	}
}
