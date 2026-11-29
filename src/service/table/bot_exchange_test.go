package table

import (
	"context"
	"slices"
	"testing"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/service/bot"
)

type exchangeTestDecider struct {
	tiles    [constant.ExchangeTileCount]entity.Tile
	observed chan bot.Observation
}

func (d exchangeTestDecider) Decide(_ context.Context, observation bot.Observation) (bot.Decision, error) {
	d.observed <- observation
	return bot.Decision{Kind: bot.TaskKindExchange, ExchangeTiles: d.tiles}, nil
}

func TestActorAppliesBotExchangeAndFallsBackForInvalidChoice(t *testing.T) {
	handTiles := []entity.Tile{
		{Suit: constant.SuitWan, Rank: 1},
		{Suit: constant.SuitWan, Rank: 2},
		{Suit: constant.SuitWan, Rank: 8},
		{Suit: constant.SuitWan, Rank: 9},
	}
	legal := [constant.ExchangeTileCount]entity.Tile(handTiles[1:])
	invalid := legal
	invalid[0].Suit = constant.SuitTong
	for _, test := range []struct {
		name      string
		selection [constant.ExchangeTileCount]entity.Tile
		want      []entity.Tile
	}{
		{name: "legal choice", selection: legal, want: legal[:]},
		{name: "invalid choice", selection: invalid, want: entity.SmallestSuitExchange(handTiles)},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			env := newTestEnv(t)
			observations := make(chan bot.Observation, 1)
			env.deps.BotDecider = exchangeTestDecider{tiles: test.selection, observed: observations}
			actor, _ := env.newActor(100, 1)
			current := &entity.Hand{
				Id:                "exchange",
				Phase:             constant.HandPhaseExchange,
				Wall:              entity.NewWall(),
				ExchangeDeadline:  env.clock.Load() + constant.ExchangeTimeoutSeconds,
				ExchangeDirection: constant.ExchangeNext,
				Players:           make(map[int]*entity.HandPlayer, constant.SeatCount),
			}
			botSeat := -1
			for seat, occupant := range actor.table.Seats {
				current.Players[seat] = &entity.HandPlayer{IsBot: occupant != nil && occupant.IsBot, Tiles: handTiles}
				if current.Players[seat].IsBot {
					botSeat = seat
				}
			}
			actor.table.Hand = current
			actor.maybeScheduleBots(ctx)
			select {
			case event := <-actor.internals:
				actor.handleInternal(ctx, event)
			case <-time.After(time.Second):
				t.Fatal("bot did not return a choice")
			}
			observed := <-observations
			if observed.Seat != botSeat || observed.ExchangeDirection != current.ExchangeDirection ||
				observed.Deadline != current.ExchangeDeadline {
				t.Fatalf("exchange observation = %+v", observed)
			}
			if got := current.PlayerAt(botSeat).ExchangeTiles; !slices.Equal(got, test.want) {
				t.Fatalf("selected %v, want %v", got, test.want)
			}
		})
	}
}
