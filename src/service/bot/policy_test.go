package bot

import (
	"context"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

func policyPureHand() []entity.Tile {
	return tilesOf(constant.SuitWan, 1, 1, 2, 2, 3, 3, 4, 5, 6, 7, 8, 9, 9)
}

func policyClaimObservation() Observation {
	observation := Observation{
		Seat:          0,
		Phase:         constant.HandPhaseClaiming,
		WallRemaining: 15,
		TurnSeq:       20,
		OwnTiles:      policyPureHand(),
		SeatDingqueSuit: [constant.SeatCount]constant.Suit{
			0: constant.SuitNone,
			1: constant.SuitTiao,
			2: constant.SuitWan,
			3: constant.SuitTiao,
		},
		DiscardHistory: []entity.Discard{
			{Seat: 1, Tile: tile(constant.SuitTiao, 7), TurnSeq: 2},
			{Seat: 1, Tile: tile(constant.SuitTong, 7), TurnSeq: 4},
			{Seat: 2, Tile: tile(constant.SuitWan, 9), TurnSeq: 3},
			{Seat: 2, Tile: tile(constant.SuitTiao, 9), TurnSeq: 5},
			{Seat: 3, Tile: tile(constant.SuitTong, 1), TurnSeq: 6},
		},
		CurrentClaimWindow: &ObservedClaimWindow{
			FromSeat: 3,
			Tile:     tile(constant.SuitWan, 9),
			MyOptions: []entity.ClaimOption{
				{Kind: constant.ClaimKindHu, Tile: tile(constant.SuitWan, 9), FanTotal: 1, Multiplier: 1},
			},
		},
	}
	return observation
}

func TestEngineDeclinesRonForRichTenpai(t *testing.T) {
	observation := policyClaimObservation()
	engine := NewEngine(DefaultConfig())
	decision, err := engine.Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("claim decision: %v", err)
	}
	if decision.Kind != TaskKindClaim || decision.ClaimKind != constant.ClaimKindPass {
		t.Fatalf("rich tenpai should decline the low-value ron: %+v", decision)
	}
	if !decision.Tile.Equal(observation.CurrentClaimWindow.Tile) {
		t.Fatalf("pass tile = %v, want window tile %v", decision.Tile, observation.CurrentClaimWindow.Tile)
	}

	greedy := DefaultConfig()
	greedy.WinEV = 0
	decision, err = NewEngine(greedy).Decide(context.Background(), observation)
	if err != nil || decision.ClaimKind != constant.ClaimKindHu {
		t.Fatalf("zero win_ev should take the ron: %+v err %v", decision, err)
	}

	greedy = DefaultConfig()
	greedy.WaitReceipts = 0
	decision, err = NewEngine(greedy).Decide(context.Background(), observation)
	if err != nil || decision.ClaimKind != constant.ClaimKindHu {
		t.Fatalf("zero wait_receipts should take the ron: %+v err %v", decision, err)
	}
}

func TestEngineMandatoryHuOnTurn(t *testing.T) {
	observation := Observation{
		Seat:          0,
		Phase:         constant.HandPhasePlaying,
		WallRemaining: 15,
		TurnSeq:       20,
		OwnTiles: append(append(tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
			tilesOf(constant.SuitTiao, 1, 2, 3)...), tilesOf(constant.SuitTong, 5, 5)...),
		TurnOptions: []entity.ClaimOption{
			{Kind: constant.ClaimKindHu, Tile: tile(constant.SuitTong, 5), FanTotal: 1, Multiplier: 1},
		},
	}
	drawn := tile(constant.SuitTong, 5)
	observation.OwnDrawn = &drawn
	decision, err := NewEngine(DefaultConfig()).Decide(context.Background(), observation)
	if err != nil || decision.Kind != TaskKindTurn || decision.ClaimKind != constant.ClaimKindHu {
		t.Fatalf("turn hu = %+v err %v", decision, err)
	}
	if !decision.Tile.Equal(tile(constant.SuitTong, 5)) {
		t.Fatalf("turn hu tile = %v", decision.Tile)
	}
}

func TestEngineMandatoryHuOnSpecialClaim(t *testing.T) {
	cases := []struct {
		name      string
		robKong   bool
		afterKong bool
	}{
		{"rob kong", true, false},
		{"after kong", false, true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			observation := policyClaimObservation()
			observation.CurrentClaimWindow.RobKong = test.robKong
			observation.CurrentClaimWindow.AfterKong = test.afterKong
			decision, err := NewEngine(DefaultConfig()).Decide(context.Background(), observation)
			if err != nil || decision.ClaimKind != constant.ClaimKindHu {
				t.Fatalf("special claim hu = %+v err %v", decision, err)
			}
		})
	}
}

