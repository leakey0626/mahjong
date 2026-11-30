package bot

import (
	"context"
	"math"
	"testing"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
)

func TestWinPolicyExplicitZeroValues(t *testing.T) {
	legacy := (&WinPolicyConfig{}).resolve()
	if legacy.minWall != 18 || legacy.maxRon != 4 || legacy.maxSelfDraw != 4 ||
		legacy.minUpgradeMultiple != 2 || legacy.minEdge != 0.5 || legacy.rollouts != 32 ||
		legacy.minUpgradeRate != 0.125 || !legacy.useLowerBound ||
		legacy.breakTenpaiCandidates != 0 || legacy.fanAwareRollout {
		t.Fatalf("unexpected legacy resolution: %+v", legacy)
	}
	policy := &WinPolicyConfig{
		MinWall:                        intPtr(0),
		MaxImmediateMultiplier:         int64Ptr(3),
		MaxImmediateMultiplierRon:      int64Ptr(0),
		MaxImmediateMultiplierSelfDraw: int64Ptr(0),
		MinUpgradeMultiple:             float64Ptr(0),
		MinEdge:                        float64Ptr(0),
		Rollouts:                       intPtr(8),
		MinUpgradeRate:                 float64Ptr(0),
		UseLowerBound:                  boolPtr(false),
		BreakTenpaiCandidates:          intPtr(0),
		FanAwareRollout:                boolPtr(false),
	}
	if err := policy.validate(); err != nil {
		t.Fatalf("explicit zeros rejected: %v", err)
	}
	resolved := policy.resolve()
	if resolved.minWall != 0 || resolved.maxRon != 0 || resolved.maxSelfDraw != 0 ||
		resolved.minUpgradeMultiple != 0 || resolved.minEdge != 0 || resolved.rollouts != 8 ||
		resolved.minUpgradeRate != 0 || resolved.useLowerBound ||
		resolved.breakTenpaiCandidates != 0 || resolved.fanAwareRollout {
		t.Fatalf("explicit zeros not honored: %+v", resolved)
	}
	fallback := (&WinPolicyConfig{MaxImmediateMultiplier: int64Ptr(3)}).resolve()
	if fallback.maxRon != 3 || fallback.maxSelfDraw != 3 {
		t.Fatalf("legacy cap fallback = %d/%d, want 3/3", fallback.maxRon, fallback.maxSelfDraw)
	}
	invalid := &WinPolicyConfig{Rollouts: intPtr(0)}
	if err := invalid.validate(); err == nil {
		t.Fatal("explicit zero rollouts must be invalid")
	}
}

func TestConfigCloneDeepCopiesWinPolicy(t *testing.T) {
	config := DefaultConfig()
	config.WinPolicy = &WinPolicyConfig{
		MinWall:                   intPtr(8),
		MaxImmediateMultiplierRon: int64Ptr(16),
		UseLowerBound:             boolPtr(false),
	}
	clone := config.Clone()
	if clone.WinPolicy == nil || clone.WinPolicy == config.WinPolicy {
		t.Fatal("clone must allocate a new win policy")
	}
	*clone.WinPolicy.MinWall = 99
	*clone.WinPolicy.UseLowerBound = true
	*clone.WinPolicy.MaxImmediateMultiplierRon = 99
	if *config.WinPolicy.MinWall == 99 || *config.WinPolicy.UseLowerBound ||
		*config.WinPolicy.MaxImmediateMultiplierRon == 99 {
		t.Fatal("clone shares win policy pointees with the original")
	}
	clone.Danger.PayoutScale = 1
	clone.Endgame.DangerWeight = 1
	if config.Danger.PayoutScale == 1 || config.Endgame.DangerWeight == 1 {
		t.Fatal("clone shares value fields with the original")
	}
	var nilPolicy Config
	if nilPolicy.Clone().WinPolicy != nil {
		t.Fatal("nil win policy gained a value")
	}
}

