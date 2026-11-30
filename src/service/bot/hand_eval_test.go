package bot

import (
	"math/rand"
	"testing"
)

func arenaCountsOf(ids ...int) arenaCounts {
	var counts arenaCounts
	for _, id := range ids {
		counts[id]++
	}
	return counts
}

func arenaWinningHand() arenaCounts {
	return arenaCountsOf(
		0, 1, 2, 3, 4, 5, 6, 7, 8,
		9, 10, 11, 12, 13,
		26, 26,
	)
}

func TestArenaLaneMinimum(t *testing.T) {
	pack := func(values ...uint64) uint64 {
		var packed uint64
		for lane, value := range values {
			packed |= value << uint(5*lane)
		}
		return packed
	}
	cases := []struct {
		name          string
		first, second uint64
	}{
		{"first smaller", pack(1, 2, 3, 4, 5, 6, 7, 8, 9, 10), pack(9, 8, 7, 6, 5, 4, 3, 2, 1, 0)},
		{"second smaller", pack(15, 14, 13, 12, 11, 10, 9, 8, 7, 6), pack(0, 1, 2, 3, 4, 5, 6, 7, 8, 9)},
		{"mixed", pack(3, 0, 15, 7, 1, 12, 5, 9, 2, 14), pack(1, 15, 0, 9, 5, 2, 14, 3, 7, 0)},
	}
	for _, test := range cases {
		got := arenaLaneMinimum(test.first, test.second)
		for lane := 0; lane < 10; lane++ {
			first := (test.first >> uint(5*lane)) & 15
			second := (test.second >> uint(5*lane)) & 15
			want := min(first, second)
			if value := (got >> uint(5*lane)) & 15; value != want {
				t.Fatalf("%s lane %d = %d, want %d", test.name, lane, value, want)
			}
		}
	}
}

type suitTarget [9]int

func enumerateSuitTargets(melds, pair int) []suitTarget {
	var targets []suitTarget
	var current suitTarget
	var walk func(start, remaining int)
	walk = func(start, remaining int) {
		if remaining == 0 {
			targets = append(targets, current)
			return
		}
		for next := start; next < 16; next++ {
			if next < 9 {
				if current[next]+3 > 4 {
					continue
				}
				current[next] += 3
				walk(next, remaining-1)
				current[next] -= 3
				continue
			}
			rank := next - 9
			if current[rank] == 4 || current[rank+1] == 4 || current[rank+2] == 4 {
				continue
			}
			current[rank]++
			current[rank+1]++
			current[rank+2]++
			walk(next, remaining-1)
			current[rank]--
			current[rank+1]--
			current[rank+2]--
		}
	}
	walk(0, melds)
	if pair == 0 {
		return targets
	}
	paired := make([]suitTarget, 0, len(targets))
	for _, target := range targets {
		for rank := 0; rank < 9; rank++ {
			if target[rank]+2 > 4 {
				continue
			}
			with := target
			with[rank] += 2
			paired = append(paired, with)
		}
	}
	return paired
}

func referenceSuitDistance(profile [9]int, targets []suitTarget) int {
	best := -1
	for _, target := range targets {
		missing := 0
		for rank := 0; rank < 9; rank++ {
			if gap := target[rank] - profile[rank]; gap > 0 {
				missing += gap
			}
		}
		if best < 0 || missing < best {
			best = missing
		}
	}
	return best
}

func TestArenaSuitTableMatchesEnumeration(t *testing.T) {
	random := rand.New(rand.NewSource(7))
	profiles := [][9]int{
		{},
		{3, 0, 0, 0, 0, 0, 0, 0, 0},
		{1, 1, 1, 1, 1, 1, 1, 1, 1},
		{2, 0, 2, 0, 2, 0, 2, 0, 2},
		{3, 1, 1, 1, 1, 1, 1, 1, 1},
	}
	for sample := 0; sample < 15; sample++ {
		var profile [9]int
		total := random.Intn(15)
		for drawn := 0; drawn < total; drawn++ {
			rank := random.Intn(9)
			if profile[rank] < 4 {
				profile[rank]++
			}
		}
		profiles = append(profiles, profile)
	}
	table := arenaSuitTable()
	for melds := 0; melds <= arenaMeldsPerHand; melds++ {
		for pair := 0; pair <= 1; pair++ {
			targets := enumerateSuitTargets(melds, pair)
			for _, profile := range profiles {
				code := 0
				for rank := 0; rank < 9; rank++ {
					code += profile[rank] * arenaPowersOfFive[rank]
				}
				got := arenaLaneDistance(table[code], melds, pair)
				if want := referenceSuitDistance(profile, targets); got != want {
					t.Fatalf("profile %v melds %d pair %d = %d, want %d", profile, melds, pair, got, want)
				}
			}
		}
	}
}

func TestArenaStandardShanten(t *testing.T) {
	cases := []struct {
		name      string
		counts    arenaCounts
		openMelds int
		voidSuit  int
		want      int
	}{
		{"winning hand", arenaWinningHand(), 0, -1, -1},
		{"tenpai waiting pair", arenaCountsOf(0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 26), 0, -1, 0},
		{"one shanten", arenaCountsOf(0, 1, 2, 3, 4, 5, 6, 7, 8, 12, 12, 18, 26), 0, -1, 1},
		{"winning with open meld", arenaCountsOf(1, 2, 3, 4, 5, 6, 9, 10, 11, 26, 26), 1, -1, -1},
		{"void suit tenpai", arenaCountsOf(0, 9, 10, 11, 12, 13, 14, 15, 16, 17, 22, 26, 26, 26), 0, 0, 0},
	}
	for _, test := range cases {
		if got := arenaStandardShanten(arenaEncode(test.counts), test.openMelds, test.voidSuit); got != test.want {
			t.Fatalf("%s shanten = %d, want %d", test.name, got, test.want)
		}
	}
}

