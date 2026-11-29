package bot

import (
	"context"
	"math"
	"math/rand"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
)

func kongObservation(hand []entity.Tile, melds []entity.Meld) Observation {
	observation := Observation{
		HandId:        "kong-test",
		Seat:          0,
		Phase:         constant.HandPhasePlaying,
		TurnSeq:       12,
		WallRemaining: 40,
		ActingSeat:    0,
		OwnTiles:      append([]entity.Tile{}, hand...),
		OwnMelds:      copyMelds(melds),
	}
	observation.Melds[0] = copyMelds(melds)
	observation.TileCounts[0] = len(hand)
	for seat := 1; seat < constant.SeatCount; seat++ {
		observation.TileCounts[seat] = constant.HandSize - 3*len(observation.Melds[seat])
	}
	return observation
}

func kongSession(rules rule.Engine, config Config, observation Observation) *decisionSession {
	config.Budget.Deterministic = true
	return &decisionSession{
		engine:      NewEngine(rules, config),
		ctx:         context.Background(),
		observation: observation,
	}
}

func TestConditionedReplacementExcludesVisibleTiles(t *testing.T) {
	rules := rule.NewSichuan()
	melds := []entity.Meld{{
		Kind:     constant.MeldKindKongAdded,
		Tiles:    tilesOf(constant.SuitWan, 8, 8, 8, 8),
		FromSeat: -1,
	}}
	hand := concatTiles(
		tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7),
		tilesOf(constant.SuitTiao, 5, 5),
	)
	observation := kongObservation(hand, melds)
	observation.WallRemaining = 6
	config := DefaultConfig()
	config.Kong.ConditionedReplacement = true
	session := kongSession(rules, config, observation)
	sampler := session.safety()
	if len(sampler.sets) == 0 {
		t.Fatalf("no safety samples")
	}
	pool := physicalUnseen(observation)
	for _, current := range pool {
		if current.Equal(tile(constant.SuitWan, 8)) {
			t.Fatalf("kong tile still in replacement pool")
		}
	}
	for sample := 0; sample < len(sampler.sets); sample++ {
		rng := rand.New(rand.NewSource(int64(100 + sample)))
		wall, ok := pimcWall(observation, sampler.sets[sample], rng)
		if !ok {
			t.Fatalf("sample %d wall rejected", sample)
		}
		if len(wall) > observation.WallRemaining {
			t.Fatalf("sample %d wall %d exceeds remaining %d", sample, len(wall), observation.WallRemaining)
		}
		var sampled [tileKindCount]int
		for _, seat := range sampler.active {
			counts := countKinds(sampler.sets[sample][seat])
			for kind := 0; kind < tileKindCount; kind++ {
				sampled[kind] += counts[kind]
			}
		}
		visible := visibleCounts(observation)
		wallCounts := countKinds(wall)
		for kind := 0; kind < tileKindCount; kind++ {
			available := constant.CopiesPerTile - visible[kind]
			if wallCounts[kind]+sampled[kind] > available {
				t.Fatalf("sample %d kind %d overdraw: wall %d + sampled %d > available %d",
					sample, kind, wallCounts[kind], sampled[kind], available)
			}
			if sampled[kind] == available && wallCounts[kind] > 0 {
				t.Fatalf("sample %d kind %d fully held by sampled hands but still in wall", sample, kind)
			}
			if wallCounts[kind] > 0 && kind == kindIndex(tile(constant.SuitWan, 8)) {
				t.Fatalf("sample %d wall contains kong tile", sample)
			}
		}
	}
	if replacement, ok := session.conditionedKongReplacement(observation, hand, melds, true); !ok || math.IsNaN(replacement) {
		t.Fatalf("conditioned replacement = %v ok=%v", replacement, ok)
	}
}

