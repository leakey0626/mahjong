package bot

import (
	"context"
	"math/rand"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
)

func pimcObservation() Observation {
	own := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 2, 3, 5, 5),
	)
	return Observation{
		TableId:            "table",
		HandId:             "hand",
		Seat:               0,
		UserId:             1,
		Phase:              constant.HandPhasePlaying,
		TurnSeq:            3,
		WallRemaining:      constant.WallSize - len(own) - 3*constant.HandSize,
		ActingSeat:         0,
		OwnTiles:           own,
		OwnDingqueSuit:     constant.SuitTong,
		OwnHasDingque:      true,
		SeatDingqueSuit:    [constant.SeatCount]constant.Suit{constant.SuitTong, constant.SuitWan, constant.SuitTiao, constant.SuitTong},
		SeatHasDingque:     [constant.SeatCount]bool{true, true, true, true},
		TileCounts:         [constant.SeatCount]int{len(own), constant.HandSize, constant.HandSize, constant.HandSize},
		CurrentClaimWindow: nil,
	}
}

func pimcTestEngine(t *testing.T) *Engine {
	t.Helper()
	config := DefaultConfig()
	config.EnableDingqueMC = false
	config.EnableEndgameEV = false
	config.Budget.SafetySamples = 4
	config.PIMC.Enabled = true
	config.PIMC.Rollouts = 2
	config.PIMC.Depth = 6
	config.PIMC.TopCandidates = 2
	return NewEngine(rule.NewSichuan(), config)
}

func TestPIMCDecideIsDeterministicAndLegal(t *testing.T) {
	engine := pimcTestEngine(t)
	observation := pimcObservation()

	first, err := engine.Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("first decide: %v", err)
	}
	second, err := engine.Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("second decide: %v", err)
	}
	if first.Kind != TaskKindTurn || second.Kind != TaskKindTurn {
		t.Fatalf("kinds = %v/%v, want turn", first.Kind, second.Kind)
	}
	if first.Tile != second.Tile {
		t.Fatalf("pimc decision not deterministic: %v vs %v", first.Tile, second.Tile)
	}
	if tileCount(observation.OwnTiles, first.Tile) == 0 {
		t.Fatalf("decided tile %v not in own hand", first.Tile)
	}
	if first.Tile.Suit == observation.OwnDingqueSuit {
		t.Fatalf("decided dingque tile %v", first.Tile)
	}
}

func TestPIMCReturnsLegalDecisionWhenDeadlineExpires(t *testing.T) {
	config := DefaultConfig()
	config.EnableDingqueMC = false
	config.EnableEndgameEV = false
	config.Budget.SafetySamples = 4
	config.Budget.DecisionLimitMS = 1
	config.PIMC.Enabled = true
	config.PIMC.Rollouts = 16
	config.PIMC.Depth = 32
	config.PIMC.TopCandidates = 4
	engine := NewEngine(rule.NewSichuan(), config)

	decision, err := engine.Decide(context.Background(), pimcObservation())
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.Kind != TaskKindTurn {
		t.Fatalf("kind = %v, want turn", decision.Kind)
	}
	if tileCount(pimcObservation().OwnTiles, decision.Tile) == 0 {
		t.Fatalf("decided tile %v not in own hand", decision.Tile)
	}
}

func TestPIMCWallConservesTiles(t *testing.T) {
	observation := pimcObservation()
	config := DefaultConfig()
	config.Budget.SafetySamples = 3
	config.PIMC.Enabled = true
	sampler := newSafetySampler(context.Background(), observation, config, "safety")
	if len(sampler.sets) != 3 {
		t.Fatalf("sampler sets = %d, want 3", len(sampler.sets))
	}
	for index, sample := range sampler.sets {
		wall, ok := pimcWall(observation, sample, randSource(index))
		if !ok {
			t.Fatalf("sample %d wall reconstruction failed", index)
		}
		if len(wall) != observation.WallRemaining {
			t.Fatalf("sample %d wall = %d, want %d", index, len(wall), observation.WallRemaining)
		}
		seen := countKinds(observation.OwnTiles)
		for seat := 0; seat < constant.SeatCount; seat++ {
			if seat == observation.Seat {
				continue
			}
			for _, tile := range sample[seat] {
				seen[kindIndex(tile)]++
			}
		}
		for _, tile := range wall {
			seen[kindIndex(tile)]++
		}
		total := 0
		for kind := 0; kind < tileKindCount; kind++ {
			if seen[kind] > constant.CopiesPerTile {
				t.Fatalf("sample %d kind %d seen %d times", index, kind, seen[kind])
			}
			total += seen[kind]
		}
		if total != constant.WallSize {
			t.Fatalf("sample %d total tiles = %d, want %d", index, total, constant.WallSize)
		}
	}
}

