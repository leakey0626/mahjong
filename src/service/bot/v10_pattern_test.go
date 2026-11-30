package bot

import (
	"context"
	"math"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
)

func flushChaseObservation() Observation {
	hand := concatTiles(
		tilesOf(constant.SuitTong, 1, 1, 2, 3, 3, 4, 5, 6, 7, 8, 9, 9),
		tilesOf(constant.SuitTiao, 5, 5),
	)
	return Observation{
		HandId:         "flush-chase",
		Seat:           0,
		Phase:          constant.HandPhasePlaying,
		ActingSeat:     0,
		WallRemaining:  50,
		OwnTiles:       hand,
		OwnDingqueSuit: constant.SuitWan,
		OwnHasDingque:  true,
		SeatHasDingque: [constant.SeatCount]bool{true, true, true, true},
		SeatDingqueSuit: [constant.SeatCount]constant.Suit{
			constant.SuitWan, constant.SuitTong, constant.SuitTong, constant.SuitTong,
		},
		TileCounts: [constant.SeatCount]int{len(hand), 13, 13, 13},
	}
}

func TestPayoutFlipsFlushChaseOverImmediateTing(t *testing.T) {
	observation := flushChaseObservation()
	offTile := tile(constant.SuitTiao, 5)
	legacy := legacyConfig()
	legacy.Budget.Deterministic = true
	decision, err := NewEngine(rule.NewSichuan(), legacy).Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("legacy decide: %v", err)
	}
	if decision.Tile.Suit != constant.SuitTong || decision.Tile.Rank != 1 {
		t.Fatalf("legacy discard = %v, want one-wan immediate ting", decision.Tile)
	}

	config := DefaultConfig()
	config.Budget.Deterministic = true
	engine := NewEngine(rule.NewSichuan(), config)
	session := &decisionSession{engine: engine, ctx: context.Background(), observation: observation}
	options := session.discardOptions(observation, observation.OwnTiles, nil)
	values := make(map[entity.Tile]float64, len(options))
	for _, option := range options {
		values[option.tile] = option.score
	}
	if values[offTile] <= values[tile(constant.SuitTong, 1)] {
		t.Fatalf("off-suit score %v must beat ting score %v", values[offTile], values[tile(constant.SuitTong, 1)])
	}

	decision, err = engine.Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("v10 decide: %v", err)
	}
	if decision.Tile != offTile {
		t.Fatalf("v10 discard = %v, want off-suit %v", decision.Tile, offTile)
	}
}

func TestPatternPayoutGainUsesMultiplierConvexity(t *testing.T) {
	cases := []struct {
		base, delta int64
		want        float64
	}{
		{1, 1, 1},
		{2, 2, 6},
		{3, 2, 12},
		{2, 3, 14},
	}
	for _, test := range cases {
		if got := patternPayoutGain(test.base, test.delta); got != test.want {
			t.Fatalf("gain(%d,%d) = %v, want %v", test.base, test.delta, got, test.want)
		}
	}
}

func TestPatternPayoutSkipsTingAndLowWall(t *testing.T) {
	rules := rule.NewSichuan()
	hand := concatTiles(tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8, 5, 5, 3, 7))
	observation := Observation{Seat: 0, WallRemaining: 40, OwnTiles: hand}
	engine := NewEngine(rules, DefaultConfig())
	assessment := engine.assess13(observation, hand, nil)
	if assessment.Ting || assessment.Shanten > 2 {
		t.Fatalf("fixture shanten/ting = %d/%v, want one or two shanten", assessment.Shanten, assessment.Ting)
	}
	if potential := engine.patternPayoutPotential(observation, hand, nil, assessment); potential <= 0 {
		t.Fatal("fixture has no payout potential")
	}
	observation.WallRemaining = 23
	if potential := engine.patternPayoutPotential(observation, hand, nil, assessment); potential != 0 {
		t.Fatalf("low-wall potential = %v, want 0", potential)
	}
	observation.WallRemaining = 24
	if potential := engine.patternPayoutPotential(observation, hand, nil, assessment); potential <= 0 {
		t.Fatal("min-wall boundary should still score")
	}

	tingHand := concatTiles(
		tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8),
		tilesOf(constant.SuitTiao, 5, 5, 2, 3),
	)
	observation = Observation{Seat: 0, WallRemaining: 40, OwnTiles: tingHand}
	assessment = engine.assess13(observation, tingHand, nil)
	if !assessment.Ting {
		t.Fatal("fixture must be ting")
	}
	if potential := engine.patternPayoutPotential(observation, tingHand, nil, assessment); potential != 0 {
		t.Fatalf("ting potential = %v, want 0", potential)
	}
}