func TestExactRobUsesWinMultiplier(t *testing.T) {
	rules := rule.NewSichuan()
	opponent := concatTiles(
		tilesOf(constant.SuitWan, 1, 1, 1, 1),
		tilesOf(constant.SuitWan, 2, 2, 3, 3, 4, 4, 5, 5),
		tilesOf(constant.SuitWan, 6),
	)
	melds := []entity.Meld{{
		Kind:     constant.MeldKindPong,
		Tiles:    tilesOf(constant.SuitWan, 6, 6, 6),
		FromSeat: 2,
	}}
	hand := concatTiles(
		tilesOf(constant.SuitTiao, 2, 3, 4, 5, 6, 7),
		tilesOf(constant.SuitTong, 2, 3, 4, 6),
		tilesOf(constant.SuitWan, 6),
	)
	observation := kongObservation(hand, melds)
	observation.OwnDingqueSuit = constant.Suit(-1)
	observation.OwnHasDingque = false
	option := entity.ClaimOption{Kind: constant.ClaimKindAddedKong, Tile: tile(constant.SuitWan, 6), FromSeat: -1}

	build := func(exact bool) *decisionSession {
		config := DefaultConfig()
		config.Kong.ExactRob = exact
		session := kongSession(rules, config, observation)
		session.sampler = manualSampler(observation, rules, opponent)
		return session
	}
	legacy := build(false)
	exact := build(true)
	robProbability, loss := legacy.safety().robRisk(tile(constant.SuitWan, 6))
	if robProbability != 1 {
		t.Fatalf("fixture rob probability = %v, want 1", robProbability)
	}
	exactProbability, exactLoss := exact.safety().robStrike(tile(constant.SuitWan, 6))
	if exactProbability != 1 {
		t.Fatalf("exact rob probability = %v, want 1", exactProbability)
	}
	win := evaluateSyntheticWinInput(rules, exact.safety().opponentObservation(1, opponent), opponent, nil,
		value.WinInput{Tile: tile(constant.SuitWan, 6), FromSeat: 0, RobKong: true})
	if win == nil {
		t.Fatalf("fixture does not win on rob")
	}
	if exactLoss != float64(win.Multiplier) {
		t.Fatalf("exact rob loss = %v, want %d", exactLoss, win.Multiplier)
	}
	if exactLoss <= loss {
		t.Fatalf("exact loss %v should exceed heuristic loss %v", exactLoss, loss)
	}
	legacyValue, ok := legacy.selfKongValue(option)
	if !ok {
		t.Fatalf("legacy added kong rejected fixture")
	}
	exactValue, ok := exact.selfKongValue(option)
	if !ok {
		t.Fatalf("exact added kong rejected fixture")
	}
	if exactValue >= legacyValue {
		t.Fatalf("exact value %v should be below legacy %v", exactValue, legacyValue)
	}
}

func TestPostKongDangerLowersContinuation(t *testing.T) {
	rules := rule.NewSichuan()
	opponent := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 5, 5, 3, 4),
	)
	melds := []entity.Meld{{
		Kind:     constant.MeldKindKongConcealed,
		Tiles:    tilesOf(constant.SuitTong, 9, 9, 9, 9),
		FromSeat: -1,
	}}
	tiles := concatTiles(
		tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8),
		tilesOf(constant.SuitTiao, 5),
		tilesOf(constant.SuitWan, 9),
	)
	observation := kongObservation(tiles[:len(tiles)-1], melds)
	observation.OwnDingqueSuit = constant.Suit(-1)
	observation.OwnHasDingque = false
	build := func(danger bool) *decisionSession {
		config := DefaultConfig()
		config.Kong.FullContinuation = true
		config.Kong.PostKongDanger = danger
		session := kongSession(rules, config, observation)
		session.sampler = manualSampler(observation, rules, opponent)
		return session
	}
	safe := build(false)
	guarded := build(true)
	dangerous := tile(constant.SuitTiao, 5)
	if guarded.safety().dangerAfterKong(dangerous, true) <= 0 {
		t.Fatalf("fixture danger on 5t = 0")
	}
	withoutDanger := safe.continuedPostDrawOffense(observation, tiles, melds, true)
	withDanger := guarded.continuedPostDrawOffense(observation, tiles, melds, true)
	if withDanger >= withoutDanger {
		t.Fatalf("post-kong danger value %v should be below %v", withDanger, withoutDanger)
	}
}

func TestPostClaimObservationRebuildsRiver(t *testing.T) {
	observation := Observation{
		HandId:        "post-claim",
		Seat:          0,
		Phase:         constant.HandPhaseClaiming,
		TurnSeq:       4,
		WallRemaining: 30,
	}
	observation.Discards[1] = concatTiles(
		tilesOf(constant.SuitWan, 1, 2),
		tilesOf(constant.SuitTiao, 5),
		tilesOf(constant.SuitTong, 7),
	)
	claimed := tile(constant.SuitTiao, 5)
	observation.LastDiscard = &entity.Discard{Seat: 1, Tile: claimed}
	observation.CurrentClaimWindow = &ObservedClaimWindow{WindowId: "w", FromSeat: 1, Tile: claimed}
	hand := concatTiles(
		tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8),
		tilesOf(constant.SuitTiao, 5, 5, 1, 9),
	)
	melds := []entity.Meld{{
		Kind:     constant.MeldKindPong,
		Tiles:    tilesOf(constant.SuitTiao, 5, 5, 5),
		FromSeat: 1,
	}}
	option := entity.ClaimOption{Kind: constant.ClaimKindPong, Tile: claimed, FromSeat: 1}
	observation.OwnTiles = append([]entity.Tile{}, hand...)
	post := postClaimObservation(observation, hand, melds, option)
	if post.Phase != constant.HandPhasePlaying || post.ActingSeat != 0 ||
		post.CurrentClaimWindow != nil || post.LastDiscard != nil {
		t.Fatalf("post claim state not rebuilt: %+v", post)
	}
	if tileCount(post.Discards[1], claimed) != 0 {
		t.Fatalf("claimed tile still in discarder river: %v", post.Discards[1])
	}
	if len(post.Discards[1]) != 3 {
		t.Fatalf("river size = %d, want 3", len(post.Discards[1]))
	}
	if len(post.OwnMelds) != 1 || len(post.Melds[0]) != 1 || len(post.Melds[1]) != 0 {
		t.Fatalf("melds not moved to own seat: %+v", post.Melds)
	}

	rules := rule.NewSichuan()
	config := DefaultConfig()
	config.Claim.RebuildPostClaim = true
	session := kongSession(rules, config, observation)
	session.sampler = manualSampler(observation, rules,
		concatTiles(tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9), tilesOf(constant.SuitTiao, 5, 5, 3, 4)))
	if _, ok := session.pongValue(option); !ok {
		t.Fatalf("rebuild pong value rejected fixture")
	}
}