func randSource(seed int) *rand.Rand {
	return rand.New(rand.NewSource(int64(seed) + 1))
}

func TestPIMCWinPayments(t *testing.T) {
	engine := pimcTestEngine(t)
	observation := pimcObservation()
	session := &decisionSession{engine: engine, observation: observation}
	state := newPIMCState(session, [constant.SeatCount][]entity.Tile{}, nil, observation.OwnTiles[:constant.HandSize])
	state.won[2] = true

	selfDrawHand := append([]entity.Tile{}, observation.OwnTiles...)
	selfDrawTile := tile(constant.SuitTiao, 5)
	selfDraw := value.WinInput{Tile: selfDrawTile, SelfDraw: true, FromSeat: -1}
	state.recordWin(0, selfDrawHand, selfDraw)
	if !state.won[0] {
		t.Fatal("self draw win did not mark seat won")
	}
	if state.value <= 0 {
		t.Fatalf("self draw value = %v, want positive", state.value)
	}

	state = newPIMCState(session, [constant.SeatCount][]entity.Tile{}, nil, observation.OwnTiles[:constant.HandSize])
	state.dingque[1] = constant.SuitTong
	state.hasDingque[1] = true
	state.hands[1] = tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9)
	state.hands[1] = append(state.hands[1], tilesOf(constant.SuitTiao, 1, 2, 3, 5)...)
	state.recordWin(1, addTile(state.hands[1], selfDrawTile), selfDraw)
	if state.value >= 0 {
		t.Fatalf("opponent self draw value = %v, want negative", state.value)
	}

	state = newPIMCState(session, [constant.SeatCount][]entity.Tile{}, nil, observation.OwnTiles[:constant.HandSize])
	state.dingque[1] = constant.SuitTong
	state.hasDingque[1] = true
	state.hands[1] = tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9)
	state.hands[1] = append(state.hands[1], tilesOf(constant.SuitTiao, 1, 2, 3, 5)...)
	before := state.value
	state.recordWin(1, state.hands[1], value.WinInput{Tile: selfDrawTile, FromSeat: observation.Seat})
	if state.value >= before {
		t.Fatalf("opponent discard win value = %v, want below %v", state.value, before)
	}
}

func TestPIMCStateRolloutConsumesWall(t *testing.T) {
	engine := pimcTestEngine(t)
	observation := pimcObservation()
	session := &decisionSession{engine: engine, observation: observation}
	wall := concatTiles(
		tilesOf(constant.SuitTong, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitWan, 3, 6, 9),
		tilesOf(constant.SuitTiao, 2, 4, 6, 8, 9),
	)
	state := newPIMCState(session, [constant.SeatCount][]entity.Tile{}, wall, observation.OwnTiles[:constant.HandSize])
	for seat := 1; seat < constant.SeatCount; seat++ {
		state.hands[seat] = concatTiles(
			tilesOf(constant.SuitWan, 1, 4, 7),
			tilesOf(constant.SuitTiao, 2, 5, 8),
			tilesOf(constant.SuitWan, 2, 5, 8),
			tilesOf(constant.SuitTiao, 3, 6, 9),
			tilesOf(constant.SuitWan, 9),
		)
		state.dingque[seat] = constant.SuitTong
		state.hasDingque[seat] = true
	}
	value := state.run()
	if len(state.wall) > len(wall) {
		t.Fatalf("wall grew from %d to %d", len(wall), len(state.wall))
	}
	if state.ourDraws > engine.config.PIMC.Depth {
		t.Fatalf("our draws = %d, want <= %d", state.ourDraws, engine.config.PIMC.Depth)
	}
	if value != value {
		t.Fatalf("value is NaN")
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		size := len(state.hands[seat])
		if size != 0 && size != constant.HandSize && size != constant.HandSize+1 {
			t.Fatalf("seat %d hand size = %d", seat, size)
		}
	}
}

