package decisionroutesettlement_test

import (
	"context"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/service/bot"
	"mahjong/src/service/bot/decisionroutesettlement"
)

func tiles(suit constant.Suit, ranks ...constant.Rank) []entity.Tile {
	hand := make([]entity.Tile, len(ranks))
	for i, rank := range ranks {
		hand[i] = entity.Tile{Suit: suit, Rank: rank}
	}
	return hand
}

// Expected decisions are from the debugger's default candidate with its fitted
// defense calibration.
func TestDefaultDecisionsMatchDebugger(t *testing.T) {
	wan, tiao, tong := constant.SuitWan, constant.SuitTiao, constant.SuitTong
	drawn := entity.Tile{Suit: tiao, Rank: 9}
	offer := entity.Tile{Suit: wan, Rank: 8}
	tests := []struct {
		name        string
		observation bot.Observation
		want        bot.Decision
	}{
		{
			name: "exchange keeps the two-sided shape",
			observation: bot.Observation{
				Phase: constant.HandPhaseExchange, WallRemaining: 55, ExchangeDirection: constant.ExchangeOpposite,
				OwnTiles:   append(append(tiles(wan, 1, 1, 1, 5, 5, 8, 9), tiles(tiao, 3, 5, 6, 7, 7)...), tiles(tong, 3)...),
				TileCounts: [4]int{13, 13, 13, 14},
			},
			want: bot.Decision{Kind: bot.TaskKindExchange, ExchangeTiles: [3]entity.Tile{
				{Suit: tiao, Rank: 3}, {Suit: tiao, Rank: 5}, {Suit: tiao, Rank: 7},
			}},
		},
		{
			name: "dingque uses opening route",
			observation: bot.Observation{
				Phase: constant.HandPhaseDingque, WallRemaining: 55, ExchangeDirection: constant.ExchangeOpposite,
				OwnTiles:   append(append(tiles(wan, 4, 7, 7, 9), tiles(tiao, 1, 3, 4, 4, 7)...), tiles(tong, 1, 6, 8, 8)...),
				TileCounts: [4]int{13, 13, 13, 14},
			},
			want: bot.Decision{Kind: bot.TaskKindDingque, Suit: wan},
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
	engine := decisionroutesettlement.New()
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := engine.Decide(context.Background(), test.observation)
			if err != nil || got != test.want {
				t.Fatalf("decision = %+v (%v), want %+v", got, err, test.want)
			}
		})
	}
}
