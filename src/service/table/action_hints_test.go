package table

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
	"mahjong/src/service/bot"
	"mahjong/src/service/bot/discardroutepreservation"
)

type hintScript struct {
	mu     sync.Mutex
	count  int
	decide func(context.Context, bot.Observation) (bot.Decision, error)
}

func (s *hintScript) Decide(ctx context.Context, observation bot.Observation) (bot.Decision, error) {
	s.mu.Lock()
	s.count++
	decide := s.decide
	s.mu.Unlock()
	if decide != nil {
		return decide(ctx, observation)
	}
	return defaultHintDecision(observation)
}

func (s *hintScript) calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.count
}

func defaultHintDecision(observation bot.Observation) (bot.Decision, error) {
	switch observation.Phase {
	case constant.HandPhaseExchange:
		tiles := entity.SmallestSuitExchange(observation.OwnTiles)
		if len(tiles) != constant.ExchangeTileCount {
			return bot.Decision{}, bot.ErrNoDecision
		}
		var selected [constant.ExchangeTileCount]entity.Tile
		copy(selected[:], tiles)
		return bot.Decision{Kind: bot.TaskKindExchange, ExchangeTiles: selected}, nil
	case constant.HandPhaseDingque:
		return bot.Decision{Kind: bot.TaskKindDingque, Suit: hintSmallestSuit(observation.OwnTiles)}, nil
	case constant.HandPhasePlaying:
		for _, option := range observation.TurnOptions {
			if option.Kind == constant.ClaimKindHu {
				return bot.Decision{Kind: bot.TaskKindTurn, ClaimKind: constant.ClaimKindHu, Tile: option.Tile}, nil
			}
		}
		if len(observation.OwnTiles) == 0 {
			return bot.Decision{}, bot.ErrNoDecision
		}
		return bot.Decision{Kind: bot.TaskKindTurn, Tile: hintDiscardTile(observation)}, nil
	case constant.HandPhaseClaiming:
		window := observation.CurrentClaimWindow
		if window == nil || len(window.MyOptions) == 0 {
			return bot.Decision{}, bot.ErrNoDecision
		}
		chosen := window.MyOptions[0]
		for _, option := range window.MyOptions {
			if option.Kind == constant.ClaimKindHu {
				chosen = option
				break
			}
		}
		return bot.Decision{Kind: bot.TaskKindClaim, ClaimKind: chosen.Kind, Tile: window.Tile}, nil
	}
	return bot.Decision{}, bot.ErrNoDecision
}

func hintDiscardTile(observation bot.Observation) entity.Tile {
	if observation.OwnHasDingque {
		for _, tile := range observation.OwnTiles {
			if tile.Suit == observation.OwnDingqueSuit {
				return tile
			}
		}
	}
	return observation.OwnTiles[0]
}

func hintSmallestSuit(tiles []entity.Tile) constant.Suit {
	best := constant.SuitWan
	bestCount := entity.CountSuit(tiles, best)
	for suit := constant.SuitTiao; suit <= constant.SuitTong; suit++ {
		if count := entity.CountSuit(tiles, suit); count < bestCount {
			best, bestCount = suit, count
		}
	}
	return best
}

func newHintEnv(t *testing.T, script *hintScript) *testEnv {
	t.Helper()
	env := newTestEnv(t)
	env.deps.HintDecider = script
	return env
}

func newSichuanHintEnv(t *testing.T, wall *entity.Wall, script *hintScript) *testEnv {
	t.Helper()
	env := newSichuanClaimEnv(t, wall)
	env.deps.HintDecider = script
	return env
}

func waitActionHint(t *testing.T, actor *Actor, userId int64, match func(*value.ActionHintView) bool) *value.TableView {
	t.Helper()
	var view *value.TableView
	waitUntil(t, 2*time.Second, "action hint", func() bool {
		view = viewActor(t, actor, userId)
		return view.Hand != nil && view.Hand.ActionHint != nil && match(view.Hand.ActionHint)
	})
	return view
}