func TestPIMCDiscardHelpersKeepTileCount(t *testing.T) {
	engine := pimcTestEngine(t)
	observation := pimcObservation()
	session := &decisionSession{engine: engine, observation: observation}
	hand := append([]entity.Tile{}, observation.OwnTiles...)
	state := newPIMCState(session, [constant.SeatCount][]entity.Tile{}, nil, hand)
	state.hasDingque[0] = true
	state.dingque[0] = constant.SuitTong

	discard, remaining := state.chooseSimDiscard(0, append(append([]entity.Tile{}, hand...), tile(constant.SuitTong, 1)))
	if discard.Suit != constant.SuitTong {
		t.Fatalf("dingque discard = %v, want ton", discard)
	}
	if len(remaining) != len(hand)+1-1 {
		t.Fatalf("remaining = %d, want %d", len(remaining), len(hand))
	}

	discard, remaining = state.chooseSimDiscard(0, hand)
	if len(remaining) != len(hand)-1 {
		t.Fatalf("remaining = %d, want %d", len(remaining), len(hand)-1)
	}
	if tileCount(hand, discard) == 0 {
		t.Fatalf("discard %v not in hand", discard)
	}

	opponentHand := concatTiles(
		tilesOf(constant.SuitWan, 1, 4, 7),
		tilesOf(constant.SuitTiao, 2, 5, 8),
		tilesOf(constant.SuitWan, 2, 5, 8),
		tilesOf(constant.SuitTiao, 3, 6, 9),
		tilesOf(constant.SuitWan, 9),
	)
	discard, remaining = state.chooseSimDiscard(1, opponentHand)
	if len(remaining) != len(opponentHand)-1 || tileCount(opponentHand, discard) == 0 {
		t.Fatalf("opponent discard = %v remaining=%d", discard, len(remaining))
	}
}

func TestPIMCRunStopsWhenAllOpponentsWon(t *testing.T) {
	engine := pimcTestEngine(t)
	observation := pimcObservation()
	session := &decisionSession{engine: engine, observation: observation}
	state := newPIMCState(session, [constant.SeatCount][]entity.Tile{}, []entity.Tile{tile(constant.SuitTong, 1)}, observation.OwnTiles[:constant.HandSize])
	state.won[1] = true
	state.won[2] = true
	state.won[3] = true
	before := state.value
	if got := state.run(); got != before {
		t.Fatalf("value = %v, want %v", got, before)
	}
	if state.ourDraws != 0 {
		t.Fatalf("our draws = %d, want 0", state.ourDraws)
	}
}

func TestPIMCSettleCheckPaysDajiao(t *testing.T) {
	engine := pimcTestEngine(t)
	observation := pimcObservation()
	session := &decisionSession{engine: engine, observation: observation}
	badHand := concatTiles(
		tilesOf(constant.SuitWan, 1, 4, 7),
		tilesOf(constant.SuitWan, 2, 5, 8),
		tilesOf(constant.SuitTiao, 1, 4, 7),
		tilesOf(constant.SuitTiao, 2, 5, 8),
		tilesOf(constant.SuitTiao, 9),
	)
	state := newPIMCState(session, [constant.SeatCount][]entity.Tile{}, nil, badHand)
	state.won[3] = true
	state.dingque[1] = constant.SuitTong
	state.hasDingque[1] = true
	state.dingque[2] = constant.SuitTong
	state.hasDingque[2] = true
	state.hands[1] = concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 2, 3, 5),
	)
	state.hands[2] = concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 2, 3, 6),
	)
	state.settleCheck()
	if state.value >= 0 {
		t.Fatalf("dajiao value = %v, want negative", state.value)
	}
}
