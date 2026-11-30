package bot

import "testing"

func TestArenaTripletPoolAdd(t *testing.T) {
	var pool arenaTripletPool
	pool.add(0, 0, 4)
	pool.add(1, 1, 2)
	pool.add(2, 2, 1)
	pool.add(3, 2, 0)
	pool.add(4, 4, 0)
	if pool.triplets[3] != 1<<0 || pool.pairs[2][3] != 1<<0 {
		t.Fatalf("zero held tile grouped wrong: %+v", pool)
	}
	if pool.triplets[2] != 1<<1 || pool.pairs[1][2] != 1<<1 {
		t.Fatalf("one held tile grouped wrong: %+v", pool)
	}
	if pool.triplets[1] != 1<<2 || pool.pairs[0][1] != 1<<2 {
		t.Fatalf("pair tile grouped wrong: %+v", pool)
	}
	if pool.triplets[0] != 1<<4 || pool.pairs[0][4]&(1<<3) == 0 || pool.pairs[0][0] != 1<<4 {
		t.Fatalf("complete tile grouped wrong: %+v", pool)
	}
	if pool.triplets[0]&(1<<3) != 0 {
		t.Fatalf("unreachable triplet was recorded: %+v", pool)
	}
}

func TestArenaMergeTripletRoute(t *testing.T) {
	best := arenaTripletRoute{draws: 2, improvingTiles: 1, pongTiles: 2}
	arenaMergeTripletRoute(&best, arenaTripletRoute{draws: 1, improvingTiles: 4, pongTiles: 8})
	if best.draws != 1 || best.improvingTiles != 4 || best.pongTiles != 8 {
		t.Fatalf("better route not adopted: %+v", best)
	}
	arenaMergeTripletRoute(&best, arenaTripletRoute{draws: 1, improvingTiles: 16, pongTiles: 32})
	if best.improvingTiles != 20 || best.pongTiles != 40 {
		t.Fatalf("equal route did not merge: %+v", best)
	}
	arenaMergeTripletRoute(&best, arenaTripletRoute{draws: 3, improvingTiles: 64, pongTiles: 128})
	if best.improvingTiles != 20 || best.pongTiles != 40 {
		t.Fatalf("worse route displaced best: %+v", best)
	}
}

func TestArenaBestTripletRoute(t *testing.T) {
	var pool arenaTripletPool
	for tile := 0; tile < 5; tile++ {
		pool.add(tile, 2, 2)
	}
	route := arenaBestTripletRoute(&pool, 4)
	if route.draws != 4 {
		t.Fatalf("best route draws = %d, want 4", route.draws)
	}
	if route.pongTiles != 0b11111 || route.improvingTiles != 0b11111 {
		t.Fatalf("best route masks = %b/%b, want 11111", route.improvingTiles, route.pongTiles)
	}

	var short arenaTripletPool
	for tile := 0; tile < 3; tile++ {
		short.add(tile, 2, 2)
	}
	if got := arenaBestTripletRoute(&short, 4); got.draws != arenaUnreachable {
		t.Fatalf("short pool route draws = %d, want unreachable", got.draws)
	}
}

func TestArenaTripletCopies(t *testing.T) {
	live := arenaCounts{1: 9, 2: 3}
	if got := arenaTripletCopies(0b110, live); got != 7 {
		t.Fatalf("copies = %d, want 7", got)
	}
	if got := arenaTripletCopies(0, live); got != 0 {
		t.Fatalf("empty copies = %d, want 0", got)
	}
}

func TestArenaTripletPotential(t *testing.T) {
	live := arenaCountsOf(0, 0)
	if got := arenaTripletPotential(arenaTripletRoute{draws: 0}, live, 3, 10, 0.75); got != 0.75 {
		t.Fatalf("complete route potential = %v, want 0.75", got)
	}
	if got := arenaTripletPotential(arenaTripletRoute{draws: 6}, live, 6, 10, 1); got != 0 {
		t.Fatalf("long route potential = %v, want 0", got)
	}
	if got := arenaTripletPotential(arenaTripletRoute{draws: 4}, live, 0, 10, 1); got != 0 {
		t.Fatalf("gap potential = %v, want 0", got)
	}
	if got := arenaTripletPotential(arenaTripletRoute{draws: 1, improvingTiles: 1, pongTiles: 1}, live, 1, 10, 1); !(got > 0) {
		t.Fatalf("one-draw potential = %v, want positive", got)
	}
}

