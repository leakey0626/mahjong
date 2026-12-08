package discardroutepreservation

import (
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

// rolloutRules enforces the debugger's discard rule when replaying sampled hands.
type rolloutRules struct {
	*rule.Sichuan
}

func (r rolloutRules) ValidateDiscard(table *entity.Table, hand *entity.Hand, seat int, tile entity.Tile) value.Error {
	if err := r.Sichuan.ValidateDiscard(table, hand, seat, tile); err != nil {
		return err
	}
	player := hand.PlayerAt(seat)
	if !player.HasDingque || tile.Suit == player.DingqueSuit {
		return nil
	}
	for _, held := range player.Tiles {
		if held.Suit == player.DingqueSuit {
			return status_code.ActionNotAllowed.ToError("must discard dingque suit first")
		}
	}
	return nil
}
