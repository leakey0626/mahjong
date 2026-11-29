package bot

import (
	"context"
	"math"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

func playingObservation(seat int, hand []entity.Tile) Observation {
	observation := Observation{
		TableId:        "table-1",
		HandId:         "hand-1",
		Seat:           seat,
		UserId:         101,
		Phase:          constant.HandPhasePlaying,
		TurnSeq:        7,
		WallRemaining:  60,
		ActingSeat:     seat,
		OwnTiles:       append([]entity.Tile{}, hand...),
		OwnDingqueSuit: constant.SuitTong,
	}
	observation.TileCounts[seat] = len(hand)
	for other := 0; other < constant.SeatCount; other++ {
		if other == seat {
			continue
		}
		observation.TileCounts[other] = 13
	}
	return observation
}

func claimObservation(seat int, hand []entity.Tile, option constant.ClaimKind, claimed entity.Tile) Observation {
	observation := Observation{
		TableId:        "table-1",
		HandId:         "hand-1",
		Seat:           seat,
		UserId:         101,
		Phase:          constant.HandPhaseClaiming,
		TurnSeq:        9,
		WallRemaining:  50,
		ActingSeat:     (seat + 1) % constant.SeatCount,
		OwnTiles:       append([]entity.Tile{}, hand...),
		OwnDingqueSuit: constant.SuitTong,
	}
	observation.CurrentClaimWindow = &ObservedClaimWindow{
		WindowId:  "window-1",
		FromSeat:  1,
		Tile:      claimed,
		TurnSeq:   9,
		MyOptions: []entity.ClaimOption{{Kind: option, Tile: claimed, FromSeat: 1}},
	}
	return observation
}

func TestDecideAlwaysTakesHu(t *testing.T) {
	engine := NewEngine(nil, DefaultConfig())
	hand := concatTiles(tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9), tilesOf(constant.SuitTiao, 1, 2, 3), tilesOf(constant.SuitTiao, 4, 4))
	observation := playingObservation(0, hand)
	observation.TurnOptions = []entity.ClaimOption{{Kind: constant.ClaimKindHu, Tile: tile(constant.SuitTiao, 4), FromSeat: -1}}
	decision, err := engine.Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.ClaimKind != constant.ClaimKindHu {
		t.Fatalf("turn decision = %+v, want hu", decision)
	}

	claim := claimObservation(0, hand[:13], constant.ClaimKindPong, tile(constant.SuitTiao, 4))
	claim.CurrentClaimWindow.MyOptions = []entity.ClaimOption{
		{Kind: constant.ClaimKindPong, Tile: tile(constant.SuitTiao, 4), FromSeat: 1},
		{Kind: constant.ClaimKindHu, Tile: tile(constant.SuitTiao, 4), FromSeat: 1},
	}
	decision, err = engine.Decide(context.Background(), claim)
	if err != nil {
		t.Fatalf("claim decide: %v", err)
	}
	if decision.ClaimKind != constant.ClaimKindHu {
		t.Fatalf("claim decision = %+v, want hu", decision)
	}
}

