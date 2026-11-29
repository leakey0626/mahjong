package bot

import (
	"context"
	"math/rand"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
)

func endgameTestSession(rules rule.Engine, observation Observation) *decisionSession {
	config := legacyConfig()
	config.Budget.Deterministic = true
	config.EnableEndgameEV = true
	config.WallLowThreshold = 6
	config.Endgame.Mode = "rollout"
	config.Endgame.Rollouts = 2
	config.Endgame.Candidates = 2
	return &decisionSession{
		engine:      NewEngine(rules, config),
		ctx:         context.Background(),
		observation: observation,
	}
}

func endgameState(
	session *decisionSession,
	ourSeat int,
	ourHand []entity.Tile,
	wall []entity.Tile,
	hands [constant.SeatCount][]entity.Tile,
) *pimcState {
	var set [constant.SeatCount][]entity.Tile
	for seat := 0; seat < constant.SeatCount; seat++ {
		set[seat] = hands[seat]
	}
	return newPIMCState(session, set, wall, ourHand)
}

func randomEndgameSeat(rng *rand.Rand, withMeld bool) ([]entity.Tile, []entity.Meld) {
	size := constant.HandSize
	var counts [tileKindCount]int
	var melds []entity.Meld
	if withMeld {
		size -= 3
		kind := rng.Intn(tileKindCount)
		counts[kind] = 3
		melds = []entity.Meld{{
			Kind:     constant.MeldKindPong,
			Tiles:    []entity.Tile{kindTile(kind), kindTile(kind), kindTile(kind)},
			FromSeat: 1,
		}}
	}
	tiles := make([]entity.Tile, 0, size)
	for len(tiles) < size {
		kind := rng.Intn(tileKindCount)
		if counts[kind] >= constant.CopiesPerTile {
			continue
		}
		counts[kind]++
		tiles = append(tiles, kindTile(kind))
	}
	return tiles, melds
}

func listenerTemplate(rng *rand.Rand) ([]entity.Tile, []entity.Meld) {
	switch rng.Intn(5) {
	case 0:
		return concatTiles(
			tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
			tilesOf(constant.SuitTiao, 1, 2, 3, 5),
		), nil
	case 1:
		return concatTiles(
			tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9, 1, 2, 3, 6),
		), nil
	case 2:
		return concatTiles(
			tilesOf(constant.SuitWan, 1, 1, 2, 2, 3, 3),
			tilesOf(constant.SuitTiao, 4, 4, 5, 5, 6, 6),
			tilesOf(constant.SuitTong, 7),
		), nil
	case 3:
		return concatTiles(
			tilesOf(constant.SuitWan, 1, 1, 1, 2, 2, 2, 3, 3, 3),
			tilesOf(constant.SuitTiao, 4, 4, 4),
			tilesOf(constant.SuitTong, 5),
		), nil
	default:
		return concatTiles(
				tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
				tilesOf(constant.SuitTiao, 5),
			), []entity.Meld{{
				Kind:     constant.MeldKindPong,
				Tiles:    tilesOf(constant.SuitTong, 9, 9, 9),
				FromSeat: 2,
			}}
	}
}

func randomEndgameState(rng *rand.Rand, session *decisionSession, ourSeat int) *pimcState {
	state := &pimcState{
		session: session,
		ourSeat: ourSeat,
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		tiles, melds := randomEndgameSeat(rng, rng.Intn(3) == 0)
		if rng.Intn(3) == 0 {
			tiles, melds = listenerTemplate(rng)
		}
		state.hands[seat] = tiles
		state.melds[seat] = melds
		if rng.Intn(3) == 0 {
			state.dingque[seat] = constant.Suit(1 + rng.Intn(3))
			state.hasDingque[seat] = true
		}
		state.won[seat] = rng.Intn(6) == 0
	}
	return state
}

