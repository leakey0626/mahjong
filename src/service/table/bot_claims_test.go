package table

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/service/bot"
)

type advancedBotDecider struct {
	mu sync.Mutex

	claimKind  constant.ClaimKind
	claimTile  entity.Tile
	claimError bool
	claimPanic bool
	turnError  bool
	delay      time.Duration
	ctxErrs    []error
	calls      []bot.Observation
}

func (d *advancedBotDecider) Decide(ctx context.Context, observation bot.Observation) (bot.Decision, error) {
	d.mu.Lock()
	d.calls = append(d.calls, observation)
	d.mu.Unlock()
	if d.delay > 0 {
		timer := time.NewTimer(d.delay)
		select {
		case <-timer.C:
		case <-ctx.Done():
			d.mu.Lock()
			d.ctxErrs = append(d.ctxErrs, ctx.Err())
			d.mu.Unlock()
			return bot.Decision{}, ctx.Err()
		}
	}
	ctxErr := ctx.Err()
	d.mu.Lock()
	d.ctxErrs = append(d.ctxErrs, ctxErr)
	d.mu.Unlock()
	if ctxErr != nil {
		return bot.Decision{}, ctxErr
	}
	switch observation.Phase {
	case constant.HandPhaseDingque:
		return bot.Decision{Kind: bot.TaskKindDingque, Suit: constant.SuitTong}, nil
	case constant.HandPhaseClaiming:
		window := observation.CurrentClaimWindow
		if window != nil {
			if d.claimPanic {
				panic("claim decision panic")
			}
			if d.claimError {
				return bot.Decision{}, errors.New("claim decision failed")
			}
			if d.claimKind != 0 && d.claimTile.Valid() {
				for _, option := range window.MyOptions {
					if option.Kind == d.claimKind && option.Tile.Equal(d.claimTile) {
						return bot.Decision{Kind: bot.TaskKindClaim, ClaimKind: d.claimKind, Tile: option.Tile}, nil
					}
				}
			}
			return bot.Decision{Kind: bot.TaskKindClaim, ClaimKind: constant.ClaimKindPass, Tile: window.Tile}, nil
		}
	case constant.HandPhasePlaying:
		if d.turnError {
			return bot.Decision{}, errors.New("turn decision failed")
		}
		for _, current := range observation.OwnTiles {
			if observation.OwnHasDingque && current.Suit == observation.OwnDingqueSuit {
				continue
			}
			return bot.Decision{Kind: bot.TaskKindTurn, Tile: current}, nil
		}
		if len(observation.OwnTiles) > 0 {
			return bot.Decision{Kind: bot.TaskKindTurn, Tile: observation.OwnTiles[0]}, nil
		}
	}
	return bot.Decision{}, errors.New("unsupported observation")
}

func (d *advancedBotDecider) contextErrors() []error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]error(nil), d.ctxErrs...)
}

func TestBotDelayDoesNotCapDecision(t *testing.T) {
	env := newTestEnv(t)
	env.deps.BotDelay = func() time.Duration { return 50 * time.Millisecond }
	env.deps.BotDecider = &advancedBotDecider{delay: 200 * time.Millisecond}
	actor, _ := env.newActor(100, 3)
	startLegacyActorHand(t, actor)
	current := actor.table.Hand
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	start := time.Now()
	actor.launchBot(ctx, "test-dingque", 1, current, bot.TaskKindDingque, "", current.DingqueDeadline)
	select {
	case result := <-actor.internals:
		if elapsed := time.Since(start); elapsed < 200*time.Millisecond {
			t.Fatalf("decision delivered after %v, before the decider finished", elapsed)
		}
		if result.err != nil {
			t.Fatalf("pacing delay capped the decision: %v", result.err)
		}
		actor.handleBotResult(ctx, result)
	case <-time.After(2 * time.Second):
		t.Fatal("bot decision did not arrive")
	}
	player := current.PlayerAt(1)
	if !player.HasDingque || player.DingqueSuit != constant.SuitTong {
		t.Fatalf("decider output was not applied: %+v", player)
	}
}

func TestBotDelayPacesFastDecision(t *testing.T) {
	env := newTestEnv(t)
	delay := 120 * time.Millisecond
	env.deps.BotDelay = func() time.Duration { return delay }
	env.deps.BotDecider = &advancedBotDecider{}
	actor, _ := env.newActor(100, 3)
	startLegacyActorHand(t, actor)
	current := actor.table.Hand
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	start := time.Now()
	actor.launchBot(ctx, "test-dingque", 1, current, bot.TaskKindDingque, "", current.DingqueDeadline)
	select {
	case result := <-actor.internals:
		if elapsed := time.Since(start); elapsed < delay {
			t.Fatalf("bot acted after %v, want at least %v", elapsed, delay)
		}
		if result.err != nil {
			t.Fatalf("fast decision failed: %v", result.err)
		}
		actor.handleBotResult(ctx, result)
	case <-time.After(2 * time.Second):
		t.Fatal("bot decision did not arrive")
	}
}