func supplyObservation(lacking int) Observation {
	observation := Observation{Seat: 0, WallRemaining: 50}
	for seat := 0; seat < constant.SeatCount; seat++ {
		observation.TileCounts[seat] = 13
	}
	for seat := 1; seat <= lacking; seat++ {
		observation.SeatHasDingque[seat] = true
		observation.SeatDingqueSuit[seat] = constant.SuitTong
	}
	return observation
}

func TestSuitSupplyRatioFromDeclaredLackSuits(t *testing.T) {
	engine := NewEngine(rule.NewSichuan(), DefaultConfig())
	for _, test := range []struct {
		lacking int
		want    float64
	}{
		{0, 1},
		{1, 1 + 13.0/76.0},
		{2, 1 + 26.0/63.0},
		{3, 1.6},
	} {
		factors := engine.suitSupplyFactors(supplyObservation(test.lacking))
		if math.Abs(factors[constant.SuitTong]-test.want) > 1e-9 {
			t.Fatalf("%d lacking: factor = %v, want %v", test.lacking, factors[constant.SuitTong], test.want)
		}
		if factors[constant.SuitWan] != 1 || factors[constant.SuitTiao] != 1 {
			t.Fatalf("%d lacking: unrelated suits changed: %v", test.lacking, factors)
		}
	}
}

func TestSuitSupplyClampDisableAndFallback(t *testing.T) {
	observation := supplyObservation(3)
	config := DefaultConfig()
	config.SuitSupplyScale = 3
	config.SuitSupplyCap = 1.2
	factors := NewEngine(rule.NewSichuan(), config).suitSupplyFactors(observation)
	if math.Abs(factors[constant.SuitTong]-1.2) > 1e-9 {
		t.Fatalf("cap not applied: %v", factors[constant.SuitTong])
	}

	config.SuitSupplyScale = 0
	factors = NewEngine(rule.NewSichuan(), config).suitSupplyFactors(observation)
	if factors[constant.SuitTong] != 1 {
		t.Fatalf("zero scale factor = %v, want 1", factors[constant.SuitTong])
	}

	config = DefaultConfig()
	config.EnableSuitSupply = false
	factors = NewEngine(rule.NewSichuan(), config).suitSupplyFactors(observation)
	if factors[constant.SuitTong] != 1 {
		t.Fatalf("disabled factor = %v, want 1", factors[constant.SuitTong])
	}

	fallback := Observation{Seat: 0, WallRemaining: 50}
	fallback.SeatHasDingque[1] = true
	fallback.SeatDingqueSuit[1] = constant.SuitTong
	fallback.Melds[1] = []entity.Meld{{Kind: constant.MeldKindPong, Tiles: tilesOf(constant.SuitWan, 2, 2, 2)}}
	want := 1 + 10.0/(50+26.0)
	factors = NewEngine(rule.NewSichuan(), DefaultConfig()).suitSupplyFactors(fallback)
	if math.Abs(factors[constant.SuitTong]-want) > 1e-9 {
		t.Fatalf("fallback factor = %v, want %v", factors[constant.SuitTong], want)
	}

	emptyWall := Observation{WallRemaining: 0}
	emptyWall.SeatHasDingque[1] = true
	emptyWall.SeatDingqueSuit[1] = constant.SuitTong
	emptyWall.TileCounts[1] = 13
	factors = NewEngine(rule.NewSichuan(), DefaultConfig()).suitSupplyFactors(emptyWall)
	if factors[constant.SuitTong] != 1 {
		t.Fatalf("empty-wall factor = %v, want 1", factors[constant.SuitTong])
	}
}

