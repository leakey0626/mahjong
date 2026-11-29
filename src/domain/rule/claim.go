package rule

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

// ClaimOptions 计算座位对一张弃牌或补杠牌的鸣牌选项；胡 > 杠 > 碰，无吃。
func (s *Sichuan) ClaimOptions(table *entity.Table, hand *entity.Hand, seat int, input value.ClaimInput) []*value.ClaimOption {
	if hand == nil || seat < 0 || seat >= constant.SeatCount || !input.Tile.Valid() {
		return nil
	}
	if seat == input.FromSeat {
		return nil
	}
	player := hand.PlayerAt(seat)
	if player == nil || player.Won {
		return nil
	}
	source := hand.PlayerAt(input.FromSeat)
	if source == nil || source.Won {
		return nil
	}
	if player.HasDingque && input.Tile.Suit == player.DingqueSuit {
		return nil
	}

	options := make([]*value.ClaimOption, 0, 3)
	win := s.EvaluateWin(table, hand, seat, value.WinInput{
		FromSeat:  input.FromSeat,
		Tile:      input.Tile,
		RobKong:   input.RobKong,
		AfterKong: input.AfterKong,
	})
	if win != nil {
		options = append(options, &value.ClaimOption{
			Kind:       constant.ClaimKindHu,
			Tile:       input.Tile,
			FromSeat:   input.FromSeat,
			Fans:       win.Fans,
			FanTotal:   win.FanTotal,
			Multiplier: win.Multiplier,
		})
	}
	if input.RobKong || (hand.Wall != nil && hand.Wall.Empty()) {
		return options
	}

	meldCount := len(player.Melds)
	held := countTile(player.Tiles, input.Tile)
	if hand.Wall != nil && !hand.Wall.Empty() && meldCount < maxMeldCount && held >= 3 {
		options = append(options, &value.ClaimOption{
			Kind:     constant.ClaimKindKong,
			Tile:     input.Tile,
			FromSeat: input.FromSeat,
		})
	}
	if meldCount < maxMeldCount && held >= 2 {
		options = append(options, &value.ClaimOption{
			Kind:     constant.ClaimKindPong,
			Tile:     input.Tile,
			FromSeat: input.FromSeat,
		})
	}
	return options
}

// TurnOptions 计算行动座位摸牌后的自摸、暗杠与补杠选项。
func (s *Sichuan) TurnOptions(table *entity.Table, hand *entity.Hand, seat int) []*value.ClaimOption {
	if hand == nil || seat < 0 || seat >= constant.SeatCount || hand.ActingSeat != seat {
		return nil
	}
	player := hand.PlayerAt(seat)
	if player == nil || player.Won || player.LastDrawn == nil {
		return nil
	}

	options := make([]*value.ClaimOption, 0, 2)
	win := s.EvaluateWin(table, hand, seat, value.WinInput{
		FromSeat:  -1,
		Tile:      *player.LastDrawn,
		SelfDraw:  true,
		AfterKong: hand.AfterKongSeat == seat,
		LastTile:  hand.Wall != nil && hand.Wall.Empty(),
	})
	if win != nil {
		options = append(options, &value.ClaimOption{
			Kind:       constant.ClaimKindHu,
			Tile:       *player.LastDrawn,
			FromSeat:   -1,
			Fans:       win.Fans,
			FanTotal:   win.FanTotal,
			Multiplier: win.Multiplier,
		})
	}

	if hand.Wall == nil || hand.Wall.Empty() {
		return options
	}
	if len(player.Melds) < maxMeldCount {
		counts := countKinds(player.Tiles)
		for kind := 0; kind < tileKindCount; kind++ {
			if counts[kind] < constant.CopiesPerTile {
				continue
			}
			tile := tileOfKind(kind)
			if player.HasDingque && tile.Suit == player.DingqueSuit {
				continue
			}
			options = append(options, &value.ClaimOption{
				Kind:     constant.ClaimKindConcealedKong,
				Tile:     tile,
				FromSeat: -1,
			})
		}
	}
	for _, meld := range player.Melds {
		if meld.Kind != constant.MeldKindPong || len(meld.Tiles) == 0 {
			continue
		}
		tile := meld.Tiles[0]
		if player.HasDingque && tile.Suit == player.DingqueSuit {
			continue
		}
		if countTile(player.Tiles, tile) == 0 {
			continue
		}
		options = append(options, &value.ClaimOption{
			Kind:     constant.ClaimKindAddedKong,
			Tile:     tile,
			FromSeat: -1,
		})
	}
	return options
}

// Waits 枚举座位所有能成胡的牌；只按形状判断，绝张也算听。
func (s *Sichuan) Waits(table *entity.Table, hand *entity.Hand, seat int) []entity.Tile {
	if hand == nil || seat < 0 || seat >= constant.SeatCount {
		return nil
	}
	player := hand.PlayerAt(seat)
	if player == nil || player.Won || hand.HasDingqueTiles(seat) {
		return nil
	}

	meldCount := len(player.Melds)
	used := countKinds(player.Tiles)
	used = addKinds(used, countMeldTiles(player.Melds))

	waits := make([]entity.Tile, 0)
	for kind := 0; kind < tileKindCount; kind++ {
		if used[kind] >= constant.CopiesPerTile {
			continue
		}
		candidate := tileOfKind(kind)
		if player.HasDingque && candidate.Suit == player.DingqueSuit {
			continue
		}
		concealed := append(copyTiles(player.Tiles), candidate)
		if len(concealed) != 14-3*meldCount {
			continue
		}
		shape := analyzeShape(concealed)
		if shape.standard || (meldCount == 0 && shape.sevenPairs) {
			waits = append(waits, candidate)
		}
	}
	return waits
}

func addKinds(left [tileKindCount]int, right [tileKindCount]int) [tileKindCount]int {
	for kind := 0; kind < tileKindCount; kind++ {
		left[kind] += right[kind]
	}
	return left
}
