package hand_test

import (
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

func TestDingquePhaseStartsPlaying(t *testing.T) {
	f := newFixture(t, 4)
	f.startHand(t, "hand-1", testNow)
	for seat := 0; seat < constant.SeatCount; seat++ {
		if err := f.actions.Dingque(f.table, seat, constant.SuitTiao, false, testNow, f.rec); err != nil {
			t.Fatalf("dingque seat %d: %v", seat, err)
		}
	}

	current := f.table.Hand
	if current.Phase != constant.HandPhasePlaying {
		t.Fatalf("phase = %d, want playing", current.Phase)
	}
	if current.ActingSeat != 0 {
		t.Fatalf("acting seat = %d, want dealer 0", current.ActingSeat)
	}
	if current.TurnSeq != 1 {
		t.Fatalf("turn seq = %d, want 1", current.TurnSeq)
	}
	if got, want := current.Deadline, testNow+constant.DiscardTimeoutSeconds; got != want {
		t.Fatalf("deadline = %d, want %d", got, want)
	}
	if current.Wall.Remaining() != constant.WallSize-constant.SeatCount*constant.HandSize-1 {
		t.Fatalf("wall remaining = %d", current.Wall.Remaining())
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		player := current.Players[seat]
		if !player.HasDingque || player.DingqueSuit != constant.SuitTiao {
			t.Fatalf("seat %d dingque state = %+v", seat, player)
		}
		if seat == 0 {
			if len(player.Tiles) != constant.HandSize+1 {
				t.Fatalf("dealer tiles = %d, want %d", len(player.Tiles), constant.HandSize+1)
			}
			if player.LastDrawn == nil {
				t.Fatal("dealer last drawn should be set")
			}
			if countTile(player.Tiles, *player.LastDrawn) == 0 {
				t.Fatal("dealer drawn tile missing from hand")
			}
		} else if len(player.Tiles) != constant.HandSize {
			t.Fatalf("seat %d tiles = %d, want %d", seat, len(player.Tiles), constant.HandSize)
		}
	}
	if len(current.Actions) != constant.SeatCount {
		t.Fatalf("actions = %d, want %d", len(current.Actions), constant.SeatCount)
	}
	if current.Actions[0].Kind != constant.ActionKindDingque || current.Actions[0].Seat != 0 {
		t.Fatalf("first action = %+v", current.Actions[0])
	}
	assertConservation(t, f.table)

	if got := f.rec.count(constant.EventKindDingqueChosen); got != constant.SeatCount {
		t.Fatalf("dingque chosen events = %d", got)
	}
	if got := f.rec.count(constant.EventKindDingquePhaseEnded); got != 1 {
		t.Fatalf("dingque phase ended events = %d, want 1", got)
	}
	if got := f.rec.count(constant.EventKindTileDrawn); got != 1 {
		t.Fatalf("tile drawn events = %d, want 1", got)
	}
	if got := f.rec.count(constant.EventKindTurnStarted); got != 1 {
		t.Fatalf("turn started events = %d, want 1", got)
	}

	chosen, ok := f.rec.payloads(constant.EventKindDingqueChosen)[0].(*value.DingqueChosenEvent)
	if !ok {
		t.Fatal("dingque payload has unexpected type")
	}
	if chosen.SeatIndex != 0 || chosen.Suit != constant.SuitTiao || chosen.Forced {
		t.Fatalf("unexpected dingque payload: %+v", chosen)
	}
	drawn, ok := f.rec.lastPayload(constant.EventKindTileDrawn).(*value.TileDrawnEvent)
	if !ok {
		t.Fatal("tile drawn payload has unexpected type")
	}
	if drawn.SeatIndex != 0 || !drawn.Tile.Equal(*current.Players[0].LastDrawn) {
		t.Fatalf("unexpected tile drawn payload: %+v", drawn)
	}
	turn, ok := f.rec.lastPayload(constant.EventKindTurnStarted).(*value.TurnStartedEvent)
	if !ok {
		t.Fatal("turn started payload has unexpected type")
	}
	if turn.SeatIndex != 0 || turn.TurnSeq != 1 || turn.Deadline != current.Deadline {
		t.Fatalf("unexpected turn started payload: %+v", turn)
	}
}

func TestPassOwnTurnOptionsPreservesDiscardTurn(t *testing.T) {
	f := newFixture(t, 42)
	f.startHand(t, "pass-own-turn", testNow)
	for seat := 0; seat < constant.SeatCount; seat++ {
		if err := f.actions.Dingque(f.table, seat, constant.SuitTiao, false, testNow, f.rec); err != nil {
			t.Fatalf("dingque seat %d: %v", seat, err)
		}
	}
	current := f.table.Hand
	deadline := current.Deadline
	turn := current.TurnSeq
	drawn := *current.Players[0].LastDrawn
	current.TurnOptions = []entity.ClaimOption{{Kind: constant.ClaimKindHu, Tile: drawn}}
	current.TurnOptionsDeadline = testNow + constant.ClaimTimeoutSeconds
	if err := f.actions.Pass(f.table, 1, "", testNow, f.rec); err == nil {
		t.Fatal("non-acting player could pass someone else's options")
	}
	if err := f.actions.Pass(f.table, 0, "", testNow, f.rec); err != nil {
		t.Fatalf("pass own options: %v", err)
	}
	if len(current.TurnOptions) != 0 || current.ActingSeat != 0 || current.Deadline != deadline || current.TurnSeq != turn {
		t.Fatalf("pass changed the discard turn: %+v", current)
	}
	if err := f.actions.Claim(f.table, 0, "", constant.ClaimKindHu, drawn, testNow, f.rec); err == nil {
		t.Fatal("passed self-draw option was still accepted")
	}

	current.TurnOptions = []entity.ClaimOption{{Kind: constant.ClaimKindHu, Tile: drawn}}
	current.TurnOptionsDeadline = testNow + constant.ClaimTimeoutSeconds
	requireNoError(t, f.actions.ActionTimeout(f.table, current.TurnOptionsDeadline-1, f.rec))
	if len(current.TurnOptions) != 1 {
		t.Fatal("turn options expired early")
	}
	claimDeadline := current.TurnOptionsDeadline
	requireCode(t, f.actions.Claim(f.table, 0, "", constant.ClaimKindHu, drawn, claimDeadline, f.rec), status_code.ActionNotAllowed)
	requireNoError(t, f.actions.ActionTimeout(f.table, claimDeadline, f.rec))
	if len(current.TurnOptions) != 0 || current.TurnOptionsDeadline != 0 ||
		current.Deadline != deadline || current.ActingSeat != 0 || current.TurnSeq != turn {
		t.Fatal("expiring self-draw and kong options must preserve the original discard deadline")
	}
}

func TestDingqueRejections(t *testing.T) {
	f := newFixture(t, 5)
	requireCode(t, f.actions.Dingque(f.table, 0, constant.SuitWan, false, testNow, f.rec), status_code.HandNotFound)

	f.startHand(t, "hand-1", testNow)
	requireCode(t, f.actions.Dingque(f.table, 0, constant.SuitNone, false, testNow, f.rec), status_code.ParamInvalid)
	requireCode(t, f.actions.Dingque(f.table, constant.SeatCount, constant.SuitWan, false, testNow, f.rec), status_code.SeatNotFound)
	requireNoError(t, f.actions.Dingque(f.table, 0, constant.SuitWan, false, testNow, f.rec))
	requireCode(t, f.actions.Dingque(f.table, 0, constant.SuitTiao, false, testNow, f.rec), status_code.ActionNotAllowed)
	requireCode(t, f.actions.AutoDingque(f.table, 0, testNow, f.rec), status_code.ActionNotAllowed)

	for seat := 1; seat < constant.SeatCount; seat++ {
		requireNoError(t, f.actions.Dingque(f.table, seat, constant.SuitWan, false, testNow, f.rec))
	}
	requireCode(t, f.actions.Dingque(f.table, 0, constant.SuitWan, true, testNow, f.rec), status_code.ActionNotAllowed)
}

func TestDingqueTimeoutAutoCompletesPhase(t *testing.T) {
	f := newFixture(t, 6)
	f.startHand(t, "hand-1", testNow)
	deadline := f.table.Hand.DingqueDeadline

	requireNoError(t, f.actions.DingqueTimeout(f.table, deadline-1, f.rec))
	if got := f.rec.count(constant.EventKindDingqueChosen); got != 0 {
		t.Fatalf("dingque chosen before deadline = %d, want 0", got)
	}

	requireNoError(t, f.actions.DingqueTimeout(f.table, deadline, f.rec))
	if got := f.rec.count(constant.EventKindDingqueChosen); got != constant.SeatCount {
		t.Fatalf("dingque chosen after deadline = %d, want %d", got, constant.SeatCount)
	}
	for _, payload := range f.rec.payloads(constant.EventKindDingqueChosen) {
		chosen, ok := payload.(*value.DingqueChosenEvent)
		if !ok || !chosen.Forced {
			t.Fatalf("timeout dingque should be forced: %+v", payload)
		}
	}
	current := f.table.Hand
	if current.Phase != constant.HandPhasePlaying {
		t.Fatalf("phase = %d, want playing", current.Phase)
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		if !current.Players[seat].HasDingque {
			t.Fatalf("seat %d should be dingque after timeout", seat)
		}
	}
	if current.ActingSeat != 0 || current.TurnSeq != 1 {
		t.Fatalf("acting/turn = %d/%d", current.ActingSeat, current.TurnSeq)
	}
	assertConservation(t, f.table)

	requireNoError(t, f.actions.DingqueTimeout(f.table, deadline+10, f.rec))
	if got := f.rec.count(constant.EventKindDingqueChosen); got != constant.SeatCount {
		t.Fatalf("dingque timeout on playing added events: %d", got)
	}
}

func TestAutoDingqueChoosesFewestSuit(t *testing.T) {
	f := newFixture(t, 7)
	f.startHand(t, "hand-1", testNow)

	first := f.table.Hand.Players[0]
	first.Tiles = []entity.Tile{
		tile(constant.SuitWan, 1), tile(constant.SuitWan, 2), tile(constant.SuitWan, 3),
		tile(constant.SuitWan, 4), tile(constant.SuitWan, 5),
		tile(constant.SuitTiao, 1),
		tile(constant.SuitTong, 1), tile(constant.SuitTong, 2), tile(constant.SuitTong, 3),
		tile(constant.SuitTong, 4), tile(constant.SuitTong, 5), tile(constant.SuitTong, 6),
		tile(constant.SuitTong, 7),
	}
	requireNoError(t, f.actions.AutoDingque(f.table, 0, testNow, f.rec))
	if !first.HasDingque || first.DingqueSuit != constant.SuitTiao {
		t.Fatalf("auto dingque = %+v, want tiao", first)
	}
	chosen, ok := f.rec.lastPayload(constant.EventKindDingqueChosen).(*value.DingqueChosenEvent)
	if !ok || !chosen.Forced || chosen.Suit != constant.SuitTiao {
		t.Fatalf("unexpected auto dingque payload: %+v", chosen)
	}

	second := f.table.Hand.Players[1]
	second.Tiles = []entity.Tile{
		tile(constant.SuitWan, 1), tile(constant.SuitWan, 2),
		tile(constant.SuitTiao, 1), tile(constant.SuitTiao, 2),
		tile(constant.SuitTong, 1), tile(constant.SuitTong, 2),
	}
	requireNoError(t, f.actions.AutoDingque(f.table, 1, testNow, f.rec))
	if second.DingqueSuit != constant.SuitWan {
		t.Fatalf("tie dingque suit = %d, want wan", second.DingqueSuit)
	}
	requireCode(t, f.actions.AutoDingque(f.table, 1, testNow, f.rec), status_code.ActionNotAllowed)
}

func TestDiscardAdvancesTurn(t *testing.T) {
	f := newFixture(t, 8)
	f.playingTable(t, constant.SuitWan)

	current := f.table.Hand
	dealer := current.Players[0]
	target := dealer.Tiles[0]
	requireNoError(t, f.actions.Discard(f.table, 0, target, false, testNow, f.rec))

	if current.Phase != constant.HandPhasePlaying {
		t.Fatalf("phase = %d, want playing", current.Phase)
	}
	if current.ActingSeat != 1 || current.TurnSeq != 2 {
		t.Fatalf("acting/turn = %d/%d", current.ActingSeat, current.TurnSeq)
	}
	if len(current.Discards[0]) != 1 || !current.Discards[0][0].Equal(target) {
		t.Fatalf("discards[0] = %v", current.Discards[0])
	}
	if current.LastDiscard == nil || current.LastDiscard.Seat != 0 || !current.LastDiscard.Tile.Equal(target) {
		t.Fatalf("last discard = %+v", current.LastDiscard)
	}
	if current.LastDiscard.TurnSeq != 1 || current.LastDiscard.Forced {
		t.Fatalf("last discard turn/forced = %d/%v", current.LastDiscard.TurnSeq, current.LastDiscard.Forced)
	}
	if countTile(dealer.Tiles, target) != 0 || len(dealer.Tiles) != constant.HandSize {
		t.Fatalf("dealer hand after discard = %v", dealer.Tiles)
	}
	next := current.Players[1]
	if len(next.Tiles) != constant.HandSize+1 || next.LastDrawn == nil {
		t.Fatalf("next player state = %+v", next)
	}
	if got, want := current.Wall.Remaining(), constant.WallSize-constant.SeatCount*constant.HandSize-2; got != want {
		t.Fatalf("wall remaining = %d, want %d", got, want)
	}
	if got := f.rec.count(constant.EventKindTileDiscarded); got != 1 {
		t.Fatalf("discard events = %d, want 1", got)
	}
	if got := f.rec.count(constant.EventKindTileDrawn); got != 2 {
		t.Fatalf("draw events = %d, want 2", got)
	}
	if got := f.rec.count(constant.EventKindTurnStarted); got != 2 {
		t.Fatalf("turn events = %d, want 2", got)
	}
	discarded, ok := f.rec.lastPayload(constant.EventKindTileDiscarded).(*value.TileDiscardedEvent)
	if !ok || !discarded.Tile.Equal(target) || discarded.Forced {
		t.Fatalf("unexpected discard payload: %+v", discarded)
	}
	drawn, ok := f.rec.lastPayload(constant.EventKindTileDrawn).(*value.TileDrawnEvent)
	if !ok || drawn.SeatIndex != 1 || !drawn.Tile.Equal(*next.LastDrawn) {
		t.Fatalf("unexpected draw payload: %+v", drawn)
	}
	assertConservation(t, f.table)
}

func TestDiscardRejections(t *testing.T) {
	f := newFixture(t, 9)
	f.startHand(t, "hand-1", testNow)
	dealer := f.table.Hand.Players[0]
	target := dealer.Tiles[0]
	requireCode(t, f.actions.Discard(f.table, 0, target, false, testNow, f.rec), status_code.ActionNotAllowed)

	f.dingqueAll(t, testNow, constant.SuitWan)
	requireCode(t, f.actions.Discard(f.table, 1, f.table.Hand.Players[1].Tiles[0], false, testNow, f.rec), status_code.NotActingPlayer)
	requireCode(t, f.actions.Discard(f.table, 0, entity.Tile{}, false, testNow, f.rec), status_code.ParamInvalid)
	missing, ok := missingTile(dealer.Tiles)
	if !ok {
		t.Fatal("no missing tile found")
	}
	requireCode(t, f.actions.Discard(f.table, 0, missing, false, testNow, f.rec), status_code.ActionNotAllowed)
	if got := f.rec.count(constant.EventKindTileDiscarded); got != 0 {
		t.Fatalf("rejected discards emitted %d events", got)
	}
	if f.table.Hand.ActingSeat != 0 || f.table.Hand.TurnSeq != 1 {
		t.Fatalf("acting/turn changed after rejections: %d/%d", f.table.Hand.ActingSeat, f.table.Hand.TurnSeq)
	}
}

func TestActionTimeoutAutoDiscards(t *testing.T) {
	f := newFixture(t, 10)
	f.playingTable(t, constant.SuitWan)
	deadline := f.table.Hand.Deadline

	requireNoError(t, f.actions.ActionTimeout(f.table, deadline-1, f.rec))
	if got := f.rec.count(constant.EventKindTileDiscarded); got != 0 {
		t.Fatalf("discard before deadline = %d, want 0", got)
	}

	requireNoError(t, f.actions.ActionTimeout(f.table, deadline, f.rec))
	if got := f.rec.count(constant.EventKindTileDiscarded); got != 1 {
		t.Fatalf("discard after deadline = %d, want 1", got)
	}
	discarded, ok := f.rec.lastPayload(constant.EventKindTileDiscarded).(*value.TileDiscardedEvent)
	if !ok || !discarded.Forced || discarded.SeatIndex != 0 {
		t.Fatalf("unexpected timeout discard payload: %+v", discarded)
	}
	if f.table.Hand.ActingSeat != 1 || f.table.Hand.TurnSeq != 2 {
		t.Fatalf("acting/turn = %d/%d", f.table.Hand.ActingSeat, f.table.Hand.TurnSeq)
	}
	assertConservation(t, f.table)

	other := newFixture(t, 11)
	other.startHand(t, "hand-1", testNow)
	requireNoError(t, other.actions.ActionTimeout(other.table, testNow+1000, other.rec))
	if got := other.rec.count(constant.EventKindTileDiscarded); got != 0 {
		t.Fatalf("action timeout during dingque emitted %d discards", got)
	}
	requireNoError(t, other.actions.ActionTimeout(&entity.Table{}, testNow, other.rec))
}

func TestAutoDiscardPriorities(t *testing.T) {
	t.Run("prefers dingque suit", func(t *testing.T) {
		f := newFixture(t, 12)
		f.playingTable(t, constant.SuitWan)
		player := f.table.Hand.Players[0]
		player.DingqueSuit = constant.SuitTong
		lastDrawn := tile(constant.SuitTiao, 9)
		player.Tiles = []entity.Tile{
			tile(constant.SuitWan, 1), tile(constant.SuitWan, 2), lastDrawn,
			tile(constant.SuitTong, 5), tile(constant.SuitTong, 9),
		}
		player.LastDrawn = &lastDrawn

		requireNoError(t, f.actions.AutoDiscard(f.table, 0, testNow, f.rec))
		if f.table.Hand.LastDiscard == nil || !f.table.Hand.LastDiscard.Tile.Equal(tile(constant.SuitTong, 5)) {
			t.Fatalf("auto discard = %+v, want tong 5", f.table.Hand.LastDiscard)
		}
		if !f.table.Hand.LastDiscard.Forced {
			t.Fatal("auto discard should be forced")
		}
	})

	t.Run("falls back to last drawn", func(t *testing.T) {
		f := newFixture(t, 13)
		f.playingTable(t, constant.SuitWan)
		player := f.table.Hand.Players[0]
		player.DingqueSuit = constant.SuitTong
		lastDrawn := tile(constant.SuitTiao, 9)
		player.Tiles = []entity.Tile{tile(constant.SuitWan, 1), tile(constant.SuitWan, 2), lastDrawn}
		player.LastDrawn = &lastDrawn

		requireNoError(t, f.actions.AutoDiscard(f.table, 0, testNow, f.rec))
		if f.table.Hand.LastDiscard == nil || !f.table.Hand.LastDiscard.Tile.Equal(lastDrawn) {
			t.Fatalf("auto discard = %+v, want last drawn", f.table.Hand.LastDiscard)
		}
	})

	t.Run("falls back to first sorted tile", func(t *testing.T) {
		f := newFixture(t, 14)
		f.playingTable(t, constant.SuitWan)
		player := f.table.Hand.Players[0]
		player.DingqueSuit = constant.SuitTong
		player.Tiles = []entity.Tile{tile(constant.SuitWan, 1), tile(constant.SuitWan, 3), tile(constant.SuitTiao, 2)}
		player.LastDrawn = nil

		requireNoError(t, f.actions.AutoDiscard(f.table, 0, testNow, f.rec))
		if f.table.Hand.LastDiscard == nil || !f.table.Hand.LastDiscard.Tile.Equal(tile(constant.SuitWan, 1)) {
			t.Fatalf("auto discard = %+v, want wan 1", f.table.Hand.LastDiscard)
		}
	})

	t.Run("empty hand", func(t *testing.T) {
		f := newFixture(t, 15)
		f.playingTable(t, constant.SuitWan)
		player := f.table.Hand.Players[0]
		player.Tiles = nil
		player.LastDrawn = nil
		requireCode(t, f.actions.AutoDiscard(f.table, 0, testNow, f.rec), status_code.InternalError)
	})
}

func TestPlayUntilWallExhausted(t *testing.T) {
	f := newFixture(t, 16)
	f.playingTable(t, constant.SuitWan)

	iterations := 0
	for f.table.Hand.Phase != constant.HandPhaseEnded {
		if iterations >= constant.WallSize {
			t.Fatalf("hand did not end after %d discards, wall=%d phase=%d", iterations, f.table.Hand.Wall.Remaining(), f.table.Hand.Phase)
		}
		iterations++
		seat := f.table.Hand.ActingSeat
		if seat < 0 || seat >= constant.SeatCount {
			t.Fatalf("invalid acting seat %d", seat)
		}
		requireNoError(t, f.actions.AutoDiscard(f.table, seat, testNow+int64(iterations), f.rec))
	}

	expectedDiscards := constant.WallSize - constant.SeatCount*constant.HandSize
	if iterations != expectedDiscards {
		t.Fatalf("discards until wall empty = %d, want %d", iterations, expectedDiscards)
	}
	current := f.table.Hand
	if current.EndReason != constant.HandEndReasonWallEmpty {
		t.Fatalf("end reason = %d, want wall empty", current.EndReason)
	}
	if current.EndTime != testNow+int64(iterations) {
		t.Fatalf("end time = %d", current.EndTime)
	}
	if current.ActingSeat != -1 || current.Deadline != 0 || current.DingqueDeadline != 0 {
		t.Fatalf("ended hand still active: %+v", current)
	}
	if !current.Wall.Empty() {
		t.Fatalf("wall remaining = %d, want 0", current.Wall.Remaining())
	}
	if current.DiscardCount() != expectedDiscards {
		t.Fatalf("discards = %d, want %d", current.DiscardCount(), expectedDiscards)
	}
	if current.TurnSeq != int64(expectedDiscards) {
		t.Fatalf("turn seq = %d, want %d", current.TurnSeq, expectedDiscards)
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		if len(current.Players[seat].Tiles) != constant.HandSize {
			t.Fatalf("seat %d tiles = %d, want %d", seat, len(current.Players[seat].Tiles), constant.HandSize)
		}
	}
	if f.table.Status != constant.TableStatusWaiting {
		t.Fatalf("table status = %d, want waiting", f.table.Status)
	}
	assertConservation(t, f.table)

	if got := f.rec.count(constant.EventKindTileDiscarded); got != expectedDiscards {
		t.Fatalf("discard events = %d, want %d", got, expectedDiscards)
	}
	if got := f.rec.count(constant.EventKindTileDrawn); got != expectedDiscards {
		t.Fatalf("draw events = %d, want %d", got, expectedDiscards)
	}
	if got := f.rec.count(constant.EventKindTurnStarted); got != expectedDiscards {
		t.Fatalf("turn events = %d, want %d", got, expectedDiscards)
	}
	if got := f.rec.count(constant.EventKindHandEnded); got != 1 {
		t.Fatalf("hand ended events = %d, want 1", got)
	}
	ended, ok := f.rec.lastPayload(constant.EventKindHandEnded).(*value.HandEndedEvent)
	if !ok {
		t.Fatal("hand ended payload has unexpected type")
	}
	if ended.HandId != "hand-1" || ended.Reason != constant.HandEndReasonWallEmpty || ended.Settlement == nil {
		t.Fatalf("unexpected hand ended payload: %+v", ended)
	}
	if len(ended.Settlement.Entries) != 0 {
		t.Fatalf("stub settlement entries = %d, want 0", len(ended.Settlement.Entries))
	}
	if f.settle.LastSettlement("hand-1") != ended.Settlement {
		t.Fatal("settle service should keep last settlement")
	}
	if f.settle.LastSettlement("other-hand") != nil {
		t.Fatal("settle service returned settlement for another hand")
	}
	requireCode(t, f.actions.AutoDiscard(f.table, 0, testNow+100, f.rec), status_code.ActionNotAllowed)
}
