package table

import (
	"context"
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
		Id:         "hand-claim",
		Phase:      constant.HandPhasePlaying,
		Wall:       entity.NewWall(),
		DealerSeat: 0,
		ActingSeat: 0,
		TurnOptions: []entity.ClaimOption{{
			Kind:       constant.ClaimKindHu,
			Tile:       winTile,
			FromSeat:   -1,
			FanTotal:   2,
			Multiplier: 2,
		}},
		Players: map[int]*entity.HandPlayer{
			0: {
				UserId: 100,
				Tiles:  []entity.Tile{claimTile(constant.SuitWan, 1), claimTile(constant.SuitWan, 2), claimTile(constant.SuitWan, 3)},
				Melds:  []entity.Meld{{Kind: constant.MeldKindKongConcealed, Tiles: []entity.Tile{claimTile(constant.SuitTong, 9), claimTile(constant.SuitTong, 9), claimTile(constant.SuitTong, 9), claimTile(constant.SuitTong, 9)}, FromSeat: -1}},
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
		},
	}
	table.Hand = hand
	projector := NewProjector(nil, botprofile.New())
	ctx := context.Background()

	actingView := projector.Project(ctx, table, 100, 1, 1, 1000, false, nil, nil, nil)
	if len(actingView.Hand.TurnOptions) != 1 {
		t.Fatalf("acting viewer turn options = %+v", actingView.Hand.TurnOptions)
	}
	if len(actingView.Hand.Wins) != 1 || len(actingView.Hand.Scoreboard) != constant.SeatCount {
		t.Fatalf("wins=%d scoreboard=%d", len(actingView.Hand.Wins), len(actingView.Hand.Scoreboard))
	}
	wantBoard := []int64{4, -2, -2, 0}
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

	otherView := projector.Project(ctx, table, 101, 1, 1, 1000, false, nil, nil, nil)
	if len(otherView.Hand.TurnOptions) != 0 {
		t.Fatalf("non acting viewer turn options = %+v", otherView.Hand.TurnOptions)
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
		claimantView.Hand.ClaimWindow.Options[0].Kind != constant.ClaimKindPong {
		t.Fatalf("unexpected claimant window: %+v", claimantView.Hand.ClaimWindow)
	}
	respondedView := projector.Project(ctx, table, 102, 1, 1, 1000, false, nil, nil, nil)
	if !respondedView.Hand.ClaimWindow.Responded || respondedView.Hand.ClaimWindow.MyResponse != constant.ClaimKindHu {
		t.Fatalf("responded state missing: %+v", respondedView.Hand.ClaimWindow)
	}
	if len(respondedView.Hand.ClaimWindow.Options) != 0 {
		t.Fatalf("responded viewer still sees options: %+v", respondedView.Hand.ClaimWindow.Options)
	}
	bystanderView := projector.Project(ctx, table, 103, 1, 1, 1000, false, nil, nil, nil)
	if bystanderView.Hand.ClaimWindow == nil || len(bystanderView.Hand.ClaimWindow.Options) != 0 {
		t.Fatalf("bystander sees options: %+v", bystanderView.Hand.ClaimWindow)
	}

	hand.Phase = constant.HandPhaseEnded
	hand.ClaimWindow = nil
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
	endedView := projector.Project(ctx, table, 103, 1, 1, 1000, false, settlement, nil, nil)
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
}
