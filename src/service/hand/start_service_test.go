package hand_test

import (
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	svchand "mahjong/src/service/hand"
)

func TestStartHandDealsFourPlayers(t *testing.T) {
	f := newFixture(t, 1)
	f.startHand(t, "hand-1", testNow)

	current := f.table.Hand
	if current == nil {
		t.Fatal("hand not created")
	}
	if current.Phase != constant.HandPhaseDingque {
		t.Fatalf("phase = %d, want dingque", current.Phase)
	}
	if current.ActingSeat != -1 {
		t.Fatalf("acting seat = %d, want -1 during dingque", current.ActingSeat)
	}
	if current.DealerSeat != 0 || f.table.DealerSeat != 0 {
		t.Fatalf("dealer = %d/%d, want seat 0", current.DealerSeat, f.table.DealerSeat)
	}
	if f.table.Status != constant.TableStatusRunning {
		t.Fatalf("table status = %d, want running", f.table.Status)
	}
	if got := current.Wall.Remaining(); got != constant.WallSize-constant.SeatCount*constant.HandSize {
		t.Fatalf("wall remaining = %d, want %d", got, constant.WallSize-constant.SeatCount*constant.HandSize)
	}
	if got := current.DingqueDeadline; got != testNow+constant.DingqueTimeoutSeconds {
		t.Fatalf("dingque deadline = %d", got)
	}

	for seat := 0; seat < constant.SeatCount; seat++ {
		player := current.Players[seat]
		if player == nil {
			t.Fatalf("seat %d missing hand player", seat)
		}
		if player.UserId != int64(100+seat) {
			t.Fatalf("seat %d user = %d", seat, player.UserId)
		}
		if player.IsBot {
			t.Fatalf("seat %d should be human", seat)
		}
		if len(player.Tiles) != constant.HandSize {
			t.Fatalf("seat %d tiles = %d, want %d", seat, len(player.Tiles), constant.HandSize)
		}
		if !isSorted(player.Tiles) {
			t.Fatalf("seat %d tiles are not sorted: %v", seat, player.Tiles)
		}
		for _, current := range player.Tiles {
			if !current.Valid() {
				t.Fatalf("seat %d has invalid tile %+v", seat, current)
			}
		}
	}
	assertConservation(t, f.table)

	if got := f.rec.count(constant.EventKindHandStarted); got != 1 {
		t.Fatalf("hand started events = %d, want 1", got)
	}
	if got := f.rec.count(constant.EventKindTilesDealt); got != constant.SeatCount {
		t.Fatalf("tiles dealt events = %d, want %d", got, constant.SeatCount)
	}
	if len(f.rec.events) == 0 || f.rec.events[0].kind != constant.EventKindHandStarted {
		t.Fatal("first event should be hand started")
	}

	started, ok := f.rec.lastPayload(constant.EventKindHandStarted).(*value.HandStartedEvent)
	if !ok {
		t.Fatal("hand started payload has unexpected type")
	}
	if started.HandId != "hand-1" || started.DealerSeat != 0 || started.HandSize != constant.HandSize {
		t.Fatalf("unexpected hand started payload: %+v", started)
	}
	if started.WallRemaining != current.Wall.Remaining() {
		t.Fatalf("hand started wall = %d, want %d", started.WallRemaining, current.Wall.Remaining())
	}

	dealtPayloads := f.rec.payloads(constant.EventKindTilesDealt)
	for seat, payload := range dealtPayloads {
		dealt, ok := payload.(*value.TilesDealtEvent)
		if !ok {
			t.Fatalf("tiles dealt payload %d has unexpected type", seat)
		}
		if dealt.SeatIndex != seat {
			t.Fatalf("tiles dealt seat = %d, want %d", dealt.SeatIndex, seat)
		}
		if !sameTiles(dealt.Tiles, current.Players[seat].Tiles) {
			t.Fatalf("tiles dealt for seat %d do not match hand", seat)
		}
	}

	requireCode(t, f.start.Start(f.table, "hand-again", testNow+1, f.rec), status_code.ActionNotAllowed)
}

func TestStartHandRotatesDealerOnNextHand(t *testing.T) {
	f := newFixture(t, 2)
	f.startHand(t, "hand-1", testNow)
	f.dingqueAll(t, testNow, constant.SuitWan)

	if _, err := f.settle.Settle(f.table, constant.HandEndReasonTableClosed, testNow+1, f.rec); err != nil {
		t.Fatalf("settle first hand: %v", err)
	}
	f.startHand(t, "hand-2", testNow+2)

	current := f.table.Hand
	if current.Id != "hand-2" {
		t.Fatalf("hand id = %s, want hand-2", current.Id)
	}
	if current.Phase != constant.HandPhaseDingque {
		t.Fatalf("second hand phase = %d, want dingque", current.Phase)
	}
	if current.DealerSeat != 1 || f.table.DealerSeat != 1 {
		t.Fatalf("second hand dealer = %d/%d, want seat 1", current.DealerSeat, f.table.DealerSeat)
	}
	if got := current.Wall.Remaining(); got != constant.WallSize-constant.SeatCount*constant.HandSize {
		t.Fatalf("second hand wall = %d", got)
	}
	requireCode(t, f.start.Start(f.table, "hand-3", testNow+3, f.rec), status_code.ActionNotAllowed)
}