func expectNoActionHint(t *testing.T, actor *Actor, userId int64) {
	t.Helper()
	view := viewActor(t, actor, userId)
	if view.Hand != nil && view.Hand.ActionHint != nil {
		t.Fatalf("user %d received an unexpected hint: %+v", userId, view.Hand.ActionHint)
	}
}

func spectatorViewActor(t *testing.T, actor *Actor, viewerId int64, seat int) *value.TableView {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	view, err := actor.View(ctx, viewerId, 0, false, &seat)
	if err != nil {
		t.Fatalf("spectator view: %v", err)
	}
	return view
}

func hintMatchTask(task constant.HintTask) func(*value.ActionHintView) bool {
	return func(hint *value.ActionHintView) bool { return hint.Task == task }
}

func TestActionHintCoversExchangeDingqueAndTurn(t *testing.T) {
	script := &hintScript{}
	env := newHintEnv(t, script)
	rolls := [][2]int{{6, 6}, {1, 1}, {1, 1}, {1, 1}, {1, 4}, {3, 3}}
	env.deps.RollDice = func() ([2]int, value.Error) {
		if len(rolls) == 0 {
			t.Fatal("unexpected extra dice roll")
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
	var view value.CommandResult
	for seat := 0; seat < constant.SeatCount; seat++ {
		ready, err := submitPreparation(t, actor, seat, &value.StartHandCommand{})
		requireNoError(t, err)
		view = ready
	}
	handId := view.View.PreHand.HandId
	for seat := 0; seat < constant.SeatCount; seat++ {
		rolled, err := submitPreparation(t, actor, seat, &value.RollDiceCommand{HandId: handId, ViewSeq: view.View.Seq})
		requireNoError(t, err)
		view = rolled
	}
	for roll := 0; roll < 2; roll++ {
		rolled, err := submitPreparation(t, actor, 0, &value.RollDiceCommand{HandId: handId, ViewSeq: view.View.Seq})
		requireNoError(t, err)
		view = rolled
	}
	if view.View.Hand == nil || view.View.Hand.Phase != constant.HandPhaseExchange {
		t.Fatalf("preparation did not reach the exchange phase: %+v", view.View)
	}
	startActor(t, actor)

	for seat := 0; seat < constant.SeatCount; seat++ {
		userId := int64(100 + seat)
		hinted := waitActionHint(t, actor, userId, hintMatchTask(constant.HintTaskExchange))
		hint := hinted.Hand.ActionHint
		if len(hint.Tiles) != constant.ExchangeTileCount {
			t.Fatalf("seat %d exchange hint = %+v", seat, hint)
		}
		for _, tile := range hint.Tiles {
			if !tileInHand(hinted.Hand.MyTiles, tile) {
				t.Fatalf("seat %d exchange hint tile is not in hand: %+v", seat, hint)
			}
		}
		_, err := submitActor(t, actor, userId, 50+int64(seat), &value.ExchangeCommand{
			HandId: handId, ViewSeq: hinted.Seq, Tiles: hint.Tiles,
		})
		requireNoError(t, err)
	}

	for seat := 0; seat < constant.SeatCount; seat++ {
		userId := int64(100 + seat)
		hinted := waitActionHint(t, actor, userId, hintMatchTask(constant.HintTaskDingque))
		if !hinted.Hand.ActionHint.Suit.Valid() {
			t.Fatalf("seat %d dingque hint = %+v", seat, hinted.Hand.ActionHint)
		}
		_, err := submitActor(t, actor, userId, 60+int64(seat), &value.DingqueCommand{
			HandId: handId, Suit: hinted.Hand.ActionHint.Suit,
		})
		requireNoError(t, err)
	}

	dealerView := waitActionHint(t, actor, 100, hintMatchTask(constant.HintTaskTurn))
	dealerHint := dealerView.Hand.ActionHint
	if dealerHint.ClaimKind != 0 || dealerHint.Tile == nil || !tileInHand(dealerView.Hand.MyTiles, *dealerHint.Tile) {
		t.Fatalf("dealer turn hint = %+v", dealerHint)
	}
	for seat := 1; seat < constant.SeatCount; seat++ {
		expectNoActionHint(t, actor, int64(100+seat))
	}
	_, err := submitActor(t, actor, 100, 70, &value.DiscardCommand{
		HandId: handId, Tile: *dealerHint.Tile, ViewSeq: dealerView.Seq,
	})
	requireNoError(t, err)
	nextView := waitActionHint(t, actor, 101, hintMatchTask(constant.HintTaskTurn))
	nextHint := nextView.Hand.ActionHint
	if nextHint.Tile == nil || !tileInHand(nextView.Hand.MyTiles, *nextHint.Tile) {
		t.Fatalf("next turn hint = %+v", nextHint)
	}
	expectNoActionHint(t, actor, 100)
}

func TestActionHintUsesSModelForDingque(t *testing.T) {
	wall := claimRiggedWall(t, claimHands(t,
		claimPongDealerHand,
		"4779w13447t1688o",
		claimTongHandA,
		"1o2o2o3o3o4o4o5o8o8o9o9o9o",
	), claimTile(constant.SuitTiao, 9))
	env := newSichuanClaimEnv(t, wall)
	env.deps.HintDecider = discardroutepreservation.New()
	actor, _ := env.newActor(100, 0)
	for _, userId := range []int64{101, 102, 103} {
		requireNoError(t, actor.handleJoinSeat(context.Background(), userId, nil, actor.deps.Now()))
	}
	startLegacyActorHand(t, actor)
	startActor(t, actor)

	view := waitActionHint(t, actor, 101, hintMatchTask(constant.HintTaskDingque))
	if got := view.Hand.ActionHint.Suit; got != constant.SuitTong {
		t.Fatalf("dingque hint = %v, want %v", got, constant.SuitTong)
	}
}

func TestActionHintUsesSecondDrawPayerForecast(t *testing.T) {
	env := newTestEnv(t)
	env.deps.Rules = rule.NewSichuan()
	env.deps.HintDecider = discardroutepreservation.New()
	actor, _ := env.newActor(100, 0)
	now := actor.deps.Now()
	for _, userID := range []int64{101, 102, 103} {
		requireNoError(t, actor.handleJoinSeat(context.Background(), userID, nil, now))
	}

	// This replay's previous S strategy discarded 5条. The second-draw payer
	// forecast changes the decision to 6条 on the same visible state.
	ownTiles := claimSpecTiles(t, "222568899t11888o")
	drawn := claimTile(constant.SuitTiao, 6)
	meldTiles := claimSpecTiles(t, "555o")
	current := &entity.Hand{
		Id: "payer-replay", Phase: constant.HandPhasePlaying, TurnSeq: 8,
		Deadline: now + 60, ExchangeDirection: constant.ExchangePrevious, AfterKongSeat: -1,
		Players: map[int]*entity.HandPlayer{
			0: {
				UserId: 100, Tiles: ownTiles, LastDrawn: &drawn, DingqueSuit: constant.SuitWan, HasDingque: true,
				ExchangeTiles: claimSpecTiles(t, "368w"), ReceivedTiles: claimSpecTiles(t, "288t"),
			},
			1: {UserId: 101, DingqueSuit: constant.SuitTiao, HasDingque: true},
			2: {UserId: 102, DingqueSuit: constant.SuitTong, HasDingque: true},
			3: {
				UserId: 103, DingqueSuit: constant.SuitTiao, HasDingque: true,
				Melds: []entity.Meld{{Kind: constant.MeldKindPong, Tiles: meldTiles, FromSeat: 1}},
			},
		},
	}
	discarded := []entity.Tile{
		claimTile(constant.SuitTong, 6), claimTile(constant.SuitTong, 6), claimTile(constant.SuitTong, 9),
		claimTile(constant.SuitTiao, 1), claimTile(constant.SuitWan, 5), claimTile(constant.SuitTong, 5),
		claimTile(constant.SuitTiao, 4),
	}
	for i, seat := range []int{0, 1, 2, 3, 0, 1, 3} {
		tile := discarded[i]
		current.Actions = append(current.Actions, entity.Action{
			Kind: constant.ActionKindDiscard, Seat: seat, Tile: tile, TurnSeq: int64(i + 1),
		})
		if i != 5 { // Seat 3 claimed this discard for its meld.
			current.Discards[seat] = append(current.Discards[seat], tile)
		}
	}
	current.LastDiscard = &entity.Discard{Seat: 3, Tile: discarded[6], TurnSeq: 7}
	unseen := entity.NewWall().Tiles
	visible := [][]entity.Tile{ownTiles, meldTiles}
	visible = append(visible, current.Discards[:]...)
	for _, tiles := range visible {
		for _, tile := range tiles {
			i := slices.Index(unseen, tile)
			if i < 0 {
				t.Fatalf("replay uses more than four copies of %v", tile)
			}
			unseen = slices.Delete(unseen, i, i+1)
		}
	}
	current.Players[1].Tiles = unseen[:13]
	current.Players[2].Tiles = unseen[13:26]
	current.Players[3].Tiles = unseen[26:36]
	current.Wall = &entity.Wall{Tiles: unseen[36:]}
	actor.table.Status = constant.TableStatusRunning
	actor.table.Hand = current
	startActor(t, actor)

	// A hint only reaches the view when the engine completes inside the Actor's budget.
	hint := waitActionHint(t, actor, 100, hintMatchTask(constant.HintTaskTurn)).Hand.ActionHint
	if hint.Tile == nil || hint.ClaimKind != 0 || hint.TurnSeq != 8 {
		t.Fatalf("turn hint = %+v, want a discard on turn 8", hint)
	}
	if got := *hint.Tile; !got.Equal(drawn) {
		t.Fatalf("discard hint = %v, want %v", got, drawn)
	}
}

func TestActionHintIsPrivateToActingHuman(t *testing.T) {
	wall := claimRiggedWall(t, claimHands(t, claimPongDealerHand, claimPongSeatHand, claimTongHandA, claimTongHandB), claimTile(constant.SuitTiao, 9), claimTile(constant.SuitTiao, 9))
	script := &hintScript{}
	env := newSichuanHintEnv(t, wall, script)
	actor, _ := env.newActor(100, 0)
	startHumanClaimHand(t, actor)

	dealer := waitActionHint(t, actor, 100, hintMatchTask(constant.HintTaskTurn))
	dealerHint := *dealer.Hand.ActionHint
	calls := script.calls()
	for _, userId := range []int64{101, 102, 103} {
		expectNoActionHint(t, actor, userId)
	}
	spectator := spectatorViewActor(t, actor, 999, 0)
	if spectator.SpectatorSeat == nil || *spectator.SpectatorSeat != 0 || len(spectator.Hand.MyTiles) == 0 {
		t.Fatalf("spectator did not receive the chosen hand: %+v", spectator.Hand)
	}
	if spectator.Hand.ActionHint != nil {
		t.Fatalf("spectator received a private hint: %+v", spectator.Hand.ActionHint)
	}
	time.Sleep(20 * time.Millisecond)
	again := viewActor(t, actor, 100)
	if again.Seq != dealer.Seq || !reflect.DeepEqual(again.Hand.ActionHint, &dealerHint) {
		t.Fatalf("hint changed without a mutation: seq %d -> %d, hint %+v -> %+v", dealer.Seq, again.Seq, dealerHint, again.Hand.ActionHint)
	}
	if got := script.calls(); got != calls {
		t.Fatalf("repeated views recomputed the hint: %d -> %d calls", calls, got)
	}
}

func TestActionHintDiscardsLateDecisionAfterTurnChange(t *testing.T) {
	started := make(chan context.Context, 1)
	release := make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(release) })
	script := &hintScript{decide: func(ctx context.Context, observation bot.Observation) (bot.Decision, error) {
		if observation.Phase == constant.HandPhasePlaying {
			select {
			case started <- ctx:
			default:
			}
			<-release
		}
		return defaultHintDecision(observation)
	}}
	wall := claimRiggedWall(t, claimHands(t, claimPongDealerHand, claimPongSeatHand, claimTongHandA, claimTongHandB), claimTile(constant.SuitTiao, 9), claimTile(constant.SuitTiao, 9))
	env := newSichuanHintEnv(t, wall, script)
	actor, _ := env.newActor(100, 0)
	dealerView := startHumanClaimHand(t, actor)
	handId := dealerView.Hand.HandId
	var worker context.Context
	select {
	case worker = <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("hint worker did not start")
	}

	_, err := submitActor(t, actor, 100, 3, &value.DiscardCommand{
		HandId: handId, Tile: claimTile(constant.SuitWan, 1), ViewSeq: dealerView.Seq,
	})
	requireNoError(t, err)
	waitUntil(t, 2*time.Second, "superseded hint worker canceled", func() bool { return worker.Err() != nil })
	once.Do(func() { close(release) })

	nextView := waitActionHint(t, actor, 101, hintMatchTask(constant.HintTaskTurn))
	nextHint := nextView.Hand.ActionHint
	if nextHint.Tile == nil || !tileInHand(nextView.Hand.MyTiles, *nextHint.Tile) {
		t.Fatalf("next turn hint = %+v", nextHint)
	}
	expectNoActionHint(t, actor, 100)
}