func TestExactCheckValueMatchesLegacyClone(t *testing.T) {
	rules := rule.NewSichuan()
	rng := rand.New(rand.NewSource(20261129))
	nonzero := 0
	for trial := 0; trial < 400; trial++ {
		ourSeat := trial % constant.SeatCount
		observation := Observation{
			HandId: "check-fuzz",
			Seat:   ourSeat,
			Phase:  constant.HandPhasePlaying,
		}
		session := endgameTestSession(rules, observation)
		state := randomEndgameState(rng, session, ourSeat)
		exact := state.exactCheckValue()
		legacy := state.legacyCheckValue()
		if exact != legacy {
			t.Fatalf("trial %d seat %d exact %v legacy %v\nhands=%v\nmelds=%v\ndingque=%v has=%v won=%v",
				trial, ourSeat, exact, legacy,
				state.hands, state.melds, state.dingque, state.hasDingque, state.won)
		}
		if exact != 0 {
			nonzero++
		}
	}
	if nonzero < 100 {
		t.Fatalf("fuzz nonzero settlements = %d, want at least 100", nonzero)
	}
}

func TestEndgameInitialDiscardWinsAreApplied(t *testing.T) {
	rules := rule.NewSichuan()
	opponent := concatTiles(
		tilesOf(constant.SuitTiao, 1, 2, 3),
		tilesOf(constant.SuitTiao, 4, 5, 6),
		tilesOf(constant.SuitTiao, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 2, 3),
		tilesOf(constant.SuitTiao, 9),
	)
	ourHand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3),
		tilesOf(constant.SuitWan, 4, 5, 6),
		tilesOf(constant.SuitWan, 7, 8, 9, 9),
	)
	observation := Observation{HandId: "initial-discard", Seat: 0, Phase: constant.HandPhasePlaying}
	session := endgameTestSession(rules, observation)
	session.sampler = manualSampler(observation, rules, opponent)
	wall := tilesOf(constant.SuitWan, 1, 2, 3)
	state := endgameState(session, 0, ourHand, wall, [constant.SeatCount][]entity.Tile{0: ourHand, 1: opponent})
	state.afterDiscard(0, tile(constant.SuitTiao, 9))
	if !state.won[1] {
		t.Fatalf("opponent did not win on initial discard")
	}
	if state.value >= 0 {
		t.Fatalf("initial discard value = %v, want negative", state.value)
	}
	oneWinner := state.value

	state = endgameState(session, 0, ourHand, wall, [constant.SeatCount][]entity.Tile{0: ourHand, 1: opponent, 2: opponent})
	state.afterDiscard(0, tile(constant.SuitTiao, 9))
	if !state.won[1] || !state.won[2] {
		t.Fatalf("multi winner flags = %v", state.won)
	}
	if state.value >= oneWinner {
		t.Fatalf("two winners value = %v, want below %v", state.value, oneWinner)
	}
}

func TestEndgameOpponentWinsDropActiveSeats(t *testing.T) {
	rules := rule.NewSichuan()
	winner := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3),
		tilesOf(constant.SuitWan, 4, 5, 6),
		tilesOf(constant.SuitWan, 7, 8, 9),
		tilesOf(constant.SuitWan, 1, 2, 3),
		tilesOf(constant.SuitWan, 5),
	)
	garbage := concatTiles(
		tilesOf(constant.SuitWan, 1, 4, 7, 2, 5),
		tilesOf(constant.SuitTiao, 1, 4, 7, 2, 5),
		tilesOf(constant.SuitTong, 1, 4, 7),
	)
	observation := Observation{HandId: "opponent-wins", Seat: 0, Phase: constant.HandPhasePlaying}
	session := endgameTestSession(rules, observation)
	state := endgameState(session, 0, garbage, nil, [constant.SeatCount][]entity.Tile{0: garbage, 1: garbage, 2: winner, 3: garbage})
	state.afterDiscard(1, tile(constant.SuitWan, 5))
	if !state.won[2] {
		t.Fatalf("seat 2 did not win opponent discard")
	}
	if state.value != 0 {
		t.Fatalf("opponent-vs-opponent win changed our value by %v", state.value)
	}
	if state.activeOpponents() != 2 {
		t.Fatalf("active opponents = %d, want 2", state.activeOpponents())
	}
	if state.wonCount() != 1 {
		t.Fatalf("won count = %d, want 1", state.wonCount())
	}
}