func TestPhysicalOpeningCutsWallAndDealerJumpsTiles(t *testing.T) {
	wall := entity.NewWall()
	wall.ShuffleWith(29)
	const dealer = 2
	const handID = "physical-hand"
	// 5+5 counts from seat 2 to seat 3, then skips five two-tile stacks.
	const cut = 92
	order := append([]entity.Tile(nil), wall.Tiles[cut:]...)
	order = append(order, wall.Tiles[:cut]...)
	f := newFixtureWithWall(t, func() (*entity.Wall, svchand.Error) { return wall, nil })
	f.table.PreHand = &entity.PreHand{
		HandId: handID, Stage: constant.PreHandDiceComplete, DealerSeat: dealer,
		Rolls: []entity.DiceRoll{{SeatIndex: dealer, Stage: constant.PreHandRollExchange, Dice: [2]int{5, 5}}},
	}
	requireNoError(t, f.start.StartExchange(f.table, handID, testNow, f.rec))
	current := f.table.Hand
	if current.Phase != constant.HandPhaseExchange || current.DealerSeat != dealer || wall.Remaining() != 55 {
		t.Fatalf("physical opening phase=%d dealer=%d wall=%d", current.Phase, current.DealerSeat, wall.Remaining())
	}
	if current.ExchangeDeadline != testNow+constant.ExchangeTimeoutSeconds {
		t.Fatalf("exchange deadline = %d", current.ExchangeDeadline)
	}
	for offset := 0; offset < constant.SeatCount; offset++ {
		seat := (dealer + offset) % constant.SeatCount
		start := 4 * offset
		want := append([]entity.Tile(nil), order[start:start+4]...)
		want = append(want, order[start+16:start+20]...)
		want = append(want, order[start+32:start+36]...)
		want = append(want, order[48+offset])
		if seat == dealer {
			want = append(want, order[52])
		}
		entity.SortTiles(want)
		if got := current.Players[seat].Tiles; !sameTiles(got, want) {
			t.Fatalf("seat %d dealt tiles = %v, want %v", seat, got, want)
		}
	}
	lastDrawn := current.Players[dealer].LastDrawn
	if lastDrawn == nil || !lastDrawn.Equal(order[52]) {
		t.Fatalf("dealer jump tile = %v, want %v", lastDrawn, order[52])
	}
	assertConservation(t, f.table)

	for seat := 0; seat < constant.SeatCount; seat++ {
		requireNoError(t, f.start.AutoExchange(f.table, seat, true, testNow, f.rec))
	}
	f.dingqueAll(t, testNow, constant.SuitWan)
	if current.ActingSeat != dealer || len(current.Players[dealer].Tiles) != constant.HandSize+1 || wall.Remaining() != 55 {
		t.Fatalf("first physical turn acting=%d dealer tiles=%d wall=%d", current.ActingSeat, len(current.Players[dealer].Tiles), wall.Remaining())
	}
	if count := f.rec.count(constant.EventKindTileDrawn); count != 0 {
		t.Fatalf("first physical turn issued %d extra draws", count)
	}
	assertConservation(t, f.table)
}

func TestStartHandRejectsInvalidInputs(t *testing.T) {
	t.Run("incomplete table", func(t *testing.T) {
		f := newFixture(t, 3)
		f.table.Seats[constant.SeatCount-1] = &entity.Seat{}
		requireCode(t, f.start.Start(f.table, "hand-1", testNow, f.rec), status_code.ActionNotAllowed)
	})

	t.Run("empty hand id", func(t *testing.T) {
		f := newFixture(t, 3)
		requireCode(t, f.start.Start(f.table, "", testNow, f.rec), status_code.ParamInvalid)
	})

	t.Run("nil table", func(t *testing.T) {
		f := newFixture(t, 3)
		requireCode(t, f.start.Start(nil, "hand-1", testNow, f.rec), status_code.ParamInvalid)
	})

	t.Run("wall factory error", func(t *testing.T) {
		f := newFixtureWithWall(t, func() (*entity.Wall, svchand.Error) {
			return nil, status_code.InternalError.ToError("wall failure")
		})
		requireCode(t, f.start.Start(f.table, "hand-1", testNow, f.rec), status_code.InternalError)
	})

	t.Run("nil wall", func(t *testing.T) {
		f := newFixtureWithWall(t, func() (*entity.Wall, svchand.Error) {
			return nil, nil
		})
		requireCode(t, f.start.Start(f.table, "hand-1", testNow, f.rec), status_code.InternalError)
	})

	t.Run("wall size mismatch", func(t *testing.T) {
		f := newFixtureWithWall(t, func() (*entity.Wall, svchand.Error) {
			return &entity.Wall{Tiles: []entity.Tile{tile(constant.SuitWan, 1)}}, nil
		})
		requireCode(t, f.start.Start(f.table, "hand-1", testNow, f.rec), status_code.InternalError)
	})
}