func TestSuitSupplyIgnoresWonSeatsAndOwnSeat(t *testing.T) {
	observation := supplyObservation(3)
	observation.SeatHasDingque[0] = true
	observation.SeatDingqueSuit[0] = constant.SuitTiao
	observation.Won[3] = true
	engine := NewEngine(rule.NewSichuan(), DefaultConfig())
	factors := engine.suitSupplyFactors(observation)
	if factors[constant.SuitTiao] != 1 {
		t.Fatalf("own lack suit factor = %v, want 1", factors[constant.SuitTiao])
	}
	want := 1 + 26.0/50.0
	if math.Abs(factors[constant.SuitTong]-want) > 1e-9 {
		t.Fatalf("won seat factor = %v, want %v", factors[constant.SuitTong], want)
	}
}

func TestSupplyUkeireBreakdownMatchesTotal(t *testing.T) {
	hand := concatTiles(tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8, 5, 5, 3, 7))
	observation := supplyObservation(3)
	for seat := 1; seat < constant.SeatCount; seat++ {
		observation.SeatDingqueSuit[seat] = constant.SuitWan
	}
	observation.OwnTiles = hand
	engine := NewEngine(rule.NewSichuan(), DefaultConfig())
	assessment := engine.assess13(observation, hand, nil)
	if assessment.Ting || assessment.Ukeire == 0 {
		t.Fatalf("fixture shanten/ukeire = %d/%d", assessment.Shanten, assessment.Ukeire)
	}
	total, bySuit := engine.ukeireBreakdownOf(hand, nil, assessment, observation)
	if total != assessment.Ukeire {
		t.Fatalf("breakdown total = %d, want %d", total, assessment.Ukeire)
	}
	factors := engine.suitSupplyFactors(observation)
	want := 0.0
	for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
		if factors[suit] > 1 {
			want += float64(bySuit[suit]) * (factors[suit] - 1)
		}
	}
	if want <= 0 || math.Abs(assessment.SupplyUkeire-want) > 1e-9 {
		t.Fatalf("supply ukeire = %v, want %v", assessment.SupplyUkeire, want)
	}

	tingHand := concatTiles(
		tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8),
		tilesOf(constant.SuitTiao, 5, 5, 2, 3),
	)
	observation.OwnTiles = tingHand
	assessment = engine.assess13(observation, tingHand, nil)
	if !assessment.Ting || assessment.SupplyUkeire != 0 {
		t.Fatalf("ting supply ukeire = %v (ting %v), want 0", assessment.SupplyUkeire, assessment.Ting)
	}
}

func TestV10ConfigDisablesToV9Semantics(t *testing.T) {
	hand := concatTiles(tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8, 5, 5, 3, 7))
	observation := supplyObservation(3)
	observation.OwnTiles = hand
	observation.OwnHasDingque = true
	observation.OwnDingqueSuit = constant.SuitTong
	config := DefaultConfig()
	config.Budget.Deterministic = true
	config.EnablePatternPayout = false
	config.EnableSuitSupply = false
	config.WinPolicy = nil
	engine := NewEngine(rule.NewSichuan(), config)
	assessment := engine.assess13(observation, hand, nil)
	if assessment.SupplyUkeire != 0 {
		t.Fatalf("disabled supply ukeire = %v", assessment.SupplyUkeire)
	}
	if potential := engine.patternPayoutPotential(observation, hand, nil, assessment); potential != 0 {
		t.Fatalf("disabled payout potential = %v", potential)
	}
	session := &decisionSession{engine: engine, ctx: context.Background(), observation: observation}
	score, _, _ := session.offenseValue(observation, hand, nil, assessment)
	want := session.fullOffense(assessment)
	if config.EnablePatternTargets {
		want += config.FanPotentialWeight * engine.patternPotential(observation, hand, nil, assessment)
	} else {
		want += config.FanPotentialWeight *
			engine.fanPotential(observation, hand, nil, assessment, config.FanPotentialMaxShanten)
	}
	if math.Abs(score-want) > 1e-9 {
		t.Fatalf("disabled offense = %v, want %v", score, want)
	}

	huHand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 2, 3),
		tilesOf(constant.SuitTiao, 4, 4),
	)
	hu := playingObservation(0, huHand)
	hu.TurnOptions = []entity.ClaimOption{{Kind: constant.ClaimKindHu, Tile: tile(constant.SuitTiao, 4), FromSeat: -1}}
	decision, err := engine.Decide(context.Background(), hu)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.ClaimKind != constant.ClaimKindHu {
		t.Fatalf("disabled win policy decision = %+v, want hu", decision)
	}
}

