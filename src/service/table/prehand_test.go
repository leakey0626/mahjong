package table

import (
	"context"
	"reflect"
	"testing"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

func submitPreparation(t *testing.T, actor *Actor, seat int, payload value.CommandPayload) (value.CommandResult, value.Error) {
	t.Helper()
	userId := int64(100 + seat)
	return actor.handleCommand(context.Background(), value.Command{
		UserId: userId, TableId: actor.table.Id, Seq: actor.sequences[userId] + 1, Payload: payload,
	})
}

func TestPreparationShowsDiceRollAndHoldsEachResult(t *testing.T) {
	env := newTestEnv(t)
	animationNow := time.Unix(env.clock.Load(), 0)
	env.deps.NowTime = func() time.Time { return animationNow }
	env.deps.BotDelay = func() time.Duration { return 1200 * time.Millisecond }
	env.deps.DiceHold = nil
	env.deps.RollDice = func() ([2]int, value.Error) { return [2]int{3, 4}, nil }
	actor, _ := env.newActor(100, 3)

	ready, err := submitPreparation(t, actor, 0, &value.StartHandCommand{})
	requireNoError(t, err)
	rolled, err := submitPreparation(t, actor, 0, &value.RollDiceCommand{
		HandId: ready.HandId, ViewSeq: ready.View.Seq,
	})
	requireNoError(t, err)
	human := rolled.View.PreHand
	if human.Rolling || human.RollingSeat != 0 || len(human.Rolls) != 1 || human.AnimationRemainingMS != 1500 {
		t.Fatalf("human outcome was not held: %+v", human)
	}

	ctx := context.Background()
	animationNow = animationNow.Add(1499 * time.Millisecond)
	actor.handleTick(ctx)
	if actor.table.PreHand.RollingSeat != 0 {
		t.Fatal("human outcome advanced before its display time elapsed")
	}

	animationNow = animationNow.Add(time.Millisecond)
	actor.handleTick(ctx)
	rolling := actor.project(ctx, 100, 0, env.clock.Load()).PreHand
	if !rolling.Rolling || rolling.RollingSeat != 1 || len(rolling.Rolls) != 1 || rolling.AnimationRemainingMS != 1200 {
		t.Fatalf("bot roll animation did not start: %+v", rolling)
	}

	animationNow = animationNow.Add(1199 * time.Millisecond)
	actor.handleTick(ctx)
	if len(actor.table.PreHand.Rolls) != 1 {
		t.Fatal("bot outcome appeared before its rolling animation elapsed")
	}

	animationNow = animationNow.Add(time.Millisecond)
	actor.handleTick(ctx)
	bot := actor.project(ctx, 100, 0, env.clock.Load()).PreHand
	if bot.Rolling || bot.RollingSeat != 1 || len(bot.Rolls) != 2 || bot.AnimationRemainingMS != 1500 {
		t.Fatalf("bot outcome was not held: %+v", bot)
	}
}

func TestPreparationElectsDealerFromTiedSeatsThenExchangesSimultaneously(t *testing.T) {
	env := newTestEnv(t)
	rolls := [][2]int{{6, 3}, {6, 3}, {2, 2}, {4, 4}, {1, 3}, {4, 3}, {1, 4}, {3, 6}, {2, 4}}
	env.deps.RollDice = func() ([2]int, value.Error) {
		if len(rolls) == 0 {
			t.Fatal("attempted unexpected extra dice roll")
		}
		dice := rolls[0]
		rolls = rolls[1:]
		return dice, nil
	}
	actor, _ := env.newActor(100, 0)
	for seat := 1; seat < constant.SeatCount; seat++ {
		_, err := submitPreparation(t, actor, seat, &value.JoinSeatCommand{})
		requireNoError(t, err)
	}

	for seat := 0; seat < constant.SeatCount-1; seat++ {
		ready, err := submitPreparation(t, actor, seat, &value.StartHandCommand{})
		requireNoError(t, err)
		if !ready.View.Seats[seat].Ready || ready.View.PreHand != nil {
			t.Fatalf("seat %d readiness started prematurely: %+v", seat, ready.View)
		}
	}
	env.clock.Add(constant.DiscardTimeoutSeconds)
	actor.handleTick(context.Background())
	if actor.table.PreHand != nil || actor.table.Hand != nil {
		t.Fatal("a full table with an unready player started on a tick")
	}

	view, err := submitPreparation(t, actor, 3, &value.StartHandCommand{})
	requireNoError(t, err)
	preparation := view.View.PreHand
	if preparation == nil || preparation.Stage != constant.PreHandElectDealer || preparation.RollingSeat != 0 ||
		preparation.Round != 1 || view.View.Hand != nil || len(preparation.Rolls) != 0 {
		t.Fatalf("wrong initial preparation: %+v", preparation)
	}
	handId := preparation.HandId
	_, err = submitPreparation(t, actor, 2, &value.RollDiceCommand{HandId: handId, ViewSeq: view.View.Seq})
	requireCode(t, err, status_code.NotActingPlayer)

	for index, seat := range []int{0, 1, 2, 3, 0, 1} {
		if view.View.PreHand.RollingSeat != seat {
			t.Fatalf("roll %d: seat %d should roll, got %+v", index, seat, view.View.PreHand)
		}
		previousSeq := view.View.Seq
		view, err = submitPreparation(t, actor, seat, &value.RollDiceCommand{HandId: handId, ViewSeq: previousSeq})
		requireNoError(t, err)
		if index == 3 && view.View.PreHand.Round != 2 {
			t.Fatalf("top tie should trigger a second round: %+v", view.View.PreHand)
		}
		if index == 5 {
			_, staleErr := submitPreparation(t, actor, seat, &value.RollDiceCommand{HandId: handId, ViewSeq: previousSeq})
			requireCode(t, staleErr, status_code.StaleView)
		}
	}
	if view.View.PreHand.Stage != constant.PreHandRollExchange || view.View.PreHand.DealerSeat != 1 {
		t.Fatalf("seat 1 should win the reroll: %+v", view.View.PreHand)
	}
	for _, dice := range [][2]int{{1, 4}, {3, 6}} {
		previousDeadline := view.View.PreHand.Deadline
		env.clock.Add(4)
		view, err = submitPreparation(t, actor, 1, &value.RollDiceCommand{HandId: handId, ViewSeq: view.View.Seq})
		requireNoError(t, err)
		preparation := view.View.PreHand
		lastRoll := preparation.Rolls[len(preparation.Rolls)-1]
		if preparation.Stage != constant.PreHandRollExchange || preparation.DealerSeat != 1 || preparation.RollingSeat != 1 ||
			preparation.Deadline != previousDeadline+4 || preparation.ExchangeDirection != nil || view.View.Hand != nil ||
			lastRoll.Dice != dice || lastRoll.Stage != constant.PreHandRollExchange || lastRoll.SeatIndex != 1 {
			t.Fatalf("roll %v should restart the dealer's timer without dealing: %+v", dice, view.View)
		}
	}
	view, err = submitPreparation(t, actor, 1, &value.RollDiceCommand{HandId: handId, ViewSeq: view.View.Seq})
	requireNoError(t, err)
	if view.View.PreHand.Stage != constant.PreHandDiceComplete || view.View.PreHand.ExchangeDirection == nil ||
		*view.View.PreHand.ExchangeDirection != constant.ExchangeNext || view.View.Hand == nil ||
		view.View.Hand.Phase != constant.HandPhaseExchange || len(view.View.Hand.MyTiles) != 14 || len(rolls) != 0 {
		t.Fatalf("wrong exchange starting state: %+v", view.View)
	}

	initialSeq := view.View.Seq
	var selected, original [constant.SeatCount][]entity.Tile
	for seat := 0; seat < constant.SeatCount; seat++ {
		current := actor.project(context.Background(), int64(100+seat), initialSeq, env.clock.Load())
		if current.Seats[seat].Ready {
			t.Fatalf("seat %d is still ready after dealing", seat)
		}
		original[seat] = current.Hand.MyTiles
		selected[seat] = exchangeTilesForTest(t, current.Hand.MyTiles)
	}

	first := selected[0][0]
	mixed := []entity.Tile{first, first, {Suit: first.Suit%constant.SuitCount + 1, Rank: 1}}
	_, err = submitPreparation(t, actor, 0, &value.ExchangeCommand{HandId: handId, ViewSeq: initialSeq, Tiles: mixed})
	requireCode(t, err, status_code.ParamInvalid)

	missing := entity.Tile{Suit: first.Suit}
	for rank := constant.RankMin; rank <= constant.RankMax; rank++ {
		candidate := entity.Tile{Suit: first.Suit, Rank: constant.Rank(rank)}
		count := 0
		for _, tile := range original[0] {
			if tile.Equal(candidate) {
				count++
			}
		}
		if count < constant.ExchangeTileCount {
			missing = candidate
			break
		}
	}
	_, err = submitPreparation(t, actor, 0, &value.ExchangeCommand{
		HandId: handId, ViewSeq: initialSeq, Tiles: []entity.Tile{missing, missing, missing},
	})
	requireCode(t, err, status_code.ActionNotAllowed)

	for seat := 0; seat < constant.SeatCount; seat++ {
		view, err = submitPreparation(t, actor, seat, &value.ExchangeCommand{HandId: handId, ViewSeq: initialSeq, Tiles: selected[seat]})
		requireNoError(t, err)
		if seat < constant.SeatCount-1 {
			next := actor.project(context.Background(), int64(101+seat), initialSeq, env.clock.Load())
			if next.Hand.Phase != constant.HandPhaseExchange || !next.Hand.Players[seat].HasExchanged ||
				len(next.Hand.MyExchangeTiles) != 0 || len(next.Hand.MyReceivedTiles) != 0 ||
				!reflect.DeepEqual(next.Hand.MyTiles, original[seat+1]) {
				t.Fatalf("submission altered another player's hand before all choices: %+v", next.Hand)
			}
		}
	}
	if view.View.Hand.Phase != constant.HandPhaseDingque || view.View.Hand.DingqueDeadline <= env.clock.Load() {
		t.Fatalf("exchange did not start a fresh dingque window: %+v", view.View.Hand)
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		current := actor.project(context.Background(), int64(100+seat), initialSeq, env.clock.Load())
		if !reflect.DeepEqual(current.Hand.MyReceivedTiles, selected[(seat+constant.SeatCount-1)%constant.SeatCount]) ||
			len(current.Hand.MyTiles) != len(original[seat]) {
			t.Fatalf("wrong exchange at seat %d: %+v", seat, current.Hand)
		}
	}
}

func TestExchangeDirectionUsesBothDice(t *testing.T) {
	for _, test := range []struct {
		total     int
		direction constant.ExchangeDirection
		ok        bool
	}{
		{1, constant.ExchangeOpposite, true},
		{2, constant.ExchangeNext, true},
		{3, constant.ExchangeOpposite, true},
		{4, constant.ExchangePrevious, true},
		{5, 0, false},
		{6, constant.ExchangeNext, true},
		{7, constant.ExchangeOpposite, true},
		{8, constant.ExchangePrevious, true},
		{9, 0, false},
		{10, constant.ExchangeNext, true},
		{11, constant.ExchangeOpposite, true},
		{12, constant.ExchangePrevious, true},
	} {
		if direction, ok := entity.ExchangeDirectionFromTotal(test.total); direction != test.direction || ok != test.ok {
			t.Errorf("dice total %d: got (%d, %t), want (%d, %t)", test.total, direction, ok, test.direction, test.ok)
		}
	}
}

func TestPreparationUsesPriorResolutionOrderAndTimeouts(t *testing.T) {
	t.Run("later dealer", func(t *testing.T) {
		for _, test := range []struct {
			name string
			wins []entity.Win
			want int
		}{
			{name: "without a winner", want: 3},
			{name: "first winner", wins: []entity.Win{{Seat: 2}, {Seat: 1}}, want: 2},
		} {
			t.Run(test.name, func(t *testing.T) {
				env := newTestEnv(t)
				actor, _ := env.newActor(100, 3)
				tile := entity.Tile{Suit: constant.SuitWan, Rank: 1}
				actor.table.Hand = &entity.Hand{
					Id: "previous", Wall: entity.NewWall(), Phase: constant.HandPhaseEnded, DealerSeat: 3,
					Wins: test.wins,
					Players: map[int]*entity.HandPlayer{
						0: {UserId: 100, Tiles: []entity.Tile{tile}, LastDrawn: &tile, ReceivedTiles: []entity.Tile{tile}},
					},
				}
				view, err := submitPreparation(t, actor, 0, &value.StartHandCommand{})
				requireNoError(t, err)
				if view.View.Hand.HandId != "previous" || view.View.PreHand.Stage != constant.PreHandRollExchange ||
					view.View.PreHand.DealerSeat != test.want || view.View.PreHand.RollingSeat != test.want {
					t.Fatalf("wrong later dealer selection: %+v", view.View)
				}
				if len(view.View.Hand.MyTiles) != 0 || view.View.Hand.MyDrawnTile != nil ||
					len(view.View.Hand.MyReceivedTiles) != 0 || len(view.View.Hand.Players[0].RevealedTiles) != 0 {
					t.Fatalf("previous hand tiles leaked into the dice view: %+v", view.View.Hand)
				}
			})
		}
	})

	t.Run("dice and exchange timeout", func(t *testing.T) {
		env := newTestEnv(t)
		rolls := [][2]int{{6, 6}, {1, 2}, {2, 2}, {2, 3}, {4, 5}, {3, 4}}
		env.deps.RollDice = func() ([2]int, value.Error) {
			dice := rolls[0]
			rolls = rolls[1:]
			return dice, nil
		}
		actor, initial := env.newActor(100, 3)
		for _, seat := range initial.Seats[1:] {
			if !seat.Ready {
				t.Fatalf("bot %d not ready", seat.SeatIndex)
			}
		}
		_, err := submitPreparation(t, actor, 0, &value.StartHandCommand{})
		requireNoError(t, err)
		env.clock.Add(constant.DiceTimeoutSeconds - 1)
		actor.handleTick(context.Background())
		if len(actor.table.PreHand.Rolls) != 0 {
			t.Fatal("dice rolled before the deadline")
		}
		env.clock.Add(1)
		for range 4 {
			actor.handleTick(context.Background())
		}
		if actor.table.PreHand.RollingSeat != 0 || actor.table.PreHand.Stage != constant.PreHandRollExchange {
			t.Fatalf("timeout plus bots did not resolve dealer: %+v", actor.table.PreHand)
		}
		env.clock.Add(constant.DiceTimeoutSeconds)
		actor.handleTick(context.Background())
		preparation := actor.table.PreHand
		if preparation.Stage != constant.PreHandRollExchange || preparation.RollingSeat != 0 ||
			preparation.Deadline != env.clock.Load()+constant.DiceTimeoutSeconds || actor.table.Hand != nil {
			t.Fatalf("after a timed-out roll of 9, dealer should get another dice window: %+v", preparation)
		}
		env.clock.Add(constant.DiceTimeoutSeconds - 1)
		actor.handleTick(context.Background())
		if len(preparation.Rolls) != 5 || actor.table.Hand != nil {
			t.Fatal("dice rerolled before the refreshed deadline")
		}
		env.clock.Add(1)
		actor.handleTick(context.Background())
		if actor.table.Hand == nil || actor.table.Hand.Phase != constant.HandPhaseExchange || len(actor.table.Hand.PlayerAt(0).ExchangeTiles) != 0 {
			t.Fatalf("human exchange should still be pending: %+v", actor.table.Hand)
		}
		env.clock.Add(constant.ExchangeTimeoutSeconds - 1)
		actor.handleTick(context.Background())
		if len(actor.table.Hand.PlayerAt(0).ExchangeTiles) != 0 {
			t.Fatal("exchange submitted before the deadline")
		}
		env.clock.Add(1)
		actor.handleTick(context.Background())
		if actor.table.Hand.Phase != constant.HandPhaseDingque || len(actor.table.Hand.PlayerAt(0).ReceivedTiles) != 3 {
			t.Fatalf("exchange timeout did not resolve: %+v", actor.table.Hand)
		}
	})
}
