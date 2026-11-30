package bot

import (
	"context"
	"math"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
)

func waitValueObservation(hand []entity.Tile) Observation {
	observation := Observation{
		HandId:        "wait-value",
		Seat:          0,
		WallRemaining: 40,
		OwnTiles:      append([]entity.Tile{}, hand...),
	}
	observation.Discards[1] = tilesOf(constant.SuitTiao, 1, 1, 1)
	return observation
}

func TestWaitValueWeightsByRemainingCopies(t *testing.T) {
	rules := rule.NewSichuan()
	hand := concatTiles(
		tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8),
		tilesOf(constant.SuitTiao, 5, 5, 2, 3),
	)
	observation := waitValueObservation(hand)
	waits := waitsFor(observation, hand, nil)
	if len(waits) != 2 {
		t.Fatalf("waits = %v, want two-sided 1t/4t", waits)
	}
	winOne := evaluateSyntheticWin(rules, observation, hand, nil, tile(constant.SuitTiao, 1), false)
	winFour := evaluateSyntheticWin(rules, observation, hand, nil, tile(constant.SuitTiao, 4), false)
	if winOne == nil || winFour == nil {
		t.Fatalf("fixture does not win on both waits")
	}
	if winFour.FanTotal <= winOne.FanTotal {
		t.Fatalf("terminal wait fan %d should be lower than simple wait fan %d", winOne.FanTotal, winFour.FanTotal)
	}

	engine := NewEngine(rules, DefaultConfig())
	expectedFan, expectedMultiplier, bestFan, bestMultiplier := engine.waitValue(observation, hand, nil, waits)
	wantFan := (1*float64(winOne.FanTotal) + 4*float64(winFour.FanTotal)) / 5
	wantMultiplier := (1*float64(winOne.Multiplier) + 4*float64(winFour.Multiplier)) / 5
	if math.Abs(expectedFan-wantFan) > 1e-9 || math.Abs(expectedMultiplier-wantMultiplier) > 1e-9 {
		t.Fatalf("expected fan/multiplier = %v/%v, want %v/%v", expectedFan, expectedMultiplier, wantFan, wantMultiplier)
	}
	if bestFan != winFour.FanTotal || bestMultiplier != winFour.Multiplier {
		t.Fatalf("best fan/multiplier = %d/%d, want %d/%d",
			bestFan, bestMultiplier, winFour.FanTotal, winFour.Multiplier)
	}

	config := DefaultConfig()
	config.WaitPayoutWeight = 1
	session := &decisionSession{engine: NewEngine(rules, config), observation: observation}
	var fan, multiplier int64
	maxPayoff := session.waitPayoff(observation, hand, nil, waits, &fan, &multiplier)
	wantMax := config.FanWeight*float64(winFour.FanTotal) + (float64(winFour.Multiplier) - 1)
	if fan != winFour.FanTotal || multiplier != winFour.Multiplier || math.Abs(maxPayoff-wantMax) > 1e-9 {
		t.Fatalf("max payoff = %v with fan/multiplier %d/%d, want %v", maxPayoff, fan, multiplier, wantMax)
	}

	config.WaitFanMode = "copies"
	session = &decisionSession{engine: NewEngine(rules, config), observation: observation}
	copiesPayoff := session.waitPayoff(observation, hand, nil, waits, &fan, &multiplier)
	wantCopies := config.FanWeight*wantFan + (wantMultiplier - 1)
	if math.Abs(copiesPayoff-wantCopies) > 1e-9 {
		t.Fatalf("copies payoff = %v, want %v", copiesPayoff, wantCopies)
	}
	if copiesPayoff >= maxPayoff {
		t.Fatalf("copies payoff %v must stay below max payoff %v", copiesPayoff, maxPayoff)
	}
}

func TestLiveWaitValueSeparatesDeadWaitFromSettlement(t *testing.T) {
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 1, 1, 1, 4, 4, 7, 7),
		tilesOf(constant.SuitTiao, 2, 2, 5, 5, 8),
	)
	wait := tile(constant.SuitTiao, 8)
	waits := []entity.Tile{wait}
	observation := Observation{OwnTiles: hand, WallRemaining: 40}
	engine := NewEngine(rule.NewSichuan(), DefaultConfig())
	live, fan, _ := engine.liveWaitValue(observation, hand, nil, waits)
	observation.Discards[1] = []entity.Tile{wait, wait, wait}
	dead, deadFan, _ := engine.liveWaitValue(observation, hand, nil, waits)
	observation.WallRemaining = 5
	settlement, settlementFan, _ := engine.liveWaitValue(observation, hand, nil, waits)
	if live <= 0 || dead != 0 || settlement <= 0 || deadFan != fan || settlementFan != fan {
		t.Fatalf("live=%.2f dead=%.2f settlement=%.2f; fans %d, %d, %d", live, dead, settlement, fan, deadFan, settlementFan)
	}
}

