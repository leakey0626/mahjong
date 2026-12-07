package bot

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

// Observe 从牌桌与手牌构造指定座位的机器人观察；只读取该座位可见的信息并深拷贝。
func Observe(table *entity.Table, hand *entity.Hand, seat int) Observation {
	observation := Observation{Seat: seat, OwnDingqueSuit: constant.Suit(-1)}
	if table != nil {
		observation.TableId = table.Id
		observation.DealerSeat = table.DealerSeat
	}
	if hand != nil {
		observation.HandId = hand.Id
		observation.Phase = hand.Phase
		observation.TurnSeq = hand.TurnSeq
		observation.Deadline = hand.Deadline
		observation.ActingSeat = hand.ActingSeat
		observation.DealerSeat = hand.DealerSeat
		observation.ExchangeDirection = hand.ExchangeDirection
		if hand.Phase == constant.HandPhaseExchange {
			observation.Deadline = hand.ExchangeDeadline
		}
		observation.WallRemaining = hand.Wall.Remaining()
		observation.WinTiles = append([]entity.Tile{}, hand.WinTiles...)
		observation.Wins = value.ProjectWins(hand, seat)
		observation.Discards = copyDiscards(hand.Discards)
		observation.DiscardHistory = observeDiscardHistory(hand.Actions)
		if hand.LastDiscard != nil {
			discard := *hand.LastDiscard
			observation.LastDiscard = &discard
		}
		observation.OwnAfterKong = hand.AfterKongSeat == seat
	}
	for index := 0; index < constant.SeatCount; index++ {
		observation.SeatDingqueSuit[index] = constant.Suit(-1)
	}
	if hand == nil || seat < 0 || seat >= constant.SeatCount {
		return observation
	}

	if player := hand.PlayerAt(seat); player != nil {
		observation.UserId = player.UserId
		observation.OwnTiles = append([]entity.Tile{}, player.Tiles...)
		if hand.Phase != constant.HandPhaseExchange && len(player.ReceivedTiles) == constant.ExchangeTileCount {
			observation.OwnSentTiles = append([]entity.Tile(nil), player.ExchangeTiles...)
			observation.OwnReceivedTiles = append([]entity.Tile(nil), player.ReceivedTiles...)
		}
		if player.LastDrawn != nil {
			drawn := *player.LastDrawn
			observation.OwnDrawn = &drawn
		}
		observation.OwnDingqueSuit = value.ProjectDingqueSuit(hand, seat, seat)
		observation.OwnHasDingque = player.HasDingque
	}
	if table != nil {
		if current := table.SeatAt(seat); current != nil && current.Occupied() {
			observation.UserId = current.UserId
		}
	}
	if hand.Phase == constant.HandPhasePlaying && hand.ActingSeat == seat {
		observation.TurnOptions = copyClaimOptions(hand.TurnOptions)
	}

	for index := 0; index < constant.SeatCount; index++ {
		player := hand.Players[index]
		if player == nil {
			continue
		}
		observation.Melds[index] = copyMelds(player.Melds)
		observation.SeatDingqueSuit[index] = value.ProjectDingqueSuit(hand, index, seat)
		observation.SeatHasDingque[index] = player.HasDingque
		observation.TileCounts[index] = len(player.Tiles)
		observation.Won[index] = player.Won
		observation.Revealed[index] = value.ProjectRevealedTiles(hand, index)
	}
	observation.OwnMelds = copyMelds(observation.Melds[seat])
	observation.Scores = value.ProjectScoreDeltas(hand)
	observation.CurrentClaimWindow = observeClaimWindow(hand.ClaimWindow, seat)
	return observation
}

func observeDiscardHistory(actions []entity.Action) []entity.Discard {
	var history []entity.Discard
	for _, action := range actions {
		if action.Kind == constant.ActionKindDiscard {
			history = append(history, entity.Discard{
				Seat: action.Seat, Tile: action.Tile, TurnSeq: action.TurnSeq, At: action.At, Forced: action.Forced,
			})
		}
	}
	return history
}

func observeClaimWindow(window *entity.ClaimWindow, seat int) *ObservedClaimWindow {
	if window == nil {
		return nil
	}
	observed := &ObservedClaimWindow{
		WindowId:  window.Id,
		FromSeat:  window.FromSeat,
		Tile:      window.Tile,
		TurnSeq:   window.TurnSeq,
		AfterKong: window.AfterKong,
		RobKong:   window.RobKong,
		Deadline:  window.Deadline,
	}
	if seat < 0 || seat >= constant.SeatCount {
		return observed
	}
	if response, responded := window.Responses[seat]; responded {
		observed.Responded = true
		observed.MyResponse = response.Kind
	}
	if options, eligible := window.Options[seat]; eligible {
		observed.MyOptions = copyClaimOptions(options)
	}
	return observed
}

func copyDiscards(discards [constant.SeatCount][]entity.Tile) [constant.SeatCount][]entity.Tile {
	var copied [constant.SeatCount][]entity.Tile
	for seat := 0; seat < constant.SeatCount; seat++ {
		copied[seat] = append([]entity.Tile{}, discards[seat]...)
	}
	return copied
}

func copyMelds(melds []entity.Meld) []entity.Meld {
	if len(melds) == 0 {
		return nil
	}
	copied := make([]entity.Meld, len(melds))
	for index := range melds {
		copied[index] = melds[index]
		copied[index].Tiles = append([]entity.Tile{}, melds[index].Tiles...)
	}
	return copied
}

func copyClaimOptions(options []entity.ClaimOption) []entity.ClaimOption {
	if len(options) == 0 {
		return nil
	}
	copied := make([]entity.ClaimOption, len(options))
	for index := range options {
		copied[index] = options[index]
		copied[index].Fans = append([]entity.FanItem{}, options[index].Fans...)
	}
	return copied
}