func TestWinPolicyConservativeGate(t *testing.T) {
	var trials winTrials
	for index := 0; index < 16; index++ {
		trials.record(8, index < 1)
	}
	if !math.IsInf(trials.conservativeValue(0.125, true), -1) {
		t.Fatal("rate gate should reject a single upgrade out of sixteen")
	}
	if math.IsInf(trials.conservativeValue(0, false), -1) {
		t.Fatal("explicit zero rate must disable the rate gate")
	}
	meanValue := trials.conservativeValue(0, false)
	if meanValue != 8 {
		t.Fatalf("mean without lower bound = %v, want 8", meanValue)
	}
	var spread winTrials
	for index := 0; index < 8; index++ {
		spread.record(16, true)
		spread.record(0, true)
	}
	spreadMean := spread.conservativeValue(0, false)
	if spreadMean != 8 {
		t.Fatalf("spread mean = %v, want 8", spreadMean)
	}
	if lower := spread.conservativeValue(0, true); lower >= spreadMean {
		t.Fatalf("lower bound %v should be below mean %v", lower, spreadMean)
	}
	var few winTrials
	for index := 0; index < 7; index++ {
		few.record(100, true)
	}
	if !math.IsInf(few.conservativeValue(0, false), -1) {
		t.Fatal("fewer than eight trials must be rejected")
	}
}

func TestWinPolicyRonSelfDrawCaps(t *testing.T) {
	wan, tiao := constant.SuitWan, constant.SuitTiao
	hand := concatTiles(tilesOf(wan, 1, 2, 3, 4, 5, 6), tilesOf(tiao, 2, 3, 4, 5, 6, 7, 8, 8))
	winningTile := tile(wan, 1)
	observation := smallWinObservation(t, hand, tilesOf(wan, 4, 4, 4, 9), tile(tiao, 9))
	observation.WallRemaining = 20
	rules := rule.NewSichuan()
	option := entity.ClaimOption{Kind: constant.ClaimKindHu, Tile: winningTile, Multiplier: 2}
	config := legacyConfig()
	config.WinPolicy = &WinPolicyConfig{
		MinWall:                        intPtr(0),
		MaxImmediateMultiplierRon:      int64Ptr(64),
		MaxImmediateMultiplierSelfDraw: int64Ptr(1),
		Rollouts:                       intPtr(8),
	}
	session := &decisionSession{
		engine:      NewEngine(rules, config),
		ctx:         context.Background(),
		observation: observation,
	}
	if _, ok := session.continueInsteadOfWin(option, nil); ok {
		t.Fatal("self-draw cap below the immediate multiplier must accept the win")
	}
	window := &ObservedClaimWindow{WindowId: "cap-ron", FromSeat: 1, Tile: winningTile}
	config.WinPolicy = &WinPolicyConfig{
		MinWall:                        intPtr(0),
		MaxImmediateMultiplierRon:      int64Ptr(1),
		MaxImmediateMultiplierSelfDraw: int64Ptr(64),
		Rollouts:                       intPtr(8),
	}
	session.engine = NewEngine(rules, config)
	if _, ok := session.continueInsteadOfWin(option, window); ok {
		t.Fatal("ron cap below the immediate multiplier must accept the win")
	}
}