func TestArenaSevenPairsShanten(t *testing.T) {
	cases := []struct {
		pairs, singles, want int
	}{
		{7, 0, -1},
		{6, 1, 0},
		{6, 0, 1},
		{5, 3, 1},
		{0, 0, 13},
	}
	for _, test := range cases {
		if got := arenaSevenPairsShanten(test.pairs, test.singles); got != test.want {
			t.Fatalf("seven pairs shanten(%d,%d) = %d, want %d", test.pairs, test.singles, got, test.want)
		}
	}
}

func TestArenaPureSuitShanten(t *testing.T) {
	pureWin := arenaCountsOf(0, 0, 0, 1, 2, 3, 4, 5, 6, 6, 7, 8, 8, 8)
	if got := arenaPureSuitShanten(pureWin, 0, 0); got != -1 {
		t.Fatalf("pure winning shanten = %d, want -1", got)
	}
	sevenPairs := arenaCountsOf(0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 8, 8)
	if got := arenaPureSuitShanten(sevenPairs, 0, 0); got != -1 {
		t.Fatalf("pure seven pairs shanten = %d, want -1", got)
	}
	openWin := arenaCountsOf(1, 2, 3, 4, 5, 6, 7, 7, 7, 8, 8)
	if got := arenaPureSuitShanten(openWin, 0, 1); got != -1 {
		t.Fatalf("pure winning shanten with open meld = %d, want -1", got)
	}
}

func TestHandStateChangeAndDeclare(t *testing.T) {
	counts := arenaCountsOf(0, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8, 17, 26, 26)
	hand := handState{tiles: counts, codes: arenaEncode(counts)}
	hand.setVoid(-1)
	if hand.pairs != 2 || hand.singles != 10 {
		t.Fatalf("initial pairs/singles = %d/%d, want 2/10", hand.pairs, hand.singles)
	}
	hand.setVoid(0)
	if hand.pairs != 1 || hand.singles != 1 {
		t.Fatalf("void wan pairs/singles = %d/%d, want 1/1", hand.pairs, hand.singles)
	}
	before := hand.codes[0]
	hand.change(3, 1)
	if hand.tiles[3] != 2 || hand.codes[0] != before+arenaCodeDelta(3) {
		t.Fatalf("void change updated counts/codes unexpectedly: %+v", hand)
	}
	hand.change(26, -1)
	if hand.pairs != 0 || hand.singles != 2 {
		t.Fatalf("removing pair member pairs/singles = %d/%d, want 0/2", hand.pairs, hand.singles)
	}

	hand = handState{tiles: arenaCountsOf(0, 0, 0, 1, 1, 1, 2, 2, 2, 2, 26, 26), codes: arenaEncode(arenaCountsOf(0, 0, 0, 1, 1, 1, 2, 2, 2, 2, 26, 26))}
	hand.setVoid(-1)
	hand.declare(0, policyKindPong)
	if hand.tiles[0] != 1 || hand.meldTiles[0] != 3 || hand.melds != 1 || hand.exposed != 1 || hand.meldSuitMask != 1 {
		t.Fatalf("pong declaration bookkeeping is wrong: %+v", hand)
	}
	hand.declare(1, policyKindExposedKong)
	if hand.tiles[1] != 0 || hand.meldTiles[1] != 4 || hand.melds != 2 || hand.exposed != 2 {
		t.Fatalf("exposed kong declaration bookkeeping is wrong: %+v", hand)
	}
	hand.declare(2, policyKindConcealedKong)
	if hand.tiles[2] != 0 || hand.meldTiles[2] != 4 || hand.melds != 3 || hand.exposed != 2 {
		t.Fatalf("concealed kong declaration bookkeeping is wrong: %+v", hand)
	}
	hand.declare(0, policyKindAddedKong)
	if hand.tiles[0] != 0 || hand.meldTiles[0] != 4 || hand.melds != 3 || hand.exposed != 2 {
		t.Fatalf("added kong declaration bookkeeping is wrong: %+v", hand)
	}
}

func TestHandStateDistance(t *testing.T) {
	counts := arenaWinningHand()
	hand := handState{tiles: counts, codes: arenaEncode(counts)}
	hand.setVoid(-1)
	if got := hand.distance(); got != -1 {
		t.Fatalf("winning hand distance = %d, want -1", got)
	}
	sevenPairs := arenaCountsOf(0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 8, 8)
	hand = handState{tiles: sevenPairs, codes: arenaEncode(sevenPairs)}
	hand.setVoid(-1)
	if got := hand.distance(); got != -1 {
		t.Fatalf("seven pairs distance = %d, want -1", got)
	}
}

func TestArenaWarmupBuildsTable(t *testing.T) {
	arenaWarmup()
	arenaWarmup()
	if got := len(arenaSuitTable()); got != arenaSuitStates {
		t.Fatalf("suit table size = %d, want %d", got, arenaSuitStates)
	}
}