func TestPongValueCreditsOnlySkippedActiveDraws(t *testing.T) {
	hand := concatTiles(
		tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5),
		tilesOf(constant.SuitTiao, 5, 5, 5, 1, 2, 4, 7, 9),
	)
	config := DefaultConfig()
	config.DefenseWeight = 0
	config.EnableEndgameEV = false
	config.ClaimTempoBonus = 1
	config.Claim.SkippedDrawWeight = 0
	baseline := NewEngine(nil, config)
	config.Claim.SkippedDrawWeight = 2
	weighted := NewEngine(nil, config)
	for _, test := range []struct {
		name     string
		fromSeat int
		wall     int
		won      [constant.SeatCount]bool
		want     float64
	}{
		{name: "next active seat", fromSeat: 3, wall: 20},
		{name: "one skipped draw", fromSeat: 2, wall: 20, want: 2},
		{name: "two skipped draws", fromSeat: 1, wall: 20, want: 4},
		{name: "winner needs no draw", fromSeat: 1, wall: 20, won: [constant.SeatCount]bool{false, false, true, false}, want: 2},
		{name: "last draw", fromSeat: 1, wall: 1, want: 2},
		{name: "empty wall", fromSeat: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			observation := claimObservation(0, hand, constant.ClaimKindPong, tile(constant.SuitTiao, 5))
			observation.CurrentClaimWindow.FromSeat = test.fromSeat
			observation.WallRemaining = test.wall
			observation.Won = test.won
			option := observation.CurrentClaimWindow.MyOptions[0]
			option.FromSeat = test.fromSeat
			session := decisionSession{engine: baseline, observation: observation, ctx: context.Background()}
			base, baseOK := session.pongValue(option)
			session.engine = weighted
			got, ok := session.pongValue(option)
			if !baseOK || !ok || math.Abs(got-base-test.want) > 1e-9 {
				t.Fatalf("pong value change = %v, want %v (valid: %t/%t)", got-base, test.want, baseOK, ok)
			}
		})
	}
}

func TestDecideDiscardsDingqueFirst(t *testing.T) {
	engine := NewEngine(nil, DefaultConfig())
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 1),
		tilesOf(constant.SuitTong, 5, 5),
		tilesOf(constant.SuitTong, 9),
	)
	observation := playingObservation(0, hand)
	observation.OwnHasDingque = true
	decision, err := engine.Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.Kind != TaskKindTurn || decision.ClaimKind != 0 {
		t.Fatalf("decision = %+v, want discard", decision)
	}
	if decision.Tile.Suit != constant.SuitTong {
		t.Fatalf("discarded %v, want dingque suit", decision.Tile)
	}
	if !containsTile(observation.OwnTiles, decision.Tile) {
		t.Fatalf("decision tile %v not in hand", decision.Tile)
	}
}

func TestDecideKeepsTenpaiWhenWallLow(t *testing.T) {
	engine := NewEngine(nil, DefaultConfig())
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 1, 2, 3),
		tilesOf(constant.SuitTong, 9),
	)
	observation := playingObservation(0, hand)
	observation.OwnDingqueSuit = constant.SuitTong
	observation.OwnHasDingque = false
	observation.WallRemaining = 8
	decision, err := engine.Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	remaining, ok := removeOneTile(observation.OwnTiles, decision.Tile)
	if !ok {
		t.Fatalf("discard %v not in hand", decision.Tile)
	}
	waits := waitsFor(observation, remaining, nil)
	if len(waits) == 0 {
		t.Fatalf("discarded %v and lost tenpai; waits=%v", decision.Tile, waits)
	}
}

func TestDecideSelfKongWhenProfitable(t *testing.T) {
	config := DefaultConfig()
	config.ClaimMargin = 0
	engine := NewEngine(nil, config)
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 1, 1, 1),
		tilesOf(constant.SuitWan, 3, 5, 7, 9),
		tilesOf(constant.SuitTiao, 1, 3, 5, 7, 9),
		tilesOf(constant.SuitTiao, 2),
	)
	observation := playingObservation(0, hand)
	observation.TurnOptions = []entity.ClaimOption{{Kind: constant.ClaimKindConcealedKong, Tile: tile(constant.SuitWan, 1), FromSeat: -1}}
	decision, err := engine.Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.ClaimKind != constant.ClaimKindConcealedKong {
		t.Fatalf("decision = %+v, want concealed kong", decision)
	}

	disabled := DefaultConfig()
	disabled.EnableKongs = false
	decision, err = NewEngine(nil, disabled).Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("decide disabled: %v", err)
	}
	if decision.ClaimKind != 0 {
		t.Fatalf("kongs disabled still claimed: %+v", decision)
	}
}