func TestPatternRouteWeightsChangePotentialOrdering(t *testing.T) {
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 1, 2, 3, 4, 5, 6, 7, 8, 9, 9),
		tilesOf(constant.SuitTong, 2, 2),
	)
	observation := Observation{Seat: 0, WallRemaining: 40, OwnTiles: hand}
	rules := rule.NewSichuan()
	triplet := DefaultConfig()
	triplet.PatternTripletWeight = 10
	triplet.PatternSevenPairsWeight = 0
	triplet.PatternFlushWeight = 0
	tripletInfo := NewEngine(rules, triplet).patternPayoutInfo(
		observation, hand, nil, NewEngine(rules, triplet).assessLight(observation, hand, nil))
	flush := DefaultConfig()
	flush.PatternFlushWeight = 10
	flush.PatternTripletWeight = 0
	flush.PatternSevenPairsWeight = 0
	flushInfo := NewEngine(rules, flush).patternPayoutInfo(
		observation, hand, nil, NewEngine(rules, flush).assessLight(observation, hand, nil))
	if tripletInfo.route != patternRouteTriplet || tripletInfo.value <= 0 {
		t.Fatalf("triplet route = %d value=%v", tripletInfo.route, tripletInfo.value)
	}
	if flushInfo.route != patternRouteFlush || flushInfo.value <= 0 {
		assessment := NewEngine(rules, flush).assessLight(observation, hand, nil)
		stock := newPatternStock(observation, hand, nil)
		t.Fatalf("flush route = %d value=%v assessment=%+v flushCost=%d tripletCost=%d",
			flushInfo.route, flushInfo.value, assessment,
			stock.flushCost(meldLimit, constant.SuitWan), stock.tripletCost(meldLimit, constant.SuitWan))
	}
}

func sevenPairsChaseObservation() Observation {
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 1, 4, 4, 7, 7),
		tilesOf(constant.SuitTong, 2, 2, 5, 5),
		tilesOf(constant.SuitTiao, 3, 6, 9),
	)
	return Observation{Seat: 0, WallRemaining: 50, OwnTiles: hand}
}

func TestSevenPairsKeepsPairsAndDeclinesBreakingPong(t *testing.T) {
	observation := sevenPairsChaseObservation()
	rules := rule.NewSichuan()
	config := DefaultConfig()
	config.PatternSevenPairsWeight = 10
	config.PatternTripletWeight = 10
	config.PatternFlushWeight = 0
	engine := NewEngine(rules, config)
	assessment := engine.assessLight(observation, observation.OwnTiles, nil)
	pass := engine.patternPayoutInfo(observation, observation.OwnTiles, nil, assessment)
	if pass.route != patternRouteSevenPairs {
		t.Fatalf("pass route = %d value=%v assessment=%+v, want seven pairs", pass.route, pass.value, assessment)
	}
	session := &decisionSession{engine: engine, ctx: context.Background(), observation: observation}
	postHand := concatTiles(
		tilesOf(constant.SuitWan, 2, 2, 3, 3),
		tilesOf(constant.SuitTong, 4, 4, 5, 5),
		tilesOf(constant.SuitTiao, 6, 7, 8),
	)
	postMelds := []entity.Meld{{Kind: constant.MeldKindPong, Tiles: tilesOf(constant.SuitWan, 1, 1, 1)}}
	if bonus := session.patternPongBonus(postHand, postMelds, tile(constant.SuitTiao, 8)); bonus != 0 {
		t.Fatalf("pong bonus while holding seven pairs = %v, want 0", bonus)
	}
}

