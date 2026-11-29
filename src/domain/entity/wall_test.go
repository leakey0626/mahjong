package entity_test

import (
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

func TestNewWallContainsFourCopiesOfEachTile(t *testing.T) {
	wall := entity.NewWall()
	if got := len(wall.Tiles); got != constant.WallSize {
		t.Fatalf("wall tile count = %d, want %d", got, constant.WallSize)
	}
	if got := wall.Remaining(); got != constant.WallSize {
		t.Fatalf("remaining = %d, want %d", got, constant.WallSize)
	}

	counts := make(map[entity.Tile]int)
	for _, tile := range wall.Tiles {
		if !tile.Valid() {
			t.Fatalf("wall contains invalid tile: %+v", tile)
		}
		counts[tile]++
	}
	for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
		for rank := constant.RankMin; rank <= constant.RankMax; rank++ {
			tile := entity.Tile{Suit: suit, Rank: constant.Rank(rank)}
			if got := counts[tile]; got != constant.CopiesPerTile {
				t.Fatalf("tile %+v count = %d, want %d", tile, got, constant.CopiesPerTile)
			}
		}
	}
	if len(counts) != constant.WallSize/constant.CopiesPerTile {
		t.Fatalf("distinct tile count = %d", len(counts))
	}
}

func TestWallShuffleWithIsDeterministic(t *testing.T) {
	first := entity.NewWall()
	first.ShuffleWith(2024)
	second := entity.NewWall()
	second.ShuffleWith(2024)
	different := entity.NewWall()
	different.ShuffleWith(2025)

	if !sameTileOrder(first.Tiles, second.Tiles) {
		t.Fatal("same seed produced different wall order")
	}
	if sameTileOrder(first.Tiles, different.Tiles) {
		t.Fatal("different seeds produced identical wall order")
	}
	if !sameTileMultiset(entity.NewWall().Tiles, first.Tiles) {
		t.Fatal("deterministic shuffle changed tile multiset")
	}
}

func TestWallCryptoShufflePreservesTiles(t *testing.T) {
	wall := entity.NewWall()
	if err := wall.Shuffle(); err != nil {
		t.Fatalf("shuffle: %v", err)
	}
	if !sameTileMultiset(entity.NewWall().Tiles, wall.Tiles) {
		t.Fatal("crypto shuffle changed tile multiset")
	}
}

func TestWallDrawDrainsInOrder(t *testing.T) {
	wall := entity.NewWall()
	expected := append([]entity.Tile(nil), wall.Tiles...)
	for index := 0; index < constant.WallSize; index++ {
		if wall.Empty() {
			t.Fatalf("wall empty before drawing %d tiles", index)
		}
		tile, ok := wall.Draw()
		if !ok {
			t.Fatalf("draw %d failed", index)
		}
		if !tile.Equal(expected[index]) {
			t.Fatalf("draw %d = %+v, want %+v", index, tile, expected[index])
		}
		if got := wall.Remaining(); got != constant.WallSize-index-1 {
			t.Fatalf("remaining after draw %d = %d", index, got)
		}
	}
	if !wall.Empty() {
		t.Fatal("wall should be empty after draining")
	}
	if _, ok := wall.Draw(); ok {
		t.Fatal("draw on empty wall should fail")
	}
}

func TestEmptyNilWall(t *testing.T) {
	var wall *entity.Wall
	if !wall.Empty() {
		t.Fatal("nil wall should be empty")
	}
	if wall.Remaining() != 0 {
		t.Fatal("nil wall remaining should be zero")
	}
	if _, ok := wall.Draw(); ok {
		t.Fatal("nil wall draw should fail")
	}
	if _, ok := wall.DrawBatch(1); ok {
		t.Fatal("nil wall batch draw should fail")
	}
	if _, ok := wall.DrawReplacement(); ok {
		t.Fatal("nil wall replacement draw should fail")
	}
}

