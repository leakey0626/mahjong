package rule

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

func winConcealed(player *entity.HandPlayer, input value.WinInput) ([]entity.Tile, bool) {
	if player == nil || !input.Tile.Valid() {
		return nil, false
	}
	var concealed []entity.Tile
	if input.SelfDraw {
		if !containsTile(player.Tiles, input.Tile) {
			return nil, false
		}
		concealed = copyTiles(player.Tiles)
	} else {
		concealed = append(copyTiles(player.Tiles), input.Tile)
	}
	entity.SortTiles(concealed)
	if len(concealed) != 14-3*len(player.Melds) {
		return nil, false
	}
	if player.HasDingque {
		if containsSuit(concealed, player.DingqueSuit) {
			return nil, false
		}
		for _, meld := range player.Melds {
			if containsSuit(meld.Tiles, player.DingqueSuit) {
				return nil, false
			}
		}
	}
	return concealed, true
}

// EvaluateWin 判定座位能否以指定牌成胡，并给出番型、倍数与付款座位。
func (s *Sichuan) EvaluateWin(_ *entity.Table, hand *entity.Hand, seat int, input value.WinInput) *value.Win {
	if hand == nil || seat < 0 || seat >= constant.SeatCount {
		return nil
	}
	player := hand.PlayerAt(seat)
	if player == nil || player.Won {
		return nil
	}
	concealed, ok := winConcealed(player, input)
	if !ok {
		return nil
	}
	result := evaluateFan(concealed, player.Melds, input)
	if result == nil {
		return nil
	}

	payers := make([]int, 0, constant.SeatCount-1)
	if input.SelfDraw {
		for other := 0; other < constant.SeatCount; other++ {
			if other == seat {
				continue
			}
			current := hand.PlayerAt(other)
			if current == nil || current.Won {
				continue
			}
			payers = append(payers, other)
		}
	} else {
		if input.FromSeat < 0 || input.FromSeat >= constant.SeatCount || input.FromSeat == seat {
			return nil
		}
		source := hand.PlayerAt(input.FromSeat)
		if source == nil || source.Won {
			return nil
		}
		payers = append(payers, input.FromSeat)
	}

	return &value.Win{
		Seat:       seat,
		FromSeat:   input.FromSeat,
		Tile:       input.Tile,
		SelfDraw:   input.SelfDraw,
		RobKong:    input.RobKong,
		AfterKong:  input.AfterKong,
		LastTile:   input.LastTile,
		Fans:       result.items,
		FanTotal:   result.total,
		Multiplier: FanMultiplier(result.total),
		Payers:     payers,
	}
}
