package bot

import (
	"slices"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

func tile(suit constant.Suit, rank int) entity.Tile {
	return entity.Tile{Suit: suit, Rank: constant.Rank(rank)}
}

func tilesOf(suit constant.Suit, ranks ...int) []entity.Tile {
	result := make([]entity.Tile, 0, len(ranks))
	for _, rank := range ranks {
		result = append(result, tile(suit, rank))
	}
	return result
}

func testWall() *entity.Wall {
	wall := entity.NewWall()
	wall.Draw()
	wall.Draw()
	return wall
}

func testObservationHand() *entity.Hand {
	own := entity.Tile{Suit: constant.SuitWan, Rank: 1}
	window := &entity.ClaimWindow{
		Id: "w1", FromSeat: 1, Tile: entity.Tile{Suit: constant.SuitWan, Rank: 2},
		TurnSeq: 7, Deadline: 80, Eligible: []int{0, 1},
		Options: map[int][]entity.ClaimOption{
			0: {{Kind: constant.ClaimKindHu, Tile: entity.Tile{Suit: constant.SuitWan, Rank: 2}, FanTotal: 3, Fans: []entity.FanItem{{Name: "ping", Fan: 1}}}},
			1: {{Kind: constant.ClaimKindPong, Tile: entity.Tile{Suit: constant.SuitWan, Rank: 2}}},
		},
		Responses: map[int]entity.ClaimResponse{2: {Seat: 2, Kind: constant.ClaimKindPass}},
	}
	return &entity.Hand{
		Id: "h1", Phase: constant.HandPhaseClaiming, Wall: testWall(),
		DealerSeat: 0, ActingSeat: 1, TurnSeq: 7, Deadline: 99,
		Players: map[int]*entity.HandPlayer{
			0: {
				UserId: 101, Tiles: []entity.Tile{own}, DingqueSuit: constant.SuitTiao, HasDingque: true,
				Melds: []entity.Meld{{Kind: constant.MeldKindPong, Tiles: []entity.Tile{own, own, own}, FromSeat: 1}},
			},
			1: {UserId: 102, Tiles: []entity.Tile{{Suit: constant.SuitTong, Rank: 9}}, DingqueSuit: constant.SuitWan, HasDingque: true},
			2: {UserId: 103, Tiles: []entity.Tile{{Suit: constant.SuitTong, Rank: 1}}, DingqueSuit: constant.SuitTiao, HasDingque: true, Won: true},
		},
		Discards:    [constant.SeatCount][]entity.Tile{1: {{Suit: constant.SuitTong, Rank: 5}}},
		LastDiscard: &entity.Discard{Seat: 1, Tile: entity.Tile{Suit: constant.SuitTong, Rank: 5}, TurnSeq: 7},
		WinTiles:    []entity.Tile{{Suit: constant.SuitTong, Rank: 3}},
		Wins: []entity.Win{{
			Seat: 0, FromSeat: 1, Tile: own, Fans: []entity.FanItem{{Name: "dianpao", Fan: 2}}, FanTotal: 2, Multiplier: 2, Payers: []int{1},
		}},
		ScoreLedger: []entity.ScoreTransfer{
			{FromSeat: 1, ToSeat: 0, Amount: 4, Kind: constant.ScoreKindHu},
			{FromSeat: 1, ToSeat: 0, Amount: 2, Kind: constant.ScoreKindKongConcealed},
		},
		ClaimWindow:   window,
		AfterKongSeat: 0,
	}
}

func TestObserve(t *testing.T) {
	hand := testObservationHand()
	table := &entity.Table{Id: "t1", DealerSeat: 0}
	table.Seats[0] = &entity.Seat{UserId: 101, Status: constant.SeatStatusActive}

	observation := Observe(table, hand, 0)
	if observation.TableId != "t1" || observation.HandId != "h1" || observation.Seat != 0 || observation.UserId != 101 {
		t.Fatalf("unexpected identity %+v", observation)
	}
	if observation.Phase != constant.HandPhaseClaiming || observation.TurnSeq != 7 || observation.WallRemaining != 106 {
		t.Fatalf("unexpected hand summary %+v", observation)
	}
	if len(observation.OwnTiles) != 1 || !observation.OwnTiles[0].Equal(hand.Players[0].Tiles[0]) {
		t.Fatalf("own tiles = %v", observation.OwnTiles)
	}
	if len(observation.OwnMelds) != 1 || len(observation.Melds[0]) != 1 || len(observation.Melds[1]) != 0 {
		t.Fatalf("melds = %v own %v", observation.Melds, observation.OwnMelds)
	}
	if observation.OwnDingqueSuit != constant.SuitTiao || !observation.OwnHasDingque {
		t.Fatalf("own dingque = %v %v", observation.OwnDingqueSuit, observation.OwnHasDingque)
	}
	if observation.SeatDingqueSuit[1] != constant.SuitWan || observation.SeatDingqueSuit[2] != constant.SuitTiao {
		t.Fatalf("public dingque = %v", observation.SeatDingqueSuit)
	}
	if observation.TileCounts[1] != 1 || observation.TileCounts[2] != 1 || observation.TileCounts[0] != 1 {
		t.Fatalf("tile counts = %v", observation.TileCounts)
	}
	if !observation.Won[2] || observation.Won[0] || observation.Won[1] {
		t.Fatalf("won = %v", observation.Won)
	}
	if len(observation.Revealed[2]) != 0 || len(observation.Revealed[0]) != 0 || len(observation.Revealed[1]) != 0 {
		t.Fatalf("revealed = %v", observation.Revealed)
	}
	if len(observation.WinTiles) != 1 || len(observation.Wins) != 1 || len(observation.Wins[0].Fans) != 1 {
		t.Fatalf("wins = %v %v", observation.WinTiles, observation.Wins)
	}
	if observation.Scores[0] != 2 || observation.Scores[1] != -2 {
		t.Fatalf("scores = %v", observation.Scores)
	}
	if !observation.OwnAfterKong {
		t.Fatalf("expected own after-kong flag")
	}
	if len(observation.Discards[1]) != 1 || observation.LastDiscard == nil {
		t.Fatalf("discards = %v %v", observation.Discards, observation.LastDiscard)
	}

	window := observation.CurrentClaimWindow
	if window == nil || window.WindowId != "w1" || window.FromSeat != 1 {
		t.Fatalf("claim window = %+v", window)
	}
	if len(window.MyOptions) != 1 || window.MyOptions[0].Kind != constant.ClaimKindHu {
		t.Fatalf("my options = %+v", window.MyOptions)
	}
	if window.Responded {
		t.Fatalf("seat 0 should not have responded")
	}

	hand.Players[0].Tiles[0] = entity.Tile{Suit: constant.SuitTong, Rank: 9}
	hand.Players[0].Melds[0].Tiles[0] = entity.Tile{Suit: constant.SuitTong, Rank: 9}
	hand.Wins[0].Fans[0].Name = "changed"
	hand.Wins[0].Payers[0] = 3
	hand.ClaimWindow.Options[0][0].Fans[0].Name = "changed"
	hand.Discards[1][0] = entity.Tile{Suit: constant.SuitTong, Rank: 8}
	hand.WinTiles[0] = entity.Tile{Suit: constant.SuitTong, Rank: 8}
	hand.LastDiscard.Tile = entity.Tile{Suit: constant.SuitTong, Rank: 8}
	if !observation.OwnTiles[0].Equal(entity.Tile{Suit: constant.SuitWan, Rank: 1}) ||
		!observation.OwnMelds[0].Tiles[0].Equal(entity.Tile{Suit: constant.SuitWan, Rank: 1}) ||
		!observation.Melds[0][0].Tiles[0].Equal(entity.Tile{Suit: constant.SuitWan, Rank: 1}) {
		t.Fatalf("tiles are not deep copied")
	}
	if observation.Wins[0].Fans[0].Name != "dianpao" || observation.Wins[0].Payers[0] != 1 {
		t.Fatalf("win is not deep copied")
	}
	if window.MyOptions[0].Fans[0].Name != "ping" {
		t.Fatalf("claim option fans are not deep copied")
	}
	if !observation.Discards[1][0].Equal(entity.Tile{Suit: constant.SuitTong, Rank: 5}) ||
		!observation.WinTiles[0].Equal(entity.Tile{Suit: constant.SuitTong, Rank: 3}) ||
		!observation.LastDiscard.Tile.Equal(entity.Tile{Suit: constant.SuitTong, Rank: 5}) {
		t.Fatalf("public tiles are not deep copied")
	}

	unknown := Observe(table, hand, 1)
	if unknown.CurrentClaimWindow == nil || len(unknown.CurrentClaimWindow.MyOptions) != 1 ||
		unknown.CurrentClaimWindow.MyOptions[0].Kind != constant.ClaimKindPong {
		t.Fatalf("seat 1 options = %+v", unknown.CurrentClaimWindow)
	}
	if len(unknown.Revealed[0]) != 0 {
		t.Fatalf("seat 0 hand leaked to seat 1")
	}
	if winner := unknown.Wins[0]; winner.Tile != hand.Wins[0].Tile || winner.FanTotal != 0 || winner.Multiplier != 0 || len(winner.Fans) != 0 || len(winner.Payers) != 0 {
		t.Fatalf("seat 0 win details leaked to seat 1: %+v", winner)
	}
	if observation := Observe(nil, nil, 0); observation.WallRemaining != 0 || observation.OwnDingqueSuit != constant.Suit(-1) {
		t.Fatalf("nil observation = %+v", observation)
	}
}

func TestObserveDingqueIsDarkUntilComplete(t *testing.T) {
	hand := testObservationHand()
	hand.Phase = constant.HandPhaseDingque
	hand.Players[2].HasDingque = false
	observation := Observe(nil, hand, 0)
	if observation.OwnDingqueSuit != constant.SuitTiao || !observation.SeatHasDingque[1] || observation.SeatDingqueSuit[1].Valid() {
		t.Fatalf("unexpected dark dingque observation: %+v", observation)
	}
}

func TestObserveIncludesOwnExchangeTilesAndPublicDiscardHistory(t *testing.T) {
	hand := testObservationHand()
	hand.ExchangeDirection = constant.ExchangeNext
	first := tile(constant.SuitWan, 2)
	claimed := tile(constant.SuitTiao, 8)
	hand.Players[0].ExchangeTiles = tilesOf(constant.SuitWan, 2, 2, 5)
	hand.Players[0].ReceivedTiles = tilesOf(constant.SuitTiao, 1, 2, 3)
	hand.Players[1].ExchangeTiles = tilesOf(constant.SuitTong, 7, 8, 9)
	hand.Players[1].ReceivedTiles = tilesOf(constant.SuitWan, 2, 2, 5)
	hand.Actions = []entity.Action{
		{Kind: constant.ActionKindDingque, Seat: 1, Suit: constant.SuitWan},
		{Kind: constant.ActionKindDiscard, Seat: 1, Tile: claimed, TurnSeq: 2},
		{Kind: constant.ActionKindDiscard, Seat: 0, Tile: first, TurnSeq: 3},
	}
	observation := Observe(nil, hand, 0)
	if observation.ExchangeDirection.Recipient(0) != 1 || len(observation.OwnSentTiles) != 3 || observation.OwnSentTiles[0] != first {
		t.Fatalf("sent exchange was not projected: %+v", observation.OwnSentTiles)
	}
	if !slices.Equal(observation.OwnReceivedTiles, hand.Players[0].ReceivedTiles) {
		t.Fatalf("seat 0 received tiles = %v, want %v", observation.OwnReceivedTiles, hand.Players[0].ReceivedTiles)
	}
	if received := Observe(nil, hand, 1).OwnReceivedTiles; !slices.Equal(received, hand.Players[1].ReceivedTiles) {
		t.Fatalf("seat 1 received tiles = %v, want %v", received, hand.Players[1].ReceivedTiles)
	}
	if len(observation.DiscardHistory) != 2 || observation.DiscardHistory[0].Tile != claimed || observation.DiscardHistory[0].TurnSeq != 2 ||
		observation.DiscardHistory[1].Seat != 0 || observation.DiscardHistory[1].Tile != first {
		t.Fatalf("unexpected history: %+v", observation.DiscardHistory)
	}
	hand.Actions[1].Tile = first
	hand.Players[0].ExchangeTiles[0] = claimed
	hand.Players[0].ReceivedTiles[0] = first
	if observation.DiscardHistory[0].Tile != claimed || observation.OwnSentTiles[0] != first ||
		observation.OwnReceivedTiles[0] != tile(constant.SuitTiao, 1) {
		t.Fatal("discard and exchange snapshots must be independent of the hand")
	}
	hand.Phase = constant.HandPhaseExchange
	pending := Observe(nil, hand, 0)
	if len(pending.OwnSentTiles) > 0 || len(pending.OwnReceivedTiles) > 0 {
		t.Fatalf("pending exchange projected sent or received tiles: %v, %v", pending.OwnSentTiles, pending.OwnReceivedTiles)
	}
	hand.Phase = constant.HandPhaseDingque
	hand.Players[0].ReceivedTiles = hand.Players[0].ReceivedTiles[:2]
	incomplete := Observe(nil, hand, 0)
	if len(incomplete.OwnSentTiles) > 0 || len(incomplete.OwnReceivedTiles) > 0 {
		t.Fatalf("incomplete exchange projected sent or received tiles: %v, %v", incomplete.OwnSentTiles, incomplete.OwnReceivedTiles)
	}
}

func TestObserveTurnOptionsOnlyForActingSeat(t *testing.T) {
	hand := testObservationHand()
	hand.Phase = constant.HandPhasePlaying
	hand.ActingSeat = 0
	hand.TurnOptions = []entity.ClaimOption{{
		Kind: constant.ClaimKindConcealedKong, Tile: entity.Tile{Suit: constant.SuitWan, Rank: 1},
		Fans: []entity.FanItem{{Name: "gen", Fan: 1}},
	}}
	observation := Observe(nil, hand, 0)
	if len(observation.TurnOptions) != 1 || observation.TurnOptions[0].Kind != constant.ClaimKindConcealedKong {
		t.Fatalf("turn options = %+v", observation.TurnOptions)
	}
	hand.TurnOptions[0].Fans[0].Name = "changed"
	if observation.TurnOptions[0].Fans[0].Name != "gen" {
		t.Fatalf("turn options are not deep copied")
	}
	other := Observe(nil, hand, 1)
	if len(other.TurnOptions) != 0 {
		t.Fatalf("turn options leaked to seat 1: %+v", other.TurnOptions)
	}
}