func TestJingouPongsFourthMeld(t *testing.T) {
	melds := []entity.Meld{
		{Kind: constant.MeldKindPong, Tiles: tilesOf(constant.SuitWan, 2, 2, 2)},
		{Kind: constant.MeldKindPong, Tiles: tilesOf(constant.SuitWan, 5, 5, 5)},
		{Kind: constant.MeldKindPong, Tiles: tilesOf(constant.SuitWan, 8, 8, 8)},
	}
	observation := Observation{
		Seat: 0, WallRemaining: 50,
		OwnTiles:   concatTiles(tilesOf(constant.SuitTiao, 5, 5), tilesOf(constant.SuitTong, 1, 2)),
		OwnMelds:   melds,
		TileCounts: [constant.SeatCount]int{4, 13, 13, 13},
	}
	config := DefaultConfig()
	config.PatternJingouWeight = 2
	engine := NewEngine(rule.NewSichuan(), config)
	session := &decisionSession{engine: engine, ctx: context.Background(), observation: observation}
	postMelds := append(append([]entity.Meld{}, melds...), entity.Meld{
		Kind: constant.MeldKindPong, Tiles: tilesOf(constant.SuitTiao, 5, 5, 5), FromSeat: 1,
	})
	session.observation.OwnTiles = concatTiles(tilesOf(constant.SuitTong, 1, 2))
	bonus := session.patternPongBonus(tilesOf(constant.SuitTong, 1, 2), postMelds, tile(constant.SuitTong, 1))
	if bonus != config.Claim.PatternPongBonus {
		t.Fatalf("fourth-meld bonus = %v, want %v", bonus, config.Claim.PatternPongBonus)
	}
}

func TestPatternPongBonusRaisesTripletRoute(t *testing.T) {
	hand := concatTiles(
		tilesOf(constant.SuitWan, 2, 2, 2, 4, 4),
		tilesOf(constant.SuitTong, 6, 6, 8, 9),
		tilesOf(constant.SuitTiao, 1, 3, 5, 5),
	)
	postHand := concatTiles(
		tilesOf(constant.SuitWan, 2, 2, 2, 4, 4),
		tilesOf(constant.SuitTong, 6, 6, 8, 9),
		tilesOf(constant.SuitTiao, 1, 3),
	)
	postMelds := []entity.Meld{{Kind: constant.MeldKindPong, Tiles: tilesOf(constant.SuitTiao, 5, 5, 5)}}
	observation := Observation{Seat: 0, WallRemaining: 50, OwnTiles: hand}
	rules := rule.NewSichuan()
	config := DefaultConfig()
	config.PatternTripletWeight = 10
	config.PatternSevenPairsWeight = 0
	config.PatternFlushWeight = 0
	config.Claim.PatternPongBonus = 4
	config.Budget.Deterministic = true
	engine := NewEngine(rules, config)
	session := &decisionSession{engine: engine, ctx: context.Background(), observation: observation}
	best := session.chooseDiscard(observation, postHand, postMelds)
	bonus := session.patternPongBonus(postHand, postMelds, best.tile)
	if bonus != 4 {
		best := session.chooseDiscard(observation, postHand, postMelds)
		remaining, _ := removeOneTile(postHand, best.tile)
		assessment := engine.assessLight(observation, remaining, postMelds)
		info := engine.patternPayoutInfo(observation, remaining, postMelds, assessment)
		passAssessment := engine.assessLight(observation, hand, nil)
		passInfo := engine.patternPayoutInfo(observation, hand, nil, passAssessment)
		t.Fatalf("pong bonus = %v, want 4 (post discard=%v assessment=%+v route=%d value=%v pass=%d/%v)",
			bonus, best.tile, assessment, info.route, info.value, passInfo.route, passInfo.value)
	}
	disabled := config
	disabled.Claim.PatternPongBonus = 0
	disabledSession := &decisionSession{engine: NewEngine(rules, disabled), ctx: context.Background(), observation: observation}
	if got := disabledSession.patternPongBonus(postHand, postMelds, best.tile); got != 0 {
		t.Fatalf("zero bonus = %v", got)
	}
}

