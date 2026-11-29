package table

import (
	"context"
	"testing"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

const (
	claimPongDealerHand = "5w1w2w3w6w7w8w1t2t3t6t7t8t"
	claimPongSeatHand   = "123w678w234t55w12t"
	claimTongHandA      = "1o1o2o2o3o3o4o4o5o5o6o6o7o"
	claimTongHandB      = "1o1o2o2o3o3o4o4o8o8o9o9o9o"
	claimSelfDrawHand   = "123w456w789w123t5t"
)

func claimSpecTiles(t *testing.T, spec string) []entity.Tile {
	t.Helper()
	tiles := make([]entity.Tile, 0, constant.HandSize)
	pending := make([]int, 0, constant.CopiesPerTile)
	for _, char := range spec {
		switch {
		case char >= '1' && char <= '9':
			pending = append(pending, int(char-'0'))
		case char == 'w' || char == 't' || char == 'o':
			suit := constant.SuitWan
			if char == 't' {
				suit = constant.SuitTiao
			} else if char == 'o' {
				suit = constant.SuitTong
			}
			if len(pending) == 0 {
				t.Fatalf("spec %q has suit without rank", spec)
			}
			for _, rank := range pending {
				tiles = append(tiles, claimTile(suit, rank))
			}
			pending = pending[:0]
		default:
			t.Fatalf("spec %q has invalid char %q", spec, char)
		}
	}
	if len(pending) != 0 {
		t.Fatalf("spec %q ends with rank without suit", spec)
	}
	entity.SortTiles(tiles)
	return tiles
}

func claimHands(t *testing.T, specs ...string) [constant.SeatCount][]entity.Tile {
	t.Helper()
	if len(specs) != constant.SeatCount {
		t.Fatalf("got %d hand specs, want %d", len(specs), constant.SeatCount)
	}
	hands := [constant.SeatCount][]entity.Tile{}
	for seat, spec := range specs {
		hands[seat] = claimSpecTiles(t, spec)
	}
	return hands
}

func claimRiggedWall(t *testing.T, hands [constant.SeatCount][]entity.Tile, dealerDraw entity.Tile, upcoming ...entity.Tile) *entity.Wall {
	t.Helper()
	pool := entity.NewWall().Tiles
	counts := make(map[entity.Tile]int, len(pool))
	for _, current := range pool {
		counts[current]++
	}
	positions := make([]entity.Tile, len(pool))
	placed := make([]bool, len(pool))
	place := func(index int, current entity.Tile) {
		if index < 0 || index >= len(positions) {
			t.Fatalf("wall index %d out of range", index)
		}
		if placed[index] {
			t.Fatalf("wall index %d placed twice", index)
		}
		if counts[current] == 0 {
			t.Fatalf("tile %v has no remaining copy", current)
		}
		counts[current]--
		positions[index] = current
		placed[index] = true
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		if len(hands[seat]) != constant.HandSize {
			t.Fatalf("seat %d has %d tiles, want %d", seat, len(hands[seat]), constant.HandSize)
		}
		for index, current := range hands[seat] {
			position := (index/4*constant.SeatCount+seat)*4 + index%4
			if index == constant.HandSize-1 {
				position = index*constant.SeatCount + seat
			}
			place(position, current)
		}
	}
	dealCount := constant.HandSize * constant.SeatCount
	place(dealCount, dealerDraw)
	for offset, current := range upcoming {
		place(dealCount+1+offset, current)
	}
	leftovers := make([]entity.Tile, 0, len(pool))
	for _, current := range pool {
		if counts[current] > 0 {
			leftovers = append(leftovers, current)
			counts[current]--
		}
	}
	next := 0
	for index := range positions {
		if placed[index] {
			continue
		}
		positions[index] = leftovers[next]
		next++
	}
	return &entity.Wall{Tiles: positions}
}

func claimTile(suit constant.Suit, rank int) entity.Tile {
	return entity.Tile{Suit: suit, Rank: constant.Rank(rank)}
}

func newSichuanClaimEnv(t *testing.T, wall *entity.Wall) *testEnv {
	t.Helper()
	env := newTestEnv(t)
	env.deps.Rules = rule.NewSichuan()
	env.deps.NewWall = func() (*entity.Wall, value.Error) {
		return wall, nil
	}
	return env
}

func startHumanClaimHand(t *testing.T, actor *Actor) *value.TableView {
	t.Helper()
	for _, userId := range []int64{101, 102, 103} {
		requireNoError(t, actor.handleJoinSeat(context.Background(), userId, nil, actor.deps.Now()))
	}
	startLegacyActorHand(t, actor)
	startActor(t, actor)
	handId := viewActor(t, actor, 100).Hand.HandId
	for _, userId := range []int64{100, 101, 102, 103} {
		_, err := submitActor(t, actor, userId, 2, &value.DingqueCommand{HandId: handId, Suit: constant.SuitTong})
		requireNoError(t, err)
	}
	view := viewActor(t, actor, 100)
	if view.Hand == nil || view.Hand.Phase != constant.HandPhasePlaying || view.Hand.ActingSeat != 0 {
		t.Fatalf("hand not ready for dealer: %+v", view.Hand)
	}
	return view
}

func startBotClaimHand(t *testing.T, actor *Actor) *value.TableView {
	t.Helper()
	startLegacyActorHand(t, actor)
	startActor(t, actor)
	handId := viewActor(t, actor, 100).Hand.HandId
	_, err := submitActor(t, actor, 100, 2, &value.DingqueCommand{HandId: handId, Suit: constant.SuitTong})
	requireNoError(t, err)
	var view *value.TableView
	waitUntil(t, 2*time.Second, "dealer turn", func() bool {
		view = viewActor(t, actor, 100)
		return view.Hand != nil && view.Hand.Phase == constant.HandPhasePlaying && view.Hand.ActingSeat == 0
	})
	return view
}

func findClaimOption(view *value.HandView, kind constant.ClaimKind, tile entity.Tile) bool {
	if view == nil || view.ClaimWindow == nil {
		return false
	}
	for _, option := range view.ClaimWindow.Options {
		if option.Kind == kind && option.Tile.Equal(tile) {
			return true
		}
	}
	return false
}

func findTurnOption(view *value.HandView, kind constant.ClaimKind, tile entity.Tile) bool {
	if view == nil {
		return false
	}
	for _, option := range view.TurnOptions {
		if option.Kind == kind && option.Tile.Equal(tile) {
			return true
		}
	}
	return false
}

func TestActorClaimWindowPongAndProjection(t *testing.T) {
	wall := claimRiggedWall(t, claimHands(t, claimPongDealerHand, claimPongSeatHand, claimTongHandA, claimTongHandB), claimTile(constant.SuitTiao, 9), claimTile(constant.SuitTiao, 9))
	env := newSichuanClaimEnv(t, wall)
	actor, _ := env.newActor(100, 0)
	dealerView := startHumanClaimHand(t, actor)
	handId := dealerView.Hand.HandId

	result, err := submitActor(t, actor, 100, 3, &value.DiscardCommand{
		HandId:  handId,
		Tile:    claimTile(constant.SuitWan, 5),
		ViewSeq: dealerView.Seq,
	})
	requireNoError(t, err)
	if result.View.Hand == nil || result.View.Hand.Phase != constant.HandPhaseClaiming {
		t.Fatalf("discard did not open claim window: %+v", result.View.Hand)
	}
	window := result.View.Hand.ClaimWindow
	if window == nil || window.FromSeat != 0 || !window.Tile.Equal(claimTile(constant.SuitWan, 5)) {
		t.Fatalf("unexpected claim window: %+v", window)
	}
	if len(window.Options) != 0 {
		t.Fatalf("discarder should see no options: %+v", window.Options)
	}

	seatView := viewActor(t, actor, 101)
	if seatView.Hand.ClaimWindow == nil || seatView.Hand.ClaimWindow.WindowId != window.WindowId {
		t.Fatalf("claimant window mismatch: %+v", seatView.Hand.ClaimWindow)
	}
	if !findClaimOption(seatView.Hand, constant.ClaimKindPong, claimTile(constant.SuitWan, 5)) {
		t.Fatalf("pong option missing: %+v", seatView.Hand.ClaimWindow.Options)
	}
	if seatView.Hand.ClaimWindow.Responded {
		t.Fatal("claimant should be unanswered")
	}

	_, err = submitActor(t, actor, 101, 3, &value.ClaimCommand{
		HandId:    handId,
		ClaimKind: constant.ClaimKindPong,
		Tile:      claimTile(constant.SuitWan, 5),
		ViewSeq:   seatView.Seq,
		WindowId:  window.WindowId + "-stale",
	})
	requireCode(t, err, status_code.StaleClaimWindow)

	claim, err := submitActor(t, actor, 101, 4, &value.ClaimCommand{
		HandId:    handId,
		ClaimKind: constant.ClaimKindPong,
		Tile:      claimTile(constant.SuitWan, 5),
		ViewSeq:   seatView.Seq,
		WindowId:  window.WindowId,
	})
	requireNoError(t, err)
	if claim.View.Hand == nil || claim.View.Hand.Phase != constant.HandPhasePlaying || claim.View.Hand.ActingSeat != 1 {
		t.Fatalf("pong did not start claimant turn: %+v", claim.View.Hand)
	}
	if claim.View.Hand.ClaimWindow != nil || claim.View.Hand.LastDiscard != nil {
		t.Fatalf("pong did not clear window/discard: window=%+v discard=%+v", claim.View.Hand.ClaimWindow, claim.View.Hand.LastDiscard)
	}
	if len(claim.View.Hand.MyTiles) != 11 {
		t.Fatalf("claimant tiles = %d, want 11", len(claim.View.Hand.MyTiles))
	}
	claimant := claim.View.Hand.Players[1]
	if len(claimant.Melds) != 1 || claimant.Melds[0].Kind != constant.MeldKindPong || len(claimant.Melds[0].Tiles) != 3 {
		t.Fatalf("unexpected claimant melds: %+v", claimant.Melds)
	}
	if claimant.TileCount != 11 || claimant.IsWon || len(claimant.RevealedTiles) != 0 {
		t.Fatalf("unexpected claimant projection: %+v", claimant)
	}
	if len(claim.View.Hand.Discards[0]) != 0 {
		t.Fatalf("claimed discard still in river: %+v", claim.View.Hand.Discards[0])
	}

	hostView := viewActor(t, actor, 100)
	if hostView.Hand.ClaimWindow != nil || hostView.Hand.ActingSeat != 1 {
		t.Fatalf("host view not advanced: window=%+v acting=%d", hostView.Hand.ClaimWindow, hostView.Hand.ActingSeat)
	}
	if len(hostView.Hand.Players[1].Melds) != 1 {
		t.Fatalf("host cannot see meld: %+v", hostView.Hand.Players[1])
	}
}

func TestActorSelfDrawClaimAndProjection(t *testing.T) {
	wall := claimRiggedWall(t, claimHands(t, claimSelfDrawHand, claimPongSeatHand, claimTongHandA, claimTongHandB), claimTile(constant.SuitTiao, 5), claimTile(constant.SuitTiao, 4))
	env := newSichuanClaimEnv(t, wall)
	actor, _ := env.newActor(100, 0)
	dealerView := startHumanClaimHand(t, actor)
	handId := dealerView.Hand.HandId

	if !findTurnOption(dealerView.Hand, constant.ClaimKindHu, claimTile(constant.SuitTiao, 5)) {
		t.Fatalf("self draw option missing: %+v", dealerView.Hand.TurnOptions)
	}
	otherView := viewActor(t, actor, 101)
	if len(otherView.Hand.TurnOptions) != 0 {
		t.Fatalf("non acting viewer sees turn options: %+v", otherView.Hand.TurnOptions)
	}

	claim, err := submitActor(t, actor, 100, 3, &value.ClaimCommand{
		HandId:    handId,
		ClaimKind: constant.ClaimKindHu,
		Tile:      claimTile(constant.SuitTiao, 5),
		ViewSeq:   dealerView.Seq,
	})
	requireNoError(t, err)
	if claim.View.Hand == nil || claim.View.Hand.Phase != constant.HandPhasePlaying || claim.View.Hand.ActingSeat != 1 {
		t.Fatalf("self draw did not advance turn: %+v", claim.View.Hand)
	}
	if len(claim.View.Hand.Wins) != 1 || !claim.View.Hand.Wins[0].SelfDraw {
		t.Fatalf("self draw win missing: %+v", claim.View.Hand.Wins)
	}
	if len(claim.View.Hand.TurnOptions) != 0 {
		t.Fatalf("winner still sees turn options: %+v", claim.View.Hand.TurnOptions)
	}
	if len(claim.View.Hand.Scoreboard) != constant.SeatCount {
		t.Fatalf("scoreboard size = %d", len(claim.View.Hand.Scoreboard))
	}
	for seat, score := range claim.View.Hand.Scoreboard {
		if score.Delta != 0 {
			t.Fatalf("scoreboard[%d] exposes ongoing win points: %d", seat, score.Delta)
		}
	}
	winner := claim.View.Hand.Players[0]
	if !winner.IsWon || len(winner.RevealedTiles) != 0 || len(claim.View.Hand.MyTiles) != constant.HandSize+1 ||
		claim.View.Hand.Wins[0].Multiplier != 4 {
		t.Fatalf("incorrectly projected winner: player=%+v private hand=%v", winner, claim.View.Hand.MyTiles)
	}
	if len(claim.View.Hand.Players[1].RevealedTiles) != 0 {
		t.Fatalf("loser hand revealed: %+v", claim.View.Hand.Players[1])
	}

	otherAfter := viewActor(t, actor, 101)
	if len(otherAfter.Hand.Players[0].RevealedTiles) != 0 || !otherAfter.Hand.Players[0].IsWon ||
		otherAfter.Hand.Wins[0].Tile != claimTile(constant.SuitTiao, 5) || otherAfter.Hand.Wins[0].Multiplier != 0 {
		t.Fatalf("incorrectly projected opponent winner: player=%+v wins=%+v", otherAfter.Hand.Players[0], otherAfter.Hand.Wins)
	}
	if otherAfter.Hand.ActingSeat != 1 {
		t.Fatalf("acting seat = %d, want 1", otherAfter.Hand.ActingSeat)
	}
}

func TestActorClaimTimeout(t *testing.T) {
	wall := claimRiggedWall(t, claimHands(t, claimPongDealerHand, claimPongSeatHand, claimTongHandA, claimTongHandB), claimTile(constant.SuitTiao, 9), claimTile(constant.SuitTiao, 9))
	env := newSichuanClaimEnv(t, wall)
	actor, _ := env.newActor(100, 0)
	dealerView := startHumanClaimHand(t, actor)
	handId := dealerView.Hand.HandId

	_, err := submitActor(t, actor, 100, 3, &value.DiscardCommand{
		HandId:  handId,
		Tile:    claimTile(constant.SuitWan, 5),
		ViewSeq: dealerView.Seq,
	})
	requireNoError(t, err)
	env.clock.Add(constant.ClaimTimeoutSeconds)

	var view *value.TableView
	waitUntil(t, 2*time.Second, "claim timeout", func() bool {
		view = viewActor(t, actor, 100)
		return view.Hand != nil && view.Hand.Phase == constant.HandPhasePlaying &&
			view.Hand.ClaimWindow == nil && view.Hand.ActingSeat == 1
	})
	if view.Hand.LastDiscard == nil || !view.Hand.LastDiscard.Tile.Equal(claimTile(constant.SuitWan, 5)) {
		t.Fatalf("last discard not preserved after timeout: %+v", view.Hand.LastDiscard)
	}
	if view.Hand.Players[1].TileCount != constant.HandSize+1 {
		t.Fatalf("next seat tile count = %d, want %d", view.Hand.Players[1].TileCount, constant.HandSize+1)
	}
}

func TestActorBotAutoPassesClaimWindow(t *testing.T) {
	wall := claimRiggedWall(t, claimHands(t, claimPongDealerHand, claimPongSeatHand, claimTongHandA, claimTongHandB), claimTile(constant.SuitTiao, 9), claimTile(constant.SuitTiao, 9))
	env := newSichuanClaimEnv(t, wall)
	env.deps.BotDelay = func() time.Duration { return 500 * time.Millisecond }
	actor, _ := env.newActor(100, 3)
	dealerView := startBotClaimHand(t, actor)
	handId := dealerView.Hand.HandId

	result, err := submitActor(t, actor, 100, 3, &value.DiscardCommand{
		HandId:  handId,
		Tile:    claimTile(constant.SuitWan, 5),
		ViewSeq: dealerView.Seq,
	})
	requireNoError(t, err)
	if result.View.Hand == nil || result.View.Hand.Phase != constant.HandPhaseClaiming || result.View.Hand.ClaimWindow == nil {
		t.Fatalf("bot window was not shown before auto-pass: %+v", result.View.Hand)
	}
	var view *value.TableView
	waitUntil(t, 2*time.Second, "delayed bot pass", func() bool {
		view = viewActor(t, actor, 100)
		return view.Hand.Phase == constant.HandPhasePlaying && view.Hand.ActingSeat == 1 && view.Hand.ClaimWindow == nil
	})
	if view.Hand.LastDiscard == nil || !view.Hand.LastDiscard.Tile.Equal(claimTile(constant.SuitWan, 5)) {
		t.Fatalf("bot pass did not preserve discard: %+v", view.Hand.LastDiscard)
	}
	bot := view.Hand.Players[1]
	if !bot.IsBot || bot.TileCount != constant.HandSize+1 || len(bot.Melds) != 0 {
		t.Fatalf("bot claimed or missed draw: %+v", bot)
	}
}
