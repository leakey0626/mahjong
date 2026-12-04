package server

import (
	"context"
	"errors"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/manager/dal/botprofile"
	"mahjong/src/service/bot"
)

func TestSystemBotDeciderClaimStyle(t *testing.T) {
	decider := newSystemBotDecider(botprofile.New(), bot.NewStub(), bot.NewBalancedEngine(bot.DefaultConfig()))
	ownTiles := []entity.Tile{
		{Suit: constant.SuitWan, Rank: 3},
		{Suit: constant.SuitWan, Rank: 5}, {Suit: constant.SuitWan, Rank: 5},
		{Suit: constant.SuitWan, Rank: 8}, {Suit: constant.SuitWan, Rank: 8},
		{Suit: constant.SuitTiao, Rank: 1}, {Suit: constant.SuitTiao, Rank: 1},
		{Suit: constant.SuitTiao, Rank: 2}, {Suit: constant.SuitTiao, Rank: 3},
		{Suit: constant.SuitTiao, Rank: 6},
		{Suit: constant.SuitTiao, Rank: 7}, {Suit: constant.SuitTiao, Rank: 7},
		{Suit: constant.SuitTiao, Rank: 9},
	}
	pureTripletsHand := []entity.Tile{
		{Suit: constant.SuitWan, Rank: 1},
		{Suit: constant.SuitWan, Rank: 2}, {Suit: constant.SuitWan, Rank: 2}, {Suit: constant.SuitWan, Rank: 2},
		{Suit: constant.SuitWan, Rank: 3}, {Suit: constant.SuitWan, Rank: 3},
		{Suit: constant.SuitWan, Rank: 5},
		{Suit: constant.SuitWan, Rank: 6}, {Suit: constant.SuitWan, Rank: 6},
		{Suit: constant.SuitWan, Rank: 7},
		{Suit: constant.SuitTiao, Rank: 2}, {Suit: constant.SuitTiao, Rank: 6}, {Suit: constant.SuitTiao, Rank: 7},
	}
	mixedHand := []entity.Tile{
		{Suit: constant.SuitWan, Rank: 1}, {Suit: constant.SuitWan, Rank: 1},
		{Suit: constant.SuitWan, Rank: 3},
		{Suit: constant.SuitWan, Rank: 4}, {Suit: constant.SuitWan, Rank: 4},
		{Suit: constant.SuitWan, Rank: 6}, {Suit: constant.SuitWan, Rank: 7},
		{Suit: constant.SuitWan, Rank: 9},
		{Suit: constant.SuitTiao, Rank: 3}, {Suit: constant.SuitTiao, Rank: 5},
		{Suit: constant.SuitTiao, Rank: 9}, {Suit: constant.SuitTiao, Rank: 9}, {Suit: constant.SuitTiao, Rank: 9},
	}
	pong, pass := constant.ClaimKindPong, constant.ClaimKindPass
	claims := []struct {
		tiles []entity.Tile
		offer entity.Tile
		wantA constant.ClaimKind
		wantB constant.ClaimKind
	}{
		{ownTiles, entity.Tile{Suit: constant.SuitWan, Rank: 5}, pass, pass},
		{pureTripletsHand, entity.Tile{Suit: constant.SuitWan, Rank: 3}, pong, pong},
		{mixedHand, entity.Tile{Suit: constant.SuitWan, Rank: 4}, pong, pass},
	}
	for _, test := range []struct {
		name  string
		botID int64
		tier  constant.BotTier
	}{
		{"团子", botprofile.BotIDTuanzi, constant.BotTierS},
		{"猫咪", botprofile.BotIDCat, constant.BotTierS},
		{"鹅", botprofile.BotIDGoose, constant.BotTierS},
		{"噜噜", botprofile.BotIDLulu, constant.BotTierA},
		{"小猪", botprofile.BotIDPig, constant.BotTierA},
		{"犇犇", botprofile.BotIDBenben, constant.BotTierA},
		{"小鹅", botprofile.BotIDLittleGoose, constant.BotTierB},
		{"小灰", botprofile.BotIDLittleGray, constant.BotTierB},
		{"小黄", botprofile.BotIDLittleYellow, constant.BotTierB},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, claim := range claims {
				observation := bot.Observation{
					UserId:         botprofile.BotUserId(test.botID),
					Phase:          constant.HandPhaseClaiming,
					WallRemaining:  39,
					OwnTiles:       claim.tiles,
					OwnDingqueSuit: constant.SuitTong,
					OwnHasDingque:  true,
					CurrentClaimWindow: &bot.ObservedClaimWindow{
						FromSeat:  2,
						Tile:      claim.offer,
						MyOptions: []entity.ClaimOption{{Kind: pong, Tile: claim.offer}},
					},
				}
				observation.SeatDingqueSuit[0] = constant.SuitTong
				observation.SeatHasDingque[0] = true
				observation.Discards[2] = []entity.Tile{claim.offer}
				decision, err := decider.Decide(context.Background(), observation)
				if test.tier == constant.BotTierS {
					if !errors.Is(err, bot.ErrNotImplemented) {
						t.Fatalf("claim on %v = %+v, %v, want settlement engine stub", claim.offer, decision, err)
					}
					continue
				}
				want := claim.wantA
				if test.tier == constant.BotTierB {
					want = claim.wantB
				}
				if err != nil || decision.Kind != bot.TaskKindClaim || decision.ClaimKind != want {
					t.Fatalf("claim on %v = %+v, %v, want claim kind %v", claim.offer, decision, err, want)
				}
			}
		})
	}
}