func TestActorAdvancedBotPongClaim(t *testing.T) {
	wall := claimRiggedWall(t,
		claimHands(t, claimPongDealerHand, claimPongSeatHand, claimTongHandA, claimTongHandB),
		claimTile(constant.SuitTiao, 9), claimTile(constant.SuitTiao, 9))
	env := newSichuanClaimEnv(t, wall)
	decider := &advancedBotDecider{
		claimKind: constant.ClaimKindPong,
		claimTile: claimTile(constant.SuitWan, 5),
		delay:     100 * time.Millisecond,
	}
	env.deps.BotAdvanced = true
	env.deps.BotDecider = decider
	actor, _ := env.newActor(100, 3)
	dealerView := startBotClaimHand(t, actor)

	_, err := submitActor(t, actor, 100, 3, &value.DiscardCommand{
		HandId:  dealerView.Hand.HandId,
		Tile:    claimTile(constant.SuitWan, 5),
		ViewSeq: dealerView.Seq,
	})
	requireNoError(t, err)

	var view *value.TableView
	waitUntil(t, 2*time.Second, "advanced bot pong", func() bool {
		view = viewActor(t, actor, 100)
		if view.Hand == nil || view.Hand.Phase == constant.HandPhaseEnded {
			return false
		}
		player := view.Hand.Players[1]
		return len(player.Melds) > 0 && player.Melds[0].Kind == constant.MeldKindPong &&
			len(player.Melds[0].Tiles) == 3
	})
	if view.Hand.ClaimWindow != nil {
		t.Fatalf("claim window still open: %+v", view.Hand.ClaimWindow)
	}
	for _, ctxErr := range decider.contextErrors() {
		if ctxErr != nil {
			t.Fatalf("bot decision context canceled: %v", ctxErr)
		}
	}
}

func TestActorAdvancedBotClaimAutoHu(t *testing.T) {
	wall := claimRiggedWall(t,
		claimHands(t, claimPongDealerHand, "123t456t789t1w1w3w4w", claimTongHandA, claimTongHandB),
		claimTile(constant.SuitTiao, 9), claimTile(constant.SuitWan, 5))
	env := newSichuanClaimEnv(t, wall)
	decider := &advancedBotDecider{claimError: true, turnError: true}
	env.deps.BotAdvanced = true
	env.deps.BotDecider = decider
	actor, _ := env.newActor(100, 3)
	dealerView := startBotClaimHand(t, actor)

	_, err := submitActor(t, actor, 100, 3, &value.DiscardCommand{
		HandId:  dealerView.Hand.HandId,
		Tile:    claimTile(constant.SuitWan, 5),
		ViewSeq: dealerView.Seq,
	})
	requireNoError(t, err)

	var win *entity.Win
	waitUntil(t, 2*time.Second, "advanced bot auto hu", func() bool {
		view := viewActor(t, actor, 100)
		if view.Hand == nil {
			return false
		}
		for index := range view.Hand.Wins {
			candidate := &view.Hand.Wins[index]
			if candidate.Seat == 1 && !candidate.SelfDraw {
				win = candidate
				return true
			}
		}
		return false
	})
	if !win.Tile.Equal(claimTile(constant.SuitWan, 5)) {
		t.Fatalf("win tile = %v, want wan-5", win.Tile)
	}
}

func TestActorAdvancedBotPanicStillResolvesWindow(t *testing.T) {
	wall := claimRiggedWall(t,
		claimHands(t, claimPongDealerHand, claimPongSeatHand, claimTongHandA, claimTongHandB),
		claimTile(constant.SuitTiao, 9), claimTile(constant.SuitTiao, 9))
	env := newSichuanClaimEnv(t, wall)
	decider := &advancedBotDecider{claimPanic: true}
	env.deps.BotAdvanced = true
	env.deps.BotDecider = decider
	actor, _ := env.newActor(100, 3)
	dealerView := startBotClaimHand(t, actor)

	_, err := submitActor(t, actor, 100, 3, &value.DiscardCommand{
		HandId:  dealerView.Hand.HandId,
		Tile:    claimTile(constant.SuitWan, 5),
		ViewSeq: dealerView.Seq,
	})
	requireNoError(t, err)

	waitUntil(t, 2*time.Second, "panicking bot passes", func() bool {
		view := viewActor(t, actor, 100)
		return view.Hand != nil && view.Hand.ClaimWindow == nil &&
			view.Hand.Phase != constant.HandPhaseEnded
	})
	view := viewActor(t, actor, 100)
	if len(view.Hand.Players[1].Melds) != 0 {
		t.Fatalf("panicking bot claimed: %+v", view.Hand.Players[1].Melds)
	}
}

func TestActorAdvancedBotTurnAutoHu(t *testing.T) {
	wall := claimRiggedWall(t,
		claimHands(t, claimPongDealerHand, "123t456t789t1w1w3w4w", claimTongHandA, claimTongHandB),
		claimTile(constant.SuitTiao, 9), claimTile(constant.SuitWan, 5))
	env := newSichuanClaimEnv(t, wall)
	decider := &advancedBotDecider{turnError: true}
	env.deps.BotAdvanced = true
	env.deps.BotDecider = decider
	actor, _ := env.newActor(100, 3)
	dealerView := startBotClaimHand(t, actor)

	_, err := submitActor(t, actor, 100, 3, &value.DiscardCommand{
		HandId:  dealerView.Hand.HandId,
		Tile:    claimTile(constant.SuitWan, 1),
		ViewSeq: dealerView.Seq,
	})
	requireNoError(t, err)

	waitUntil(t, 2*time.Second, "advanced bot turn auto hu", func() bool {
		view := viewActor(t, actor, 100)
		if view.Hand == nil {
			return false
		}
		for _, candidate := range view.Hand.Wins {
			if candidate.Seat == 1 && candidate.SelfDraw {
				return true
			}
		}
		return false
	})
}