func TestDirectKongAndPongAccepted(t *testing.T) {
	rules := rule.NewSichuan()
	config := DefaultConfig()
	config.Budget.Deterministic = true

	kongHand := concatTiles(
		tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7),
		tilesOf(constant.SuitTiao, 5, 5, 5, 1),
	)
	kongClaim := claimObservation(0, kongHand, constant.ClaimKindKong, tile(constant.SuitTiao, 5))
	kongClaim.CurrentClaimWindow.MyOptions = []entity.ClaimOption{
		{Kind: constant.ClaimKindKong, Tile: tile(constant.SuitTiao, 5), FromSeat: 1},
	}
	engine := NewEngine(rules, config)
	decision, err := engine.Decide(context.Background(), kongClaim)
	if err != nil {
		t.Fatalf("direct kong decide: %v", err)
	}
	if decision.Kind != TaskKindClaim || decision.ClaimKind != constant.ClaimKindKong {
		t.Fatalf("direct kong decision = %+v", decision)
	}

	pongHand := concatTiles(
		tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8),
		tilesOf(constant.SuitTiao, 5, 5, 1, 9),
	)
	pongClaim := claimObservation(0, pongHand, constant.ClaimKindPong, tile(constant.SuitTiao, 5))
	decision, err = engine.Decide(context.Background(), pongClaim)
	if err != nil {
		t.Fatalf("pong decide: %v", err)
	}
	if decision.Kind != TaskKindClaim || decision.ClaimKind != constant.ClaimKindPong {
		t.Fatalf("pong decision = %+v", decision)
	}
}

func TestPostDrawOffenseGatesOffMatchesLegacy(t *testing.T) {
	rules := rule.NewSichuan()
	observation := kongObservation(nil, nil)
	observation.OwnDingqueSuit = constant.Suit(-1)
	tiles := concatTiles(
		tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8),
		tilesOf(constant.SuitTiao, 5, 5, 3),
	)
	config := DefaultConfig()
	config.Budget.Deterministic = true
	config.Kong.FullContinuation = false
	config.Kong.PostKongDanger = false
	session := kongSession(rules, config, observation)
	got := session.postDrawOffense(observation, tiles, nil, tiles[len(tiles)-1], true)
	best := pigPenalty
	for _, candidate := range uniqueTiles(tiles) {
		remaining, ok := removeOneTile(tiles, candidate)
		if !ok {
			continue
		}
		assessment := session.engine.assessLight(observation, remaining, nil)
		if score := session.lightOffense(assessment); score > best {
			best = score
		}
	}
	if got != best {
		t.Fatalf("post draw offense = %v, want legacy %v", got, best)
	}
}

func TestReplacementDrawIsRemovedFromLiveStock(t *testing.T) {
	kong := tile(constant.SuitWan, 5)
	drawn := tile(constant.SuitTiao, 8)
	observation := Observation{Seat: 0, WallRemaining: 1, OwnTiles: []entity.Tile{kong, kong, kong}}
	observation.Discards[1] = []entity.Tile{kong}
	observation.Discards[2] = []entity.Tile{drawn, drawn, drawn}
	observation.CurrentClaimWindow = &ObservedClaimWindow{FromSeat: 1, Tile: kong}
	meld := entity.Meld{Kind: constant.MeldKindKongExposed, Tiles: []entity.Tile{kong, kong, kong, kong}}
	post := projectReplacementDraw(observation, []entity.Tile{drawn}, []entity.Meld{meld}, drawn)
	counts := visibleCounts(post)
	if post.WallRemaining != 0 || counts[kindIndex(drawn)] != 4 || counts[kindIndex(kong)] != 4 {
		t.Fatalf("replacement wall=%d, counts=%v", post.WallRemaining, counts)
	}
	if len(observation.Discards[1]) != 1 {
		t.Fatal("replacement projection mutated the original river")
	}
}
