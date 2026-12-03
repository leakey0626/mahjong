package bot

import "testing"

func TestArenaBaseFan(t *testing.T) {
	cases := []struct {
		name                             string
		concealed, meldTiles             arenaCounts
		openMelds, exposedMelds, wantFan int
	}{
		{
			name:      "pure all triplets simple",
			concealed: arenaCountsOf(1, 1, 1, 2, 2, 2, 3, 3, 3, 4, 4),
			wantFan:   6,
		},
		{
			name:      "pure all triplets with open kong",
			concealed: arenaCountsOf(1, 1, 1, 2, 2, 2, 3, 3, 3, 4, 4),
			meldTiles: arenaCountsOf(5, 5, 5, 5),
			openMelds: 1,
			wantFan:   6,
		},
		{
			name:         "golden hook",
			concealed:    arenaCountsOf(4, 4),
			meldTiles:    arenaCountsOf(0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3),
			openMelds:    4,
			exposedMelds: 4,
			wantFan:      9,
		},
		{
			name:      "mixed seven pairs",
			concealed: arenaCountsOf(0, 0, 1, 1, 9, 9, 10, 10, 18, 18, 19, 19, 2, 2),
			wantFan:   4,
		},
		{
			name:      "mixed seven pairs with root",
			concealed: arenaCountsOf(0, 0, 1, 1, 2, 2, 12, 12, 13, 13, 15, 15, 15, 15),
			wantFan:   5,
		},
		{
			name:      "pure seven pairs",
			concealed: arenaCountsOf(0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6),
			wantFan:   6,
		},
		{
			name:      "pure seven pairs with root",
			concealed: arenaCountsOf(0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5),
			wantFan:   7,
		},
		{
			name:      "pure seven pairs with two roots",
			concealed: arenaCountsOf(0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 6, 6, 6, 6),
			wantFan:   7,
		},
	}
	for _, test := range cases {
		if got := arenaBaseFan(test.concealed, test.meldTiles, test.openMelds, test.exposedMelds); got != test.wantFan {
			t.Fatalf("%s fan = %d, want %d", test.name, got, test.wantFan)
		}
	}
}

func TestArenaEstimatedMultiplier(t *testing.T) {
	cases := []struct {
		fan  int
		want float64
	}{
		{-5, 1},
		{0, 1},
		{1, 1},
		{2, 2},
		{3, 4},
		{10, 512},
		{62, float64(uint64(1) << 61)},
		{63, float64(uint64(1) << 61)},
		{100, float64(uint64(1) << 61)},
	}
	for _, test := range cases {
		if got := arenaEstimatedMultiplier(test.fan); got != test.want {
			t.Fatalf("multiplier(%d) = %v, want %v", test.fan, got, test.want)
		}
	}
}
