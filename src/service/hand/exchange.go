package hand

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

// Exchange records one seat's choice and deals the incoming tiles after the last choice.
func (s *StartService) Exchange(table *entity.Table, seat int, tiles []entity.Tile, forced bool, now int64, emit Emitter) Error {
	if table == nil || table.Hand == nil || table.Hand.Phase != constant.HandPhaseExchange {
		return status_code.ActionNotAllowed.ToError("not in exchange phase")
	}
	current := table.Hand
	player := current.PlayerAt(seat)
	if player == nil {
		return status_code.SeatNotFound.ToError("seat not in hand")
	}
	if len(player.ExchangeTiles) > 0 {
		return status_code.ActionNotAllowed.ToError("seat already selected exchange tiles")
	}
	if len(tiles) != constant.ExchangeTileCount {
		return status_code.ParamInvalid.ToError("exactly three tiles are required")
	}
	for _, tile := range tiles {
		if !tile.Valid() || tile.Suit != tiles[0].Suit {
			return status_code.ParamInvalid.ToError("exchange tiles must have the same suit")
		}
	}
	if _, ok := removeExchangeTiles(player.Tiles, tiles); !ok {
		return status_code.ActionNotAllowed.ToError("exchange tile not in hand")
	}

	player.ExchangeTiles = append([]entity.Tile(nil), tiles...)
	emit.Emit(constant.EventKindExchangeSelected, &value.ExchangeSelectedEvent{
		HandId: current.Id, SeatIndex: seat, Forced: forced,
	})
	for _, other := range current.Players {
		if len(other.ExchangeTiles) == 0 {
			return nil
		}
	}
	s.completeExchange(table, now, emit)
	return nil
}

// AutoExchange chooses three tiles from the smallest eligible suit for bots and timed-out seats.
func (s *StartService) AutoExchange(table *entity.Table, seat int, forced bool, now int64, emit Emitter) Error {
	if table == nil || table.Hand == nil || table.Hand.Phase != constant.HandPhaseExchange {
		return status_code.ActionNotAllowed.ToError("not in exchange phase")
	}
	player := table.Hand.PlayerAt(seat)
	if player == nil {
		return status_code.SeatNotFound.ToError("seat not in hand")
	}

	var chosen constant.Suit
	chosenCount := len(player.Tiles) + 1
	for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
		count := entity.CountSuit(player.Tiles, suit)
		if count >= constant.ExchangeTileCount && count < chosenCount {
			chosen, chosenCount = suit, count
		}
	}
	if !chosen.Valid() {
		return status_code.InternalError.ToError("no eligible exchange tiles")
	}
	tiles := make([]entity.Tile, 0, constant.ExchangeTileCount)
	for _, tile := range player.Tiles {
		if tile.Suit == chosen {
			tiles = append(tiles, tile)
			if len(tiles) == constant.ExchangeTileCount {
				break
			}
		}
	}
	return s.Exchange(table, seat, tiles, forced, now, emit)
}

func removeExchangeTiles(hand, selected []entity.Tile) ([]entity.Tile, bool) {
	remaining := hand
	for _, tile := range selected {
		var ok bool
		remaining, ok = removeTile(remaining, tile)
		if !ok {
			return nil, false
		}
	}
	return remaining, true
}

func (s *StartService) completeExchange(table *entity.Table, now int64, emit Emitter) {
	current := table.Hand
	for seat, player := range current.Players {
		recipient := current.PlayerAt(exchangeRecipient(seat, current.ExchangeDirection))
		recipient.ReceivedTiles = append([]entity.Tile(nil), player.ExchangeTiles...)
	}
	for _, player := range current.Players {
		remaining, _ := removeExchangeTiles(player.Tiles, player.ExchangeTiles)
		if player.LastDrawn != nil && !containsTile(remaining, *player.LastDrawn) {
			drawn := player.ReceivedTiles[0]
			player.LastDrawn = &drawn
		}
		player.Tiles = append(remaining, player.ReceivedTiles...)
		entity.SortTiles(player.Tiles)
	}

	current.Phase = constant.HandPhaseDingque
	current.ExchangeDeadline = 0
	current.DingqueDeadline = deadlineAfter(now, constant.DingqueTimeoutSeconds)
	emit.Emit(constant.EventKindExchangeCompleted, &value.ExchangeCompletedEvent{
		HandId: current.Id, Direction: current.ExchangeDirection, DingqueDeadline: current.DingqueDeadline,
	})
}

func exchangeRecipient(seat int, direction constant.ExchangeDirection) int {
	offset := 2
	switch direction {
	case constant.ExchangeNext:
		offset = 1
	case constant.ExchangePrevious:
		offset = constant.SeatCount - 1
	}
	return (seat + offset) % constant.SeatCount
}
