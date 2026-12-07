package discardroutepreservation_test

import (
	"context"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/service/bot"
	"mahjong/src/service/bot/discardroutepreservation"
)

func tiles(suit constant.Suit, ranks ...constant.Rank) []entity.Tile {
	hand := make([]entity.Tile, len(ranks))
	for i, rank := range ranks {
		hand[i] = entity.Tile{Suit: suit, Rank: rank}
	}
	return hand
}

// Keep these representative decisions from the debugger's original model as
// regression fixtures for the server's tuned model.
func TestDecisionsOnDebuggerFixtures(t *testing.T) {
	wan, tiao, tong := constant.SuitWan, constant.SuitTiao, constant.SuitTong
	drawn := entity.Tile{Suit: tiao, Rank: 9}
	offer := entity.Tile{Suit: wan, Rank: 8}
	winningDraw := entity.Tile{Suit: wan, Rank: 1}
	pong := entity.Meld{Kind: constant.MeldKindPong, Tiles: tiles(tiao, 8, 8, 8), FromSeat: 3}
	tests := []struct {
		name        string
		observation bot.Observation
		want        bot.Decision
	}{
		{
			name: "exchange sends three five six tiao",
			observation: bot.Observation{
				Phase: constant.HandPhaseExchange, WallRemaining: 55, ExchangeDirection: constant.ExchangeOpposite,
				OwnTiles:   append(append(tiles(wan, 1, 1, 1, 5, 5, 8, 9), tiles(tiao, 3, 5, 6, 7, 7)...), tiles(tong, 3)...),
				TileCounts: [4]int{13, 13, 13, 14},
			},
			want: bot.Decision{Kind: bot.TaskKindExchange, ExchangeTiles: [3]entity.Tile{
				{Suit: tiao, Rank: 3}, {Suit: tiao, Rank: 5}, {Suit: tiao, Rank: 6},
			}},
		},
		{
			name: "dingque chooses tong",
			observation: bot.Observation{
				Phase: constant.HandPhaseDingque, WallRemaining: 55, ExchangeDirection: constant.ExchangeOpposite,
				OwnTiles:   append(append(tiles(wan, 4, 7, 7, 9), tiles(tiao, 1, 3, 4, 4, 7)...), tiles(tong, 1, 6, 8, 8)...),
				TileCounts: [4]int{13, 13, 13, 14},
			},
			want: bot.Decision{Kind: bot.TaskKindDingque, Suit: tong},
		},
		{
			name: "ordinary discard",
			observation: bot.Observation{
				Phase: constant.HandPhasePlaying, WallRemaining: 25,
				OwnTiles: append(tiles(wan, 1, 2, 3, 4, 5, 7, 8), tiles(tiao, 2, 3, 4, 6, 7, 8, 9)...),
				OwnDrawn: &drawn, OwnHasDingque: true, OwnDingqueSuit: tong,
				SeatHasDingque:  [4]bool{true, true, true, true},
				SeatDingqueSuit: [4]constant.Suit{tong, wan, tong, tiao},
				TileCounts:      [4]int{14, 13, 13, 13},
			},
			want: bot.Decision{Kind: bot.TaskKindTurn, Tile: drawn},
		},
		{
			name: "passes on early self-draw by discarding the winning tile",
			observation: bot.Observation{
				Phase: constant.HandPhasePlaying, WallRemaining: 50, TurnSeq: 5,
				OwnTiles: tiles(wan, 2, 3, 3, 3, 4, 4, 4, 6, 6, 6, 1), OwnDrawn: &winningDraw,
				OwnMelds: []entity.Meld{pong}, Melds: [4][]entity.Meld{0: {pong}},
				OwnHasDingque: true, OwnDingqueSuit: tong,
				SeatHasDingque:  [4]bool{true, true, true, true},
				SeatDingqueSuit: [4]constant.Suit{tong, wan, wan, tiao},
				TileCounts:      [4]int{11, 13, 13, 13},
				Discards:        [4][]entity.Tile{tiles(tong, 2), tiles(wan, 6), tiles(wan, 7), tiles(tiao, 1)},
				TurnOptions:     []entity.ClaimOption{{Kind: constant.ClaimKindHu, Tile: winningDraw, FromSeat: -1, FanTotal: 1, Multiplier: 2}},
			},
			want: bot.Decision{Kind: bot.TaskKindTurn, Tile: winningDraw},
		},
		{
			name: "pass keeps seven pairs",
			observation: bot.Observation{
				Phase: constant.HandPhaseClaiming, ActingSeat: 3, TurnSeq: 24, WallRemaining: 24,
				OwnTiles:      tiles(wan, 1, 1, 2, 2, 4, 4, 5, 5, 7, 7, 8, 8, 9),
				OwnHasDingque: true, OwnDingqueSuit: tong,
				SeatHasDingque:  [4]bool{true, true, true, true},
				SeatDingqueSuit: [4]constant.Suit{tong, wan, tong, tiao},
				TileCounts:      [4]int{13, 13, 13, 13},
				DiscardHistory:  []entity.Discard{{Seat: 3, Tile: offer, TurnSeq: 24}},
				CurrentClaimWindow: &bot.ObservedClaimWindow{
					FromSeat: 3, Tile: offer, TurnSeq: 24,
					MyOptions: []entity.ClaimOption{{Kind: constant.ClaimKindPong, Tile: offer}},
				},
			},
			want: bot.Decision{Kind: bot.TaskKindClaim, ClaimKind: constant.ClaimKindPass, Tile: offer},
		},
	}
	engine := discardroutepreservation.New()
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := engine.Decide(context.Background(), test.observation)
			if err != nil || got != test.want {
				t.Fatalf("decision = %+v (%v), want %+v", got, err, test.want)
			}
		})
	}
}

