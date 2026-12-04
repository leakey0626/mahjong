package discardroutepreservation

import (
	"errors"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/service/bot"
)

func policyTileID(tile entity.Tile) (int, bool) {
	if tile.Suit < constant.SuitWan || tile.Suit > constant.SuitTong || tile.Rank < 1 || tile.Rank > 9 {
		return 0, false
	}
	return int(tile.Suit-1)*9 + int(tile.Rank-1), true
}

func tileFromPolicyID(id int) entity.Tile {
	return entity.Tile{Suit: constant.Suit(id/9 + 1), Rank: constant.Rank(id%9 + 1)}
}

func policyVoidSuit(suit constant.Suit) int {
	if suit.Valid() {
		return int(suit) - 1
	}
	return -1
}

func policyMeldKind(kind constant.MeldKind) (int, bool) {
	switch kind {
	case constant.MeldKindPong:
		return int(policyKindPong), true
	case constant.MeldKindKongExposed:
		return int(policyKindExposedKong), true
	case constant.MeldKindKongConcealed:
		return int(policyKindConcealedKong), true
	case constant.MeldKindKongAdded:
		return int(policyKindAddedKong), true
	default:
		return 0, false
	}
}

func policyExchangeOffset(direction constant.ExchangeDirection) int {
	switch direction {
	case constant.ExchangeNext:
		return 1
	case constant.ExchangeOpposite:
		return 2
	case constant.ExchangePrevious:
		return 3
	default:
		return 0
	}
}

func policyPositionFrom(observation bot.Observation, task policyTask) (policyPosition, error) {
	if observation.Seat < 0 || observation.Seat >= constant.SeatCount {
		return policyPosition{}, errors.New("bot observation has invalid seat")
	}
	position := policyPosition{
		task:           task,
		seat:           observation.Seat,
		wall:           observation.WallRemaining,
		turn:           int(observation.TurnSeq),
		claimFrom:      -1,
		drawn:          -1,
		afterKong:      arenaIntOf(observation.OwnAfterKong),
		exchangeOffset: policyExchangeOffset(observation.ExchangeDirection),
	}

	concealed := 0
	for _, tile := range observation.OwnTiles {
		id, ok := policyTileID(tile)
		if !ok {
			return policyPosition{}, errors.New("bot observation has invalid own tile")
		}
		position.hand[id]++
		concealed++
		if position.hand[id] > constant.CopiesPerTile {
			return policyPosition{}, errors.New("bot observation has too many copies of a tile")
		}
	}
	if concealed > constant.HandSize+1 {
		return policyPosition{}, errors.New("bot observation has too many concealed tiles")
	}
	if observation.OwnDrawn != nil {
		id, ok := policyTileID(*observation.OwnDrawn)
		if !ok {
			return policyPosition{}, errors.New("bot observation has invalid drawn tile")
		}
		position.drawn = id
	}
	window := observation.CurrentClaimWindow
	if task == policyTaskClaim {
		if window == nil {
			return policyPosition{}, errors.New("bot claim task without claim window")
		}
		if window.FromSeat < 0 || window.FromSeat >= constant.SeatCount {
			return policyPosition{}, errors.New("bot claim window has invalid source seat")
		}
		position.claimFrom = window.FromSeat
		if window.RobKong || window.AfterKong {
			position.specialClaim = 1
		}
	}

	history := observation.DiscardHistory
	var visible arenaCounts
	if len(history) > 0 {
		for _, discard := range history {
			id, ok := policyTileID(discard.Tile)
			if !ok {
				return policyPosition{}, errors.New("bot observation has invalid discard history tile")
			}
			visible[id]++
		}
	} else {
		for seat := 0; seat < constant.SeatCount; seat++ {
			for _, tile := range observation.Discards[seat] {
				id, ok := policyTileID(tile)
				if !ok {
					return policyPosition{}, errors.New("bot observation has invalid river tile")
				}
				visible[id]++
			}
		}
	}

	if task == policyTaskTurn && position.drawn < 0 && position.afterKong == 0 &&
		len(observation.OwnMelds) > 0 && len(history) > 0 {
		meld := observation.OwnMelds[len(observation.OwnMelds)-1]
		discard := history[len(history)-1]
		if meld.Kind == constant.MeldKindPong && len(meld.Tiles) > 0 &&
			meld.FromSeat == discard.Seat && discard.Seat != position.seat &&
			meld.Tiles[0] == discard.Tile && int(discard.TurnSeq)+1 == position.turn {
			position.afterPong = 1
		}
	}

	for seat := 0; seat < constant.SeatCount; seat++ {
		player := policyPlayer{
			won:            arenaIntOf(observation.Won[seat]),
			voidSuit:       policyVoidSuit(observation.SeatDingqueSuit[seat]),
			concealedCount: observation.TileCounts[seat],
		}
		melds := observation.Melds[seat]
		if len(melds) > arenaMeldsPerHand {
			return policyPosition{}, errors.New("bot observation has too many melds")
		}
		player.meldCount = len(melds)
		for index, meld := range melds {
			kind, ok := policyMeldKind(meld.Kind)
			if !ok {
				return policyPosition{}, errors.New("bot observation has invalid meld kind")
			}
			player.meldKinds[index] = kind
			tileID := -1
			if len(meld.Tiles) > 0 {
				id, ok := policyTileID(meld.Tiles[0])
				if !ok {
					return policyPosition{}, errors.New("bot observation has invalid meld tile")
				}
				tileID = id
			}
			player.meldTiles[index] = tileID
			for _, tile := range meld.Tiles {
				id, ok := policyTileID(tile)
				if !ok {
					return policyPosition{}, errors.New("bot observation has invalid meld tile")
				}
				visible[id]++
			}
			if tileID >= 0 && kind != int(policyKindConcealedKong) && meld.FromSeat >= 0 && len(history) > 0 {
				visible[tileID]--
			}
		}
		position.players[seat] = player
	}

	type robbedKey struct {
		seat int
		tile int
	}
	robbed := make(map[robbedKey]struct{})
	for _, win := range observation.Wins {
		id, ok := policyTileID(win.Tile)
		if !ok {
			return policyPosition{}, errors.New("bot observation has invalid win tile")
		}
		if win.SelfDraw {
			visible[id]++
		} else if win.RobKong {
			robbed[robbedKey{seat: win.FromSeat, tile: id}] = struct{}{}
		}
	}
	if task == policyTaskClaim && window != nil && window.RobKong {
		id, ok := policyTileID(window.Tile)
		if !ok {
			return policyPosition{}, errors.New("bot observation has invalid claim tile")
		}
		robbed[robbedKey{seat: window.FromSeat, tile: id}] = struct{}{}
	}
	for key := range robbed {
		visible[key.tile]++
	}
	position.publicTiles = visible
	if task >= policyTaskTurn {
		position.exchangeRetained = retainedExchangeTiles(observation, &position)
	}
	return position, nil
}