func TestDecideClaimRules(t *testing.T) {
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 1, 2, 3),
	)
	engine := NewEngine(nil, DefaultConfig())

	rob := claimObservation(0, hand, constant.ClaimKindPong, tile(constant.SuitTiao, 1))
	rob.CurrentClaimWindow.RobKong = true
	decision, err := engine.Decide(context.Background(), rob)
	if err != nil {
		t.Fatalf("rob decide: %v", err)
	}
	if decision.ClaimKind != constant.ClaimKindPass {
		t.Fatalf("rob kong window claimed: %+v", decision)
	}

	disabled := DefaultConfig()
	disabled.EnableClaims = false
	claim := claimObservation(0, hand, constant.ClaimKindPong, tile(constant.SuitTiao, 1))
	decision, err = NewEngine(nil, disabled).Decide(context.Background(), claim)
	if err != nil {
		t.Fatalf("disabled decide: %v", err)
	}
	if decision.ClaimKind != constant.ClaimKindPass {
		t.Fatalf("claims disabled still claimed: %+v", decision)
	}

	dingque := claimObservation(0, append(append([]entity.Tile{}, hand...), tile(constant.SuitTong, 1)), constant.ClaimKindPong, tile(constant.SuitTiao, 1))
	dingque.OwnHasDingque = true
	decision, err = engine.Decide(context.Background(), dingque)
	if err != nil {
		t.Fatalf("dingque decide: %v", err)
	}
	if decision.ClaimKind != constant.ClaimKindPass {
		t.Fatalf("claim while holding dingque: %+v", decision)
	}
}

func TestDecideDingquePrefersEmptySuit(t *testing.T) {
	engine := NewEngine(nil, DefaultConfig())
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTong, 1, 1, 1, 2),
	)
	observation := Observation{
		TableId:       "table-1",
		HandId:        "hand-1",
		Seat:          0,
		Phase:         constant.HandPhaseDingque,
		WallRemaining: 60,
		OwnTiles:      hand,
	}
	decision, err := engine.Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.Kind != TaskKindDingque || decision.Suit != constant.SuitTiao {
		t.Fatalf("decision = %+v, want tiao dingque", decision)
	}
	if decision.Suit.Valid() == false {
		t.Fatalf("invalid dingque suit")
	}
}

func TestDecideIgnoresUserId(t *testing.T) {
	engine := NewEngine(nil, DefaultConfig())
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 1, 2, 3),
		tilesOf(constant.SuitTong, 9),
	)
	observation := playingObservation(0, hand)
	observation.WallRemaining = 20
	first, err := engine.Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("first decide: %v", err)
	}
	observation.UserId = 999999
	second, err := engine.Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("second decide: %v", err)
	}
	if first != second {
		t.Fatalf("decision depends on user id: %+v vs %+v", first, second)
	}
}

func TestDecideCanceledContext(t *testing.T) {
	engine := NewEngine(nil, DefaultConfig())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	observation := playingObservation(0, tilesOf(constant.SuitWan, 1, 2, 3))
	if _, err := engine.Decide(ctx, observation); err == nil {
		t.Fatalf("expected context error")
	}
}

func TestSafetyDangerForDingqueSuit(t *testing.T) {
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 1, 2),
	)
	observation := Observation{
		Seat:           0,
		OwnTiles:       hand,
		OwnDingqueSuit: constant.SuitTiao,
		WallRemaining:  50,
	}
	for other := 1; other < constant.SeatCount; other++ {
		observation.SeatDingqueSuit[other] = constant.SuitTong
		observation.SeatHasDingque[other] = true
	}
	sampler := newSafetySampler(context.Background(), observation, DefaultConfig(), "test-danger")
	if danger := sampler.danger(tile(constant.SuitTong, 5)); danger != 0 {
		t.Fatalf("danger for opponent dingque suit = %v, want 0", danger)
	}
	if danger := sampler.danger(tile(constant.SuitWan, 5)); danger < 0 {
		t.Fatalf("danger must not be negative: %v", danger)
	}
}