func TestOrdinaryDiscardDoesNotAssumeUnreadyAllSimples(t *testing.T) {
	wan, tiao, tong := constant.SuitWan, constant.SuitTiao, constant.SuitTong
	drawn := entity.Tile{Suit: tong, Rank: 2}
	// Ordered discards by seat, including the fourth tiao claimed for hu.
	discardsBySeat := [4][]entity.Tile{
		{
			{Suit: tiao, Rank: 2}, {Suit: tiao, Rank: 3}, {Suit: tiao, Rank: 6}, {Suit: wan, Rank: 1},
			{Suit: tiao, Rank: 1}, {Suit: tiao, Rank: 2}, {Suit: tong, Rank: 1},
		},
		{
			{Suit: tong, Rank: 4}, {Suit: tong, Rank: 4}, {Suit: tong, Rank: 9}, {Suit: wan, Rank: 9},
			{Suit: tiao, Rank: 9}, {Suit: tong, Rank: 1}, {Suit: tiao, Rank: 2},
		},
		{
			{Suit: tiao, Rank: 1}, {Suit: tiao, Rank: 5}, {Suit: tiao, Rank: 9}, {Suit: tiao, Rank: 8},
			{Suit: tiao, Rank: 9}, {Suit: tiao, Rank: 4}, {Suit: wan, Rank: 9},
		},
		{
			{Suit: wan, Rank: 1}, {Suit: tiao, Rank: 9}, {Suit: tiao, Rank: 3}, {Suit: wan, Rank: 6},
			{Suit: tiao, Rank: 8},
		},
	}
	var history []entity.Discard
	for round := range discardsBySeat[0] {
		for seat, discards := range discardsBySeat {
			if round < len(discards) {
				history = append(history, entity.Discard{Seat: seat, Tile: discards[round], TurnSeq: int64(len(history) + 1)})
			}
		}
	}
	observation := bot.Observation{
		Phase: constant.HandPhasePlaying, WallRemaining: 29, TurnSeq: int64(len(history) + 1),
		OwnTiles: append(tiles(wan, 3, 4, 5, 6, 7, 8, 8, 9), tiles(tong, 2, 5, 7, 7, 8, 9)...),
		OwnDrawn: &drawn, OwnHasDingque: true, OwnDingqueSuit: tiao,
		SeatHasDingque:  [4]bool{true, true, true, true},
		SeatDingqueSuit: [4]constant.Suit{tiao, tong, tiao, wan},
		TileCounts:      [4]int{14, 13, 13, 13},
		Won:             [4]bool{3: true},
		DiscardHistory:  history,
		Wins:            []entity.Win{{Seat: 3, FromSeat: 2, Tile: discardsBySeat[2][5]}},
	}

	got, err := discardroutepreservation.New().Decide(context.Background(), observation)
	want := bot.Decision{Kind: bot.TaskKindTurn, Tile: drawn}
	if err != nil || got != want {
		t.Fatalf("decision = %+v (%v), want %+v", got, err, want)
	}
}

func TestDecideDingqueAfterExchangeOnDebuggerFixture(t *testing.T) {
	wan, tiao, tong := constant.SuitWan, constant.SuitTiao, constant.SuitTong
	own := append(tiles(wan, 2, 2, 8, 8), tiles(tiao, 2, 3, 5, 6, 8)...)
	own = append(own, tiles(tong, 6, 7, 7, 9)...)
	hand := &entity.Hand{
		Phase:             constant.HandPhaseDingque,
		DealerSeat:        2,
		ActingSeat:        -1,
		AfterKongSeat:     -1,
		ExchangeDirection: constant.ExchangeOpposite,
		Wall:              &entity.Wall{Tiles: make([]entity.Tile, 55)},
		Players: map[int]*entity.HandPlayer{
			0: {Tiles: make([]entity.Tile, 13)},
			1: {Tiles: make([]entity.Tile, 13)},
			2: {Tiles: make([]entity.Tile, 14)},
			3: {Tiles: own, ExchangeTiles: tiles(tong, 1, 3, 8), ReceivedTiles: tiles(tong, 6, 7, 9)},
		},
	}

	// The preceding S policy chose wan on this observation.
	got, err := discardroutepreservation.New().Decide(context.Background(), bot.Observe(nil, hand, 3))
	want := bot.Decision{Kind: bot.TaskKindDingque, Suit: tong}
	if err != nil || got != want {
		t.Fatalf("decision = %+v (%v), want %+v", got, err, want)
	}
}