func TestWallDrawBatchAndReplacementShareRemainingTiles(t *testing.T) {
	const tileCount = 8
	wall := &entity.Wall{Tiles: make([]entity.Tile, tileCount)}
	for index := range wall.Tiles {
		wall.Tiles[index] = entity.Tile{Suit: constant.SuitWan, Rank: constant.Rank(index + 1)}
	}
	want := append([]entity.Tile(nil), wall.Tiles...)

	batch, ok := wall.DrawBatch(4)
	if !ok || !sameTileOrder(batch, want[:4]) {
		t.Fatalf("batch = %v, %v, want first four tiles", batch, ok)
	}
	batch[0] = entity.Tile{}
	if !sameTileOrder(wall.Tiles, want) {
		t.Fatal("batch aliases wall order")
	}
	if _, ok := wall.DrawBatch(5); ok || wall.Remaining() != 4 {
		t.Fatal("failed batch draw consumed tiles")
	}

	back, ok := wall.DrawReplacement()
	if !ok || !back.Equal(want[7]) || wall.Remaining() != 3 {
		t.Fatalf("replacement = %v, remaining = %d", back, wall.Remaining())
	}
	front, ok := wall.Draw()
	if !ok || !front.Equal(want[4]) || wall.Remaining() != 2 {
		t.Fatalf("front = %v, remaining = %d", front, wall.Remaining())
	}
	back, ok = wall.DrawReplacement()
	if !ok || !back.Equal(want[6]) || wall.Remaining() != 1 {
		t.Fatalf("replacement = %v, remaining = %d", back, wall.Remaining())
	}
	if _, ok := wall.DrawBatch(2); ok || wall.Remaining() != 1 {
		t.Fatal("failed batch drew from an already consumed tail")
	}
	front, ok = wall.Draw()
	if !ok || !front.Equal(want[5]) || !wall.Empty() {
		t.Fatalf("last front tile = %v, remaining = %d", front, wall.Remaining())
	}
	if _, ok := wall.DrawReplacement(); ok {
		t.Fatal("replacement redrew the already consumed last tile")
	}
	if _, ok := wall.Draw(); ok {
		t.Fatal("front should also be exhausted")
	}
}

func TestWallCutPreservesCircularOrder(t *testing.T) {
	wall := entity.NewWall()
	wall.ShuffleWith(2024)
	original := append([]entity.Tile(nil), wall.Tiles...)
	const cut = 84
	if !wall.Cut(cut) || wall.Remaining() != len(original) {
		t.Fatalf("cut failed or changed remaining count to %d", wall.Remaining())
	}
	if !sameTileOrder(wall.Tiles[:len(original)-cut], original[cut:]) || !sameTileOrder(wall.Tiles[len(original)-cut:], original[:cut]) {
		t.Fatal("cut changed the circular tile order")
	}
	if tile, ok := wall.Draw(); !ok || !tile.Equal(original[cut]) {
		t.Fatalf("first tile after cut = %v, want %v", tile, original[cut])
	}
	if wall.Cut(0) {
		t.Fatal("cut after a draw should fail")
	}
	if tile, ok := wall.DrawReplacement(); !ok || !tile.Equal(original[cut-1]) {
		t.Fatalf("first replacement after cut = %v, want %v", tile, original[cut-1])
	}
}

func TestSortTilesAndCountSuit(t *testing.T) {
	tiles := []entity.Tile{
		{Suit: constant.SuitTong, Rank: 2},
		{Suit: constant.SuitWan, Rank: 9},
		{Suit: constant.SuitWan, Rank: 1},
		{Suit: constant.SuitTiao, Rank: 5},
		{Suit: constant.SuitWan, Rank: 1},
	}
	entity.SortTiles(tiles)
	want := []entity.Tile{
		{Suit: constant.SuitWan, Rank: 1},
		{Suit: constant.SuitWan, Rank: 1},
		{Suit: constant.SuitWan, Rank: 9},
		{Suit: constant.SuitTiao, Rank: 5},
		{Suit: constant.SuitTong, Rank: 2},
	}
	for index := range want {
		if !tiles[index].Equal(want[index]) {
			t.Fatalf("sorted tile %d = %+v, want %+v", index, tiles[index], want[index])
		}
	}
	if got := entity.CountSuit(tiles, constant.SuitWan); got != 3 {
		t.Fatalf("wan count = %d, want 3", got)
	}
	if got := entity.CountSuit(tiles, constant.SuitTong); got != 1 {
		t.Fatalf("tong count = %d, want 1", got)
	}
}

func sameTileOrder(left, right []entity.Tile) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if !left[index].Equal(right[index]) {
			return false
		}
	}
	return true
}

func sameTileMultiset(left, right []entity.Tile) bool {
	if len(left) != len(right) {
		return false
	}
	counts := make(map[entity.Tile]int, len(left))
	for _, tile := range left {
		counts[tile]++
	}
	for _, tile := range right {
		counts[tile]--
	}
	for _, count := range counts {
		if count != 0 {
			return false
		}
	}
	return true
}
