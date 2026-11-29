package hand_test

import (
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	svchand "mahjong/src/service/hand"
)

const (
	tongHandA = "1o1o2o2o3o3o4o4o5o5o6o6o7o"
	tongHandB = "1o1o2o2o3o3o4o4o8o8o9o9o9o"
	openHandC = "4w5w6w7w8w9w4t5t6t7t8t9t9t"

	pongDealerHand  = "5w1w2w3w6w7w8w1t2t3t6t7t8t"
	pongHand        = "123w678w234t55w12t"
	multiDealerHand = "5t1w4w7w2w5w8w3w6w9w1t4t7t"
	multiWinHandA   = "123w456w789w123t5t"
	multiWinHandB   = "234w567w789w123t5t"
	allWinDealer    = "1o2o3o4o5o6o7o8o9o1o2o3o5t"
	allWinHandB     = "111w222w333w678t5t"
	allWinHandC     = "444w555w666w789t5t"
	selfDrawHand    = "123w456w789w123t5t"
	concealedHand   = "1111w222w333w44t5t"
	addedKongHand   = "2222w111w333w44t5t"
	robWaitHand     = "1w3w456w789w123t55t"
)

func specTiles(t *testing.T, spec string) []entity.Tile {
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
				tiles = append(tiles, tile(suit, rank))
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

func specHands(t *testing.T, specs ...string) [constant.SeatCount][]entity.Tile {
	t.Helper()
	if len(specs) != constant.SeatCount {
		t.Fatalf("got %d hand specs, want %d", len(specs), constant.SeatCount)
	}
	hands := [constant.SeatCount][]entity.Tile{}
	for seat, spec := range specs {
		hands[seat] = specTiles(t, spec)
	}
	return hands
}

func riggedWall(t *testing.T, hands [constant.SeatCount][]entity.Tile, dealerDraw entity.Tile, upcoming ...entity.Tile) *entity.Wall {
	t.Helper()
	return riggedWallWithTail(t, hands, dealerDraw, nil, upcoming...)
}

func riggedWallWithTail(t *testing.T, hands [constant.SeatCount][]entity.Tile, dealerDraw entity.Tile, tail []entity.Tile, upcoming ...entity.Tile) *entity.Wall {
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
	for offset, current := range tail {
		place(len(positions)-1-offset, current)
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

func newSichuanFixture(t *testing.T, hands [constant.SeatCount][]entity.Tile, dealerDraw entity.Tile, upcoming ...entity.Tile) *fixture {
	t.Helper()
	wall := riggedWall(t, hands, dealerDraw, upcoming...)
	f := newFixtureWithRules(t, rule.NewSichuan(), func() (*entity.Wall, svchand.Error) {
		return wall, nil
	})
	f.startHand(t, "hand-1", testNow)
	f.dingqueAll(t, testNow, constant.SuitTong)
	return f
}

func requireClaimOption(t *testing.T, options []entity.ClaimOption, kind constant.ClaimKind, target entity.Tile) entity.ClaimOption {
	t.Helper()
	for _, option := range options {
		if option.Kind == kind && option.Tile.Equal(target) {
			return option
		}
	}
	t.Fatalf("missing claim option kind=%d tile=%v in %+v", kind, target, options)
	return entity.ClaimOption{}
}

func requireNoClaimOption(t *testing.T, options []entity.ClaimOption, kind constant.ClaimKind) {
	t.Helper()
	for _, option := range options {
		if option.Kind == kind {
			t.Fatalf("unexpected claim option kind=%d in %+v", kind, options)
		}
	}
}

func requireFan(t *testing.T, fans []entity.FanItem, name string) {
	t.Helper()
	for _, fan := range fans {
		if fan.Name == name {
			return
		}
	}
	t.Fatalf("missing fan %q in %+v", name, fans)
}

func requireSeats(t *testing.T, got []int, want ...int) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("eligible seats = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("eligible seats = %v, want %v", got, want)
		}
	}
}

func removeTiles(t *testing.T, tiles []entity.Tile, target entity.Tile, count int) []entity.Tile {
	t.Helper()
	for removed := 0; removed < count; removed++ {
		index := -1
		for current := range tiles {
			if tiles[current].Equal(target) {
				index = current
				break
			}
		}
		if index < 0 {
			t.Fatalf("tile %v not found in hand %+v", target, tiles)
		}
		tiles = append(tiles[:index], tiles[index+1:]...)
	}
	return tiles
}

func passAllClaiming(t *testing.T, f *fixture, now int64) {
	t.Helper()
	current := f.table.Hand
	if current.Phase != constant.HandPhaseClaiming || current.ClaimWindow == nil {
		return
	}
	window := current.ClaimWindow
	eligible := append([]int(nil), window.Eligible...)
	for _, seat := range eligible {
		if _, responded := window.Responses[seat]; responded {
			continue
		}
		requireNoError(t, f.actions.Pass(f.table, seat, window.Id, now, f.rec))
	}
}

func settlementDeltas(settlement *value.Settlement) []int64 {
	deltas := make([]int64, constant.SeatCount)
	for _, entry := range settlement.Entries {
		deltas[entry.SeatIndex] = entry.DeltaCoins
	}
	return deltas
}

func requireZeroSum(t *testing.T, deltas []int64) {
	t.Helper()
	var total int64
	for _, delta := range deltas {
		total += delta
	}
	if total != 0 {
		t.Fatalf("settlement is not zero sum: %v", deltas)
	}
}

func TestSichuanDiscardClaimWindowAndPong(t *testing.T) {
	f := newSichuanFixture(t, specHands(t, pongDealerHand, pongHand, tongHandA, tongHandB), tile(constant.SuitTiao, 9))
	current := f.table.Hand

	requireNoError(t, f.actions.Discard(f.table, 0, tile(constant.SuitWan, 5), false, testNow, f.rec))
	if current.Phase != constant.HandPhaseClaiming {
		t.Fatalf("phase = %d, want claiming", current.Phase)
	}
	window := current.ClaimWindow
	if window == nil {
		t.Fatal("claim window missing")
	}
	if window.Id != "hand-1-1" || window.FromSeat != 0 || !window.Tile.Equal(tile(constant.SuitWan, 5)) {
		t.Fatalf("unexpected window: %+v", window)
	}
	if window.TurnSeq != 1 || window.RobKong || window.AfterKong {
		t.Fatalf("unexpected window flags: %+v", window)
	}
	if window.Deadline != testNow+constant.ClaimTimeoutSeconds || current.Deadline != window.Deadline {
		t.Fatalf("deadline mismatch: window=%d hand=%d", window.Deadline, current.Deadline)
	}
	if current.ActingSeat != -1 || len(window.Responses) != 0 {
		t.Fatalf("unexpected window state: acting=%d responses=%d", current.ActingSeat, len(window.Responses))
	}
	requireSeats(t, window.Eligible, 1)
	option := requireClaimOption(t, window.Options[1], constant.ClaimKindPong, tile(constant.SuitWan, 5))
	if option.FromSeat != 0 {
		t.Fatalf("pong option from seat = %d, want 0", option.FromSeat)
	}
	requireNoClaimOption(t, window.Options[1], constant.ClaimKindHu)
	if len(window.Options[2]) != 0 || len(window.Options[3]) != 0 {
		t.Fatalf("unexpected options for seats 2/3: %+v", window.Options)
	}
	if f.rec.count(constant.EventKindClaimWindowStarted) != 1 {
		t.Fatalf("claim window events = %d, want 1", f.rec.count(constant.EventKindClaimWindowStarted))
	}
	assertConservation(t, f.table)

	requireNoError(t, f.actions.Claim(f.table, 1, window.Id, constant.ClaimKindPong, tile(constant.SuitWan, 5), testNow+1, f.rec))
	if current.Phase != constant.HandPhasePlaying || current.ActingSeat != 1 {
		t.Fatalf("after pong phase=%d acting=%d, want playing/1", current.Phase, current.ActingSeat)
	}
	if current.TurnSeq != 2 || current.ClaimWindow != nil || current.LastDiscard != nil {
		t.Fatalf("after pong turn=%d window=%+v lastDiscard=%+v", current.TurnSeq, current.ClaimWindow, current.LastDiscard)
	}
	if len(current.Discards[0]) != 0 || len(current.TurnOptions) != 0 {
		t.Fatalf("after pong discards=%d options=%d", len(current.Discards[0]), len(current.TurnOptions))
	}
	player := current.Players[1]
	if len(player.Tiles) != 11 {
		t.Fatalf("pong seat hand = %d tiles, want 11", len(player.Tiles))
	}
	if len(player.Melds) != 1 {
		t.Fatalf("pong seat melds = %d, want 1", len(player.Melds))
	}
	meld := player.Melds[0]
	if meld.Kind != constant.MeldKindPong || len(meld.Tiles) != 3 || meld.FromSeat != 0 {
		t.Fatalf("unexpected meld: %+v", meld)
	}
	if !meld.Tiles[0].Equal(tile(constant.SuitWan, 5)) {
		t.Fatalf("meld tile = %v, want 5w", meld.Tiles[0])
	}
	if f.rec.count(constant.EventKindMeldFormed) != 1 || f.rec.count(constant.EventKindClaimResolved) != 1 {
		t.Fatalf("events meld=%d resolved=%d", f.rec.count(constant.EventKindMeldFormed), f.rec.count(constant.EventKindClaimResolved))
	}
	assertConservation(t, f.table)
}

func TestSichuanClaimWindowPassAndTimeout(t *testing.T) {
	openPongWindow := func(t *testing.T) (*fixture, *entity.Hand, *entity.ClaimWindow) {
		t.Helper()
		f := newSichuanFixture(t, specHands(t, pongDealerHand, pongHand, tongHandA, tongHandB), tile(constant.SuitTiao, 9), tile(constant.SuitTiao, 9))
		current := f.table.Hand
		requireNoError(t, f.actions.Discard(f.table, 0, tile(constant.SuitWan, 5), false, testNow, f.rec))
		window := current.ClaimWindow
		if window == nil {
			t.Fatal("claim window missing")
		}
		return f, current, window
	}

	t.Run("pass advances turn", func(t *testing.T) {
		f, current, window := openPongWindow(t)
		requireNoError(t, f.actions.Pass(f.table, 1, window.Id, testNow+1, f.rec))
		if current.Phase != constant.HandPhasePlaying || current.ActingSeat != 1 {
			t.Fatalf("after pass phase=%d acting=%d, want playing/1", current.Phase, current.ActingSeat)
		}
		if current.TurnSeq != 2 || current.ClaimWindow != nil {
			t.Fatalf("after pass turn=%d window=%+v", current.TurnSeq, current.ClaimWindow)
		}
		if current.LastDiscard == nil || !current.LastDiscard.Tile.Equal(tile(constant.SuitWan, 5)) {
			t.Fatalf("last discard not preserved: %+v", current.LastDiscard)
		}
		if len(current.Players[1].Tiles) != 14 || current.Wall.Remaining() != 54 {
			t.Fatalf("hand=%d wall=%d, want 14/54", len(current.Players[1].Tiles), current.Wall.Remaining())
		}
		payload, ok := f.rec.lastPayload(constant.EventKindClaimResolved).(*value.ClaimResolvedEvent)
		if !ok || !payload.AllPass || payload.Kind != constant.ClaimKindPass {
			t.Fatalf("unexpected all pass event: %+v", payload)
		}
		assertConservation(t, f.table)
	})

	t.Run("deadline auto passes", func(t *testing.T) {
		f, current, window := openPongWindow(t)
		requireNoError(t, f.actions.ClaimTimeout(f.table, window.Deadline-1, f.rec))
		if current.Phase != constant.HandPhaseClaiming {
			t.Fatalf("phase before deadline = %d, want claiming", current.Phase)
		}
		requireNoError(t, f.actions.ClaimTimeout(f.table, window.Deadline, f.rec))
		if current.Phase != constant.HandPhasePlaying || current.ActingSeat != 1 {
			t.Fatalf("after timeout phase=%d acting=%d, want playing/1", current.Phase, current.ActingSeat)
		}
		if current.ClaimWindow != nil || current.TurnSeq != 2 {
			t.Fatalf("after timeout window=%+v turn=%d", current.ClaimWindow, current.TurnSeq)
		}
		assertConservation(t, f.table)
	})
}

func TestSichuanClaimWindowRejectsInvalidResponses(t *testing.T) {
	f := newSichuanFixture(t, specHands(t, pongDealerHand, pongHand, tongHandA, tongHandB), tile(constant.SuitTiao, 9))
	current := f.table.Hand
	requireNoError(t, f.actions.Discard(f.table, 0, tile(constant.SuitWan, 5), false, testNow, f.rec))
	window := current.ClaimWindow
	if window == nil {
		t.Fatal("claim window missing")
	}

	requireCode(t, f.actions.Claim(f.table, 1, "hand-1-99", constant.ClaimKindPong, tile(constant.SuitWan, 5), testNow, f.rec), status_code.StaleClaimWindow)
	requireCode(t, f.actions.Claim(f.table, 1, window.Id, constant.ClaimKindHu, tile(constant.SuitWan, 5), testNow, f.rec), status_code.ActionNotAllowed)
	requireCode(t, f.actions.Claim(f.table, 1, window.Id, constant.ClaimKindPong, tile(constant.SuitWan, 6), testNow, f.rec), status_code.ParamInvalid)
	requireCode(t, f.actions.Claim(f.table, 1, window.Id, constant.ClaimKindConcealedKong, tile(constant.SuitWan, 5), testNow, f.rec), status_code.ParamInvalid)
	requireCode(t, f.actions.Pass(f.table, 2, window.Id, testNow, f.rec), status_code.ActionNotAllowed)
	requireCode(t, f.actions.Claim(f.table, 0, window.Id, constant.ClaimKindPong, tile(constant.SuitWan, 5), testNow, f.rec), status_code.ActionNotAllowed)
	requireCode(t, f.actions.Pass(f.table, 1, window.Id, window.Deadline, f.rec), status_code.ActionNotAllowed)
	if _, responded := window.Responses[1]; responded {
		t.Fatal("invalid responses should not be recorded")
	}

	requireNoError(t, f.actions.Pass(f.table, 1, window.Id, testNow+1, f.rec))
	requireCode(t, f.actions.Pass(f.table, 1, window.Id, testNow+1, f.rec), status_code.ActionNotAllowed)
	requireCode(t, f.actions.Claim(f.table, 1, window.Id, constant.ClaimKindPong, tile(constant.SuitWan, 5), testNow+1, f.rec), status_code.ActionNotAllowed)
}

func TestSichuanAutoPassInactiveSeats(t *testing.T) {
	wall := riggedWall(t, specHands(t, pongDealerHand, pongHand, tongHandA, tongHandB), tile(constant.SuitTiao, 9), tile(constant.SuitTiao, 9))
	f := newFixtureWithRules(t, rule.NewSichuan(), func() (*entity.Wall, svchand.Error) {
		return wall, nil
	})
	f.table.Seats[1].IsBot = true
	f.startHand(t, "hand-1", testNow)
	f.dingqueAll(t, testNow, constant.SuitTong)
	current := f.table.Hand

	requireNoError(t, f.actions.Discard(f.table, 0, tile(constant.SuitWan, 5), false, testNow, f.rec))
	if current.Phase != constant.HandPhaseClaiming {
		t.Fatalf("phase = %d, want claiming", current.Phase)
	}
	requireNoError(t, f.actions.AutoPassInactive(f.table, testNow+1, f.rec))
	if current.Phase != constant.HandPhasePlaying || current.ActingSeat != 1 {
		t.Fatalf("after auto pass phase=%d acting=%d, want playing/1", current.Phase, current.ActingSeat)
	}
	if current.ClaimWindow != nil {
		t.Fatalf("window not resolved: %+v", current.ClaimWindow)
	}
	if !current.Players[1].IsBot || len(current.Players[1].Tiles) != 14 {
		t.Fatalf("bot state unexpected: bot=%v tiles=%d", current.Players[1].IsBot, len(current.Players[1].Tiles))
	}
	payload, ok := f.rec.lastPayload(constant.EventKindClaimResolved).(*value.ClaimResolvedEvent)
	if !ok || !payload.AllPass {
		t.Fatalf("unexpected resolved event: %+v", payload)
	}
	assertConservation(t, f.table)
}

func TestSichuanMultiWinOnDiscard(t *testing.T) {
	f := newSichuanFixture(t, specHands(t, multiDealerHand, multiWinHandA, multiWinHandB, tongHandA), tile(constant.SuitTiao, 2), tile(constant.SuitTong, 8))
	current := f.table.Hand

	requireNoError(t, f.actions.Discard(f.table, 0, tile(constant.SuitTiao, 5), false, testNow, f.rec))
	window := current.ClaimWindow
	if window == nil {
		t.Fatal("claim window missing")
	}
	requireSeats(t, window.Eligible, 1, 2)
	requireClaimOption(t, window.Options[1], constant.ClaimKindHu, tile(constant.SuitTiao, 5))
	requireClaimOption(t, window.Options[2], constant.ClaimKindHu, tile(constant.SuitTiao, 5))
	if len(window.Options[3]) != 0 {
		t.Fatalf("seat 3 should have no options: %+v", window.Options[3])
	}

	requireNoError(t, f.actions.Claim(f.table, 1, window.Id, constant.ClaimKindHu, tile(constant.SuitTiao, 5), testNow+1, f.rec))
	if current.Phase != constant.HandPhaseClaiming {
		t.Fatalf("phase after first hu = %d, want claiming", current.Phase)
	}
	requireNoError(t, f.actions.Claim(f.table, 2, window.Id, constant.ClaimKindHu, tile(constant.SuitTiao, 5), testNow+2, f.rec))

	if !current.Players[1].Won || !current.Players[2].Won || current.WonCount() != 2 {
		t.Fatalf("winning seats unexpected: won1=%v won2=%v count=%d", current.Players[1].Won, current.Players[2].Won, current.WonCount())
	}
	if current.Phase != constant.HandPhasePlaying || current.ActingSeat != 3 || current.TurnSeq != 2 {
		t.Fatalf("after multi win phase=%d acting=%d turn=%d", current.Phase, current.ActingSeat, current.TurnSeq)
	}
	if len(current.Wins) != 2 || len(current.WinTiles) != 1 || !current.WinTiles[0].Equal(tile(constant.SuitTiao, 5)) {
		t.Fatalf("wins=%d winTiles=%+v", len(current.Wins), current.WinTiles)
	}
	if current.DiscardCount() != 0 || current.LastDiscard != nil {
		t.Fatalf("claimed discard not removed: discards=%d last=%+v", current.DiscardCount(), current.LastDiscard)
	}
	if current.Wall.Remaining() != 54 || len(current.Players[3].Tiles) != 14 {
		t.Fatalf("wall=%d seat3=%d, want 54/14", current.Wall.Remaining(), len(current.Players[3].Tiles))
	}
	if len(current.ScoreLedger) != 2 {
		t.Fatalf("score ledger = %d entries, want 2", len(current.ScoreLedger))
	}
	for _, win := range current.Wins {
		if win.FromSeat != 0 || !win.Tile.Equal(tile(constant.SuitTiao, 5)) || win.SelfDraw || win.RobKong {
			t.Fatalf("unexpected win: %+v", win)
		}
		if win.FanTotal != 2 || win.Multiplier != 2 || len(win.Payers) != 1 || win.Payers[0] != 0 {
			t.Fatalf("unexpected win payout: %+v", win)
		}
	}
	for _, transfer := range current.ScoreLedger {
		if transfer.FromSeat != 0 || transfer.Amount != 2 || transfer.Kind != constant.ScoreKindHu {
			t.Fatalf("unexpected transfer: %+v", transfer)
		}
	}
	if f.rec.count(constant.EventKindHuDeclared) != 2 || f.rec.count(constant.EventKindHandEnded) != 0 {
		t.Fatalf("events hu=%d ended=%d", f.rec.count(constant.EventKindHuDeclared), f.rec.count(constant.EventKindHandEnded))
	}
	assertConservation(t, f.table)
}

func TestSichuanThreeWinnersAllWon(t *testing.T) {
	wall := riggedWall(t, specHands(t, allWinDealer, multiWinHandA, allWinHandB, allWinHandC), tile(constant.SuitTong, 4))
	f := newFixtureWithRules(t, rule.NewSichuan(), func() (*entity.Wall, svchand.Error) {
		return wall, nil
	})
	f.startHand(t, "hand-1", testNow)
	requireNoError(t, f.actions.Dingque(f.table, 0, constant.SuitTiao, false, testNow, f.rec))
	for seat := 1; seat < constant.SeatCount; seat++ {
		requireNoError(t, f.actions.Dingque(f.table, seat, constant.SuitTong, false, testNow, f.rec))
	}
	current := f.table.Hand

	requireNoError(t, f.actions.Discard(f.table, 0, tile(constant.SuitTiao, 5), false, testNow, f.rec))
	window := current.ClaimWindow
	if window == nil {
		t.Fatal("claim window missing")
	}
	requireSeats(t, window.Eligible, 1, 2, 3)
	for offset, seat := range []int{1, 2, 3} {
		requireNoError(t, f.actions.Claim(f.table, seat, window.Id, constant.ClaimKindHu, tile(constant.SuitTiao, 5), testNow+int64(offset+1), f.rec))
	}

	if current.Phase != constant.HandPhaseEnded || current.EndReason != constant.HandEndReasonAllWon {
		t.Fatalf("phase=%d reason=%d, want ended/allWon", current.Phase, current.EndReason)
	}
	if f.table.Status != constant.TableStatusWaiting || current.ActingSeat != -1 || current.ClaimWindow != nil || current.Deadline != 0 {
		t.Fatalf("unexpected end state: status=%d acting=%d window=%+v deadline=%d", f.table.Status, current.ActingSeat, current.ClaimWindow, current.Deadline)
	}
	if current.WonCount() != 3 || len(current.Wins) != 3 || len(current.WinTiles) != 1 {
		t.Fatalf("winners=%d wins=%d winTiles=%d", current.WonCount(), len(current.Wins), len(current.WinTiles))
	}
	if current.DiscardCount() != 0 {
		t.Fatalf("discard count = %d, want 0", current.DiscardCount())
	}
	if f.rec.count(constant.EventKindHuDeclared) != 3 || f.rec.count(constant.EventKindHandEnded) != 1 {
		t.Fatalf("events hu=%d ended=%d", f.rec.count(constant.EventKindHuDeclared), f.rec.count(constant.EventKindHandEnded))
	}
	assertConservation(t, f.table)

	settlement := f.settle.LastSettlement(current.Id)
	if settlement == nil || settlement.Reason != constant.HandEndReasonAllWon || len(settlement.Entries) != constant.SeatCount {
		t.Fatalf("unexpected settlement: %+v", settlement)
	}
	source := settlement.Entries[0]
	if source.Won || source.DeltaCoins != -6 || len(source.Items) != 3 {
		t.Fatalf("source entry unexpected: %+v", source)
	}
	for seat := 1; seat < constant.SeatCount; seat++ {
		entry := settlement.Entries[seat]
		if !entry.Won || entry.DeltaCoins != 2 || entry.FanTotal != 2 || entry.Multiplier != 2 || len(entry.Items) != 1 {
			t.Fatalf("winner entry %d unexpected: %+v", seat, entry)
		}
		payment, receipt := source.Items[seat-1], entry.Items[0]
		if payment.Kind != constant.ScoreKindHu || payment.Amount != -2 || payment.CounterpartySeat == nil || *payment.CounterpartySeat != seat {
			t.Fatalf("payment to seat %d unexpected: %+v", seat, payment)
		}
		if receipt.Kind != constant.ScoreKindHu || receipt.Amount != 2 || receipt.CounterpartySeat == nil || *receipt.CounterpartySeat != 0 {
			t.Fatalf("receipt for seat %d unexpected: %+v", seat, receipt)
		}
	}
	requireZeroSum(t, settlementDeltas(settlement))
}

func TestSichuanSelfDrawWin(t *testing.T) {
	f := newSichuanFixture(t, specHands(t, selfDrawHand, pongHand, tongHandA, tongHandB), tile(constant.SuitTiao, 5), tile(constant.SuitTiao, 4))
	current := f.table.Hand

	requireClaimOption(t, current.TurnOptions, constant.ClaimKindHu, tile(constant.SuitTiao, 5))
	requireNoError(t, f.actions.Claim(f.table, 0, "", constant.ClaimKindHu, tile(constant.SuitTiao, 5), testNow, f.rec))

	if !current.Players[0].Won || len(current.Wins) != 1 {
		t.Fatalf("self draw not recorded: won=%v wins=%d", current.Players[0].Won, len(current.Wins))
	}
	win := current.Wins[0]
	if win.Seat != 0 || win.FromSeat != -1 || !win.Tile.Equal(tile(constant.SuitTiao, 5)) || !win.SelfDraw || win.RobKong {
		t.Fatalf("unexpected win: %+v", win)
	}
	if win.FanTotal != 3 || win.Multiplier != 4 {
		t.Fatalf("win fan=%d multiplier=%d, want 3/4", win.FanTotal, win.Multiplier)
	}
	if len(win.Payers) != 3 {
		t.Fatalf("payer count = %d, want 3", len(win.Payers))
	}
	requireFan(t, win.Fans, "自摸")
	if len(current.WinTiles) != 0 {
		t.Fatalf("self draw put tiles in WinTiles: %+v", current.WinTiles)
	}
	if current.Phase != constant.HandPhasePlaying || current.ActingSeat != 1 || current.TurnSeq != 2 {
		t.Fatalf("after self draw phase=%d acting=%d turn=%d", current.Phase, current.ActingSeat, current.TurnSeq)
	}
	if len(current.ScoreLedger) != 3 || current.Wall.Remaining() != 54 {
		t.Fatalf("ledger=%d wall=%d, want 3/54", len(current.ScoreLedger), current.Wall.Remaining())
	}
	for _, transfer := range current.ScoreLedger {
		if transfer.ToSeat != 0 || transfer.Amount != 4 || transfer.Kind != constant.ScoreKindZimo {
			t.Fatalf("unexpected transfer: %+v", transfer)
		}
	}
	assertConservation(t, f.table)
}

func TestSichuanConcealedKong(t *testing.T) {
	replacement := tile(constant.SuitTiao, 7)
	front := tile(constant.SuitTiao, 8)
	wall := riggedWallWithTail(t, specHands(t, concealedHand, tongHandA, tongHandB, openHandC), tile(constant.SuitTiao, 6), []entity.Tile{replacement}, front)
	f := newFixtureWithRules(t, rule.NewSichuan(), func() (*entity.Wall, svchand.Error) { return wall, nil })
	f.startHand(t, "hand-1", testNow)
	f.dingqueAll(t, testNow, constant.SuitTong)
	current := f.table.Hand

	requireClaimOption(t, current.TurnOptions, constant.ClaimKindConcealedKong, tile(constant.SuitWan, 1))
	requireNoError(t, f.actions.Claim(f.table, 0, "", constant.ClaimKindConcealedKong, tile(constant.SuitWan, 1), testNow, f.rec))

	player := current.Players[0]
	if len(player.Tiles) != 11 || len(player.Melds) != 1 {
		t.Fatalf("after concealed kong tiles=%d melds=%d", len(player.Tiles), len(player.Melds))
	}
	meld := player.Melds[0]
	if meld.Kind != constant.MeldKindKongConcealed || len(meld.Tiles) != 4 || meld.FromSeat != -1 {
		t.Fatalf("unexpected meld: %+v", meld)
	}
	if current.Phase != constant.HandPhasePlaying || current.ActingSeat != 0 || current.TurnSeq != 2 || current.AfterKongSeat != 0 {
		t.Fatalf("after kong phase=%d acting=%d turn=%d afterKong=%d", current.Phase, current.ActingSeat, current.TurnSeq, current.AfterKongSeat)
	}
	if current.Wall.Remaining() != 54 {
		t.Fatalf("wall remaining = %d, want 54", current.Wall.Remaining())
	}
	if len(current.ScoreLedger) != 3 {
		t.Fatalf("score ledger = %d entries, want 3", len(current.ScoreLedger))
	}
	for _, transfer := range current.ScoreLedger {
		if transfer.ToSeat != 0 || transfer.FromSeat == 0 || transfer.Amount != 2 || transfer.Kind != constant.ScoreKindKongConcealed {
			t.Fatalf("unexpected transfer: %+v", transfer)
		}
	}
	huOption := requireClaimOption(t, current.TurnOptions, constant.ClaimKindHu, replacement)
	requireFan(t, huOption.Fans, "杠上花")
	for _, fan := range huOption.Fans {
		if fan.Name == "门清" {
			t.Fatalf("concealed kong still qualifies for 门清: %+v", huOption.Fans)
		}
	}
	assertConservation(t, f.table)

	requireNoError(t, f.actions.Claim(f.table, 0, "", constant.ClaimKindHu, replacement, testNow, f.rec))
	if len(current.ScoreLedger) != 6 {
		t.Fatalf("score ledger = %d entries, want 6", len(current.ScoreLedger))
	}
	for _, transfer := range current.ScoreLedger[3:] {
		if transfer.Kind != constant.ScoreKindZimo {
			t.Fatalf("kong replacement self draw recorded as kind %d", transfer.Kind)
		}
	}
	drawn := current.Players[1].LastDrawn
	if drawn == nil || !drawn.Equal(front) {
		t.Fatalf("ordinary draw after kong = %v, want front tile %v", drawn, front)
	}
	assertConservation(t, f.table)
}

func TestSichuanAddedKong(t *testing.T) {
	wall := riggedWall(t, specHands(t, addedKongHand, tongHandA, tongHandB, openHandC), tile(constant.SuitTiao, 6), tile(constant.SuitTiao, 7))
	f := newFixtureWithRules(t, rule.NewSichuan(), func() (*entity.Wall, svchand.Error) {
		return wall, nil
	})
	f.startHand(t, "hand-1", testNow)
	dealer := f.table.Hand.Players[0]
	dealer.Tiles = removeTiles(t, dealer.Tiles, tile(constant.SuitWan, 2), 3)
	dealer.Melds = append(dealer.Melds, entity.Meld{
		Kind:     constant.MeldKindPong,
		Tiles:    []entity.Tile{tile(constant.SuitWan, 2), tile(constant.SuitWan, 2), tile(constant.SuitWan, 2)},
		FromSeat: 1,
	})
	f.dingqueAll(t, testNow, constant.SuitTong)
	current := f.table.Hand

	requireClaimOption(t, current.TurnOptions, constant.ClaimKindAddedKong, tile(constant.SuitWan, 2))
	requireNoError(t, f.actions.Claim(f.table, 0, "", constant.ClaimKindAddedKong, tile(constant.SuitWan, 2), testNow, f.rec))

	if current.Phase != constant.HandPhasePlaying || current.ActingSeat != 0 || current.TurnSeq != 2 || current.AfterKongSeat != 0 {
		t.Fatalf("after added kong phase=%d acting=%d turn=%d afterKong=%d", current.Phase, current.ActingSeat, current.TurnSeq, current.AfterKongSeat)
	}
	if len(dealer.Tiles) != 11 || len(dealer.Melds) != 1 {
		t.Fatalf("after added kong tiles=%d melds=%d", len(dealer.Tiles), len(dealer.Melds))
	}
	meld := dealer.Melds[0]
	if meld.Kind != constant.MeldKindKongAdded || len(meld.Tiles) != 4 || meld.FromSeat != 1 {
		t.Fatalf("unexpected meld: %+v", meld)
	}
	if current.Wall.Remaining() != 54 {
		t.Fatalf("wall remaining = %d, want 54", current.Wall.Remaining())
	}
	if len(current.ScoreLedger) != 3 {
		t.Fatalf("score ledger = %d entries, want 3", len(current.ScoreLedger))
	}
	for _, transfer := range current.ScoreLedger {
		if transfer.ToSeat != 0 || transfer.FromSeat == 0 || transfer.Amount != 1 || transfer.Kind != constant.ScoreKindKongAdded {
			t.Fatalf("unexpected transfer: %+v", transfer)
		}
	}
	if f.rec.count(constant.EventKindMeldFormed) != 1 {
		t.Fatalf("meld formed events = %d, want 1", f.rec.count(constant.EventKindMeldFormed))
	}
	assertConservation(t, f.table)
}

func TestSichuanRobKong(t *testing.T) {
	wall := riggedWall(t, specHands(t, addedKongHand, robWaitHand, tongHandA, tongHandB), tile(constant.SuitTiao, 6), tile(constant.SuitTiao, 7))
	f := newFixtureWithRules(t, rule.NewSichuan(), func() (*entity.Wall, svchand.Error) {
		return wall, nil
	})
	f.startHand(t, "hand-1", testNow)
	dealer := f.table.Hand.Players[0]
	dealer.Tiles = removeTiles(t, dealer.Tiles, tile(constant.SuitWan, 2), 3)
	dealer.Melds = append(dealer.Melds, entity.Meld{
		Kind:     constant.MeldKindPong,
		Tiles:    []entity.Tile{tile(constant.SuitWan, 2), tile(constant.SuitWan, 2), tile(constant.SuitWan, 2)},
		FromSeat: 1,
	})
	f.dingqueAll(t, testNow, constant.SuitTong)
	current := f.table.Hand

	requireClaimOption(t, current.TurnOptions, constant.ClaimKindAddedKong, tile(constant.SuitWan, 2))
	requireNoError(t, f.actions.Claim(f.table, 0, "", constant.ClaimKindAddedKong, tile(constant.SuitWan, 2), testNow, f.rec))

	if current.Phase != constant.HandPhaseClaiming {
		t.Fatalf("phase after added kong claim = %d, want claiming", current.Phase)
	}
	window := current.ClaimWindow
	if window == nil || !window.RobKong || window.AfterKong || window.FromSeat != 0 || !window.Tile.Equal(tile(constant.SuitWan, 2)) {
		t.Fatalf("unexpected rob window: %+v", window)
	}
	requireSeats(t, window.Eligible, 1)
	option := requireClaimOption(t, window.Options[1], constant.ClaimKindHu, tile(constant.SuitWan, 2))
	requireFan(t, option.Fans, "抢杠胡")
	if countTile(dealer.Tiles, tile(constant.SuitWan, 2)) != 1 || len(dealer.Melds) != 1 || dealer.Melds[0].Kind != constant.MeldKindPong {
		t.Fatalf("fourth tile moved before resolution: tiles=%d melds=%+v", len(dealer.Tiles), dealer.Melds)
	}

	requireNoError(t, f.actions.Claim(f.table, 1, window.Id, constant.ClaimKindHu, tile(constant.SuitWan, 2), testNow+1, f.rec))

	if len(current.Wins) != 1 || !current.Players[1].Won {
		t.Fatalf("rob kong win missing: wins=%d won=%v", len(current.Wins), current.Players[1].Won)
	}
	win := current.Wins[0]
	if !win.RobKong || win.SelfDraw || win.FromSeat != 0 || !win.Tile.Equal(tile(constant.SuitWan, 2)) {
		t.Fatalf("unexpected rob win: %+v", win)
	}
	if win.FanTotal != 3 || win.Multiplier != 4 {
		t.Fatalf("rob fan=%d multiplier=%d, want 3/4", win.FanTotal, win.Multiplier)
	}
	requireFan(t, win.Fans, "抢杠胡")
	if countTile(dealer.Tiles, tile(constant.SuitWan, 2)) != 0 {
		t.Fatal("robbed tile still in konger hand")
	}
	if len(dealer.Melds) != 1 || dealer.Melds[0].Kind != constant.MeldKindPong {
		t.Fatalf("kong should not complete after rob: %+v", dealer.Melds)
	}
	if len(current.WinTiles) != 1 || !current.WinTiles[0].Equal(tile(constant.SuitWan, 2)) {
		t.Fatalf("win tiles = %+v", current.WinTiles)
	}
	if len(current.ScoreLedger) != 1 {
		t.Fatalf("score ledger = %d entries, want 1", len(current.ScoreLedger))
	}
	transfer := current.ScoreLedger[0]
	if transfer.FromSeat != 0 || transfer.ToSeat != 1 || transfer.Amount != 4 || transfer.Kind != constant.ScoreKindHu {
		t.Fatalf("unexpected transfer: %+v", transfer)
	}
	if current.Phase != constant.HandPhasePlaying || current.ActingSeat != 2 || current.TurnSeq != 2 {
		t.Fatalf("after rob phase=%d acting=%d turn=%d", current.Phase, current.ActingSeat, current.TurnSeq)
	}
	if len(dealer.Tiles) != 10 || current.Wall.Remaining() != 54 {
		t.Fatalf("dealer hand=%d wall=%d, want 10/54", len(dealer.Tiles), current.Wall.Remaining())
	}
	if f.rec.count(constant.EventKindMeldFormed) != 0 {
		t.Fatalf("meld formed events = %d, want 0", f.rec.count(constant.EventKindMeldFormed))
	}
	assertConservation(t, f.table)
}

func TestSichuanEmptyWallDiscardSettlesWithoutPong(t *testing.T) {
	wall := riggedWall(t, specHands(t, pongDealerHand, pongHand, tongHandA, tongHandB), tile(constant.SuitTiao, 9))
	f := newFixtureWithRules(t, rule.NewSichuan(), func() (*entity.Wall, svchand.Error) {
		return wall, nil
	})
	f.startHand(t, "hand-1", testNow)
	f.dingqueAll(t, testNow, constant.SuitTong)
	current := f.table.Hand
	current.Wall = &entity.Wall{Tiles: []entity.Tile{}}

	requireNoError(t, f.actions.Discard(f.table, 0, tile(constant.SuitWan, 5), false, testNow, f.rec))
	if current.ClaimWindow != nil || len(current.Players[1].Melds) != 0 {
		t.Fatal("last discard offered a Pong after the wall ran out")
	}
	if current.Phase != constant.HandPhaseEnded || current.EndReason != constant.HandEndReasonWallEmpty {
		t.Fatalf("phase=%d reason=%d, want ended/wallEmpty", current.Phase, current.EndReason)
	}
	settlement := f.settle.LastSettlement(current.Id)
	if settlement == nil || settlement.Reason != constant.HandEndReasonWallEmpty || len(settlement.Entries) != constant.SeatCount {
		t.Fatalf("unexpected settlement: %+v", settlement)
	}
	requireZeroSum(t, settlementDeltas(settlement))
}
