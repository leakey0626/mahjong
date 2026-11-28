package entity

import (
	"crypto/rand"
	"math/big"
	mrand "math/rand"

	"mahjong/src/constant"
)

// Wall 是一局牌墙；牌墙内容与剩余顺序只对服务端可见。
type Wall struct {
	Tiles []Tile
	next  int
}

// NewWall 按花色、点数顺序生成 108 张未洗牌的牌墙。
func NewWall() *Wall {
	tiles := make([]Tile, 0, constant.WallSize)
	for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
		for rank := constant.RankMin; rank <= constant.RankMax; rank++ {
			for copyIndex := 0; copyIndex < constant.CopiesPerTile; copyIndex++ {
				tiles = append(tiles, Tile{Suit: suit, Rank: constant.Rank(rank)})
			}
		}
	}
	return &Wall{Tiles: tiles}
}

// Shuffle 使用 crypto/rand 做 Fisher-Yates 洗牌。
func (w *Wall) Shuffle() error {
	for i := len(w.Tiles) - 1; i > 0; i-- {
		limit := big.NewInt(int64(i + 1))
		j, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return err
		}
		index := int(j.Int64())
		w.Tiles[i], w.Tiles[index] = w.Tiles[index], w.Tiles[i]
	}
	return nil
}

// ShuffleWith 使用固定种子洗牌，仅用于测试复现。
func (w *Wall) ShuffleWith(seed int64) {
	rng := mrand.New(mrand.NewSource(seed))
	rng.Shuffle(len(w.Tiles), func(i, j int) {
		w.Tiles[i], w.Tiles[j] = w.Tiles[j], w.Tiles[i]
	})
}

// Draw 从牌墙取下一张牌。
func (w *Wall) Draw() (Tile, bool) {
	if w == nil || w.next >= len(w.Tiles) {
		return Tile{}, false
	}
	tile := w.Tiles[w.next]
	w.next++
	return tile, true
}

// Remaining 返回牌墙剩余张数。
func (w *Wall) Remaining() int {
	if w == nil {
		return 0
	}
	return len(w.Tiles) - w.next
}

// Empty 报告牌墙是否已摸尽。
func (w *Wall) Empty() bool {
	return w.Remaining() == 0
}