func TestEndgameCheckSkipsWinnersAndThreeWins(t *testing.T) {
	rules := rule.NewSichuan()
	listener := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3),
		tilesOf(constant.SuitWan, 4, 5, 6),
		tilesOf(constant.SuitWan, 7, 8, 9),
		tilesOf(constant.SuitWan, 1, 2, 3),
		tilesOf(constant.SuitWan, 6),
	)
	garbage := concatTiles(
		tilesOf(constant.SuitTiao, 1, 4, 7, 2, 5),
		tilesOf(constant.SuitTong, 1, 4, 7, 2, 5),
		tilesOf(constant.SuitWan, 1, 4, 7),
	)
	observation := Observation{HandId: "check-winners", Seat: 0, Phase: constant.HandPhasePlaying}
	session := endgameTestSession(rules, observation)
	state := endgameState(session, 0, listener, nil, [constant.SeatCount][]entity.Tile{0: listener, 1: garbage, 2: garbage, 3: garbage})
	state.won[1] = true
	check := state.exactCheckValue()
	if check <= 0 {
		t.Fatalf("listener check value = %v, want positive", check)
	}
	value, _ := state.runEndgame()
	if value != check {
		t.Fatalf("runEndgame check = %v, want %v", value, check)
	}

	state = endgameState(session, 0, listener, nil, [constant.SeatCount][]entity.Tile{0: listener, 1: garbage, 2: garbage, 3: garbage})
	state.won[1] = true
	state.won[2] = true
	state.won[3] = true
	before := state.value
	if value, _ := state.runEndgame(); value != before {
		t.Fatalf("three wins value = %v, want unchanged %v", value, before)
	}
}

func TestEndgameLastTileStillChecks(t *testing.T) {
	rules := rule.NewSichuan()
	listener := concatTiles(
		tilesOf(constant.SuitWan, 1, 1, 2, 2, 3, 3),
		tilesOf(constant.SuitTiao, 4, 4, 5, 5, 6, 6),
		tilesOf(constant.SuitTong, 7),
	)
	garbage := concatTiles(
		tilesOf(constant.SuitWan, 1, 4, 7, 2, 5),
		tilesOf(constant.SuitTiao, 1, 4, 7, 2, 5),
		tilesOf(constant.SuitTong, 1, 4, 8),
	)
	observation := Observation{HandId: "last-tile-check", Seat: 0, Phase: constant.HandPhasePlaying}
	session := endgameTestSession(rules, observation)
	wall := tilesOf(constant.SuitWan, 9)
	state := endgameState(session, 0, listener, wall, [constant.SeatCount][]entity.Tile{0: listener, 1: garbage, 2: garbage, 3: garbage})
	value, _ := state.runEndgame()
	if len(state.wall) != 0 {
		t.Fatalf("wall left = %d, want 0", len(state.wall))
	}
	if value <= 0 {
		t.Fatalf("last tile check value = %v, want positive", value)
	}
	if check := state.exactCheckValue(); value != check {
		t.Fatalf("last tile value = %v, want check %v", value, check)
	}
}