func TestEngineDingquePrefersEmptySuit(t *testing.T) {
	own := tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9)
	own = append(own, tilesOf(constant.SuitTiao, 1, 2, 3)...)
	observation := Observation{Seat: 0, Phase: constant.HandPhaseDingque, WallRemaining: 55, OwnTiles: own}
	decision, err := NewEngine(DefaultConfig()).Decide(context.Background(), observation)
	if err != nil || decision.Kind != TaskKindDingque {
		t.Fatalf("dingque decision = %+v err %v", decision, err)
	}
	if decision.Suit != constant.SuitTong {
		t.Fatalf("dingque suit = %v, want empty suit tong", decision.Suit)
	}

	general := Observation{Seat: 0, Phase: constant.HandPhaseDingque, WallRemaining: 55, OwnTiles: mappingHand()}
	decision, err = NewEngine(DefaultConfig()).Decide(context.Background(), general)
	if err != nil || decision.Kind != TaskKindDingque || !decision.Suit.Valid() {
		t.Fatalf("dingque on mixed hand = %+v err %v", decision, err)
	}
}

func policyExchangeObservation(direction constant.ExchangeDirection) Observation {
	return Observation{
		Seat:              0,
		Phase:             constant.HandPhaseExchange,
		WallRemaining:     55,
		ExchangeDirection: direction,
		OwnTiles:          mappingHand(),
	}
}

func assertExchangeDecision(t *testing.T, observation Observation, decision Decision) {
	t.Helper()
	if decision.Kind != TaskKindExchange {
		t.Fatalf("exchange kind = %d", decision.Kind)
	}
	counts := make(map[entity.Tile]int, len(observation.OwnTiles))
	for _, own := range observation.OwnTiles {
		counts[own]++
	}
	suit := constant.SuitNone
	for index, chosen := range decision.ExchangeTiles {
		if !chosen.Valid() {
			t.Fatalf("exchange tile %d is invalid: %v", index, chosen)
		}
		if counts[chosen] == 0 {
			t.Fatalf("exchange tile %v is not in hand", chosen)
		}
		counts[chosen]--
		if index == 0 {
			suit = chosen.Suit
		} else if chosen.Suit != suit {
			t.Fatalf("exchange mixes suits: %+v", decision.ExchangeTiles)
		}
		if index > 0 && decision.ExchangeTiles[index-1].Rank > chosen.Rank {
			t.Fatalf("exchange tiles are not sorted: %+v", decision.ExchangeTiles)
		}
	}
}

func TestEngineExchangeDecisions(t *testing.T) {
	directions := []constant.ExchangeDirection{
		constant.ExchangeNext, constant.ExchangeOpposite, constant.ExchangePrevious,
	}
	configs := []struct {
		name   string
		config Config
	}{
		{"default", DefaultConfig()},
		{"gift", func() Config { config := DefaultConfig(); config.ExchangeGift = 3; return config }()},
		{"route", func() Config { config := DefaultConfig(); config.ExchangeRoute = 0.9; return config }()},
	}
	for _, test := range configs {
		t.Run(test.name, func(t *testing.T) {
			engine := NewEngine(test.config)
			for _, direction := range directions {
				observation := policyExchangeObservation(direction)
				first, err := engine.Decide(context.Background(), observation)
				if err != nil {
					t.Fatalf("exchange direction %d: %v", direction, err)
				}
				assertExchangeDecision(t, observation, first)
				second, err := engine.Decide(context.Background(), observation)
				if err != nil || second != first {
					t.Fatalf("exchange is not deterministic: %+v vs %+v err %v", first, second, err)
				}
			}
		})
	}
}

func policyNetPlanPosition() policyPosition {
	position := policyPosition{
		task: policyTaskTurn, seat: 0, wall: 24, turn: 20, claimFrom: -1, drawn: -1,
	}
	position.players[0] = policyPlayer{voidSuit: -1}
	position.players[1] = policyPlayer{voidSuit: 0}
	position.players[2] = policyPlayer{voidSuit: 1}
	position.players[3] = policyPlayer{voidSuit: 2}
	return position
}

func policyHandStateOf(counts arenaCounts) handState {
	hand := handState{tiles: counts}
	hand.codes = arenaEncode(counts)
	hand.setVoid(-1)
	return hand
}

func policyNetPlanOf(index int, hand handState, score float64, distance int, copies float64) policyNetPlan {
	return policyNetPlan{
		index: index, next: 1, riskTile: -1,
		ordinary: policyValue{score: score, distance: distance, copies: copies},
		hand:     hand,
	}
}

