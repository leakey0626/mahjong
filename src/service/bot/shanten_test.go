package bot

import (
	"math/rand"
	"testing"

	"mahjong/src/constant"
)

func TestStandardShantenMatchesRecursive(t *testing.T) {
	// Includes all combinations of three adjacent ranks, exercising competing
	// pairs, triplets, sequences and adjacent or gapped partial groups.
	for first := 0; first <= constant.CopiesPerTile; first++ {
		for second := 0; second <= constant.CopiesPerTile; second++ {
			for third := 0; third <= constant.CopiesPerTile; third++ {
				counts := [tileKindCount]int{6: first, 7: second, 8: third, 9: 1, 10: 1, 18: 2}
				for melds := 0; melds <= meldLimit; melds++ {
					checkStandardShanten(t, counts, melds)
				}
			}
		}
	}

	rng := rand.New(rand.NewSource(28793))
	for melds := 0; melds <= meldLimit; melds++ {
		for hand := 0; hand < 500; hand++ {
			tileKinds := suitRankCount * (1 + hand%3)
			tiles := constant.HandSize - 3*melds + hand%2
			checkStandardShanten(t, randomShantenCounts(rng, tileKinds, tiles), melds)
		}
	}
}

func checkStandardShanten(t *testing.T, counts [tileKindCount]int, melds int) {
	t.Helper()
	if got, want := standardShanten(counts, melds), standardShantenRecursive(counts, melds); got != want {
		t.Fatalf("counts %v with %d melds: got %d, want %d", counts, melds, got, want)
	}
}

func BenchmarkStandardShanten(b *testing.B) {
	rng := rand.New(rand.NewSource(28793))
	hands := make([][tileKindCount]int, 256)
	for index := range hands {
		hands[index] = randomShantenCounts(rng, suitRankCount*(2+index%2), constant.HandSize+index%2)
		standardShanten(hands[index], 0)
	}
	b.Run("suit_profiles", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			standardShanten(hands[i%len(hands)], 0)
		}
	})
	b.Run("recursive", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			standardShantenRecursive(hands[i%len(hands)], 0)
		}
	})
}

func randomShantenCounts(rng *rand.Rand, kinds, tiles int) [tileKindCount]int {
	var counts [tileKindCount]int
	for dealt := 0; dealt < tiles; {
		kind := rng.Intn(kinds)
		if counts[kind] < constant.CopiesPerTile {
			counts[kind]++
			dealt++
		}
	}
	return counts
}