func TestEndgameRolloutStopsAtOurWin(t *testing.T) {
	rules := rule.NewSichuan()
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3),
		tilesOf(constant.SuitWan, 4, 5, 6),
		tilesOf(constant.SuitWan, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 2, 3),
		tilesOf(constant.SuitTiao, 5),
	)
	garbage := concatTiles(
		tilesOf(constant.SuitWan, 1, 4, 7, 2, 5),
		tilesOf(constant.SuitTiao, 1, 4, 7, 2, 5),
		tilesOf(constant.SuitTong, 1, 4, 7),
	)
	observation := Observation{HandId: "our-win", Seat: 1, Phase: constant.HandPhasePlaying}
	session := endgameTestSession(rules, observation)
	wall := concatTiles(
		tilesOf(constant.SuitTong, 1, 4, 7),
		tilesOf(constant.SuitTiao, 5),
	)
	state := endgameState(session, 1, hand, wall, [constant.SeatCount][]entity.Tile{0: garbage, 1: hand, 2: garbage, 3: garbage})
	value, _ := state.runEndgame()
	if !state.won[1] {
		t.Fatalf("our seat did not win self draw")
	}
	if value <= 0 {
		t.Fatalf("self draw value = %v, want positive", value)
	}
	if state.activeOpponents() != 3 {
		t.Fatalf("active opponents = %d, want 3", state.activeOpponents())
	}
}

func TestEndgameLastTileAddsFan(t *testing.T) {
	rules := rule.NewSichuan()
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3),
		tilesOf(constant.SuitWan, 4, 5, 6),
		tilesOf(constant.SuitWan, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 2, 3),
		tilesOf(constant.SuitTiao, 5),
	)
	observation := Observation{HandId: "last-tile", Seat: 0, Phase: constant.HandPhasePlaying}
	session := endgameTestSession(rules, observation)
	state := endgameState(session, 0, hand, nil, [constant.SeatCount][]entity.Tile{0: hand})
	full := append(append([]entity.Tile{}, hand...), tile(constant.SuitTiao, 5))
	input := value.WinInput{Tile: tile(constant.SuitTiao, 5), SelfDraw: true, FromSeat: -1}
	normal := state.winMultiplier(0, full, input)
	input.LastTile = true
	last := state.winMultiplier(0, full, input)
	if normal <= 0 || last <= normal {
		t.Fatalf("last tile multiplier = %d, normal = %d", last, normal)
	}
}

func TestEndgameActionScoresConcealedKongReplacementWin(t *testing.T) {
	kong := tile(constant.SuitTiao, 9)
	wait := tile(constant.SuitTiao, 1)
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		[]entity.Tile{wait, kong, kong, kong, kong},
	)
	wall := []entity.Tile{tile(constant.SuitTong, 4), wait}
	observation := Observation{Seat: 0, OwnTiles: hand, WallRemaining: len(wall)}
	session := endgameTestSession(rule.NewSichuan(), observation)
	state := newPIMCState(session, [constant.SeatCount][]entity.Tile{}, wall, hand)
	state.precise = true
	got, ok := state.runEndgameAction(Decision{Kind: TaskKindTurn, ClaimKind: constant.ClaimKindConcealedKong, Tile: kong})
	meld := entity.Meld{Kind: constant.MeldKindKongConcealed, Tiles: []entity.Tile{kong, kong, kong, kong}}
	complete := addTile(hand[:10], wait)
	win := evaluateSyntheticWinInput(session.engine.rules, observation, complete, []entity.Meld{meld},
		value.WinInput{Tile: wait, SelfDraw: true, AfterKong: true})
	if win == nil {
		t.Fatal("fixture does not win after replacement")
	}
	want := float64((win.Multiplier + kongConcealedPayment) * 3)
	if !ok || got != want || !state.won[0] || len(state.wall) != 1 {
		t.Fatalf("kong rollout = %v, ok=%v, won=%v, wall=%d, want %v", got, ok, state.won[0], len(state.wall), want)
	}
}

