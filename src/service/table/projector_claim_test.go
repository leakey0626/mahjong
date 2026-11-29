package table

import (
	"context"
	"slices"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/manager/dal/botprofile"
)

func TestProjectorClaimWinMeldAndScoreboard(t *testing.T) {
	table := &entity.Table{
		Id:         "table-claim",
		Config:     &entity.TableConfig{EnableBots: false},
		Status:     constant.TableStatusRunning,
		HostUserId: 100,
		HostSeat:   0,
		DealerSeat: 0,
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		table.Seats[seat] = &entity.Seat{UserId: int64(100 + seat), Status: constant.SeatStatusActive}
	}

	winTile := claimTile(constant.SuitTiao, 5)
	hand := &entity.Hand{
		Id:                  "hand-claim",
		Phase:               constant.HandPhasePlaying,
		Wall:                entity.NewWall(),
		DealerSeat:          0,
		ActingSeat:          0,
		Deadline:            1060,
		TurnOptionsDeadline: 1030,
		TurnOptions: []entity.ClaimOption{{
			Kind:       constant.ClaimKindHu,
			Tile:       winTile,
			FromSeat:   -1,
			FanTotal:   2,
			Multiplier: 2,
		}},
		Players: map[int]*entity.HandPlayer{
			0: {
				UserId:        100,
				Tiles:         []entity.Tile{claimTile(constant.SuitWan, 1), claimTile(constant.SuitWan, 2), claimTile(constant.SuitWan, 3)},
				ExchangeTiles: []entity.Tile{claimTile(constant.SuitTiao, 3)},
				ReceivedTiles: []entity.Tile{claimTile(constant.SuitWan, 3)},
				Melds:         []entity.Meld{{Kind: constant.MeldKindKongConcealed, Tiles: []entity.Tile{claimTile(constant.SuitTong, 9), claimTile(constant.SuitTong, 9), claimTile(constant.SuitTong, 9), claimTile(constant.SuitTong, 9)}, FromSeat: -1}},
			},
			1: {
				UserId: 101,
				Tiles:  []entity.Tile{claimTile(constant.SuitTiao, 1), claimTile(constant.SuitTiao, 2)},
				Melds:  []entity.Meld{{Kind: constant.MeldKindPong, Tiles: []entity.Tile{winTile, winTile, winTile}, FromSeat: 0}},
			},
			2: {
				UserId: 102,
				Tiles:  []entity.Tile{claimTile(constant.SuitTong, 1)},
			},
			3: {
				UserId: 103,
				Tiles:  []entity.Tile{claimTile(constant.SuitTong, 2)},
			},
		},
		Wins: []entity.Win{{
			Seat:       0,
			FromSeat:   -1,
			Tile:       winTile,
			SelfDraw:   true,
			Fans:       []entity.FanItem{{Name: "平胡", Fan: 1}, {Name: "自摸", Fan: 1}},
			FanTotal:   2,
			Multiplier: 2,
			Payers:     []int{1, 2, 3},
		}},
		WinTiles: []entity.Tile{winTile},
		ScoreLedger: []entity.ScoreTransfer{
			{FromSeat: 1, ToSeat: 0, Amount: 2, Kind: constant.ScoreKindHu},
			{FromSeat: 2, ToSeat: 0, Amount: 2, Kind: constant.ScoreKindHu},
			{FromSeat: 3, ToSeat: 0, Amount: 2, Kind: constant.ScoreKindKongConcealed},
		},
	}
	table.Hand = hand
	projector := NewProjector(nil, botprofile.New())
	ctx := context.Background()

	turnEvent := &value.TurnStartedEvent{HandId: hand.Id, SeatIndex: 0, Deadline: 1060}
	huEvent := &value.HuDeclaredEvent{HandId: hand.Id, SeatIndex: 0, Tile: winTile, Fans: hand.Wins[0].Fans, FanTotal: 2, Multiplier: 2}
	turnEvents := []value.Event{
		{Kind: constant.EventKindTurnStarted, Payload: turnEvent},
		{Kind: constant.EventKindHuDeclared, Payload: huEvent},
	}
	actingView := projector.Project(ctx, table, 100, 1, 1, 1000, false, nil, nil, turnEvents)
	if len(actingView.Hand.TurnOptions) != 1 || actingView.Hand.Deadline != 1060 ||
		actingView.Hand.TurnOptionsDeadline != 1030 || actingView.Events[0].Payload.(*value.TurnStartedEvent).Deadline != 1060 {
		t.Fatalf("acting viewer did not receive their own timer and options: %+v", actingView.Hand)
	}
	if len(actingView.Hand.Wins) != 1 || len(actingView.Hand.Scoreboard) != constant.SeatCount {
		t.Fatalf("wins=%d scoreboard=%d", len(actingView.Hand.Wins), len(actingView.Hand.Scoreboard))
	}
	wantBoard := []int64{2, 0, 0, -2}
	for seat, want := range wantBoard {
		if actingView.Hand.Scoreboard[seat].Delta != want {
			t.Fatalf("scoreboard[%d] = %d, want %d", seat, actingView.Hand.Scoreboard[seat].Delta, want)
		}
	}
	if len(actingView.Hand.Players[0].Melds) != 1 || actingView.Hand.Players[0].Melds[0].Kind != constant.MeldKindKongConcealed {
		t.Fatalf("concealed kong not visible: %+v", actingView.Hand.Players[0].Melds)
	}
	if len(actingView.Hand.Players[1].Melds) != 1 || actingView.Hand.Players[1].Melds[0].FromSeat != 0 {
		t.Fatalf("pong meld not visible: %+v", actingView.Hand.Players[1].Melds)
	}
	if len(actingView.Hand.Players[1].RevealedTiles) != 0 {
		t.Fatalf("playing seat tiles revealed: %+v", actingView.Hand.Players[1].RevealedTiles)
	}
	if actingView.Hand.Wins[0].Multiplier != 2 || actingView.Events[1].Payload.(*value.HuDeclaredEvent).FanTotal != 2 {
		t.Fatal("winner lost their private scoring details")
	}

	auto := -1
	watcher := projector.projectSnapshot(table, 999, 1, 1, 1000, false, nil, nil, turnEvents, &auto)
	if watcher.MySeat != -1 || watcher.SpectatorSeat == nil {
		t.Fatalf("automatic spectator perspective missing: %+v", watcher)
	}
	selected := hand.PlayerAt(*watcher.SpectatorSeat)
	if selected == nil || !slices.Equal(watcher.Hand.MyTiles, selected.Tiles) {
		t.Fatalf("automatic spectator perspective did not show the selected hand: %+v", watcher.Hand)
	}
	hostSeat := 0
	watcher = projector.projectSnapshot(table, 999, 1, 1, 1000, false, nil, nil, turnEvents, &hostSeat)
	if len(watcher.Hand.TurnOptions) != 0 || watcher.Hand.Deadline != 0 ||
		len(watcher.Hand.MyExchangeTiles) != 0 || len(watcher.Hand.MyReceivedTiles) != 0 ||
		len(watcher.Hand.Players[1].Melds) != 1 || !slices.Equal(watcher.Hand.MyTiles, hand.Players[0].Tiles) {
		t.Fatalf("spectator did not receive only the selected hand and public information: %+v", watcher.Hand)
	}
	switchTo := 1
	watcher = projector.projectSnapshot(table, 999, 1, 1, 1000, false, nil, nil, turnEvents, &switchTo)
	if watcher.SpectatorSeat == nil || *watcher.SpectatorSeat != 1 || !slices.Equal(watcher.Hand.MyTiles, hand.Players[1].Tiles) {
		t.Fatalf("spectator did not switch to the occupied seat: %+v", watcher)
	}
	owner := projector.projectSnapshot(table, 100, 1, 1, 1000, false, nil, nil, turnEvents, &switchTo)
	if owner.MySeat != 0 || owner.SpectatorSeat != nil || !slices.Equal(owner.Hand.MyTiles, hand.Players[0].Tiles) ||
		!slices.Equal(owner.Hand.MyExchangeTiles, hand.Players[0].ExchangeTiles) || !slices.Equal(owner.Hand.MyReceivedTiles, hand.Players[0].ReceivedTiles) {
		t.Fatalf("seated player could switch away from their own hand: %+v", owner)
	}

	otherView := projector.Project(ctx, table, 101, 1, 1, 1000, false, nil, nil, turnEvents)
	if len(otherView.Hand.TurnOptions) != 0 || otherView.Hand.Deadline != 0 ||
		otherView.Hand.TurnOptionsDeadline != 0 || otherView.Events[0].Payload.(*value.TurnStartedEvent).Deadline != 0 || turnEvent.Deadline != 1060 {
		t.Fatalf("non acting viewer received a private turn timer or options: %+v", otherView.Hand)
	}
	win := otherView.Hand.Wins[0]
	otherHu := otherView.Events[1].Payload.(*value.HuDeclaredEvent)
	if win.Tile != winTile || win.FanTotal != 0 || win.Multiplier != 0 || len(win.Fans) != 0 || len(win.Payers) != 0 ||
		otherHu.Tile != winTile || otherHu.FanTotal != 0 || otherHu.Multiplier != 0 || len(otherHu.Fans) != 0 ||
		huEvent.FanTotal != 2 || len(hand.Wins[0].Fans) == 0 {
		t.Fatalf("incorrect opponent win redaction: win=%+v event=%+v", win, otherHu)
	}

	hand.Phase = constant.HandPhaseClaiming
	hand.ActingSeat = -1
	hand.TurnOptions = nil
	hand.ClaimWindow = &entity.ClaimWindow{
		Id:       "hand-claim-1",
		FromSeat: 0,
		Tile:     claimTile(constant.SuitWan, 5),
		TurnSeq:  1,
		Deadline: 1010,
		Eligible: []int{1, 2},
		Options: map[int][]entity.ClaimOption{
			1: {{Kind: constant.ClaimKindPong, Tile: claimTile(constant.SuitWan, 5), FromSeat: 0}},
			2: {{Kind: constant.ClaimKindHu, Tile: claimTile(constant.SuitWan, 5), FromSeat: 0, FanTotal: 2, Multiplier: 2}},
		},
		Responses: map[int]entity.ClaimResponse{
			2: {Seat: 2, Kind: constant.ClaimKindHu, Tile: claimTile(constant.SuitWan, 5)},
		},
	}

	claimantView := projector.Project(ctx, table, 101, 1, 1, 1000, false, nil, nil, nil)
	if claimantView.Hand.ClaimWindow == nil {
		t.Fatal("claimant window missing")
	}
	if claimantView.Hand.ClaimWindow.Responded || len(claimantView.Hand.ClaimWindow.Options) != 1 ||
		claimantView.Hand.ClaimWindow.Deadline != 1010 || claimantView.Hand.Deadline != 0 ||
		claimantView.Hand.ClaimWindow.Options[0].Kind != constant.ClaimKindPong {
		t.Fatalf("unexpected claimant window: %+v", claimantView.Hand.ClaimWindow)
	}
	respondedView := projector.Project(ctx, table, 102, 1, 1, 1000, false, nil, nil, nil)
	if !respondedView.Hand.ClaimWindow.Responded || respondedView.Hand.ClaimWindow.MyResponse != constant.ClaimKindHu {
		t.Fatalf("responded state missing: %+v", respondedView.Hand.ClaimWindow)
	}
	if len(respondedView.Hand.ClaimWindow.Options) != 0 || respondedView.Hand.ClaimWindow.Deadline != 0 {
		t.Fatalf("responded viewer still sees options or timer: %+v", respondedView.Hand.ClaimWindow)
	}
	claimEvent := &value.ClaimWindowStartedEvent{Deadline: 1010}
	claimEvents := []value.Event{{Kind: constant.EventKindClaimWindowStarted, Payload: claimEvent}}
	for _, viewer := range []int64{103, 200} {
		bystanderView := projector.Project(ctx, table, viewer, 1, 1, 1000, false, nil, nil, claimEvents)
		if bystanderView.Hand.ClaimWindow == nil || len(bystanderView.Hand.ClaimWindow.Options) != 0 ||
			bystanderView.Hand.ClaimWindow.Deadline != 0 || bystanderView.Hand.Deadline != 0 ||
			bystanderView.Events[0].Payload.(*value.ClaimWindowStartedEvent).Deadline != 0 || claimEvent.Deadline != 1010 {
			t.Fatalf("viewer %d received private claim options or timer: %+v", viewer, bystanderView.Hand)
		}
	}

	hand.Phase = constant.HandPhaseEnded
	hand.ClaimWindow = nil
	hand.Wins = append(hand.Wins,
		entity.Win{Seat: 1, FromSeat: 3, Tile: winTile, RobKong: true},
		entity.Win{Seat: 2, FromSeat: 3, Tile: winTile, RobKong: true},
	)
	settlement := &value.Settlement{
		HandId: hand.Id,
		Reason: constant.HandEndReasonAllWon,
		Entries: []value.SettlementEntry{
			{SeatIndex: 0, DeltaCoins: 10, Won: true},
			{SeatIndex: 1, DeltaCoins: -3, Won: true},
			{SeatIndex: 2, DeltaCoins: -3, Won: true},
			{SeatIndex: 3, DeltaCoins: -4},
		},
	}
	endedView := projector.Project(ctx, table, 103, 1, 1, 1000, false, settlement, nil, turnEvents)
	if endedView.Hand.Settlement == nil || len(endedView.Hand.Settlement.Entries) != constant.SeatCount {
		t.Fatalf("settlement missing from ended view: %+v", endedView.Hand.Settlement)
	}
	wantEndedBoard := []int64{10, -3, -3, -4}
	for seat, want := range wantEndedBoard {
		if endedView.Hand.Scoreboard[seat].Delta != want {
			t.Fatalf("ended scoreboard[%d] = %d, want %d", seat, endedView.Hand.Scoreboard[seat].Delta, want)
		}
		if len(endedView.Hand.Players[seat].RevealedTiles) == 0 {
			t.Fatalf("ended hand seat %d not revealed", seat)
		}
	}
	if len(endedView.Hand.Players[0].RevealedTiles) != len(hand.Players[0].Tiles) {
		t.Fatal("self-draw tile was appended again")
	}
	for _, seat := range []int{1, 2} {
		tiles := endedView.Hand.Players[seat].RevealedTiles
		if len(tiles) != len(hand.Players[seat].Tiles)+1 || tiles[len(tiles)-1] != winTile {
			t.Fatalf("seat %d did not reveal the shared winning tile: %v", seat, tiles)
		}
	}
	if endedView.Hand.Wins[0].Multiplier != 2 || endedView.Events[1].Payload.(*value.HuDeclaredEvent).FanTotal != 2 {
		t.Fatal("ended view did not restore winner scoring details")
	}
}
