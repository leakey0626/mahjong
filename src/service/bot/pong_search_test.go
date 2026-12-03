package bot

import (
	"context"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

func pongPassObservation() Observation {
	claim := tile(constant.SuitWan, 8)
	return Observation{
		Phase:          constant.HandPhaseClaiming,
		Seat:           0,
		ActingSeat:     3,
		TurnSeq:        24,
		WallRemaining:  24,
		OwnTiles:       append(tilesOf(constant.SuitWan, 1, 2, 3, 4, 6, 8, 8), tilesOf(constant.SuitTiao, 2, 3, 4, 5, 6, 9)...),
		OwnHasDingque:  true,
		OwnDingqueSuit: constant.SuitTong,
		SeatDingqueSuit: [4]constant.Suit{
			constant.SuitTong, constant.SuitWan, constant.SuitTong, constant.SuitTiao,
		},
		SeatHasDingque: [4]bool{true, true, true, true},
		TileCounts:     [4]int{13, 13, 13, 13},
		DiscardHistory: []entity.Discard{{Seat: 3, Tile: claim, TurnSeq: 24}},
		CurrentClaimWindow: &ObservedClaimWindow{
			FromSeat: 3, Tile: claim, TurnSeq: 24,
			MyOptions: []entity.ClaimOption{{Kind: constant.ClaimKindPong, Tile: claim}},
		},
	}
}

func postPongDiscardObservation() Observation {
	observation := pongPassObservation()
	claim := observation.CurrentClaimWindow.Tile
	discard := observation.DiscardHistory[0]
	observation.OwnTiles = append(observation.OwnTiles[:5], observation.OwnTiles[7:]...)
	observation.OwnMelds = []entity.Meld{{
		Kind: constant.MeldKindPong, Tiles: []entity.Tile{claim, claim, claim}, FromSeat: discard.Seat,
	}}
	observation.Melds[0] = observation.OwnMelds
	observation.TileCounts[0] -= 2
	observation.Phase = constant.HandPhasePlaying
	observation.ActingSeat = 0
	observation.TurnSeq++
	observation.CurrentClaimWindow = nil
	return observation
}

func TestPongSearchObservationGates(t *testing.T) {
	if !IsPongPassObservation(pongPassObservation()) || !IsPostPongDiscardObservation(postPongDiscardObservation()) {
		t.Fatal("expected eligible ordinary Pong decisions")
	}
	for _, kind := range []constant.ClaimKind{constant.ClaimKindHu, constant.ClaimKindKong} {
		observation := pongPassObservation()
		window := observation.CurrentClaimWindow
		window.MyOptions = append(window.MyOptions, entity.ClaimOption{Kind: kind, Tile: window.Tile})
		if IsPongPassObservation(observation) {
			t.Fatalf("Pong search unexpectedly accepts option %v", kind)
		}
	}
	observation := pongPassObservation()
	observation.CurrentClaimWindow.RobKong = true
	if IsPongPassObservation(observation) {
		t.Fatal("rob-kong must keep its own claim policy")
	}
	observation = pongPassObservation()
	observation.CurrentClaimWindow.AfterKong = true
	if IsPongPassObservation(observation) {
		t.Fatal("after-kong claim must keep its own policy")
	}
	observation = postPongDiscardObservation()
	observation.TurnSeq++
	if IsPostPongDiscardObservation(observation) {
		t.Fatal("Pong followed by a different turn must keep its own policy")
	}
	observation = postPongDiscardObservation()
	observation.OwnTiles[0] = tile(constant.SuitTong, 1)
	if IsPostPongDiscardObservation(observation) {
		t.Fatal("post-Pong forced void discard must keep its own policy")
	}
}

func TestPongSearchCountsInitialDrawsFromBranchActor(t *testing.T) {
	position := &policyPosition{seat: 0, claimFrom: 3}
	position.players[2].won = 1
	policy := &policy{position: position, active: 2}
	if draws := pongDrawsToSelf(policy, policy.nextActiveSeat(position.claimFrom)); draws != 1 {
		t.Fatalf("passing when next should draw immediately, got %d wall draws", draws)
	}
	if draws := pongDrawsToSelf(policy, policy.nextActiveSeat(position.seat)); draws != 3 {
		t.Fatalf("Pong should consume both active opponents' draws before own draw, got %d", draws)
	}
}

func TestPongSearchProducesLegalDeterministicDecisions(t *testing.T) {
	base := NewPongSearchEngine(DefaultConfig(), DefenseCalibration{})
	refined := base.
		WithPongSearch(PongSearchOptions{CompetingHu: true, SecondDrawBranches: 3})
	closeClaim := pongPassObservation()
	closeClaim.WallRemaining = 8
	closeFollowup := postPongDiscardObservation()
	closeFollowup.WallRemaining = 9
	closeFollowup.OwnMelds[0].FromSeat = 1
	closeFollowup.DiscardHistory[0].Seat = 1
	for _, test := range []struct {
		name        string
		engine      *Engine
		observation Observation
		deep        bool
	}{
		{"one-draw claim", base, pongPassObservation(), false},
		{"one-draw followup", base, postPongDiscardObservation(), false},
		{"second-draw claim", refined, closeClaim, true},
		{"second-draw followup", refined, closeFollowup, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			observation := test.observation
			ctx := context.Background()
			decision, trace, err := test.engine.DecideWithTrace(ctx, observation)
			if err != nil {
				t.Fatal(err)
			}
			replay, replayTrace, err := test.engine.DecideWithTrace(ctx, observation)
			if err != nil || replay != decision || replayTrace != trace {
				t.Fatalf("replay diverged, got %+v %+v %v, want %+v %+v", replay, replayTrace, err, decision, trace)
			}
			if observation.Phase == constant.HandPhaseClaiming {
				window := observation.CurrentClaimWindow
				if !trace.PongPassCompared || trace.PongFollowupCompared ||
					trace.PongPassSecondDraw != test.deep || trace.PongFollowupSecondDraw {
					t.Fatalf("expected Pong/Pass comparison (deep=%t), got %+v", test.deep, trace)
				}
				if decision.Kind != TaskKindClaim || decision.Tile != window.Tile ||
					(decision.ClaimKind != constant.ClaimKindPong && decision.ClaimKind != constant.ClaimKindPass) {
					t.Fatalf("illegal claim decision %+v", decision)
				}
			} else {
				if !trace.PongFollowupCompared || trace.PongPassCompared ||
					trace.PongFollowupSecondDraw != test.deep || trace.PongPassSecondDraw {
					t.Fatalf("expected post-Pong discard comparison (deep=%t), got %+v", test.deep, trace)
				}
				valid := false
				for _, tile := range observation.OwnTiles {
					valid = valid || tile == decision.Tile
				}
				if decision.Kind != TaskKindTurn || decision.ClaimKind != 0 || !valid {
					t.Fatalf("illegal followup discard %+v", decision)
				}
			}
		})
	}
}

func TestPongSearchSecondDrawSkipsUnpairedWall(t *testing.T) {
	search := discardSearch{policy: &policy{active: 1}}
	short, long := pongDrawLine{wall: 1}, pongDrawLine{wall: 2}
	if search.refinePongPair(context.Background(), &short, &long, 3) ||
		search.refinePongPair(context.Background(), &long, &short, 3) {
		t.Fatal("both lines need enough wall to reach the second draw")
	}
}