func TestWinPolicyBreakTenpaiCandidates(t *testing.T) {
	wan, tiao := constant.SuitWan, constant.SuitTiao
	hand := tilesOf(wan, 1, 2, 3, 4, 5, 6, 7, 8, 9, 2, 2, 3, 3, 9)
	winningTile := tile(wan, 9)
	observation := smallWinObservation(t, hand, tilesOf(wan, 7, 7, 7, 8), tile(tiao, 9))
	observation.OwnDrawn = &winningTile
	config := DefaultConfig()
	config.Budget.Deterministic = true
	config.PatternPayoutMinWall = 0
	session := &decisionSession{
		engine:      NewEngine(rule.NewSichuan(), config),
		ctx:         context.Background(),
		observation: observation,
	}
	base := session.winContinuations(nil, 0, 0)
	withBreaks := session.winContinuations(nil, 0, 3)
	if len(withBreaks) <= len(base) {
		t.Fatalf("break candidates added nothing: base=%d breaks=%d", len(base), len(withBreaks))
	}
	if len(withBreaks) > maxWinContinuations {
		t.Fatalf("continuations = %d, want at most %d", len(withBreaks), maxWinContinuations)
	}
	for _, continuation := range withBreaks[len(base):] {
		remaining, ok := removeOneTile(observation.OwnTiles, continuation.decision.Tile)
		if !ok {
			t.Fatalf("break discard %v not in hand", continuation.decision.Tile)
		}
		assessment := session.engine.assessLight(observation, remaining, observation.OwnMelds)
		if assessment.Pig || assessment.Shanten > 2 || assessment.Ting {
			t.Fatalf("break candidate %v is not a legal break: %+v",
				continuation.decision.Tile, assessment)
		}
	}
	again := session.winContinuations(nil, 0, 3)
	if len(again) != len(withBreaks) {
		t.Fatalf("break candidates are not deterministic: %d vs %d", len(withBreaks), len(again))
	}
	for index := range again {
		if again[index].decision.Tile != withBreaks[index].decision.Tile {
			t.Fatalf("candidate %d = %v, want %v", index,
				again[index].decision.Tile, withBreaks[index].decision.Tile)
		}
	}
}

func TestFanAwareDiscardKeepsHighFanRoute(t *testing.T) {
	wan, tiao, tong := constant.SuitWan, constant.SuitTiao, constant.SuitTong
	simple := tile(tiao, 5)
	terminal := tile(tong, 9)
	hand := concatTiles(
		[]entity.Tile{simple, terminal},
		tilesOf(wan, 2, 3, 4, 6, 7, 8),
		tilesOf(tiao, 2, 3, 4),
		tilesOf(tong, 2, 3, 4),
	)
	engine := NewEngine(rule.NewSichuan(), legacyConfig())
	legacyTile, legacyRemaining := engine.simulationDiscardTile(hand, 0)
	if legacyTile != simple {
		t.Fatalf("legacy pick = %v, want fixture-first single %v", legacyTile, simple)
	}
	plainTile, _ := engine.simulationDiscardTileFanAware(Observation{}, hand, nil, false)
	if plainTile != legacyTile {
		t.Fatalf("fanAware=false pick = %v, want legacy %v", plainTile, legacyTile)
	}
	fanTile, fanRemaining := engine.simulationDiscardTileFanAware(Observation{}, hand, nil, true)
	if fanTile != terminal {
		t.Fatalf("fan-aware pick = %v, want terminal %v", fanTile, terminal)
	}
	if len(fanRemaining) != len(hand)-1 {
		t.Fatalf("fan-aware remaining = %d tiles, want %d", len(fanRemaining), len(hand)-1)
	}
	if heuristicFan(fanRemaining, nil) <= heuristicFan(legacyRemaining, nil) {
		t.Fatalf("fan-aware kept fan %d, legacy kept %d",
			heuristicFan(fanRemaining, nil), heuristicFan(legacyRemaining, nil))
	}
	again, _ := engine.simulationDiscardTileFanAware(Observation{}, hand, nil, true)
	if again != fanTile {
		t.Fatalf("fan-aware pick is not deterministic: %v vs %v", again, fanTile)
	}
}