func TestEndgameActionScoresAllRobKongWinners(t *testing.T) {
	kong := tile(constant.SuitTiao, 9)
	ourHand := concatTiles(tilesOf(constant.SuitTong, 1, 2, 3, 4, 5, 6, 7, 8, 9, 9), []entity.Tile{kong})
	waiter := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 1, 7, 8),
	)
	meld := entity.Meld{Kind: constant.MeldKindPong, Tiles: []entity.Tile{kong, kong, kong}}
	wall := tilesOf(constant.SuitTong, 4, 5)
	observation := Observation{Seat: 0, OwnTiles: ourHand, OwnMelds: []entity.Meld{meld}}
	session := endgameTestSession(rule.NewSichuan(), observation)
	sample := [constant.SeatCount][]entity.Tile{1: waiter, 2: waiter}
	state := newPIMCState(session, sample, wall, ourHand)
	state.precise = true
	win := evaluateSyntheticWinInput(session.engine.rules, state.seatObservation(1), waiter, nil,
		value.WinInput{Tile: kong, FromSeat: 0, RobKong: true})
	if win == nil {
		t.Fatal("fixture does not qualify to rob a kong")
	}
	claim, ok := state.declareKong(0, constant.ClaimKindAddedKong, kong)
	if !ok || claim != nil || !state.won[1] || !state.won[2] || state.value != -2*float64(win.Multiplier) ||
		len(state.wall) != len(wall) || state.melds[0][0].Kind != constant.MeldKindPong {
		t.Fatalf("robbed kong produced claim=%+v, value=%.0f, wins=%v, meld=%+v", claim, state.value, state.won, state.melds[0][0])
	}
}

func TestEndgameOpponentKongChargesOurSeatAndUsesReplacement(t *testing.T) {
	kong := tile(constant.SuitTiao, 9)
	wait := tile(constant.SuitTiao, 1)
	ready := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		[]entity.Tile{wait, kong, kong, kong},
	)
	wall := []entity.Tile{kong, tile(constant.SuitTong, 4), wait}
	observation := Observation{Seat: 0, WallRemaining: len(wall)}
	session := endgameTestSession(rule.NewSichuan(), observation)
	state := newPIMCState(session, [constant.SeatCount][]entity.Tile{1: ready}, wall, nil)
	state.precise, state.claims = true, true
	state.takeTurn(1, false)
	meld := entity.Meld{Kind: constant.MeldKindKongConcealed, Tiles: []entity.Tile{kong, kong, kong, kong}}
	win := evaluateSyntheticWinInput(session.engine.rules, state.seatObservation(1), addTile(ready[:10], wait), []entity.Meld{meld},
		value.WinInput{Tile: wait, SelfDraw: true, AfterKong: true})
	if win == nil {
		t.Fatal("fixture does not win after replacement")
	}
	want := -float64(win.Multiplier + kongConcealedPayment)
	if !state.won[1] || len(state.wall) != 1 || state.value != want {
		t.Fatalf("simulated opponent won=%v wall=%d net=%.0f, want true, 1, %.0f", state.won[1], len(state.wall), state.value, want)
	}
}

func endgameChooseFixture(t *testing.T, mode string) (*decisionSession, Observation, []discardOption, discardOption) {
	t.Helper()
	rules := rule.NewSichuan()
	ourHand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitWan, 1, 2, 3, 6),
		tilesOf(constant.SuitTiao, 9),
	)
	seat1 := concatTiles(
		tilesOf(constant.SuitTiao, 1, 2, 3),
		tilesOf(constant.SuitTiao, 4, 5, 6),
		tilesOf(constant.SuitTiao, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 2, 3, 9),
	)
	seat2 := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTong, 1, 2, 3, 2),
	)
	seat3 := concatTiles(
		tilesOf(constant.SuitTiao, 1, 2, 3, 4, 5, 6),
		tilesOf(constant.SuitTong, 4, 5, 6),
		tilesOf(constant.SuitWan, 1, 2, 3, 4),
	)
	observation := Observation{
		HandId:         "endgame-choose",
		Seat:           0,
		Phase:          constant.HandPhasePlaying,
		TurnSeq:        25,
		WallRemaining:  2,
		ActingSeat:     0,
		OwnTiles:       append([]entity.Tile{}, ourHand...),
		OwnDingqueSuit: constant.Suit(-1),
	}
	observation.Discards[1] = tilesOf(constant.SuitWan, 4)
	observation.Discards[2] = tilesOf(constant.SuitTiao, 9)
	observation.Discards[3] = tilesOf(constant.SuitTong, 2, 2)
	config := legacyConfig()
	config.Budget.Deterministic = true
	config.EnableEndgameEV = true
	config.WallLowThreshold = 6
	config.Endgame.Mode = mode
	config.Endgame.Rollouts = 2
	config.Endgame.Candidates = 2
	session := &decisionSession{
		engine:      NewEngine(rules, config),
		ctx:         context.Background(),
		observation: observation,
	}
	session.sampler = manualSampler(observation, rules, seat1, seat2, seat3)
	options := session.discardOptions(observation, ourHand, nil)
	best := session.pickDiscard(options)
	return session, observation, options, best
}

