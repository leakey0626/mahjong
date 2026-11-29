package bot

import (
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

func scarcePatternObservation(tiles []entity.Tile, unseen entity.Tile) Observation {
	observation := Observation{OwnTiles: tiles}
	held := countKinds(tiles)
	for kind, copies := range held {
		current := kindTile(kind)
		if current.Equal(unseen) {
			copies++
		}
		for ; copies < constant.CopiesPerTile; copies++ {
			observation.Discards[1] = append(observation.Discards[1], current)
		}
	}
	return observation
}

func TestPatternRoutesRequireReachableCopies(t *testing.T) {
	flush := tilesOf(constant.SuitWan, 1, 2, 5, 5)
	triplets := tilesOf(constant.SuitWan, 1, 1, 5, 5)
	for _, test := range []struct {
		name   string
		tiles  []entity.Tile
		unseen entity.Tile
		cost   func(*patternStock) int
	}{
		{name: "flush sequence", tiles: flush, unseen: tile(constant.SuitWan, 3),
			cost: func(stock *patternStock) int { return stock.flushCost(1, constant.SuitWan) }},
		{name: "triplets and pair", tiles: triplets, unseen: tile(constant.SuitWan, 1),
			cost: func(stock *patternStock) int { return stock.tripletCost(1, constant.SuitWan) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			obs := scarcePatternObservation(test.tiles, test.unseen)
			stock := newPatternStock(obs, test.tiles, nil)
			if got := test.cost(&stock); got != patternDrawCost+3 {
				t.Fatalf("cost of the only visible route = %d, want %d", got, patternDrawCost+3)
			}
			obs.Discards[1] = append(obs.Discards[1], test.unseen)
			stock = newPatternStock(obs, test.tiles, nil)
			if got := test.cost(&stock); got != patternBlocked {
				t.Fatalf("cost after the last copy is seen = %d, want blocked", got)
			}
		})
	}
}

func TestPatternSevenPairsCountsFourAsTwoPairs(t *testing.T) {
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 1, 1, 1, 4, 4, 7, 7),
		tilesOf(constant.SuitTiao, 2, 2, 5, 5, 8),
	)
	winning := tile(constant.SuitTiao, 8)
	obs := scarcePatternObservation(hand, winning)
	stock := newPatternStock(obs, hand, nil)
	normal, luxury := stock.pairCosts(0)
	if normal != patternDrawCost+3 || luxury != normal {
		t.Fatalf("seven pairs = %d, luxury = %d", normal, luxury)
	}
	if normal, luxury := stock.pairCosts(constant.SuitWan); normal != patternBlocked || luxury != patternBlocked {
		t.Fatalf("mixed-suit seven pairs was accepted for one suit: %d / %d", normal, luxury)
	}
}