func TestArenaLiveTripletRoutes(t *testing.T) {
	hand := arenaCountsOf(0, 0, 1, 1, 2, 2, 3, 3, 4, 4)
	live := arenaCountsOf(0, 0, 1, 1, 2, 2, 3, 3, 4, 4)
	routes := arenaLiveTripletRoutes(hand, live, 0, -1, 0)
	if routes.all.draws != 4 || routes.pure.draws != 4 {
		t.Fatalf("pure ready routes = %+v, want 4/4", routes)
	}
	if routes.all.pongTiles != 0b11111 {
		t.Fatalf("pong tiles = %b, want 11111", routes.all.pongTiles)
	}

	mixedMelds := arenaLiveTripletRoutes(hand, live, 1, -1, 0b011)
	if mixedMelds.all.draws != 3 {
		t.Fatalf("mixed meld route draws = %d, want 3", mixedMelds.all.draws)
	}
	if mixedMelds.pure.draws != arenaUnreachable {
		t.Fatalf("pure route with mixed melds draws = %d, want unreachable", mixedMelds.pure.draws)
	}

	voidMeld := arenaLiveTripletRoutes(hand, live, 1, 2, 0b100)
	if voidMeld.all.draws != arenaUnreachable || voidMeld.pure.draws != arenaUnreachable {
		t.Fatalf("void meld routes = %+v, want unreachable", voidMeld)
	}

	tooManyMelds := arenaLiveTripletRoutes(hand, live, 5, -1, 0)
	if tooManyMelds.all.draws != arenaUnreachable || tooManyMelds.pure.draws != arenaUnreachable {
		t.Fatalf("five meld routes = %+v, want unreachable", tooManyMelds)
	}

	voidHand := arenaCountsOf(18, 18, 19, 19, 20, 20)
	if got := arenaLiveTripletRoutes(voidHand, voidHand, 0, 2, 0); got.all.draws != arenaUnreachable || got.pure.draws != arenaUnreachable {
		t.Fatalf("all-void routes = %+v, want unreachable", got)
	}

	withVoidPair := arenaLiveTripletRoutes(arenaCountsOf(0, 0, 1, 1, 2, 2, 18, 18), live, 1, 2, 0)
	if withVoidPair.all.pongTiles&(uint32(1)<<18) != 0 {
		t.Fatal("void suit tile entered pong tiles")
	}

	pureMeld := arenaLiveTripletRoutes(hand, live, 1, -1, 0b001)
	if pureMeld.all.draws != 3 || pureMeld.pure.draws != 3 {
		t.Fatalf("pure meld routes = %+v, want 3/3", pureMeld)
	}
}

func TestArenaTripletsPotential(t *testing.T) {
	hand := arenaCountsOf(0, 0, 1, 1, 2, 2, 3, 3, 4, 4)
	live := arenaCountsOf(0, 0, 1, 1, 2, 2, 3, 3, 4, 4)
	if got := arenaTripletsPotential(hand, live, 0, -1, 0, 3, 0, 1); got != 0 {
		t.Fatalf("potential at empty wall = %v, want 0", got)
	}
	if got := arenaTripletsPotential(hand, live, 0, -1, 0, 3, 20, 1); !(got > 0) {
		t.Fatalf("potential = %v, want positive", got)
	}
	routes := arenaLiveTripletRoutes(hand, live, 0, -1, 0)
	pair := arenaTripletPotentials(routes, live, 3, 20, 1)
	if pair.all <= 0 || !(pair.pure > pair.all) {
		t.Fatalf("potential pair = %+v", pair)
	}
	if got := arenaTripletsPotentialRoutes(routes, live, 3, 20, 1); got != pair.pure {
		t.Fatalf("best route potential = %v, want %v", got, pair.pure)
	}
}