func TestActionHintRejectsDecisionAfterBudget(t *testing.T) {
	script := &hintScript{decide: func(ctx context.Context, _ bot.Observation) (bot.Decision, error) {
		<-ctx.Done()
		return bot.Decision{Kind: bot.TaskKindDingque, Suit: constant.SuitWan}, nil
	}}
	actor := &Actor{
		deps:      Deps{HintDecider: script},
		internals: make(chan internalEvent, 1),
	}
	actor.launchActionHint(context.Background(), nil, 0, actionHintKey{task: bot.TaskKindDingque})
	select {
	case event := <-actor.internals:
		if !errors.Is(event.err, context.DeadlineExceeded) {
			t.Fatalf("late decision error = %v, want deadline exceeded", event.err)
		}
	case <-time.After(actionHintBudget + 2*time.Second):
		t.Fatal("hint worker did not return")
	}
}

func TestActionHintRejectsIllegalDecisions(t *testing.T) {
	cases := []struct {
		name   string
		decide func(context.Context, bot.Observation) (bot.Decision, error)
	}{
		{"hu without turn options", func(_ context.Context, observation bot.Observation) (bot.Decision, error) {
			return bot.Decision{Kind: bot.TaskKindTurn, ClaimKind: constant.ClaimKindHu, Tile: observation.OwnTiles[0]}, nil
		}},
		{"tile not in hand", func(context.Context, bot.Observation) (bot.Decision, error) {
			return bot.Decision{Kind: bot.TaskKindTurn, Tile: claimTile(constant.SuitTong, 9)}, nil
		}},
		{"decider error", func(context.Context, bot.Observation) (bot.Decision, error) {
			return bot.Decision{}, errors.New("hint engine failed")
		}},
		{"decider panic", func(context.Context, bot.Observation) (bot.Decision, error) {
			panic("hint engine panic")
		}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			wall := claimRiggedWall(t, claimHands(t, claimPongDealerHand, claimPongSeatHand, claimTongHandA, claimTongHandB), claimTile(constant.SuitTiao, 9), claimTile(constant.SuitTiao, 9))
			script := &hintScript{decide: testCase.decide}
			env := newSichuanHintEnv(t, wall, script)
			actor, _ := env.newActor(100, 0)
			startHumanClaimHand(t, actor)
			waitUntil(t, 2*time.Second, "hint decision", func() bool { return script.calls() > 0 })
			time.Sleep(10 * time.Millisecond)
			calls := script.calls()
			time.Sleep(20 * time.Millisecond)
			if got := script.calls(); got != calls {
				t.Fatalf("hint recomputed for an unchanged key: %d -> %d calls", calls, got)
			}
			for _, userId := range []int64{100, 101, 102, 103} {
				expectNoActionHint(t, actor, userId)
			}
		})
	}
}