func TestPickNetPlanGates(t *testing.T) {
	weights := DefaultConfig().weights()
	ready := policyHandStateOf(arenaCountsOf(0, 1, 2, 3, 3, 4, 4, 5, 5, 6, 7, 8, 8))
	slow := policyHandStateOf(arenaCountsOf(0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 22, 23))
	if ready.distance() != 0 || slow.distance() != 1 {
		t.Fatalf("setup hands: ready distance %d slow distance %d", ready.distance(), slow.distance())
	}
	position := policyNetPlanPosition()

	t.Run("better candidate replaces original", func(t *testing.T) {
		plans := []policyNetPlan{
			policyNetPlanOf(0, slow, 1, slow.distance(), 0),
			policyNetPlanOf(1, ready, 0.9, 0, 0),
		}
		if got := newPolicy(&position, nil, &weights).pickNetPlan(0, plans); got != 1 {
			t.Fatalf("net plan = %d, want the ready candidate", got)
		}
	})

	t.Run("edge threshold reverts", func(t *testing.T) {
		strict := weights
		strict[weightEVEdge] = 20
		plans := []policyNetPlan{
			policyNetPlanOf(0, slow, 1, slow.distance(), 0),
			policyNetPlanOf(1, ready, 0.9, 0, 0),
		}
		if got := newPolicy(&position, nil, &strict).pickNetPlan(0, plans); got != 0 {
			t.Fatalf("net plan = %d, want the original plan", got)
		}
	})

	t.Run("advance gate keeps original", func(t *testing.T) {
		plain := weights
		plain[weightEVAdvance] = 0
		plans := []policyNetPlan{
			policyNetPlanOf(0, slow, 1, slow.distance(), 0),
			policyNetPlanOf(1, ready, 0.9, 0, 0),
		}
		if got := newPolicy(&position, nil, &plain).pickNetPlan(0, plans); got != 0 {
			t.Fatalf("net plan without EV advance = %d, want the original plan", got)
		}
	})

	t.Run("no active opponents keeps original", func(t *testing.T) {
		won := position
		for seat := 1; seat < constant.SeatCount; seat++ {
			player := won.players[seat]
			player.won = 1
			won.players[seat] = player
		}
		plans := []policyNetPlan{
			policyNetPlanOf(0, slow, 1, slow.distance(), 0),
			policyNetPlanOf(1, ready, 0.9, 0, 0),
		}
		if got := newPolicy(&won, nil, &weights).pickNetPlan(0, plans); got != 0 {
			t.Fatalf("net plan without opponents = %d, want the original plan", got)
		}
	})

	t.Run("missing reference keeps original", func(t *testing.T) {
		plans := []policyNetPlan{
			policyNetPlanOf(0, slow, 1, slow.distance(), 0),
			policyNetPlanOf(1, ready, 0.9, 0, 0),
		}
		if got := newPolicy(&position, nil, &weights).pickNetPlan(5, plans); got != 5 {
			t.Fatalf("net plan without reference = %d, want 5", got)
		}
	})

	t.Run("shape gate keeps original", func(t *testing.T) {
		plans := []policyNetPlan{
			policyNetPlanOf(0, slow, 1, slow.distance(), 0),
			policyNetPlanOf(1, ready, 1-weights[weightEVShape]-1, 0, 0),
		}
		if got := newPolicy(&position, nil, &weights).pickNetPlan(0, plans); got != 0 {
			t.Fatalf("net plan outside ev_shape = %d, want the original plan", got)
		}
	})

	t.Run("stable tie keeps first candidate", func(t *testing.T) {
		plans := []policyNetPlan{
			policyNetPlanOf(0, slow, 1, slow.distance(), 0),
			policyNetPlanOf(1, ready, 0.9, 0, 0),
			policyNetPlanOf(2, ready, 0.9, 0, 0),
		}
		if got := newPolicy(&position, nil, &weights).pickNetPlan(0, plans); got != 1 {
			t.Fatalf("net plan with tied candidates = %d, want 1", got)
		}
	})

	t.Run("candidate cap keeps original", func(t *testing.T) {
		plans := []policyNetPlan{
			policyNetPlanOf(0, slow, 1, slow.distance(), 0),
			policyNetPlanOf(1, slow, 0.9, slow.distance(), 0),
			policyNetPlanOf(2, slow, 0.8, slow.distance(), 0),
			policyNetPlanOf(3, slow, 0.7, slow.distance(), 0),
			policyNetPlanOf(4, ready, 0.6, 0, 0),
			policyNetPlanOf(5, policyHandStateOf(arenaCountsOf(0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 21)), 0.5, 0, 0),
		}
		measure := newPolicy(&position, nil, &weights)
		measure.initializeNetWorld()
		base := measure.planNet(&plans[0])
		if edge := measure.planNet(&plans[4]) - base - weights[weightEVEdge]; edge <= 0 {
			t.Fatalf("setup: excluded candidate is not attractive, edge %v", edge)
		}
		if got := newPolicy(&position, nil, &weights).pickNetPlan(0, plans); got != 0 {
			t.Fatalf("net plan compared past the candidate cap: %d", got)
		}
	})

	t.Run("ready risk reverts candidate", func(t *testing.T) {
		weakReady := policyHandStateOf(arenaCountsOf(0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 22))
		plans := []policyNetPlan{
			policyNetPlanOf(0, weakReady, 1, weakReady.distance(), 3),
			policyNetPlanOf(1, slow, 0.9, slow.distance(), 0),
		}
		measure := newPolicy(&position, nil, &weights)
		measure.initializeNetWorld()
		diff := measure.planNet(&plans[1]) - measure.planNet(&plans[0])
		custom := weights
		custom[weightEVEdge] = diff / 2
		if got := newPolicy(&position, nil, &custom).pickNetPlan(0, plans); got != 0 {
			t.Fatalf("net plan = %d, want the original plan once ready risk applies", got)
		}
		plans[0].ordinary.copies = 0
		if got := newPolicy(&position, nil, &custom).pickNetPlan(0, plans); got != 1 {
			t.Fatalf("net plan = %d, want the candidate when the original has no live waits", got)
		}
	})

	t.Run("exposure risk reverts candidate", func(t *testing.T) {
		exposed := policyHandStateOf(arenaCountsOf(0, 0, 1, 2, 3, 4, 5, 6, 7, 8, 8, 8, 9))
		exposed.declare(0, policyKindPong)
		exposed.change(9, -1)
		plans := []policyNetPlan{
			policyNetPlanOf(0, slow, 1, slow.distance(), 0),
			policyNetPlanOf(1, exposed, 0.9, exposed.distance(), 0),
		}
		measure := newPolicy(&position, nil, &weights)
		measure.initializeNetWorld()
		diff := measure.planNet(&plans[1]) - measure.planNet(&plans[0])
		custom := weights
		custom[weightEVEdge] = diff - 0.5
		if got := newPolicy(&position, nil, &custom).pickNetPlan(0, plans); got != 0 {
			t.Fatalf("net plan = %d, want the original plan once exposure risk applies", got)
		}
		custom[weightEVExposureEdge] = 0
		if got := newPolicy(&position, nil, &custom).pickNetPlan(0, plans); got != 1 {
			t.Fatalf("net plan = %d, want the candidate with the exposure penalty disabled", got)
		}
	})
}

