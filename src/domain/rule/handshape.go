package rule

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

const tileKindCount = 27

func kindIndex(tile entity.Tile) int {
	return (int(tile.Suit)-1)*9 + int(tile.Rank) - 1
}

func tileOfKind(index int) entity.Tile {
	suit := constant.Suit(index/9 + 1)
	rank := constant.Rank(index%9 + 1)
	return entity.Tile{Suit: suit, Rank: rank}
}

func countKinds(tiles []entity.Tile) [tileKindCount]int {
	var counts [tileKindCount]int
	for _, tile := range tiles {
		if tile.Valid() {
			counts[kindIndex(tile)]++
		}
	}
	return counts
}

type shapeInfo struct {
	standard    bool
	allTriplets bool
	sevenPairs  bool
	sevenRoots  int
}

func analyzeShape(concealed []entity.Tile) shapeInfo {
	counts := countKinds(concealed)
	info := shapeInfo{}
	info.standard = canStandard(&counts)
	if info.standard {
		info.allTriplets = isAllTriplets(&counts)
	}
	info.sevenPairs, info.sevenRoots = isSevenPairs(&counts, len(concealed))
	return info
}

func canStandard(counts *[tileKindCount]int) bool {
	for kind := 0; kind < tileKindCount; kind++ {
		if counts[kind] < 2 {
			continue
		}
		counts[kind] -= 2
		ok := canSplitSets(counts)
		counts[kind] += 2
		if ok {
			return true
		}
	}
	return false
}

func canSplitSets(counts *[tileKindCount]int) bool {
	kind := -1
	for index := 0; index < tileKindCount; index++ {
		if counts[index] > 0 {
			kind = index
			break
		}
	}
	if kind < 0 {
		return true
	}
	if counts[kind] >= 3 {
		counts[kind] -= 3
		ok := canSplitSets(counts)
		counts[kind] += 3
		if ok {
			return true
		}
	}
	rank := kind % 9
	if rank <= 6 && counts[kind+1] > 0 && counts[kind+2] > 0 {
		counts[kind]--
		counts[kind+1]--
		counts[kind+2]--
		ok := canSplitSets(counts)
		counts[kind]++
		counts[kind+1]++
		counts[kind+2]++
		if ok {
			return true
		}
	}
	return false
}

func isAllTriplets(counts *[tileKindCount]int) bool {
	pairKind := -1
	for kind := 0; kind < tileKindCount; kind++ {
		remainder := counts[kind] % 3
		if remainder == 0 {
			continue
		}
		if remainder != 2 || pairKind >= 0 {
			return false
		}
		pairKind = kind
	}
	if pairKind < 0 {
		return false
	}
	return true
}

func isSevenPairs(counts *[tileKindCount]int, tileCount int) (bool, int) {
	if tileCount != 14 {
		return false, 0
	}
	roots := 0
	for kind := 0; kind < tileKindCount; kind++ {
		if counts[kind]%2 != 0 {
			return false, 0
		}
		if counts[kind] == 4 {
			roots++
		}
	}
	return true, roots
}

func fullTiles(concealed []entity.Tile, melds []entity.Meld) []entity.Tile {
	tiles := make([]entity.Tile, 0, len(concealed)+len(melds)*4)
	tiles = append(tiles, concealed...)
	tiles = append(tiles, meldTiles(melds)...)
	entity.SortTiles(tiles)
	return tiles
}

func allSameSuit(tiles []entity.Tile) bool {
	if len(tiles) == 0 {
		return false
	}
	suit := tiles[0].Suit
	for _, tile := range tiles {
		if tile.Suit != suit {
			return false
		}
	}
	return true
}

func allSimpleRanks(tiles []entity.Tile) bool {
	for _, tile := range tiles {
		if tile.Rank < 2 || tile.Rank > 8 {
			return false
		}
	}
	return len(tiles) > 0
}

func countRoots(tiles []entity.Tile) int {
	counts := countKinds(tiles)
	roots := 0
	for kind := 0; kind < tileKindCount; kind++ {
		if counts[kind] == constant.CopiesPerTile {
			roots++
		}
	}
	return roots
}
