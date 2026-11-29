package converter

import (
	"encoding/json"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/protocol/httpapi"
)

func TestToScoreItemsDTOKeepsSeatZero(t *testing.T) {
	firstSeat := 0
	items := toScoreItemsDTO([]value.ScoreItem{
		{Kind: constant.ScoreKindHu, Amount: 2, CounterpartySeat: &firstSeat},
		{Kind: constant.ScoreKindZimo, Amount: -4},
	})
	data, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	const want = `[{"kind":4,"amount":2,"counterparty_seat":0},{"kind":5,"amount":-4}]`
	if string(data) != want {
		t.Fatalf("score items = %s, want %s", data, want)
	}
}

func TestTableViewAdvertisesFixedTiming(t *testing.T) {
	view := ToTableView(&value.TableView{Config: &entity.TableConfig{}})
	config := view.Config
	if config.DiceTimeoutSeconds != 15 || config.ExchangeTimeoutSeconds != 60 ||
		config.DingqueTimeoutSeconds != 30 || config.ActionTimeoutSeconds != 60 ||
		config.ClaimTimeoutSeconds != 30 {
		t.Fatalf("unexpected table timing: %+v", config)
	}
}

func TestToTableViewClaimDetails(t *testing.T) {
	tile := entity.Tile{Suit: constant.SuitTiao, Rank: 5}
	view := &value.TableView{
		TableId: "t1",
		Hand: &value.HandView{
			HandId: "h1",
			Wins: []value.Win{{
				Seat:       0,
				FromSeat:   -1,
				Tile:       tile,
				SelfDraw:   true,
				AfterKong:  true,
				Fans:       []value.FanItem{{Name: "自摸", Fan: 1}},
				FanTotal:   3,
				Multiplier: 4,
				Payers:     []int{1, 2, 3},
			}},
			TurnOptions: []value.ClaimOption{{
				Kind:       constant.ClaimKindHu,
				Tile:       tile,
				FromSeat:   -1,
				Fans:       []value.FanItem{{Name: "门清", Fan: 1}},
				FanTotal:   2,
				Multiplier: 2,
			}},
			Scoreboard: []value.ScoreboardEntry{
				{SeatIndex: 0, Delta: 12},
				{SeatIndex: 1, Delta: -4},
			},
			Players: []value.HandPlayerView{{
				SeatIndex: 0,
				IsWon:     true,
				Melds: []value.MeldView{{
					Kind:     constant.MeldKindKongConcealed,
					Tiles:    []entity.Tile{tile, tile, tile, tile},
					FromSeat: -1,
				}},
				RevealedTiles: []entity.Tile{tile},
			}},
			ClaimWindow: &value.ClaimWindowView{
				HandId:     "h1",
				WindowId:   "h1-1-1",
				FromSeat:   0,
				Tile:       tile,
				TurnSeq:    3,
				RobKong:    true,
				Deadline:   100,
				Responded:  true,
				MyResponse: constant.ClaimKindHu,
				Options: []value.ClaimOption{{
					Kind:       constant.ClaimKindHu,
					Tile:       tile,
					FromSeat:   0,
					Fans:       []value.FanItem{{Name: "清一色", Fan: 3}},
					FanTotal:   4,
					Multiplier: 8,
				}},
			},
			Settlement: &value.Settlement{
				HandId: "h1",
				Reason: constant.HandEndReasonWallEmpty,
				Entries: []value.SettlementEntry{
					{
						SeatIndex:  0,
						Won:        true,
						DeltaCoins: 12,
						FanTotal:   3,
						Multiplier: 4,
						Fans:       []value.FanItem{{Name: "自摸", Fan: 1}},
						Items:      []value.ScoreItem{{Kind: constant.ScoreKindZimo, Amount: 12}},
					},
					{
						SeatIndex:      1,
						DeltaCoins:     -12,
						HuaZhu:         true,
						Tings:          []entity.Tile{tile},
						TingFanTotal:   2,
						TingMultiplier: 2,
						Items:          []value.ScoreItem{{Kind: constant.ScoreKindCheckHuazhu, Amount: -12}},
					},
				},
			},
		},
	}

	dto := ToTableView(view)
	if dto == nil || dto.Hand == nil {
		t.Fatal("hand dto missing")
	}
	hand := dto.Hand
	if len(hand.Wins) != 1 {
		t.Fatalf("wins = %+v", hand.Wins)
	}
	win := hand.Wins[0]
	if win.Seat != 0 || win.FromSeat != -1 || win.Tile.Suit != int64(constant.SuitTiao) || win.Tile.Rank != 5 ||
		!win.SelfDraw || win.RobKong || !win.AfterKong || win.LastTile ||
		win.FanTotal != 3 || win.Multiplier != 4 || len(win.Fans) != 1 || win.Fans[0].Name != "自摸" || len(win.Payers) != 3 {
		t.Fatalf("win dto = %+v", win)
	}
	if len(hand.TurnOptions) != 1 || hand.TurnOptions[0].Kind != int64(constant.ClaimKindHu) ||
		hand.TurnOptions[0].FanTotal != 2 || hand.TurnOptions[0].Multiplier != 2 || len(hand.TurnOptions[0].Fans) != 1 {
		t.Fatalf("turn options = %+v", hand.TurnOptions)
	}
	if len(hand.Scoreboard) != 2 || hand.Scoreboard[0].Delta != 12 || hand.Scoreboard[1].Delta != -4 {
		t.Fatalf("scoreboard = %+v", hand.Scoreboard)
	}
	if len(hand.Players) != 1 {
		t.Fatalf("players = %+v", hand.Players)
	}
	player := hand.Players[0]
	if !player.IsWon || len(player.Melds) != 1 || player.Melds[0].Kind != int64(constant.MeldKindKongConcealed) ||
		player.Melds[0].FromSeat != -1 || len(player.Melds[0].Tiles) != 4 || len(player.RevealedTiles) != 1 {
		t.Fatalf("player dto = %+v", player)
	}
	window := hand.ClaimWindow
	if window == nil || window.WindowId != "h1-1-1" || window.TurnSeq != 3 || !window.RobKong ||
		!window.Responded || window.MyResponse != int64(constant.ClaimKindHu) || len(window.Options) != 1 ||
		window.Options[0].Multiplier != 8 || len(window.Options[0].Fans) != 1 {
		t.Fatalf("claim window = %+v", window)
	}
	if hand.Settlement == nil || len(hand.Settlement.Entries) != 2 {
		t.Fatalf("settlement = %+v", hand.Settlement)
	}
	first := hand.Settlement.Entries[0]
	if !first.Won || first.FanTotal != 3 || first.Multiplier != 4 || len(first.Items) != 1 ||
		first.Items[0].Kind != int64(constant.ScoreKindZimo) || first.Items[0].Amount != 12 {
		t.Fatalf("won entry = %+v", first)
	}
	second := hand.Settlement.Entries[1]
	if !second.HuaZhu || len(second.Tings) != 1 || second.TingFanTotal != 2 || second.TingMultiplier != 2 ||
		len(second.Items) != 1 || second.Items[0].Kind != int64(constant.ScoreKindCheckHuazhu) || second.Items[0].Amount != -12 {
		t.Fatalf("check entry = %+v", second)
	}
}

