package discardroutepreservation

import (
	"context"
	"math"
	"testing"
)

func TestReceivedTileStockIsStableAndConservesMass(t *testing.T) {
	var stock arenaCounts
	for tile := range stock {
		stock[tile] = 4
	}
	for _, tile := range [3]int{0, 4, 8} {
		stock[tile]--
	}
	stock[7] = 0
	received := [3]int{0, 4, 8}
	first, ok := estimateReceivedTileStock(context.Background(), stock, received, 10)
	if !ok {
		t.Fatal("expected a valid estimate")
	}
	reordered, ok := estimateReceivedTileStock(context.Background(), stock, [3]int{8, 0, 4}, 10)
	if !ok || first != reordered {
		t.Fatal("estimate must be deterministic and independent of received tile order")
	}
	var want, got, suitBefore, suitAfter float64
	for tile, mass := range first {
		if mass < 0 || math.IsNaN(mass) || (stock[tile] == 0 && mass != 0) {
			t.Fatalf("tile %d has invalid mass %g for %d copies", tile, mass, stock[tile])
		}
		want += float64(stock[tile])
		got += mass
		if tile < arenaRankCount {
			suitBefore += float64(stock[tile])
			suitAfter += mass
		}
	}
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("drawable mass changed from %g to %g", want, got)
	}
	if suitAfter <= suitBefore {
		t.Fatalf("the sender appears depleted in the sent suit, expected more than %g equivalent copies, got %g", suitBefore, suitAfter)
	}
}

func TestReceivedTripleProbabilityCountsRepeatedRanksOnce(t *testing.T) {
	hand := [arenaRankCount]int{3}
	given := [arenaRankCount]int{3}
	if got := receivedTripleProbability(&hand, &given, 3); got != 1 {
		t.Fatalf("only one order exists for a same-rank triple, got probability %g", got)
	}
	if hand[0] != 3 || given[0] != 3 {
		t.Fatal("probability calculation must restore hand and triple")
	}
}

func TestReceivedTileStockRejectsInvalidInput(t *testing.T) {
	var stock arenaCounts
	for tile := range stock {
		stock[tile] = 4
	}
	if _, ok := estimateReceivedTileStock(context.Background(), stock, [3]int{0, 3, 9}, 10); ok {
		t.Fatal("mixed-suit triple cannot be received")
	}
	if _, ok := estimateReceivedTileStock(context.Background(), stock, [3]int{0, 3, 8}, 10); ok {
		t.Fatal("the given copies cannot still be in unknown stock")
	}
	stock[0], stock[3], stock[8] = 3, 3, 3
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := estimateReceivedTileStock(ctx, stock, [3]int{0, 3, 8}, 10); ok {
		t.Fatal("canceled estimate must leave caller's fallback in effect")
	}
}
