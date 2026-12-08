package discardroutepreservation

import (
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/kit/status_code"
)

func TestRolloutRulesRejectDiscardBeforeDingqueCleared(t *testing.T) {
	wan := entity.Tile{Suit: constant.SuitWan, Rank: 1}
	tiao := entity.Tile{Suit: constant.SuitTiao, Rank: 5}
	player := &entity.HandPlayer{
		Tiles:       []entity.Tile{wan, tiao},
		HasDingque:  true,
		DingqueSuit: constant.SuitWan,
	}
	hand := &entity.Hand{Players: map[int]*entity.HandPlayer{0: player}}
	rules := &rolloutRules{rule.NewSichuan()}

	if err := rules.ValidateDiscard(nil, hand, 0, tiao); err == nil || err.Code() != status_code.ActionNotAllowed {
		t.Fatalf("discard with dingque tiles remaining: got %v, want ActionNotAllowed", err)
	}
	if err := rules.ValidateDiscard(nil, hand, 0, wan); err != nil {
		t.Fatalf("discard of the dingque suit: %v", err)
	}
	player.Tiles = []entity.Tile{tiao}
	if err := rules.ValidateDiscard(nil, hand, 0, tiao); err != nil {
		t.Fatalf("discard after clearing dingque: %v", err)
	}
}
