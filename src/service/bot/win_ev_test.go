package bot

import "testing"

func winEVChoice() arenaWinChoice {
	return arenaWinChoice{
		wall:                24,
		activeOpponents:     2,
		offer:               1,
		readyThreat:         0.3,
		discardRisk:         0,
		aggressiveness:      0.88,
		unseenTiles:         30,
		opponentsBeforeDraw: 1,
		settlementPayout:    2,
	}
}

func winEVWaits() []arenaWinWait {
	return []arenaWinWait{
		{copies: 2, ronMultiplier: 2, releaseWeight: 1},
		{copies: 2, ronMultiplier: 1, releaseWeight: 1.1},
	}
}

func TestTakeOfferedRonForcedTake(t *testing.T) {
	waits := winEVWaits()
	cases := []struct {
		name   string
		choice arenaWinChoice
		waits  []arenaWinWait
	}{
		{"zero aggressiveness", func() arenaWinChoice { c := winEVChoice(); c.aggressiveness = 0; return c }(), waits},
		{"zero offer", func() arenaWinChoice { c := winEVChoice(); c.offer = 0; return c }(), waits},
		{"offer above four", func() arenaWinChoice { c := winEVChoice(); c.offer = 4.5; return c }(), waits},
		{"wall below twelve", func() arenaWinChoice { c := winEVChoice(); c.wall = 11; return c }(), waits},
		{"single active opponent", func() arenaWinChoice { c := winEVChoice(); c.activeOpponents = 1; return c }(), waits},
		{"four active opponents", func() arenaWinChoice { c := winEVChoice(); c.activeOpponents = 4; return c }(), waits},
		{"no waits", winEVChoice(), nil},
		{"too few copies", winEVChoice(), []arenaWinWait{{copies: 1, ronMultiplier: 2, releaseWeight: 1}}},
	}
	for _, test := range cases {
		if !takeOfferedRon(test.choice, test.waits) {
			t.Fatalf("%s should force taking the ron", test.name)
		}
	}
}

func TestTakeOfferedRonMonotone(t *testing.T) {
	waits := winEVWaits()
	previous := false
	for offer := 1.0; offer <= 4; offer++ {
		choice := winEVChoice()
		choice.offer = offer
		taken := takeOfferedRon(choice, waits)
		if previous && !taken {
			t.Fatalf("taking at lower offer should take at offer %v", offer)
		}
		previous = taken
	}

	low := winEVChoice()
	low.aggressiveness = 0.2
	high := winEVChoice()
	high.aggressiveness = 1.2
	if takeOfferedRon(high, waits) && !takeOfferedRon(low, waits) {
		t.Fatal("lower aggressiveness must take at least as often")
	}
}

func TestTakeOfferedRonUsesWaitsAndThreat(t *testing.T) {
	choice := winEVChoice()
	weak := []arenaWinWait{{copies: 1, ronMultiplier: 1, releaseWeight: 1}}
	if !takeOfferedRon(choice, weak) {
		t.Fatal("fewer than two copies must force taking")
	}
	wide := []arenaWinWait{
		{copies: 4, ronMultiplier: 4, releaseWeight: 1.5},
		{copies: 4, ronMultiplier: 3, releaseWeight: 1.5},
	}
	calm := choice
	calm.readyThreat = 0
	calm.settlementPayout = 8
	risky := calm
	risky.readyThreat = 0.9
	risky.discardRisk = 0.27
	takenCalm := takeOfferedRon(calm, wide)
	takenRisky := takeOfferedRon(risky, wide)
	if takenCalm && !takenRisky {
		t.Fatal("higher threat must take at least as often")
	}
}