func TestToEventPayloadClaimEvents(t *testing.T) {
	tile := entity.Tile{Suit: constant.SuitWan, Rank: 5}

	window, ok := toEventPayload(&value.ClaimWindowStartedEvent{
		HandId:   "h1",
		WindowId: "h1-1-1",
		FromSeat: 1,
		Tile:     tile,
		TurnSeq:  7,
		RobKong:  true,
		Deadline: 99,
	}).(httpapi.ClaimWindowStartedPayload)
	if !ok {
		t.Fatal("claim window payload type mismatch")
	}
	if window.WindowId != "h1-1-1" || window.FromSeat != 1 || window.TurnSeq != 7 || !window.RobKong ||
		window.Tile.Suit != int64(constant.SuitWan) || window.Tile.Rank != 5 || window.Deadline != 99 {
		t.Fatalf("claim window payload = %+v", window)
	}

	resolved, ok := toEventPayload(&value.ClaimResolvedEvent{
		HandId:    "h1",
		WindowId:  "h1-1-1",
		FromSeat:  1,
		Tile:      tile,
		SeatIndex: 2,
		Kind:      constant.ClaimKindPong,
	}).(httpapi.ClaimResolvedPayload)
	if !ok {
		t.Fatal("claim resolved payload type mismatch")
	}
	if resolved.WindowId != "h1-1-1" || resolved.FromSeat != 1 || resolved.SeatIndex != 2 ||
		resolved.Kind != int64(constant.ClaimKindPong) || resolved.AllPass || resolved.Tile.Rank != 5 {
		t.Fatalf("claim resolved payload = %+v", resolved)
	}

	passed, ok := toEventPayload(&value.ClaimResolvedEvent{
		HandId:    "h1",
		WindowId:  "h1-1-1",
		FromSeat:  1,
		Tile:      tile,
		SeatIndex: -1,
		AllPass:   true,
	}).(httpapi.ClaimResolvedPayload)
	if !ok || !passed.AllPass || passed.SeatIndex != -1 {
		t.Fatalf("all pass payload = %+v", passed)
	}

	meld, ok := toEventPayload(&value.MeldFormedEvent{
		HandId:    "h1",
		SeatIndex: 1,
		Kind:      constant.MeldKindKongExposed,
		Tiles:     []entity.Tile{tile, tile, tile, tile},
		FromSeat:  0,
	}).(httpapi.MeldFormedPayload)
	if !ok {
		t.Fatal("meld payload type mismatch")
	}
	if meld.Kind != int64(constant.MeldKindKongExposed) || meld.FromSeat != 0 || len(meld.Tiles) != 4 {
		t.Fatalf("meld payload = %+v", meld)
	}

	hu, ok := toEventPayload(&value.HuDeclaredEvent{
		HandId:     "h1",
		SeatIndex:  2,
		FromSeat:   1,
		Tile:       tile,
		RobKong:    true,
		AfterKong:  true,
		LastTile:   true,
		Fans:       []value.FanItem{{Name: "抢杠胡", Fan: 1}},
		FanTotal:   4,
		Multiplier: 8,
	}).(httpapi.HuDeclaredPayload)
	if !ok {
		t.Fatal("hu payload type mismatch")
	}
	if hu.SeatIndex != 2 || hu.FromSeat != 1 || hu.SelfDraw || !hu.RobKong || !hu.AfterKong || !hu.LastTile ||
		hu.FanTotal != 4 || hu.Multiplier != 8 || len(hu.Fans) != 1 || hu.Fans[0].Name != "抢杠胡" || hu.Tile.Rank != 5 {
		t.Fatalf("hu payload = %+v", hu)
	}
}