func TestActionHintCoversClaimWindowPerEligibleSeat(t *testing.T) {
	wall := claimRiggedWall(t, claimHands(t,
		claimPongDealerHand,
		"123w456w789w55t23t",
		"11t234t567t789w2w3w",
		"1o2o3o4o5o6o7o8o9o1t4t7t9t",
	), claimTile(constant.SuitTiao, 9), claimTile(constant.SuitTiao, 9))
	script := &hintScript{}
	env := newSichuanHintEnv(t, wall, script)
	actor, _ := env.newActor(100, 0)
	dealerView := startHumanClaimHand(t, actor)
	handId := dealerView.Hand.HandId

	discarded := claimTile(constant.SuitTiao, 1)
	result, err := submitActor(t, actor, 100, 3, &value.DiscardCommand{
		HandId: handId, Tile: discarded, ViewSeq: dealerView.Seq,
	})
	requireNoError(t, err)
	if result.View.Hand == nil || result.View.Hand.Phase != constant.HandPhaseClaiming || result.View.Hand.ClaimWindow == nil {
		t.Fatalf("discard did not open a claim window: %+v", result.View.Hand)
	}
	windowId := result.View.Hand.ClaimWindow.WindowId

	winner := waitActionHint(t, actor, 101, hintMatchTask(constant.HintTaskClaim))
	winnerHint := winner.Hand.ActionHint
	if winnerHint.ClaimKind != constant.ClaimKindHu || winnerHint.WindowId != windowId ||
		winnerHint.Tile == nil || !winnerHint.Tile.Equal(discarded) {
		t.Fatalf("seat 101 claim hint = %+v", winnerHint)
	}
	ponger := waitActionHint(t, actor, 102, hintMatchTask(constant.HintTaskClaim))
	pongerHint := ponger.Hand.ActionHint
	if pongerHint.ClaimKind != constant.ClaimKindPong || pongerHint.WindowId != windowId {
		t.Fatalf("seat 102 claim hint = %+v", pongerHint)
	}
	expectNoActionHint(t, actor, 100)
	expectNoActionHint(t, actor, 103)

	_, err = submitActor(t, actor, 101, 3, &value.ClaimCommand{
		HandId: handId, ClaimKind: constant.ClaimKindHu, Tile: discarded, ViewSeq: winner.Seq, WindowId: windowId,
	})
	requireNoError(t, err)
	expectNoActionHint(t, actor, 101)
	stillOpen := waitActionHint(t, actor, 102, hintMatchTask(constant.HintTaskClaim))
	if stillOpen.Hand.ActionHint.ClaimKind != constant.ClaimKindPong || stillOpen.Hand.ActionHint.WindowId != windowId {
		t.Fatalf("seat 102 hint did not survive another seat's response: %+v", stillOpen.Hand.ActionHint)
	}

	_, err = submitActor(t, actor, 102, 3, &value.PassCommand{
		HandId: handId, ViewSeq: stillOpen.Seq, WindowId: windowId,
	})
	requireNoError(t, err)
	turnView := waitActionHint(t, actor, 102, hintMatchTask(constant.HintTaskTurn))
	turnHint := turnView.Hand.ActionHint
	if turnHint.Tile == nil || !tileInHand(turnView.Hand.MyTiles, *turnHint.Tile) {
		t.Fatalf("seat 102 turn hint after the window = %+v", turnHint)
	}
	for _, userId := range []int64{100, 101, 103} {
		expectNoActionHint(t, actor, userId)
	}
}

func TestActionHintClearedWhenTableCloses(t *testing.T) {
	wall := claimRiggedWall(t, claimHands(t, claimPongDealerHand, claimPongSeatHand, claimTongHandA, claimTongHandB), claimTile(constant.SuitTiao, 9), claimTile(constant.SuitTiao, 9))
	script := &hintScript{}
	env := newSichuanHintEnv(t, wall, script)
	actor, _ := env.newActor(100, 0)
	startHumanClaimHand(t, actor)
	waitActionHint(t, actor, 100, hintMatchTask(constant.HintTaskTurn))

	result, err := submitActor(t, actor, 100, 3, &value.EndTableCommand{})
	requireNoError(t, err)
	if !result.View.TableEnded {
		t.Fatalf("table did not close: %+v", result.View)
	}
	if result.View.Hand != nil && result.View.Hand.ActionHint != nil {
		t.Fatalf("final view still carries a hint: %+v", result.View.Hand.ActionHint)
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		if actor.actionHints[seat] != nil {
			t.Fatalf("seat %d hint worker survived close: %+v", seat, actor.actionHints[seat])
		}
	}
}