func TestEndgameClaimsDisabledByDefault(t *testing.T) {
	rules := rule.NewSichuan()
	opponent := concatTiles(
		tilesOf(constant.SuitTiao, 7, 8, 9, 9),
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
	)
	ourHand := concatTiles(
		tilesOf(constant.SuitWan, 1, 4, 7),
		tilesOf(constant.SuitTiao, 1, 4, 7, 2, 5, 8),
		tilesOf(constant.SuitTong, 1, 4, 7, 2),
	)
	observation := Observation{HandId: "claims-off", Seat: 0, Phase: constant.HandPhasePlaying}
	session := endgameTestSession(rules, observation)
	wall := tilesOf(constant.SuitTong, 2, 3, 5)
	state := endgameState(session, 0, ourHand, wall, [constant.SeatCount][]entity.Tile{0: ourHand, 1: opponent})
	if claim := state.afterDiscard(0, tile(constant.SuitTiao, 9)); claim != nil {
		t.Fatalf("claim with claims disabled = %+v", claim)
	}
	if len(state.melds[1]) != 0 {
		t.Fatalf("meld added with claims disabled: %v", state.melds[1])
	}
}

func TestEndgameClaimsPongOnDiscard(t *testing.T) {
	rules := rule.NewSichuan()
	opponent := concatTiles(
		tilesOf(constant.SuitTiao, 1, 2, 9, 9),
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
	)
	ourHand := concatTiles(
		tilesOf(constant.SuitWan, 1, 4, 7),
		tilesOf(constant.SuitTiao, 1, 4, 7, 2, 5, 8),
		tilesOf(constant.SuitTong, 1, 4, 7, 2),
	)
	observation := Observation{HandId: "claims-pong", Seat: 0, Phase: constant.HandPhasePlaying}
	session := endgameTestSession(rules, observation)
	wall := tilesOf(constant.SuitTong, 2, 3, 5)
	state := endgameState(session, 0, ourHand, wall, [constant.SeatCount][]entity.Tile{0: ourHand, 1: opponent})
	state.claims = true
	claim := state.afterDiscard(0, tile(constant.SuitTiao, 9))
	if claim == nil || claim.seat != 1 || claim.kong {
		t.Fatalf("pong claim = %+v, want seat 1 pong", claim)
	}
	if len(state.hands[1]) != 11 {
		t.Fatalf("claimant hand size = %d, want 11", len(state.hands[1]))
	}
	if len(state.melds[1]) != 1 || state.melds[1][0].Kind != constant.MeldKindPong {
		t.Fatalf("claimant melds = %v, want one pong", state.melds[1])
	}
	if state.value != 0 {
		t.Fatalf("our value changed on opponent pong: %v", state.value)
	}
}