func TestPolicyMarksKnownSingletonFromExchange(t *testing.T) {
	position := policyPosition{
		task: policyTaskTurn, seat: 0, wall: 20, turn: 8,
		claimFrom: -1, drawn: -1, exchangeOffset: 1,
	}
	position.exchangeRetained[2] = 1
	for meld := 0; meld < 4; meld++ {
		position.players[1].meldTiles[meld] = 10 + meld
		position.players[1].meldKinds[meld] = int(policyKindPong)
	}
	position.players[1].meldCount = 4
	position.players[1].concealedCount = 1
	position.players[1].voidSuit = 2
	weights := DefaultConfig().weights()

	built := newPolicy(&position, nil, &weights)
	if got := built.threat.exchangeRecipient; got != 1 {
		t.Fatalf("exchange recipient = %d, want 1", got)
	}
	opponent := &built.threat.opponents[1]
	if !opponent.knownSingletonSet || opponent.knownSingleton != 2 {
		t.Fatalf("known singleton = %+v, want tile 2", opponent)
	}
	if opponent.knownWaitPoints != 8 {
		t.Fatalf("known wait points = %v, want 8", opponent.knownWaitPoints)
	}
	if got := defenseReady(&built.threat, 1); got != 1 {
		t.Fatalf("known wait ready = %v, want 1", got)
	}
	if got := defenseRiskOf(&built.threat, 1, 2); got != (defenseRiskValue{probability: 1, points: 8}) {
		t.Fatalf("known wait risk = %+v, want {1 8}", got)
	}

	dingqueSingleton := position
	dingqueSingleton.players[1].voidSuit = 0
	built = newPolicy(&dingqueSingleton, nil, &weights)
	if !built.threat.opponents[1].knownSingletonSet || built.threat.opponents[1].knownWaitPoints != 0 {
		t.Fatalf("dingque singleton = %+v, want known without waits", built.threat.opponents[1])
	}

	manyTiles := position
	manyTiles.players[1].concealedCount = 2
	built = newPolicy(&manyTiles, nil, &weights)
	if built.threat.opponents[1].knownSingletonSet {
		t.Fatal("concealed count above one should not mark a known singleton")
	}
}