func TestOffenseValueScoresNearPureHand(t *testing.T) {
	rules := rule.NewSichuan()
	hand := concatTiles(tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8, 5, 5, 3, 7))
	observation := Observation{
		HandId:        "fan-potential",
		Seat:          0,
		WallRemaining: 40,
		OwnTiles:      append([]entity.Tile{}, hand...),
	}
	config := DefaultConfig()
	config.EnablePatternTargets = false
	config.FanPotentialWeight = 1
	engine := NewEngine(rules, config)
	assessment := engine.assess13(observation, hand, nil)
	if assessment.Ting || assessment.Shanten < 1 || assessment.Shanten > 2 {
		t.Fatalf("fixture shanten/ting = %d/%v, want one or two shanten", assessment.Shanten, assessment.Ting)
	}
	potential := engine.fanPotential(observation, hand, nil, assessment, config.FanPotentialMaxShanten)
	if potential <= 0 {
		t.Fatalf("near pure hand potential = %v, want positive", potential)
	}

	session := &decisionSession{engine: engine, observation: observation}
	base := session.fullOffense(assessment)
	score, _, _ := session.offenseValue(observation, hand, nil, assessment)
	if math.Abs(score-(base+potential)) > 1e-9 {
		t.Fatalf("offense = %v, want base %v + potential %v", score, base, potential)
	}

	config.FanPotentialWeight = 0
	session = &decisionSession{engine: NewEngine(rules, config), observation: observation}
	score, _, _ = session.offenseValue(observation, hand, nil, assessment)
	if score != base {
		t.Fatalf("weight zero offense = %v, want %v", score, base)
	}

	engine = NewEngine(rules, DefaultConfig())
	session = &decisionSession{engine: engine, observation: observation}
	target := engine.patternPayoutPotential(observation, hand, nil, assessment)
	score, _, _ = session.offenseValue(observation, hand, nil, assessment)
	want := base + engine.config.PatternPayoutWeight*target
	if target <= 0 || math.Abs(score-want) > 1e-9 {
		t.Fatalf("production offense = %v, want %v", score, want)
	}
}

func TestFanPotentialSkipsTingAndDistantHands(t *testing.T) {
	rules := rule.NewSichuan()
	tingHand := concatTiles(
		tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8),
		tilesOf(constant.SuitTiao, 5, 5, 2, 3),
	)
	observation := Observation{
		HandId:        "fan-potential-ting",
		Seat:          0,
		WallRemaining: 40,
		OwnTiles:      append([]entity.Tile{}, tingHand...),
	}
	engine := NewEngine(rules, DefaultConfig())
	assessment := engine.assess13(observation, tingHand, nil)
	if !assessment.Ting {
		t.Fatalf("fixture not ting")
	}
	if potential := (&Engine{}).fanPotential(observation, tingHand, nil, assessment, 2); potential != 0 {
		t.Fatalf("ting potential = %v, want 0", potential)
	}

	distant := concatTiles(
		tilesOf(constant.SuitWan, 1, 4, 7, 2, 5, 8),
		tilesOf(constant.SuitTiao, 1, 4, 7, 3),
		tilesOf(constant.SuitTong, 1, 4, 7),
	)
	observation.HandId = "fan-potential-distant"
	observation.OwnTiles = append([]entity.Tile{}, distant...)
	assessment = engine.assess13(observation, distant, nil)
	if assessment.Ting || assessment.Shanten <= 2 {
		t.Fatalf("distant shanten = %d, want above two", assessment.Shanten)
	}
	if potential := (&Engine{}).fanPotential(observation, distant, nil, assessment, 2); potential != 0 {
		t.Fatalf("distant potential = %v, want 0", potential)
	}
}

func TestHandValueAndPongUseLegacyFanPotential(t *testing.T) {
	rules := rule.NewSichuan()
	hand := concatTiles(tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8, 5, 5, 3, 7))
	observation := Observation{
		HandId:        "hand-value",
		Seat:          0,
		WallRemaining: 40,
		OwnTiles:      append([]entity.Tile{}, hand...),
	}
	legacyConfig := DefaultConfig()
	legacyConfig.EnablePatternTargets = false
	legacyConfig.FanPotentialWeight = 0
	legacy := &decisionSession{engine: NewEngine(rules, legacyConfig), observation: observation}
	assessment := legacy.engine.assess13(observation, hand, nil)
	legacyValue := legacy.fullOffense(assessment)

	config := legacyConfig
	config.FanPotentialWeight = 1
	session := &decisionSession{engine: NewEngine(rules, config), observation: observation}
	if got := session.handValue(observation, hand, nil); got <= legacyValue {
		t.Fatalf("hand value with potential = %v, want above %v", got, legacyValue)
	}

	pongHand := concatTiles(
		tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5),
		tilesOf(constant.SuitTiao, 5, 5, 5, 1, 2, 4, 7, 9),
	)
	claim := claimObservation(0, pongHand, constant.ClaimKindPong, tile(constant.SuitTiao, 5))
	option := claim.CurrentClaimWindow.MyOptions[0]
	legacyConfig.Budget.Deterministic = true
	legacy = &decisionSession{
		engine:      NewEngine(rules, legacyConfig),
		ctx:         context.Background(),
		observation: claim,
	}
	legacyPong, ok := legacy.pongValue(option)
	if !ok {
		t.Fatalf("legacy pong value rejected fixture")
	}
	config.Budget.Deterministic = true
	session = &decisionSession{
		engine:      NewEngine(rules, config),
		ctx:         context.Background(),
		observation: claim,
	}
	pong, ok := session.pongValue(option)
	if !ok {
		t.Fatalf("pong value rejected fixture")
	}
	if pong <= legacyPong {
		t.Fatalf("pong value with potential = %v, want above %v", pong, legacyPong)
	}
}