func TestEndgameClaimsKongChargesDiscarder(t *testing.T) {
	rules := rule.NewSichuan()
	opponent := concatTiles(
		tilesOf(constant.SuitTiao, 9, 9, 9),
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9, 1),
	)
	ourHand := concatTiles(
		tilesOf(constant.SuitWan, 1, 4, 7),
		tilesOf(constant.SuitTiao, 1, 4, 7, 2, 5, 8),
		tilesOf(constant.SuitTong, 1, 4, 7, 2),
	)
	observation := Observation{HandId: "claims-kong", Seat: 0, Phase: constant.HandPhasePlaying}
	session := endgameTestSession(rules, observation)
	wall := tilesOf(constant.SuitTong, 2, 3, 5)
	state := endgameState(session, 0, ourHand, wall, [constant.SeatCount][]entity.Tile{0: ourHand, 1: opponent})
	state.claims = true
	claim := state.afterDiscard(0, tile(constant.SuitTiao, 9))
	if claim == nil || claim.seat != 1 || !claim.kong {
		t.Fatalf("kong claim = %+v, want seat 1 kong", claim)
	}
	if len(state.hands[1]) != 10 {
		t.Fatalf("claimant hand size = %d, want 10", len(state.hands[1]))
	}
	if len(state.melds[1]) != 1 || state.melds[1][0].Kind != constant.MeldKindKongExposed {
		t.Fatalf("claimant melds = %v, want one exposed kong", state.melds[1])
	}
	if state.value != -kongExposedPayment {
		t.Fatalf("our value = %v, want -%d", state.value, kongExposedPayment)
	}
}

func TestEndgameClaimsRolloutTerminates(t *testing.T) {
	rules := rule.NewSichuan()
	rng := rand.New(rand.NewSource(20261130))
	for trial := 0; trial < 100; trial++ {
		ourSeat := trial % constant.SeatCount
		observation := Observation{HandId: "claims-fuzz", Seat: ourSeat, Phase: constant.HandPhasePlaying}
		session := endgameTestSession(rules, observation)
		state := randomEndgameState(rng, session, ourSeat)
		state.claims = true
		state.wall = nil
		for draw := 0; draw < 6; draw++ {
			state.wall = append(state.wall, kindTile(rng.Intn(tileKindCount)))
		}
		value, _ := state.runEndgame()
		if value != value {
			t.Fatalf("trial %d produced NaN", trial)
		}
		if len(state.wall) > 0 && !state.won[state.ourSeat] && state.wonCount() < constant.SeatCount-1 {
			t.Fatalf("trial %d left wall %d without ending", trial, len(state.wall))
		}
	}
}

func TestEndgameChooseAvoidsInitialDealIn(t *testing.T) {
	session, observation, options, best := endgameChooseFixture(t, "rollout")
	if !best.tile.Equal(tile(constant.SuitTiao, 9)) {
		t.Fatalf("dict best = %v, want 9t", best.tile)
	}
	chosen, ok := session.endgameChoose(observation, options, best)
	if !ok {
		t.Fatalf("rollout did not choose")
	}
	if !chosen.tile.Equal(tile(constant.SuitWan, 6)) {
		t.Fatalf("rollout chose %v, want safe 6w", chosen.tile)
	}
	repeat, ok := session.endgameChoose(observation, options, best)
	if !ok || !repeat.tile.Equal(chosen.tile) {
		t.Fatalf("rollout not deterministic: %v vs %v", chosen.tile, repeat.tile)
	}
}

func TestEndgameChooseGates(t *testing.T) {
	session, observation, options, best := endgameChooseFixture(t, "dict")
	if _, ok := session.endgameChoose(observation, options, best); ok {
		t.Fatalf("dict mode chose a rollout discard")
	}

	session, observation, options, best = endgameChooseFixture(t, "rollout")
	far := observation
	far.WallRemaining = 7
	if _, ok := session.endgameChoose(far, options, best); ok {
		t.Fatalf("rollout ran outside endgame window")
	}
	empty := session.safety()
	empty.sets = nil
	if _, ok := session.endgameChoose(observation, options, best); ok {
		t.Fatalf("rollout ran without samples")
	}
}
