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
		{mixedHand, entity.Tile{Suit: constant.SuitWan, Rank: 4}, pass, pong},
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
						t.Fatalf("claim on %v = %+v, %v, want S-tier engine stub", claim.offer, decision, err)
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
		UserId:         botprofile.BotUserId(botprofile.BotIDLulu),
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

func TestBasicBotConfigReducesRouteAndDefenseWeights(t *testing.T) {
	balanced := bot.DefaultConfig()
	basic := newBasicBotEngine().Config()
	if err := basic.Validate(); err != nil {
		t.Fatalf("B-tier config is invalid: %v", err)
	}
	for _, weight := range []struct {
		name     string
		basic    float64
		balanced float64
	}{
		{"fan", basic.Fan, balanced.Fan},
		{"fan_3_wait", basic.Fan3Wait, balanced.Fan3Wait},
		{"pure", basic.Pure, balanced.Pure},
		{"pairs", basic.Pairs, balanced.Pairs},
		{"triplet_open", basic.TripletOpen, balanced.TripletOpen},
		{"triplet_follow", basic.TripletFollow, balanced.TripletFollow},
		{"opening_routes", basic.OpeningRoutes, balanced.OpeningRoutes},
		{"exchange_route", basic.ExchangeRoute, balanced.ExchangeRoute},
		{"route_lookahead", basic.RouteLookahead, balanced.RouteLookahead},
		{"route_actions", basic.RouteActions, balanced.RouteActions},
		{"defense", basic.Defense, balanced.Defense},
		{"ev_risk", basic.EVRisk, balanced.EVRisk},
	} {
		if weight.basic >= weight.balanced {
			t.Errorf("B-tier %s = %g, want less than balanced %g", weight.name, weight.basic, weight.balanced)
		}
	}
	if basic.SelfDrawMaxMultiplier != 0 {
		t.Errorf("B-tier self_draw_max_multiplier = %g, want 0", basic.SelfDrawMaxMultiplier)
	}
}

func TestSystemBotDeciderBasicClaimDiffersFromBalancedFallback(t *testing.T) {
	decider := newSystemBotDecider(botprofile.New(), bot.NewStub(), bot.NewBalancedEngine(bot.DefaultConfig()))
	wan, tiao, tong := constant.SuitWan, constant.SuitTiao, constant.SuitTong
	tiles := func(suit constant.Suit, ranks ...constant.Rank) []entity.Tile {
		result := make([]entity.Tile, 0, len(ranks))
		for _, rank := range ranks {
			result = append(result, entity.Tile{Suit: suit, Rank: rank})
		}
		return result
	}
	offer := entity.Tile{Suit: wan, Rank: 3}
	observation := bot.Observation{
		Seat:              1,
		Phase:             constant.HandPhaseClaiming,
		TurnSeq:           14,
		WallRemaining:     42,
		ExchangeDirection: constant.ExchangeNext,
		OwnTiles:          append(tiles(wan, 1, 3, 3, 6, 9), tiles(tong, 1, 2, 2, 3, 3, 4, 5, 6)...),
		OwnSentTiles:      tiles(tiao, 6, 6, 8),
		OwnDingqueSuit:    tiao,
		OwnHasDingque:     true,
		SeatDingqueSuit:   [4]constant.Suit{wan, tiao, wan, tong},
		SeatHasDingque:    [4]bool{true, true, true, true},
		TileCounts:        [4]int{13, 13, 13, 13},
		Discards: [4][]entity.Tile{
			tiles(wan, 2, 4, 7, 3),
			{{Suit: tiao, Rank: 8}, {Suit: tong, Rank: 4}, {Suit: wan, Rank: 5}},
			tiles(wan, 6, 7, 9),
			{{Suit: tong, Rank: 7}, {Suit: wan, Rank: 6}, {Suit: wan, Rank: 9}, {Suit: tong, Rank: 6}},
		},
		CurrentClaimWindow: &bot.ObservedClaimWindow{
			FromSeat: 0, Tile: offer, TurnSeq: 14,
			MyOptions: []entity.ClaimOption{{Kind: constant.ClaimKindPong, Tile: offer}},
		},
	}
	for _, test := range []struct {
		name   string
		userID int64
		want   constant.ClaimKind
	}{
		{"小鹅", botprofile.BotUserId(botprofile.BotIDLittleGoose), constant.ClaimKindPong},
		{"小灰", botprofile.BotUserId(botprofile.BotIDLittleGray), constant.ClaimKindPong},
		{"小黄", botprofile.BotUserId(botprofile.BotIDLittleYellow), constant.ClaimKindPong},
		{"balanced fallback", 2, constant.ClaimKindPass},
	} {
		t.Run(test.name, func(t *testing.T) {
			observation.UserId = test.userID
			got, err := decider.Decide(context.Background(), observation)
			if err != nil || got.Kind != bot.TaskKindClaim || got.ClaimKind != test.want {
				t.Fatalf("decision = %+v, %v; want %v", got, err, test.want)
			}
		})
	}
}
