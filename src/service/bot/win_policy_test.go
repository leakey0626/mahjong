package bot

import (
	"context"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
)

func TestSmallWinPolicyDeclinesRonWhenTheRemainingWallSupportsAnUpgrade(t *testing.T) {
	wan, tiao := constant.SuitWan, constant.SuitTiao
	hand := concatTiles(tilesOf(wan, 2, 3, 4, 5, 6, 7, 8, 8), tilesOf(tiao, 3, 4, 5, 9, 9))
	winningTile := tile(tiao, 9)
	observation := smallWinObservation(t, hand, tilesOf(wan, 8, 8), winningTile)
	observation.Phase = constant.HandPhaseClaiming
	observation.ActingSeat = -1
	rules := rule.NewSichuan()
	option := smallWinOption(t, rules, observation, winningTile, false)
	observation.CurrentClaimWindow = &ObservedClaimWindow{
		WindowId: "test-ron", FromSeat: 1, Tile: winningTile, MyOptions: []entity.ClaimOption{option},
	}
	config := DefaultConfig()
	assertWinDecision(t, rules, config, observation, constant.ClaimKindHu)
	config.WinPolicy = &WinPolicyConfig{MinWall: intPtr(2)}
	assertWinDecision(t, rules, config, observation, constant.ClaimKindPass)
	observation.CurrentClaimWindow.RobKong = true
	assertWinDecision(t, rules, config, observation, constant.ClaimKindHu)
}

func TestSmallWinPolicyOnlyDeclinesSelfDrawWithAnAffordableAlternative(t *testing.T) {
	wan, tiao := constant.SuitWan, constant.SuitTiao
	hand := concatTiles(tilesOf(wan, 1, 2, 3, 4, 5, 6), tilesOf(tiao, 2, 3, 4, 5, 6, 7, 8, 8))
	winningTile := tile(wan, 1)
	observation := smallWinObservation(t, hand, tilesOf(wan, 4, 4, 4, 9), tile(tiao, 9))
	rules := rule.NewSichuan()
	observation.OwnDrawn = &winningTile
	observation.TurnOptions = []entity.ClaimOption{smallWinOption(t, rules, observation, winningTile, true)}
	config := DefaultConfig()
	config.WinPolicy = &WinPolicyConfig{MinWall: intPtr(2), Rollouts: intPtr(64)}
	decision := assertWinDecision(t, rules, config, observation, 0)
	if decision.Tile != winningTile {
		t.Fatalf("discard = %v, want edge tile %v", decision.Tile, winningTile)
	}
	observation.Won[2] = false
	assertWinDecision(t, rules, config, observation, constant.ClaimKindHu)
}

func TestSmallWinPolicyUsesAConservativeNetValue(t *testing.T) {
	var risky, steady winTrials
	for i := 0; i < 16; i++ {
		risky.record(8, i < 1)
		steady.record(8, true)
	}
	if risky.conservativeValue(0.125, true) >= steady.conservativeValue(0.125, true) || steady.conservativeValue(0.125, true) != 8 {
		t.Fatalf("too few upgrades qualified: risky=%v steady=%v", risky.conservativeValue(0.125, true), steady.conservativeValue(0.125, true))
	}
}

func assertWinDecision(t *testing.T, rules rule.Engine, config Config, observation Observation, want constant.ClaimKind) Decision {
	t.Helper()
	decision, err := NewEngine(rules, config).Decide(context.Background(), observation)
	if err != nil || decision.ClaimKind != want {
		t.Fatalf("decision = %+v, error = %v, want claim kind %d", decision, err, want)
	}
	return decision
}

func smallWinOption(t *testing.T, rules rule.Engine, observation Observation, tile entity.Tile, selfDraw bool) entity.ClaimOption {
	t.Helper()
	fromSeat := 1
	if selfDraw {
		fromSeat = -1
	}
	win := evaluateSyntheticWinInput(rules, observation, observation.OwnTiles, nil, value.WinInput{
		Tile: tile, FromSeat: fromSeat, SelfDraw: selfDraw,
	})
	if win == nil {
		t.Fatal("fixture does not have a legal win")
	}
	return entity.ClaimOption{Kind: constant.ClaimKindHu, Tile: tile, FromSeat: fromSeat, Multiplier: win.Multiplier}
}

func smallWinObservation(t *testing.T, hand, wall []entity.Tile, opponentDiscard entity.Tile) Observation {
	t.Helper()
	observation := Observation{
		HandId: "small-win-test", Seat: 0, Phase: constant.HandPhasePlaying, ActingSeat: 0,
		WallRemaining: len(wall), OwnTiles: hand,
		SeatHasDingque:  [constant.SeatCount]bool{false, true, true, true},
		SeatDingqueSuit: [constant.SeatCount]constant.Suit{0, constant.SuitWan, constant.SuitWan, constant.SuitWan},
		TileCounts:      [constant.SeatCount]int{len(hand), 13, 13, 13},
		Won:             [constant.SeatCount]bool{false, false, true, true},
		Discards:        [constant.SeatCount][]entity.Tile{1: {opponentDiscard}},
	}
	visible, hidden := visibleCounts(observation), countKinds(wall)
	unallocated := 3 * constant.HandSize
	for kind := 0; kind < tileKindCount; kind++ {
		tile := kindTile(kind)
		copies := constant.CopiesPerTile - visible[kind] - hidden[kind]
		if copies < 0 {
			t.Fatalf("fixture overuses tile %+v", tile)
		}
		if tile.Suit != constant.SuitWan {
			allocated := min(copies, unallocated)
			unallocated -= allocated
			copies -= allocated
		}
		for copyIndex := 0; copyIndex < copies; copyIndex++ {
			observation.Discards[0] = append(observation.Discards[0], tile)
		}
	}
	if unallocated != 0 {
		t.Fatalf("fixture leaves %d hidden hand slots without tiles", unallocated)
	}
	return observation
}
