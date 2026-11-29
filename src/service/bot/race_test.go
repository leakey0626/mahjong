package bot

import (
	"context"
	"math"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
)

func TestPayerFactorTracksActiveOpponents(t *testing.T) {
	config := DefaultConfig()
	config.Race.Enabled = true
	session := &decisionSession{engine: NewEngine(nil, config)}
	cases := []struct {
		name string
		won  [constant.SeatCount]bool
		want float64
	}{
		{"three active", [constant.SeatCount]bool{}, 1},
		{"two active", [constant.SeatCount]bool{false, false, true, false}, 2.0 / 3.0},
		{"one active", [constant.SeatCount]bool{false, false, true, true}, 1.0 / 3.0},
		{"none active", [constant.SeatCount]bool{false, true, true, true}, 0},
	}
	for _, testCase := range cases {
		observation := Observation{Seat: 0, Won: testCase.won}
		if got := session.payerFactor(observation); math.Abs(got-testCase.want) > 1e-9 {
			t.Fatalf("%s payer factor = %v, want %v", testCase.name, got, testCase.want)
		}
	}

	config.Race.Enabled = false
	session = &decisionSession{engine: NewEngine(nil, config)}
	if got := session.payerFactor(Observation{Seat: 0, Won: [constant.SeatCount]bool{false, true, true, true}}); got != 1 {
		t.Fatalf("disabled payer factor = %v, want 1", got)
	}
}

func TestPayerFactorScalesFanButNotShanten(t *testing.T) {
	rules := rule.NewSichuan()
	tingHand := concatTiles(
		tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8),
		tilesOf(constant.SuitTiao, 5, 5, 2, 3),
	)
	observation := Observation{
		HandId:        "race-ting",
		Seat:          0,
		WallRemaining: 40,
		OwnTiles:      append([]entity.Tile{}, tingHand...),
	}
	config := DefaultConfig()
	config.Race.Enabled = true
	config.EnableLiveWaitValue = false
	engine := NewEngine(rules, config)
	assessment := engine.assess13(observation, tingHand, nil)
	if !assessment.Ting {
		t.Fatalf("fixture not ting")
	}
	overtaken := observation
	overtaken.Won[2] = true
	full := &decisionSession{engine: engine, observation: observation}
	reduced := &decisionSession{engine: engine, observation: overtaken}
	fullScore, fullFan, _ := full.offenseValue(observation, tingHand, nil, assessment)
	reducedScore, reducedFan, _ := reduced.offenseValue(overtaken, tingHand, nil, assessment)
	if fullFan != reducedFan {
		t.Fatalf("fan changed with active count: %d vs %d", fullFan, reducedFan)
	}
	wantDrop := (1.0 / 3.0) * config.FanWeight * float64(fullFan)
	if math.Abs((fullScore-reducedScore)-wantDrop) > 1e-9 {
		t.Fatalf("fan drop = %v, want %v", fullScore-reducedScore, wantDrop)
	}
	if full.fullOffense(assessment) != reduced.fullOffense(assessment) {
		t.Fatalf("shanten/ukeire base changed with active count")
	}

	quiet := DefaultConfig()
	quiet.Race.Enabled = true
	quiet.EnableLiveWaitValue = false
	quiet.FanPotentialWeight = 0
	quietEngine := NewEngine(rules, quiet)
	quietAssessment := quietEngine.assess13(observation, tingHand, nil)
	quietFull := &decisionSession{engine: quietEngine, observation: observation}
	quietReduced := &decisionSession{engine: quietEngine, observation: overtaken}
	quietFullScore, _, _ := quietFull.offenseValue(observation, tingHand, nil, quietAssessment)
	quietReducedScore, _, _ := quietReduced.offenseValue(overtaken, tingHand, nil, quietAssessment)
	if quietFullScore == quietReducedScore {
		t.Fatalf("expected fan payoff to shrink when an opponent is out")
	}
}

func TestExactDangerExcludesWonSeats(t *testing.T) {
	rules := rule.NewSichuan()
	observation := Observation{
		HandId:        "race-danger",
		Seat:          0,
		WallRemaining: 40,
	}
	observation.SeatHasDingque[1] = true
	observation.SeatDingqueSuit[1] = constant.SuitWan
	observation.SeatDingqueSuit[2] = constant.SuitTong
	observation.SeatDingqueSuit[3] = constant.SuitTong
	observation.Won[3] = true
	config := DefaultConfig()
	config.Danger.Model = "exact"
	sampler := newSafetySamplerWithRules(context.Background(), observation, config, rules, "race-danger")
	if len(sampler.active) != 2 || sampler.active[0] != 1 || sampler.active[1] != 2 {
		t.Fatalf("active seats = %v, want [1 2]", sampler.active)
	}

	allWon := observation
	allWon.Won = [constant.SeatCount]bool{false, true, true, true}
	sampler = newSafetySamplerWithRules(context.Background(), allWon, config, rules, "race-danger")
	if danger := sampler.dangerAfterKong(tile(constant.SuitTiao, 5), false); danger != 0 {
		t.Fatalf("danger with no active opponents = %v, want 0", danger)
	}
}