func TestWinPolicyExpiredSessionAcceptsWin(t *testing.T) {
	wan, tiao := constant.SuitWan, constant.SuitTiao
	hand := concatTiles(tilesOf(wan, 2, 3, 4, 5, 6, 7, 8, 8), tilesOf(tiao, 3, 4, 5, 9, 9))
	winningTile := tile(tiao, 9)
	observation := smallWinObservation(t, hand, tilesOf(wan, 8, 8), winningTile)
	observation.Phase = constant.HandPhaseClaiming
	observation.ActingSeat = -1
	observation.WallRemaining = 20
	rules := rule.NewSichuan()
	option := smallWinOption(t, rules, observation, winningTile, false)
	window := &ObservedClaimWindow{
		WindowId: "expired-ron", FromSeat: 1, Tile: winningTile,
		MyOptions: []entity.ClaimOption{option},
	}
	config := legacyConfig()
	config.WinPolicy = &WinPolicyConfig{MinWall: intPtr(0)}
	session := &decisionSession{
		engine:      NewEngine(rules, config),
		ctx:         context.Background(),
		observation: observation,
		deadline:    time.Now().Add(-time.Second),
	}
	if _, ok := session.continueInsteadOfWin(option, window); ok {
		t.Fatal("expired session should accept the immediate win")
	}
}

func TestEndgameExpiredSessionAbortsRollout(t *testing.T) {
	rules := rule.NewSichuan()
	observation := Observation{HandId: "expired-endgame", Seat: 0, Phase: constant.HandPhasePlaying}
	session := endgameTestSession(rules, observation)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	session.ctx = ctx
	state := newPIMCState(session, [constant.SeatCount][]entity.Tile{}, []entity.Tile{tile(constant.SuitWan, 9)},
		observation.OwnTiles)
	value, ok := state.runEndgame()
	if ok || value != 0 {
		t.Fatalf("expired rollout = %v/%t, want 0/false", value, ok)
	}
}

func TestPIMCWindowPassDoesNotClaimOrWin(t *testing.T) {
	engine := pimcTestEngine(t)
	observation := pimcObservation()
	session := &decisionSession{engine: engine, observation: observation, ctx: context.Background()}
	ourHand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 3, 4, 5, 5),
	)
	winningTile := tile(constant.SuitTiao, 5)
	opponent := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 5, 5, 3, 4),
	)
	garbage := concatTiles(
		tilesOf(constant.SuitWan, 1, 4, 7),
		tilesOf(constant.SuitTiao, 1, 4, 7),
		tilesOf(constant.SuitTong, 1, 4, 7),
		tilesOf(constant.SuitWan, 2, 5, 8),
	)
	sample := [constant.SeatCount][]entity.Tile{1: opponent, 2: garbage, 3: garbage}
	state := newPIMCState(session, sample, nil, ourHand)
	state.claims = true
	before := append([]entity.Tile{}, state.hands[0]...)
	meldsBefore := len(state.melds[0])
	claim := state.resolveDiscard(1, winningTile, false, constant.ClaimKindPass, 0)
	if len(state.hands[0]) != len(before) {
		t.Fatalf("pass changed our hand: %v -> %v", before, state.hands[0])
	}
	for index, current := range state.hands[0] {
		if current != before[index] {
			t.Fatalf("pass changed our hand at %d: %v -> %v", index, before[index], current)
		}
	}
	if len(state.melds[0]) != meldsBefore || state.won[0] {
		t.Fatalf("pass claimed for us: melds=%d won=%t", len(state.melds[0]), state.won[0])
	}
	if claim != nil {
		t.Fatalf("pass produced a claim: %+v", claim)
	}
	control := newPIMCState(session, sample, nil, ourHand)
	control.claims = true
	control.resolveDiscard(1, winningTile, false, 0, -1)
	if !control.won[0] && len(control.melds[0]) == 0 {
		t.Fatal("fixture does not let our seat win or pong without the pass")
	}
}

func TestPayoutAwareMaxDangerRanksHighFanHigher(t *testing.T) {
	sampler, winTile := payoutDangerFixture()
	legacy := sampler.maxDanger(winTile)
	config := legacyConfig()
	config.Danger.PayoutScale = 0.2
	sampler.config = config
	payout := sampler.maxDanger(winTile)
	if payout <= legacy {
		t.Fatalf("payout-aware danger %v <= legacy danger %v", payout, legacy)
	}
	config.Danger.PayoutScale = 0
	sampler.config = config
	if got := sampler.maxDanger(winTile); got != legacy {
		t.Fatalf("payout scale zero = %v, want legacy %v", got, legacy)
	}
}

