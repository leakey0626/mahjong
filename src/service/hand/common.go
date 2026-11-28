package hand

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

// Error 是本层与牌桌 actor 共享的业务错误类型。
type Error = value.Error

// Emitter 接收一手牌过程中产生的有序事件。
type Emitter interface {
	Emit(kind constant.EventKind, payload value.EventPayload)
}

func deadlineAfter(now int64, seconds int) int64 {
	return now + int64(seconds)
}

func autoDingqueSuit(tiles []entity.Tile) constant.Suit {
	best := constant.SuitWan
	bestCount := entity.CountSuit(tiles, best)
	for _, suit := range []constant.Suit{constant.SuitTiao, constant.SuitTong} {
		if count := entity.CountSuit(tiles, suit); count < bestCount {
			best = suit
			bestCount = count
		}
	}
	return best
}

func autoDiscardTile(player *entity.HandPlayer) (entity.Tile, bool) {
	if player == nil || len(player.Tiles) == 0 {
		return entity.Tile{}, false
	}
	if player.HasDingque {
		for _, tile := range player.Tiles {
			if tile.Suit == player.DingqueSuit {
				return tile, true
			}
		}
	}
	if player.LastDrawn != nil && containsTile(player.Tiles, *player.LastDrawn) {
		return *player.LastDrawn, true
	}
	return player.Tiles[0], true
}

func containsTile(tiles []entity.Tile, target entity.Tile) bool {
	for _, tile := range tiles {
		if tile.Equal(target) {
			return true
		}
	}
	return false
}

func removeTile(tiles []entity.Tile, target entity.Tile) ([]entity.Tile, bool) {
	for index, tile := range tiles {
		if tile.Equal(target) {
			remaining := make([]entity.Tile, 0, len(tiles)-1)
			remaining = append(remaining, tiles[:index]...)
			remaining = append(remaining, tiles[index+1:]...)
			return remaining, true
		}
	}
	return tiles, false
}