func TestHandBuildingDeciderValuesGoldenHook(t *testing.T) {
	decider := newSystemBotDecider(botprofile.New(), bot.NewStub(), bot.NewBalancedEngine(bot.DefaultConfig()))
	oneWan := entity.Tile{Suit: constant.SuitWan, Rank: 1}
	fourWan := entity.Tile{Suit: constant.SuitWan, Rank: 4}
	sevenWan := entity.Tile{Suit: constant.SuitWan, Rank: 7}
	eightWan := entity.Tile{Suit: constant.SuitWan, Rank: 8}
	observation := bot.Observation{
		UserId:         botprofile.BotUserId(botprofile.BotIDLittleGray),
		Phase:          constant.HandPhaseClaiming,
		WallRemaining:  39,
		TurnSeq:        30,
		OwnDingqueSuit: constant.SuitTong,
		OwnHasDingque:  true,
		OwnTiles: []entity.Tile{
			eightWan, eightWan,
			{Suit: constant.SuitTiao, Rank: 7}, {Suit: constant.SuitTiao, Rank: 2},
		},
		CurrentClaimWindow: &bot.ObservedClaimWindow{
			FromSeat:  2,
			Tile:      eightWan,
			MyOptions: []entity.ClaimOption{{Kind: constant.ClaimKindPong, Tile: eightWan}},
		},
	}
	observation.SeatDingqueSuit[0] = constant.SuitTong
	observation.SeatHasDingque[0] = true
	observation.Discards[2] = []entity.Tile{eightWan}
	observation.Melds[0] = []entity.Meld{
		{Kind: constant.MeldKindKongExposed, Tiles: []entity.Tile{oneWan, oneWan, oneWan, oneWan}},
		{Kind: constant.MeldKindPong, Tiles: []entity.Tile{sevenWan, sevenWan, sevenWan}},
		{Kind: constant.MeldKindPong, Tiles: []entity.Tile{fourWan, fourWan, fourWan}},
	}

	decision, err := decider.Decide(context.Background(), observation)
	if err != nil || decision.ClaimKind != constant.ClaimKindPong {
		t.Fatalf("claim with three exposed melds = %+v, %v, want pong", decision, err)
	}

	observation.Melds[0][0].Kind = constant.MeldKindKongConcealed
	decision, err = decider.Decide(context.Background(), observation)
	if err != nil || decision.ClaimKind != constant.ClaimKindPong {
		t.Fatalf("claim with two exposed melds and a concealed kong = %+v, %v, want pong", decision, err)
	}
}
