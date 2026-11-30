package bot

import "testing"

func TestArenaPairChoose(t *testing.T) {
	cases := []struct {
		copies, needed, want int
	}{
		{0, 0, 1},
		{1, 0, 1},
		{1, 1, 1},
		{2, 1, 2},
		{2, 2, 1},
		{3, 2, 3},
		{4, 2, 6},
		{4, 4, 1},
		{2, 3, 0},
	}
	for _, test := range cases {
		if got := arenaPairChoose(test.copies, test.needed); got != test.want {
			t.Fatalf("choose(%d,%d) = %d, want %d", test.copies, test.needed, got, test.want)
		}
	}
}

func TestArenaMergePairRoute(t *testing.T) {
	target := arenaPairRoute{draws: 5, improvingTiles: 1, drawCombinations: 1}
	arenaMergePairRoute(&target, arenaPairRoute{draws: 2, improvingTiles: 2, drawCombinations: 3}, 1, 4, 2)
	if target.draws != 3 || target.improvingTiles != 6 || target.drawCombinations != 6 {
		t.Fatalf("better route was not adopted: %+v", target)
	}
	arenaMergePairRoute(&target, arenaPairRoute{draws: 4, improvingTiles: 8, drawCombinations: 9}, 0, 0, 1)
	if target.draws != 3 {
		t.Fatalf("worse route displaced better route: %+v", target)
	}
	arenaMergePairRoute(&target, arenaPairRoute{draws: 2, improvingTiles: 8, drawCombinations: 2}, 1, 0, 5)
	if target.draws != 3 || target.improvingTiles != 14 || target.drawCombinations != 10 {
		t.Fatalf("equal route did not merge: %+v", target)
	}
	arenaMergePairRoute(&target, arenaPairRoute{draws: arenaUnreachable - 1, improvingTiles: 16, drawCombinations: 1}, 1, 0, 1)
	if target.improvingTiles != 14 {
		t.Fatalf("unreachable route was merged: %+v", target)
	}
}

func TestArenaLivePairRoutes(t *testing.T) {
	hand := arenaCountsOf(0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6)
	live := arenaCounts{}
	for tile := 0; tile < 27; tile++ {
		live[tile] = 4 - hand[tile]
	}
	routes := arenaLivePairRoutes(hand, live, 2)
	if routes.seven.draws != 1 {
		t.Fatalf("seven pairs route draws = %d, want 1", routes.seven.draws)
	}
	if routes.seven.improvingTiles != uint32(1)<<6 {
		t.Fatalf("seven pairs improving tiles = %b, want only the single", routes.seven.improvingTiles)
	}
	if routes.dragon.draws != 2 {
		t.Fatalf("dragon route without a quad draws = %d, want 2", routes.dragon.draws)
	}

	withVoid := hand
	withVoid[20] = 1
	routes = arenaLivePairRoutes(withVoid, live, 2)
	if routes.seven.improvingTiles&(uint32(1)<<20) != 0 {
		t.Fatal("void suit tile entered the improving set")
	}

	quad := arenaCountsOf(0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5)
	live = arenaCounts{}
	for tile := 0; tile < 27; tile++ {
		live[tile] = 4 - quad[tile]
	}
	routes = arenaLivePairRoutes(quad, live, 2)
	if routes.dragon.draws != 1 || routes.seven.draws != 1 {
		t.Fatalf("routes with a quad = %+v, want one draw each", routes)
	}
}

func TestArenaPairsPotential(t *testing.T) {
	hand := arenaCountsOf(0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6)
	available := arenaCounts{}
	for tile := 0; tile < 27; tile++ {
		available[tile] = 4 - hand[tile]
	}
	if got := arenaPairsPotential(hand, available, 2, 1, 20, 1); !(got > 0) {
		t.Fatalf("six-pair potential = %v, want positive", got)
	}
	cases := []struct {
		name                                string
		hand, available                     arenaCounts
		voidSuit, distance, wall, opponents int
	}{
		{"distance zero", hand, available, 2, 0, 20, 1},
		{"short wall", hand, available, 2, 1, 3, 1},
		{"unknown void", hand, available, -1, 1, 20, 1},
		{"no pairs", arenaCountsOf(0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12), available, 2, 2, 20, 1},
	}
	for _, test := range cases {
		if got := arenaPairsPotential(test.hand, test.available, test.voidSuit, test.distance, test.wall, test.opponents); got != 0 {
			t.Fatalf("%s potential = %v, want zero", test.name, got)
		}
	}
}

func TestArenaPairPotentialBounds(t *testing.T) {
	live := arenaCountsOf(0, 0)
	if got := arenaPairPotential(arenaPairRoute{draws: 0, drawCombinations: 1}, live, 1, 10, 1); got != 0 {
		t.Fatalf("zero-draw potential = %v, want zero", got)
	}
	if got := arenaPairPotential(arenaPairRoute{draws: 5, drawCombinations: 1}, live, 5, 10, 1); got != 0 {
		t.Fatalf("five-draw potential = %v, want zero", got)
	}
	distant := arenaPairRoute{draws: 4, improvingTiles: 1, drawCombinations: 1}
	if got := arenaPairPotential(distant, live, 0, 10, 1); got != 0 {
		t.Fatalf("out-of-range gap potential = %v, want zero", got)
	}
	if got := arenaPairPotential(arenaPairRoute{draws: 1, improvingTiles: 1, drawCombinations: 1}, live, 1, 10, 1); !(got > 0) {
		t.Fatalf("one-draw potential = %v, want positive", got)
	}
}