func TestPatternPayoutScarceRouteIsBlocked(t *testing.T) {
	hand := concatTiles(tilesOf(constant.SuitTong, 1, 1, 2, 3, 4, 5, 6, 7, 8, 9, 9), tilesOf(constant.SuitTiao, 5))
	observation := Observation{Seat: 0, WallRemaining: 50, OwnTiles: hand}
	for rank := 1; rank <= 9; rank++ {
		for copyIndex := 0; copyIndex < constant.CopiesPerTile; copyIndex++ {
			observation.Discards[0] = append(observation.Discards[0], tile(constant.SuitTiao, rank))
		}
	}
	stock := newPatternStock(observation, hand, nil)
	if cost := stock.flushCost(meldLimit, constant.SuitTiao); cost < patternBlocked {
		t.Fatalf("scarce flush cost = %d, want blocked", cost)
	}
	if cost := stock.flushCost(meldLimit, constant.SuitTong); cost >= patternBlocked {
		t.Fatalf("tile-backed flush cost = %d, want feasible", cost)
	}
}

func TestPatternPayoutCapLimitsExtremeRoutes(t *testing.T) {
	hand := concatTiles(tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8, 5, 5, 3, 7))
	observation := Observation{Seat: 0, WallRemaining: 40, OwnTiles: hand}
	rules := rule.NewSichuan()
	capped := DefaultConfig()
	capped.PatternPayoutCap = 4
	uncapped := DefaultConfig()
	uncapped.PatternPayoutCap = 0
	cappedEngine := NewEngine(rules, capped)
	uncappedEngine := NewEngine(rules, uncapped)
	assessment := cappedEngine.assessLight(observation, hand, nil)
	cappedValue := cappedEngine.patternPayoutPotential(observation, hand, nil, assessment)
	uncappedValue := uncappedEngine.patternPayoutPotential(observation, hand, nil, assessment)
	if cappedValue <= 0 || uncappedValue <= 0 || cappedValue >= uncappedValue {
		t.Fatalf("capped = %v, uncapped = %v; want 0 < capped < uncapped", cappedValue, uncappedValue)
	}
}

func TestPatternFlushSuitTracksHandAndMelds(t *testing.T) {
	if got := patternFlushSuit(tilesOf(constant.SuitTong, 1, 2, 3), nil); got != constant.SuitTong {
		t.Fatalf("single-suit hand = %v", got)
	}
	if got := patternFlushSuit(concatTiles(tilesOf(constant.SuitTong, 1, 2), tilesOf(constant.SuitTiao, 3)), nil); got != 0 {
		t.Fatalf("mixed tiles = %v, want invalid", got)
	}
	if got := patternFlushSuit(tilesOf(constant.SuitTong, 1, 2), []entity.Meld{
		{Kind: constant.MeldKindPong, Tiles: tilesOf(constant.SuitTong, 3, 3, 3)},
	}); got != constant.SuitTong {
		t.Fatalf("same-suit meld = %v", got)
	}
	if got := patternFlushSuit(tilesOf(constant.SuitTong, 1, 2), []entity.Meld{
		{Kind: constant.MeldKindPong, Tiles: tilesOf(constant.SuitWan, 3, 3, 3)},
	}); got != 0 {
		t.Fatalf("mixed-suit meld = %v, want invalid", got)
	}
}

