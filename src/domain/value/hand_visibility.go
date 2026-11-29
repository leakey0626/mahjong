package value

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

// ProjectDingqueSuit 返回本人所选或定缺完成后已公开的花色。
func ProjectDingqueSuit(hand *entity.Hand, seat, viewerSeat int) constant.Suit {
	player := hand.PlayerAt(seat)
	if player != nil && player.HasDingque && (seat == viewerSeat || !hand.DingquePending()) {
		return player.DingqueSuit
	}
	return constant.Suit(-1)
}

// ProjectWins 在本手结束前只向胡牌者本人提供番型和计分详情。
func ProjectWins(hand *entity.Hand, viewerSeat int) []Win {
	var wins []Win
	for _, win := range hand.Wins {
		if hand.Phase == constant.HandPhaseEnded || win.Seat == viewerSeat {
			win.Fans = append([]FanItem(nil), win.Fans...)
			win.Payers = append([]int(nil), win.Payers...)
		} else {
			win.Fans = nil
			win.Payers = nil
			win.FanTotal = 0
			win.Multiplier = 0
		}
		wins = append(wins, win)
	}
	return wins
}

// ProjectRevealedTiles 在结算时亮出完整手牌，点炮胡或抢杠胡另附胡牌张。
func ProjectRevealedTiles(hand *entity.Hand, seat int) []Tile {
	if hand.Phase != constant.HandPhaseEnded {
		return nil
	}
	player := hand.PlayerAt(seat)
	if player == nil {
		return nil
	}
	tiles := append([]Tile(nil), player.Tiles...)
	for _, win := range hand.Wins {
		if win.Seat == seat && !win.SelfDraw {
			return append(tiles, win.Tile)
		}
	}
	return tiles
}

// ProjectScoreDeltas 在进行中汇总杠分，手牌结束后汇总全部转账。
func ProjectScoreDeltas(hand *entity.Hand) [constant.SeatCount]int64 {
	var scores [constant.SeatCount]int64
	for _, transfer := range hand.ScoreLedger {
		switch transfer.Kind {
		case constant.ScoreKindKongExposed, constant.ScoreKindKongAdded, constant.ScoreKindKongConcealed:
		default:
			if hand.Phase != constant.HandPhaseEnded {
				continue
			}
		}
		if transfer.FromSeat >= 0 && transfer.FromSeat < constant.SeatCount {
			scores[transfer.FromSeat] -= transfer.Amount
		}
		if transfer.ToSeat >= 0 && transfer.ToSeat < constant.SeatCount {
			scores[transfer.ToSeat] += transfer.Amount
		}
	}
	return scores
}
