package bot

import (
	"math"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
)

func TestMeldPressureDiscountsSpeculativeFan(t *testing.T) {
	hand := tilesOf(constant.SuitWan, 2, 3, 4, 3, 4, 5, 6, 7, 8, 5, 5, 3, 7)
	observation := Observation{OwnTiles: hand, WallRemaining: 40}
	observation.Melds[1] = []entity.Meld{
		{Kind: constant.MeldKindPong, Tiles: tilesOf(constant.SuitTiao, 3, 3, 3)},
		{Kind: constant.MeldKindPong, Tiles: tilesOf(constant.SuitTiao, 8, 8, 8)},
	}
	baseline := DefaultConfig()
	baseline.Race.MeldPressureDiscount = 0
	config := baseline
	config.Race.MeldPressureDiscount = 0.75
	original := &decisionSession{engine: NewEngine(rule.NewSichuan(), baseline)}
	adjusted := &decisionSession{engine: NewEngine(rule.NewSichuan(), config)}
	for _, won := range []bool{false, true} {
		observation.Won[1] = won
		assessment := original.engine.assess13(observation, hand, nil)
		potential := original.engine.patternPayoutPotential(observation, hand, nil, assessment)
		if potential <= 0 {
			t.Fatal("fixture must have speculative fan value")
		}
		old, _, _ := original.offenseValue(observation, hand, nil, assessment)
		newScore, _, _ := adjusted.offenseValue(observation, hand, nil, assessment)
		wantDrop := 0.0
		if !won {
			wantDrop = baseline.PatternPayoutWeight * potential * 0.5
		}
		if math.Abs(old-newScore-wantDrop) > 1e-9 {
			t.Fatalf("won=%v score change = %v, want %v", won, old-newScore, wantDrop)
		}
	}
}