func TestV10DefaultWinPolicySettings(t *testing.T) {
	config := DefaultConfig()
	if config.WinPolicy == nil {
		t.Fatal("v10 must enable the conservative win policy")
	}
	resolved := config.WinPolicy.resolve()
	if resolved.minWall != 18 || resolved.maxRon != 1 || resolved.maxSelfDraw != 2 ||
		resolved.minUpgradeMultiple != 2 || resolved.minEdge != 0.5 ||
		resolved.rollouts != 16 || resolved.minUpgradeRate != 0.125 ||
		!resolved.useLowerBound || resolved.breakTenpaiCandidates != 1 || !resolved.fanAwareRollout {
		t.Fatalf("unexpected v10 win policy: %+v", resolved)
	}
}

func TestPatternPayoutKeepsTingWithoutSupply(t *testing.T) {
	observation := flushChaseObservation()
	observation.WallRemaining = 40
	observation.SeatDingqueSuit = [constant.SeatCount]constant.Suit{
		constant.SuitWan, constant.SuitTiao, constant.SuitWan, constant.SuitTiao,
	}
	for _, rank := range []int{2, 5, 8} {
		for copyIndex := 0; copyIndex < 3; copyIndex++ {
			observation.Discards[1] = append(observation.Discards[1], tile(constant.SuitTong, rank))
		}
	}
	config := DefaultConfig()
	config.Budget.Deterministic = true
	decision, err := NewEngine(rule.NewSichuan(), config).Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.Tile.Suit != constant.SuitTong || decision.Tile.Rank != 1 {
		t.Fatalf("discard = %v, want safe immediate ting", decision.Tile)
	}
}

func TestPatternPayoutKeepsTingOnLowWall(t *testing.T) {
	observation := flushChaseObservation()
	observation.WallRemaining = 11
	config := DefaultConfig()
	config.Budget.Deterministic = true
	decision, err := NewEngine(rule.NewSichuan(), config).Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.Tile.Suit != constant.SuitTong || decision.Tile.Rank != 1 {
		t.Fatalf("discard = %v, want safe immediate ting", decision.Tile)
	}
}

func TestPatternPayoutSkipsDistantHand(t *testing.T) {
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 4, 7, 9),
		tilesOf(constant.SuitTiao, 1, 4, 7),
		tilesOf(constant.SuitTong, 2, 5, 8),
		tilesOf(constant.SuitWan, 2),
		tilesOf(constant.SuitTiao, 3),
		tilesOf(constant.SuitTong, 6),
	)
	observation := Observation{Seat: 0, WallRemaining: 50, OwnTiles: hand}
	engine := NewEngine(rule.NewSichuan(), DefaultConfig())
	assessment := engine.assess13(observation, hand, nil)
	if assessment.Shanten <= 2 {
		t.Fatalf("fixture shanten = %d, want above the payout gate", assessment.Shanten)
	}
	if potential := engine.patternPayoutPotential(observation, hand, nil, assessment); potential != 0 {
		t.Fatalf("distant potential = %v, want 0", potential)
	}
}

func TestPatternPayoutDeterministic(t *testing.T) {
	observation := flushChaseObservation()
	config := DefaultConfig()
	config.Budget.Deterministic = true
	engine := NewEngine(rule.NewSichuan(), config)
	hand := observation.OwnTiles
	assessment := engine.assessLight(observation, hand, nil)
	first := engine.patternPayoutInfo(observation, hand, nil, assessment)
	second := engine.patternPayoutInfo(observation, hand, nil, assessment)
	if first != second {
		t.Fatalf("potential = %+v then %+v", first, second)
	}
	var previous entity.Tile
	for attempt := 0; attempt < 3; attempt++ {
		decision, err := engine.Decide(context.Background(), observation)
		if err != nil {
			t.Fatalf("decide: %v", err)
		}
		if attempt > 0 && decision.Tile != previous {
			t.Fatalf("decision %d = %v, want %v", attempt, decision.Tile, previous)
		}
		previous = decision.Tile
	}
}
