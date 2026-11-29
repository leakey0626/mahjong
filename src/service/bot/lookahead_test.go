package bot

import (
	"context"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
)

func lookaheadFixture(t *testing.T, enabled bool) (*decisionSession, Observation, []discardOption, discardOption) {
	t.Helper()
	rules := rule.NewSichuan()
	opponent := concatTiles(
		tilesOf(constant.SuitTiao, 1, 1, 1, 1),
		tilesOf(constant.SuitTiao, 2, 2, 3, 3, 4, 4, 5, 5),
		tilesOf(constant.SuitTiao, 6),
	)
	hand := concatTiles(
		tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8),
		tilesOf(constant.SuitWan, 9, 9),
		tilesOf(constant.SuitTiao, 5, 6, 9),
	)
	observation := Observation{
		HandId:         "lookahead-test",
		Seat:           0,
		Phase:          constant.HandPhasePlaying,
		TurnSeq:        15,
		WallRemaining:  24,
		ActingSeat:     0,
		OwnTiles:       append([]entity.Tile{}, hand...),
		OwnDingqueSuit: constant.Suit(-1),
	}
	config := DefaultConfig()
	config.Budget.Deterministic = true
	config.Lookahead.Enabled = enabled
	config.Lookahead.TieWindow = 1
	config.Lookahead.Samples = 8
	config.Lookahead.TopCandidates = 3
	session := &decisionSession{
		engine:      NewEngine(rules, config),
		ctx:         context.Background(),
		observation: observation,
	}
	session.sampler = manualSampler(observation, rules, opponent)
	options := []discardOption{
		{tile: tile(constant.SuitTiao, 6), offense: 6, score: 6},
		{tile: tile(constant.SuitTiao, 9), offense: 5, score: 5.5},
	}
	best := session.pickDiscard(options)
	if !best.tile.Equal(tile(constant.SuitTiao, 6)) {
		t.Fatalf("fixture best = %v, want 6t", best.tile)
	}
	return session, observation, options, best
}

func TestLookaheadAvoidsExactDiscardLoss(t *testing.T) {
	session, observation, options, best := lookaheadFixture(t, true)
	dangerous := tile(constant.SuitTiao, 6)
	safe := tile(constant.SuitTiao, 9)
	if loss := session.sampler.exactDiscardLoss(dangerous, false); loss.mean <= 0 {
		t.Fatalf("fixture dangerous tile loss = %v", loss.mean)
	}
	if loss := session.sampler.exactDiscardLoss(safe, false); loss.mean != 0 {
		t.Fatalf("fixture safe tile loss = %v", loss.mean)
	}
	chosen, ok := session.lookaheadChoose(observation, options, best)
	if !ok {
		t.Fatalf("lookahead did not choose")
	}
	if !chosen.tile.Equal(safe) {
		t.Fatalf("lookahead chose %v, want safe 9t over 6t", chosen.tile)
	}
	repeat, ok := session.lookaheadChoose(observation, options, best)
	if !ok || !repeat.tile.Equal(chosen.tile) {
		t.Fatalf("lookahead not deterministic: %v vs %v", chosen.tile, repeat.tile)
	}
}

func TestLookaheadGatesAndFallbacks(t *testing.T) {
	session, observation, options, best := lookaheadFixture(t, false)
	if _, ok := session.lookaheadChoose(observation, options, best); ok {
		t.Fatalf("disabled lookahead chose a discard")
	}

	disabledConfig := session.engine.config
	disabledConfig.Lookahead.Enabled = true
	session.engine.config = disabledConfig
	empty := manualSampler(observation, nil)
	empty.sets = nil
	session.sampler = empty
	if _, ok := session.lookaheadChoose(observation, options, best); ok {
		t.Fatalf("lookahead without samples chose a discard")
	}

	session, observation, options, best = lookaheadFixture(t, true)
	if _, ok := session.lookaheadChoose(observation, options[:1], best); ok {
		t.Fatalf("single candidate lookahead chose a discard")
	}

	endgame := observation
	endgame.WallRemaining = 4
	if _, ok := session.lookaheadChoose(endgame, options, best); ok {
		t.Fatalf("endgame lookahead chose a discard")
	}
}

func TestTieChoiceIsSeeded(t *testing.T) {
	if got := tieChoice(Observation{}, 1); got != 0 {
		t.Fatalf("single tie choice = %d", got)
	}
	seen := map[int]bool{}
	for index := int64(0); index < 64; index++ {
		observation := Observation{HandId: "tie-" + string(rune('a'+index)), TurnSeq: index}
		first := tieChoice(observation, 2)
		if first != tieChoice(observation, 2) {
			t.Fatalf("tie choice not deterministic for %v", observation.HandId)
		}
		if first < 0 || first >= 2 {
			t.Fatalf("tie choice out of range: %d", first)
		}
		seen[first] = true
	}
	if !seen[0] || !seen[1] {
		t.Fatalf("tie choice never explored both indices: %v", seen)
	}
}

func TestDecideTurnWithLookaheadStaysLegal(t *testing.T) {
	rules := rule.NewSichuan()
	hand := concatTiles(
		tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8),
		tilesOf(constant.SuitWan, 9, 9),
		tilesOf(constant.SuitTiao, 5, 6, 9),
	)
	observation := playingObservation(0, hand)
	observation.OwnDingqueSuit = constant.Suit(-1)
	config := DefaultConfig()
	config.Budget.Deterministic = true
	config.Lookahead.Enabled = true
	engine := NewEngine(rules, config)
	decision, err := engine.Decide(context.Background(), observation)
	if err != nil {
		t.Fatalf("decide with lookahead: %v", err)
	}
	if decision.Kind != TaskKindTurn || decision.ClaimKind != 0 {
		t.Fatalf("decision = %+v, want discard", decision)
	}
	if !containsTile(observation.OwnTiles, decision.Tile) {
		t.Fatalf("discarded tile %v not in hand", decision.Tile)
	}
}