func TestPayoutAwareDangerWithoutWinsOrRules(t *testing.T) {
	sampler, _ := payoutDangerFixture()
	sampler.config.Danger.PayoutScale = 0.2
	sampler.rules = nil
	noWin := tile(constant.SuitTong, 9)
	if danger := sampler.maxDanger(noWin); danger != 0 {
		t.Fatalf("danger without wins = %v, want 0", danger)
	}
}

func TestMaxDangerExactWallThreshold(t *testing.T) {
	sampler, winTile := payoutDangerFixture()
	sampler.observation.WallRemaining = 4
	config := legacyConfig()
	config.Danger.ExactWallThreshold = 8
	sampler.config = config
	if got, want := sampler.dangerAfterKong(winTile, false), sampler.exactDanger(winTile, false); got != want {
		t.Fatalf("threshold danger = %v, want exact %v", got, want)
	}
	config.Danger.ExactWallThreshold = 0
	sampler.config = config
	if got, want := sampler.dangerAfterKong(winTile, false), sampler.maxDanger(winTile); got != want {
		t.Fatalf("disabled threshold danger = %v, want max %v", got, want)
	}
	sampler.rules = nil
	config.Danger.ExactWallThreshold = 8
	sampler.config = config
	if got, want := sampler.dangerAfterKong(winTile, false), sampler.maxDanger(winTile); got != want {
		t.Fatalf("nil rules danger = %v, want max %v", got, want)
	}
}

func payoutDangerFixture() (*safetySampler, entity.Tile) {
	rules := rule.NewSichuan()
	observation := safetyObservation()
	observation.OwnTiles = tilesOf(constant.SuitTong, 1, 2, 3, 4, 5, 6, 7, 8, 9, 1, 2, 3, 4)
	for seat := 1; seat < constant.SeatCount; seat++ {
		observation.SeatDingqueSuit[seat] = constant.Suit(-1)
		observation.SeatHasDingque[seat] = false
	}
	handOne := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 5, 5, 3, 4),
	)
	handTwo := concatTiles(tilesOf(constant.SuitTiao, 1, 2, 3, 4, 5, 6, 7, 8, 9, 9, 9, 3, 4))
	sampler := manualSampler(observation, rules, handOne, handTwo)
	sampler.threat[1] = 0.4
	sampler.threat[2] = 0.4
	return sampler, tile(constant.SuitTiao, 5)
}

func TestEndgameDangerWeightPrefersSafeLowFan(t *testing.T) {
	config := legacyConfig()
	config.EnableEndgameEV = true
	config.WallLowThreshold = 6
	engine := NewEngine(nil, config)
	session := &decisionSession{
		engine:      engine,
		ctx:         context.Background(),
		observation: Observation{WallRemaining: 4},
	}
	risky := discardOption{
		tile: tile(constant.SuitWan, 1), fan: 5, multiplier: 4, danger: 20, offense: 10,
		assessment: handAssessment{Ting: true},
	}
	safe := discardOption{
		tile: tile(constant.SuitWan, 2), fan: 2, multiplier: 2, danger: 1, offense: 5,
		assessment: handAssessment{Ting: true},
	}
	options := []discardOption{risky, safe}
	if got := session.pickDiscard(options); got.tile != risky.tile {
		t.Fatalf("legacy endgame picked %v, want high-fan %v", got.tile, risky.tile)
	}
	session.engine.config.Endgame.DangerWeight = 0.5
	if got := session.pickDiscard(options); got.tile != safe.tile {
		t.Fatalf("risk-aware endgame picked %v, want safe %v", got.tile, safe.tile)
	}
}
