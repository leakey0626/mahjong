package bot

import (
	"errors"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

func TestPolicyTaskOf(t *testing.T) {
	cases := []struct {
		phase constant.HandPhase
		want  policyTask
		ok    bool
	}{
		{constant.HandPhaseExchange, policyTaskExchange, true},
		{constant.HandPhaseDingque, policyTaskDingque, true},
		{constant.HandPhasePlaying, policyTaskTurn, true},
		{constant.HandPhaseClaiming, policyTaskClaim, true},
		{constant.HandPhaseEnded, 0, false},
		{constant.HandPhase(99), 0, false},
	}
	for _, test := range cases {
		got, ok := policyTaskOf(test.phase)
		if ok != test.ok || (ok && got != test.want) {
			t.Fatalf("task of phase %d = %d/%v, want %d/%v", test.phase, got, ok, test.want, test.ok)
		}
	}
}

func TestPolicyExchangeActions(t *testing.T) {
	observation := Observation{OwnTiles: []entity.Tile{
		tile(constant.SuitWan, 1), tile(constant.SuitWan, 1), tile(constant.SuitWan, 1), tile(constant.SuitWan, 2),
		tile(constant.SuitTiao, 5), tile(constant.SuitTong, 9),
	}}
	actions, err := policyExchangeActions(observation)
	if err != nil {
		t.Fatalf("exchange actions: %v", err)
	}
	want := []policyAction{
		{kind: policyKindExchange, a: 0, b: 0, c: 0},
		{kind: policyKindExchange, a: 0, b: 0, c: 1},
	}
	if len(actions) != len(want) {
		t.Fatalf("exchange actions = %+v, want %+v", actions, want)
	}
	for index := range want {
		if actions[index] != want[index] {
			t.Fatalf("exchange action %d = %+v, want %+v", index, actions[index], want[index])
		}
	}

	double := Observation{OwnTiles: []entity.Tile{
		tile(constant.SuitWan, 1), tile(constant.SuitWan, 1), tile(constant.SuitWan, 1),
		tile(constant.SuitWan, 2), tile(constant.SuitWan, 2),
	}}
	actions, err = policyExchangeActions(double)
	if err != nil || len(actions) != 3 {
		t.Fatalf("pair exchange actions = %+v, err %v", actions, err)
	}
	want = []policyAction{
		{kind: policyKindExchange, a: 0, b: 0, c: 0},
		{kind: policyKindExchange, a: 0, b: 0, c: 1},
		{kind: policyKindExchange, a: 0, b: 1, c: 1},
	}
	for index := range want {
		if actions[index] != want[index] {
			t.Fatalf("pair exchange action %d = %+v, want %+v", index, actions[index], want[index])
		}
	}

	if _, err := policyExchangeActions(Observation{OwnTiles: []entity.Tile{
		tile(constant.SuitWan, 1), tile(constant.SuitWan, 2), tile(constant.SuitTiao, 1),
	}}); !errors.Is(err, ErrNoDecision) {
		t.Fatalf("exchange without a legal triplet = %v, want ErrNoDecision", err)
	}
	if _, err := policyExchangeActions(Observation{OwnTiles: []entity.Tile{entity.Tile{}}}); err == nil {
		t.Fatal("exchange accepted an invalid tile")
	}
}

func turnObservation() Observation {
	own := tilesOf(constant.SuitWan, 1, 1, 1, 1, 2, 2, 2, 2)
	own = append(own, tilesOf(constant.SuitWan, 5, 5)...)
	own = append(own, tilesOf(constant.SuitTiao, 3, 3, 3, 3)...)
	return Observation{
		Phase:          constant.HandPhasePlaying,
		OwnTiles:       own,
		OwnDingqueSuit: constant.SuitTiao,
	}
}

func TestPolicyTurnActions(t *testing.T) {
	observation := turnObservation()
	drawn := tile(constant.SuitWan, 5)
	observation.OwnDrawn = &drawn
	observation.TurnOptions = []entity.ClaimOption{
		{Kind: constant.ClaimKindKong, Tile: tile(constant.SuitTiao, 3)},
		{Kind: constant.ClaimKindHu, Tile: tile(constant.SuitWan, 5), FanTotal: 4, Multiplier: 9},
		{Kind: constant.ClaimKindPong, Tile: tile(constant.SuitTiao, 3)},
		{Kind: constant.ClaimKindAddedKong, Tile: tile(constant.SuitWan, 2)},
		{Kind: constant.ClaimKindConcealedKong, Tile: tile(constant.SuitWan, 1)},
	}
	actions, err := policyTurnActions(observation)
	if err != nil {
		t.Fatalf("turn actions: %v", err)
	}
	want := []policyAction{
		{kind: policyKindHu, a: 4, b: -1, c: -1, multiplier: 9},
		{kind: policyKindConcealedKong, a: 0, b: -1, c: -1},
		{kind: policyKindAddedKong, a: 1, b: -1, c: -1},
		{kind: policyKindDiscard, a: 11, b: -1, c: -1},
	}
	if len(actions) != len(want) {
		t.Fatalf("turn actions = %+v, want %+v", actions, want)
	}
	for index := range want {
		if actions[index] != want[index] {
			t.Fatalf("turn action %d = %+v, want %+v", index, actions[index], want[index])
		}
	}

	observation.OwnDingqueSuit = constant.SuitNone
	actions, err = policyTurnActions(observation)
	if err != nil || len(actions) != 7 {
		t.Fatalf("turn actions without void = %+v, err %v", actions, err)
	}
	wantDiscards := []int{0, 1, 4, 11}
	for index, tileID := range wantDiscards {
		action := actions[3+index]
		if action.kind != policyKindDiscard || action.a != tileID || action.b != -1 || action.c != -1 {
			t.Fatalf("discard action %d = %+v, want tile %d", 3+index, action, tileID)
		}
	}

	noOptionTile := observation
	noOptionTile.OwnDingqueSuit = constant.SuitTiao
	noOptionTile.TurnOptions = []entity.ClaimOption{{Kind: constant.ClaimKindHu, FanTotal: 2, Multiplier: 7}}
	actions, err = policyTurnActions(noOptionTile)
	if err != nil || len(actions) != 2 {
		t.Fatalf("hu without option tile actions = %+v, err %v", actions, err)
	}
	if actions[0].kind != policyKindHu || actions[0].a != 4 || actions[0].multiplier != 7 {
		t.Fatalf("hu without option tile = %+v, want drawn tile", actions[0])
	}

	invalid := Observation{OwnTiles: []entity.Tile{entity.Tile{}}}
	if _, err := policyTurnActions(invalid); err == nil {
		t.Fatal("turn accepted an invalid tile")
	}
}

func TestPolicyClaimActions(t *testing.T) {
	window := &ObservedClaimWindow{
		FromSeat: 1,
		Tile:     tile(constant.SuitWan, 5),
		MyOptions: []entity.ClaimOption{
			{Kind: constant.ClaimKindHu, Tile: tile(constant.SuitWan, 5), FanTotal: 2, Multiplier: 6},
			{Kind: constant.ClaimKindKong, Tile: tile(constant.SuitWan, 5)},
			{Kind: constant.ClaimKindPong, Tile: tile(constant.SuitWan, 5)},
			{Kind: constant.ClaimKindHu, Tile: tile(constant.SuitWan, 5), FanTotal: 1, Multiplier: 3},
		},
	}
	observation := Observation{Phase: constant.HandPhaseClaiming, CurrentClaimWindow: window}
	actions, err := policyClaimActions(observation)
	if err != nil {
		t.Fatalf("claim actions: %v", err)
	}
	want := []policyAction{
		{kind: policyKindHu, a: 4, b: -1, c: -1, multiplier: 6},
		{kind: policyKindExposedKong, a: 4, b: -1, c: -1},
		{kind: policyKindPong, a: 4, b: -1, c: -1},
		{kind: policyKindHu, a: 4, b: -1, c: -1, multiplier: 3},
		{kind: policyKindPass, a: 4, b: -1, c: -1},
	}
	if len(actions) != len(want) {
		t.Fatalf("claim actions = %+v, want %+v", actions, want)
	}
	for index := range want {
		if actions[index] != want[index] {
			t.Fatalf("claim action %d = %+v, want %+v", index, actions[index], want[index])
		}
	}

	if _, err := policyClaimActions(Observation{}); !errors.Is(err, ErrNoDecision) {
		t.Fatalf("claim without window = %v, want ErrNoDecision", err)
	}
	invalid := Observation{CurrentClaimWindow: &ObservedClaimWindow{Tile: entity.Tile{}}}
	if _, err := policyClaimActions(invalid); err == nil {
		t.Fatal("claim accepted an invalid window tile")
	}
}

func TestPolicyDecisionMapping(t *testing.T) {
	exchange := []policyAction{{kind: policyKindExchange, a: 0, b: 9, c: 18}}
	wantExchange := Decision{
		Kind: TaskKindExchange,
		ExchangeTiles: [constant.ExchangeTileCount]entity.Tile{
			tile(constant.SuitWan, 1), tile(constant.SuitTiao, 1), tile(constant.SuitTong, 1),
		},
	}
	if got, err := policyDecision(Observation{}, policyTaskExchange, exchange, 0); err != nil || got != wantExchange {
		t.Fatalf("exchange decision = %+v, err %v", got, err)
	}
	if _, err := policyDecision(Observation{}, policyTaskExchange, []policyAction{{a: 27}}, 0); !errors.Is(err, ErrNoDecision) {
		t.Fatalf("exchange out-of-range tile = %v, want ErrNoDecision", err)
	}

	if got, err := policyDecision(Observation{}, policyTaskDingque, []policyAction{{a: 2}}, 0); err != nil ||
		got != (Decision{Kind: TaskKindDingque, Suit: constant.SuitTong}) {
		t.Fatalf("dingque decision = %+v, err %v", got, err)
	}
	for _, suit := range []int{-1, 3} {
		if _, err := policyDecision(Observation{}, policyTaskDingque, []policyAction{{a: suit}}, 0); !errors.Is(err, ErrNoDecision) {
			t.Fatalf("dingque suit %d = %v, want ErrNoDecision", suit, err)
		}
	}

	turnCases := []struct {
		action policyAction
		want   Decision
	}{
		{policyAction{kind: policyKindDiscard, a: 4}, Decision{Kind: TaskKindTurn, Tile: tile(constant.SuitWan, 5)}},
		{policyAction{kind: policyKindHu, a: 4}, Decision{Kind: TaskKindTurn, ClaimKind: constant.ClaimKindHu, Tile: tile(constant.SuitWan, 5)}},
		{policyAction{kind: policyKindConcealedKong, a: 4}, Decision{Kind: TaskKindTurn, ClaimKind: constant.ClaimKindConcealedKong, Tile: tile(constant.SuitWan, 5)}},
		{policyAction{kind: policyKindAddedKong, a: 4}, Decision{Kind: TaskKindTurn, ClaimKind: constant.ClaimKindAddedKong, Tile: tile(constant.SuitWan, 5)}},
	}
	for _, test := range turnCases {
		got, err := policyDecision(Observation{}, policyTaskTurn, []policyAction{test.action}, 0)
		if err != nil || got != test.want {
			t.Fatalf("turn decision %+v = %+v, err %v", test.action, got, err)
		}
	}
	if _, err := policyDecision(Observation{}, policyTaskTurn, []policyAction{{kind: policyKindPass, a: 4}}, 0); !errors.Is(err, ErrNoDecision) {
		t.Fatalf("turn pass decision = %v, want ErrNoDecision", err)
	}
	if _, err := policyDecision(Observation{}, policyTaskTurn, []policyAction{{kind: policyKindDiscard, a: -1}}, 0); !errors.Is(err, ErrNoDecision) {
		t.Fatalf("turn invalid tile = %v, want ErrNoDecision", err)
	}

	observation := Observation{CurrentClaimWindow: &ObservedClaimWindow{Tile: tile(constant.SuitWan, 5)}}
	claimCases := []struct {
		action policyAction
		want   Decision
	}{
		{policyAction{kind: policyKindHu, a: 4}, Decision{Kind: TaskKindClaim, ClaimKind: constant.ClaimKindHu, Tile: tile(constant.SuitWan, 5)}},
		{policyAction{kind: policyKindExposedKong, a: 4}, Decision{Kind: TaskKindClaim, ClaimKind: constant.ClaimKindKong, Tile: tile(constant.SuitWan, 5)}},
		{policyAction{kind: policyKindPong, a: 4}, Decision{Kind: TaskKindClaim, ClaimKind: constant.ClaimKindPong, Tile: tile(constant.SuitWan, 5)}},
		{policyAction{kind: policyKindPass, a: -1}, Decision{Kind: TaskKindClaim, ClaimKind: constant.ClaimKindPass, Tile: tile(constant.SuitWan, 5)}},
	}
	for _, test := range claimCases {
		got, err := policyDecision(observation, policyTaskClaim, []policyAction{test.action}, 0)
		if err != nil || got != test.want {
			t.Fatalf("claim decision %+v = %+v, err %v", test.action, got, err)
		}
	}
	if _, err := policyDecision(observation, policyTaskClaim, []policyAction{{kind: policyKindConcealedKong, a: 4}}, 0); !errors.Is(err, ErrNoDecision) {
		t.Fatalf("claim concealed kong = %v, want ErrNoDecision", err)
	}
	if _, err := policyDecision(Observation{}, policyTaskClaim, []policyAction{{kind: policyKindPass}}, 0); !errors.Is(err, ErrNoDecision) {
		t.Fatalf("claim without window = %v, want ErrNoDecision", err)
	}

	if _, err := policyDecision(observation, policyTaskClaim, []policyAction{{kind: policyKindPass}}, -1); !errors.Is(err, ErrNoDecision) {
		t.Fatalf("negative index = %v, want ErrNoDecision", err)
	}
	if _, err := policyDecision(observation, policyTaskClaim, []policyAction{{kind: policyKindPass}}, 1); !errors.Is(err, ErrNoDecision) {
		t.Fatalf("index past end = %v, want ErrNoDecision", err)
	}
	if _, err := policyActionsFor(Observation{}, policyTask(99)); !errors.Is(err, ErrNoDecision) {
		t.Fatalf("unknown task actions = %v, want ErrNoDecision", err)
	}
	dingqueActions, err := policyActionsFor(Observation{}, policyTaskDingque)
	if err != nil || len(dingqueActions) != 3 || dingqueActions[0].a != 0 || dingqueActions[2].a != 2 {
		t.Fatalf("dingque actions = %+v, err %v", dingqueActions, err)
	}
}