func retainedExchangeTiles(observation bot.Observation, position *policyPosition) arenaCounts {
	var none arenaCounts
	if position.exchangeOffset == 0 || len(observation.OwnSentTiles) != constant.ExchangeTileCount {
		return none
	}
	recipient := (position.seat + position.exchangeOffset) % constant.SeatCount
	if observation.Won[recipient] {
		return none
	}
	sent := make([]int, 0, constant.ExchangeTileCount)
	for _, tile := range observation.OwnSentTiles {
		id, ok := policyTileID(tile)
		if !ok {
			return none
		}
		sent = append(sent, id)
	}
	for _, id := range sent[1:] {
		if id/9 != sent[0]/9 {
			return none
		}
	}
	var retained arenaCounts
	for _, id := range sent {
		retained[id]++
	}
	for _, discard := range observation.DiscardHistory {
		if discard.Seat != recipient {
			continue
		}
		id, ok := policyTileID(discard.Tile)
		if !ok {
			return none
		}
		retained[id]--
	}
	for _, meld := range observation.Melds[recipient] {
		size := 4
		if meld.Kind == constant.MeldKindPong {
			size = 3
		}
		if len(meld.Tiles) != size {
			return none
		}
		id, ok := policyTileID(meld.Tiles[0])
		if !ok {
			return none
		}
		for _, tile := range meld.Tiles {
			other, ok := policyTileID(tile)
			if !ok || other != id {
				return none
			}
		}
		borrowed := 0
		if meld.Kind != constant.MeldKindKongConcealed && meld.FromSeat >= 0 && meld.FromSeat < constant.SeatCount &&
			meld.FromSeat != recipient {
			borrowed = 1
		}
		retained[id] -= size - borrowed
	}
	type robbedTile struct {
		seat int
		tile int
	}
	robbed := make(map[robbedTile]struct{})
	for _, win := range observation.Wins {
		if !win.RobKong {
			continue
		}
		id, ok := policyTileID(win.Tile)
		if !ok {
			return none
		}
		robbed[robbedTile{seat: win.FromSeat, tile: id}] = struct{}{}
	}
	if window := observation.CurrentClaimWindow; window != nil && window.RobKong {
		id, ok := policyTileID(window.Tile)
		if !ok {
			return none
		}
		robbed[robbedTile{seat: window.FromSeat, tile: id}] = struct{}{}
	}
	for key := range robbed {
		if key.seat == recipient {
			retained[key.tile]--
		}
	}

	var clipped arenaCounts
	total := 0
	for tile := 0; tile < 27; tile++ {
		if retained[tile] > 0 {
			clipped[tile] = retained[tile]
			total += retained[tile]
		}
	}
	if total > position.players[recipient].concealedCount {
		return none
	}
	for tile := 0; tile < 27; tile++ {
		if clipped[tile] > 4-position.publicTiles[tile]-position.hand[tile] {
			return none
		}
	}
	return clipped
}

func policyEventsFrom(observation bot.Observation) []policyEvent {
	events := make([]policyEvent, 0, len(observation.DiscardHistory))
	for _, discard := range observation.DiscardHistory {
		id, ok := policyTileID(discard.Tile)
		if !ok {
			continue
		}
		events = append(events, policyEvent{seat: discard.Seat, tile: id, turn: int(discard.TurnSeq)})
	}
	return events
}
