package entity

import (
	"sort"

	"mahjong/src/constant"
)

// Tile 是一张麻将牌，只有万/条/筒三门花色。
type Tile struct {
	Suit constant.Suit
	Rank constant.Rank
}

// Valid 报告这张牌是否在合法牌面范围内。
func (t Tile) Valid() bool {
	return t.Suit.Valid() && t.Rank.Valid()
}

// Equal 报告两张牌牌面相同。
func (t Tile) Equal(other Tile) bool {
	return t.Suit == other.Suit && t.Rank == other.Rank
}

// Less 定义牌面排序：先花色，后点数。
func (t Tile) Less(other Tile) bool {
	if t.Suit != other.Suit {
		return t.Suit < other.Suit
	}
	return t.Rank < other.Rank
}

// SortTiles 原地按花色、点数升序排列。
func SortTiles(tiles []Tile) {
	sort.Slice(tiles, func(i, j int) bool {
		return tiles[i].Less(tiles[j])
	})
}

// CountSuit 统计手牌中指定花色的张数。
func CountSuit(tiles []Tile, suit constant.Suit) int {
	count := 0
	for _, tile := range tiles {
		if tile.Suit == suit {
			count++
		}
	}
	return count
}

// SmallestSuitExchange 依手牌顺序选取张数最少的合格花色中的前三张。
func SmallestSuitExchange(tiles []Tile) []Tile {
	var chosen constant.Suit
	chosenCount := len(tiles) + 1
	for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
		count := CountSuit(tiles, suit)
		if count >= constant.ExchangeTileCount && count < chosenCount {
			chosen, chosenCount = suit, count
		}
	}
	if !chosen.Valid() {
		return nil
	}
	selected := make([]Tile, 0, constant.ExchangeTileCount)
	for _, tile := range tiles {
		if tile.Suit == chosen {
			selected = append(selected, tile)
			if len(selected) == constant.ExchangeTileCount {
				return selected
			}
		}
	}
	return nil
}
