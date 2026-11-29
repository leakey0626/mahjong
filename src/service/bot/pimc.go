package bot

import (
	"math/rand"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

const pimcSalt = "pimc"

type pimcState struct {
	session    *decisionSession
	ourSeat    int
	depth      int
	wall       []entity.Tile
	hands      [constant.SeatCount][]entity.Tile
	melds      [constant.SeatCount][]entity.Meld
	dingque    [constant.SeatCount]constant.Suit
	hasDingque [constant.SeatCount]bool
	won        [constant.SeatCount]bool
	value      float64
	ourDraws   int
	claims     bool
}

type discardClaim struct {
	seat int
	kong bool
}

func (s *decisionSession) pimcChoose(observation Observation, options []discardOption) (discardOption, bool) {
	cfg := s.engine.config.PIMC
	if !cfg.Enabled || len(options) < 2 || s.endgame() {
		return discardOption{}, false
	}
	sampler := s.safety()
	if len(sampler.sets) == 0 {
		return discardOption{}, false
	}
	eligible := 1
	for eligible < len(options) && options[0].score-options[eligible].score <= cfg.TieWindow {
		eligible++
	}
	if eligible < 2 {
		return discardOption{}, false
	}
	limit := cfg.TopCandidates
	if limit > eligible {
		limit = eligible
	}
	samples := cfg.Rollouts
	if samples > len(sampler.sets) {
		samples = len(sampler.sets)
	}
	if samples <= 0 {
		return discardOption{}, false
	}
	baseSeed := decisionSeed(observation, pimcSalt)
	values := make([]float64, limit)
	used := 0
	for sample := 0; sample < samples; sample++ {
		if s.expired() {
			break
		}
		rng := rand.New(rand.NewSource(baseSeed + int64(sample+1)*104729))
		wall, ok := pimcWall(observation, sampler.sets[sample], rng)
		if !ok {
			continue
		}
		complete := true
		delta := make([]float64, limit)
		for index := 0; index < limit; index++ {
			if s.expired() {
				complete = false
				break
			}
			hand, removed := removeOneTile(observation.OwnTiles, options[index].tile)
			if !removed {
				continue
			}
			state := newPIMCState(s, sampler.sets[sample], wall, hand)
			delta[index] = state.run()
		}
		if !complete {
			break
		}
		for index := range values {
			values[index] += delta[index]
		}
		used++
	}
	if used == 0 {
		return discardOption{}, false
	}
	bestIndex := 0
	bestValue := values[0] / float64(used)
	for index := 1; index < limit; index++ {
		value := values[index] / float64(used)
		if value > bestValue+1e-9 ||
			(value > bestValue-1e-9 && options[index].score > options[bestIndex].score) {
			bestIndex = index
			bestValue = value
		}
	}
	return options[bestIndex], true
}

func pimcWall(observation Observation, hands [constant.SeatCount][]entity.Tile, rng *rand.Rand) ([]entity.Tile, bool) {
	wall := physicalUnseen(observation)
	for seat := 0; seat < constant.SeatCount; seat++ {
		if seat == observation.Seat || observation.Won[seat] {
			continue
		}
		for _, tile := range hands[seat] {
			index := -1
			for poolIndex, candidate := range wall {
				if candidate.Equal(tile) {
					index = poolIndex
					break
				}
			}
			if index < 0 {
				return nil, false
			}
			wall[index] = wall[len(wall)-1]
			wall = wall[:len(wall)-1]
		}
	}
	rng.Shuffle(len(wall), func(i, j int) {
		wall[i], wall[j] = wall[j], wall[i]
	})
	if len(wall) > observation.WallRemaining {
		wall = wall[:observation.WallRemaining]
	}
	return wall, true
}

func newPIMCState(s *decisionSession, sample [constant.SeatCount][]entity.Tile, wall []entity.Tile, ourHand []entity.Tile) *pimcState {
	observation := s.observation
	state := &pimcState{
		session: s,
		ourSeat: observation.Seat,
		depth:   s.engine.config.PIMC.Depth,
		wall:    append([]entity.Tile{}, wall...),
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		state.melds[seat] = copyMelds(observation.Melds[seat])
		state.dingque[seat] = observation.SeatDingqueSuit[seat]
		state.hasDingque[seat] = observation.SeatHasDingque[seat]
		state.won[seat] = observation.Won[seat]
	}
	state.melds[observation.Seat] = copyMelds(observation.OwnMelds)
	state.dingque[observation.Seat] = observation.OwnDingqueSuit
	state.hasDingque[observation.Seat] = observation.OwnHasDingque
	state.won[observation.Seat] = false
	state.hands[observation.Seat] = append([]entity.Tile{}, ourHand...)
	for seat := 0; seat < constant.SeatCount; seat++ {
		if seat == observation.Seat || state.won[seat] {
			continue
		}
		state.hands[seat] = append([]entity.Tile{}, sample[seat]...)
	}
	return state
}

func (st *pimcState) run() float64 {
	if st.activeOpponents() == 0 {
		return st.value
	}
	seat := (st.ourSeat + 1) % constant.SeatCount
	finished := false
	for {
		if st.won[st.ourSeat] || st.ourDraws >= st.depth || len(st.wall) == 0 {
			break
		}
		if st.won[seat] {
			seat = (seat + 1) % constant.SeatCount
			continue
		}
		st.draw(seat)
		if st.won[st.ourSeat] {
			break
		}
		if st.activeOpponents() == 0 {
			finished = true
			break
		}
		seat = (seat + 1) % constant.SeatCount
	}
	if !st.won[st.ourSeat] && !finished {
		if len(st.wall) == 0 {
			st.settleCheck()
		} else {
			st.value += st.potentialValue()
		}
	}
	return st.value
}

func (st *pimcState) draw(seat int) {
	st.takeTurn(seat, false)
}

func (st *pimcState) takeTurn(seat int, fromTail bool) *discardClaim {
	if len(st.wall) == 0 {
		return nil
	}
	var drawn entity.Tile
	if fromTail {
		drawn = st.wall[len(st.wall)-1]
		st.wall = st.wall[:len(st.wall)-1]
	} else {
		drawn = st.wall[0]
		st.wall = st.wall[1:]
	}
	lastTile := len(st.wall) == 0
	hand := append(append([]entity.Tile{}, st.hands[seat]...), drawn)
	if seat == st.ourSeat {
		st.ourDraws++
	}
	if st.selfDrawWin(seat, hand) {
		st.applyWin(seat, hand, drawn, true, -1, lastTile)
		return nil
	}
	discard, remaining := st.chooseSimDiscard(seat, hand)
	st.hands[seat] = remaining
	return st.afterDiscard(seat, discard)
}

func (st *pimcState) selfDrawWin(seat int, hand []entity.Tile) bool {
	melds := st.melds[seat]
	if len(hand) != sevenPairsTileCount-3*len(melds) {
		return false
	}
	if st.hasDingque[seat] && hasDingqueTiles(st.dingque[seat], hand, melds) {
		return false
	}
	return canWinShape(hand, len(melds))
}

func (st *pimcState) discardWin(seat int, tile entity.Tile) bool {
	if !tile.Valid() {
		return false
	}
	melds := st.melds[seat]
	concealed := append(append([]entity.Tile{}, st.hands[seat]...), tile)
	if len(concealed) != sevenPairsTileCount-3*len(melds) {
		return false
	}
	if st.hasDingque[seat] && hasDingqueTiles(st.dingque[seat], concealed, melds) {
		return false
	}
	return canWinShape(concealed, len(melds))
}

func (st *pimcState) afterDiscard(fromSeat int, tile entity.Tile) *discardClaim {
	wonAny := false
	for seat := 0; seat < constant.SeatCount; seat++ {
		if seat == fromSeat || st.won[seat] || !st.discardWin(seat, tile) {
			continue
		}
		st.applyWin(seat, st.hands[seat], tile, false, fromSeat, false)
		wonAny = true
	}
	if wonAny || !st.claims || !tile.Valid() {
		return nil
	}
	for _, kong := range []bool{true, false} {
		for offset := 1; offset < constant.SeatCount; offset++ {
			seat := (fromSeat + offset) % constant.SeatCount
			if !st.canClaim(seat, tile, kong) {
				continue
			}
			if st.takeClaim(seat, fromSeat, tile, kong) {
				return &discardClaim{seat: seat, kong: kong}
			}
		}
	}
	return nil
}

func (st *pimcState) canClaim(seat int, tile entity.Tile, kong bool) bool {
	if !tile.Valid() || st.won[seat] || len(st.melds[seat]) >= meldLimit {
		return false
	}
	if st.hasDingque[seat] && st.dingque[seat] == tile.Suit {
		return false
	}
	need := 2
	if kong {
		need = 3
		if len(st.wall) == 0 {
			return false
		}
	}
	if tileCount(st.hands[seat], tile) < need {
		return false
	}
	hand := st.hands[seat]
	before := shantenOf(hand, len(st.melds[seat]))
	remaining, ok := removeTiles(hand, tile, need)
	if !ok {
		return false
	}
	_, afterHand := simulationDiscardTile(remaining, len(st.melds[seat])+1)
	return shantenOf(afterHand, len(st.melds[seat])+1) <= before
}

func (st *pimcState) takeClaim(seat, fromSeat int, tile entity.Tile, kong bool) bool {
	need := 2
	meld := entity.Meld{
		Kind:     constant.MeldKindPong,
		Tiles:    []entity.Tile{tile, tile, tile},
		FromSeat: fromSeat,
	}
	if kong {
		need = 3
		meld = entity.Meld{
			Kind:     constant.MeldKindKongExposed,
			Tiles:    []entity.Tile{tile, tile, tile, tile},
			FromSeat: fromSeat,
		}
	}
	remaining, ok := removeTiles(st.hands[seat], tile, need)
	if !ok {
		return false
	}
	st.hands[seat] = remaining
	st.melds[seat] = append(copyMelds(st.melds[seat]), meld)
	if kong && fromSeat == st.ourSeat {
		st.value -= kongExposedPayment
	}
	return true
}

func (st *pimcState) discardOnly(seat int) *discardClaim {
	if len(st.hands[seat]) == 0 {
		return nil
	}
	discard, remaining := st.chooseSimDiscard(seat, st.hands[seat])
	st.hands[seat] = remaining
	return st.afterDiscard(seat, discard)
}

func (st *pimcState) applyWin(seat int, hand []entity.Tile, tile entity.Tile, selfDraw bool, fromSeat int, lastTile bool) {
	multiplier := st.winMultiplier(seat, hand, tile, selfDraw, fromSeat, lastTile)
	if multiplier <= 0 {
		return
	}
	if seat == st.ourSeat {
		if selfDraw {
			st.value += float64(multiplier) * float64(st.activeOpponents())
		} else {
			st.value += float64(multiplier)
		}
		st.won[st.ourSeat] = true
		return
	}
	if selfDraw || fromSeat == st.ourSeat {
		st.value -= float64(multiplier)
	}
	st.won[seat] = true
}

func (st *pimcState) winMultiplier(
	seat int,
	hand []entity.Tile,
	tile entity.Tile,
	selfDraw bool,
	fromSeat int,
	lastTile bool,
) int64 {
	observation := st.seatObservation(seat)
	input := value.WinInput{Tile: tile, SelfDraw: selfDraw, LastTile: lastTile}
	if !selfDraw {
		input.FromSeat = fromSeat
	}
	if st.session.engine.rules == nil {
		full := hand
		if !selfDraw {
			full = append(append([]entity.Tile{}, hand...), tile)
		}
		return ruleFanMultiplier(heuristicFan(full, st.melds[seat]))
	}
	win := evaluateSyntheticWinInput(st.session.engine.rules, observation, hand, st.melds[seat], input)
	if win == nil {
		return 0
	}
	return win.Multiplier
}

func (st *pimcState) chooseSimDiscard(seat int, hand []entity.Tile) (entity.Tile, []entity.Tile) {
	if st.hasDingque[seat] {
		for _, tile := range hand {
			if tile.Suit != st.dingque[seat] {
				continue
			}
			remaining, ok := removeOneTile(hand, tile)
			if ok {
				return tile, remaining
			}
		}
	}
	if seat == st.ourSeat {
		return simulationDiscardTile(hand, len(st.melds[seat]))
	}
	tile := cheapDiscardTile(hand)
	remaining, ok := removeOneTile(hand, tile)
	if !ok {
		return hand[len(hand)-1], hand[:len(hand)-1]
	}
	return tile, remaining
}

func simulationDiscardTile(hand []entity.Tile, meldCount int) (entity.Tile, []entity.Tile) {
	if len(hand) == 0 {
		return entity.Tile{}, hand
	}
	bestTile := hand[0]
	var bestRemaining []entity.Tile
	bestShanten := 99
	for _, candidate := range uniqueTiles(hand) {
		remaining, ok := removeOneTile(hand, candidate)
		if !ok {
			continue
		}
		shanten := shantenOf(remaining, meldCount)
		if shanten < bestShanten {
			bestShanten = shanten
			bestTile = candidate
			bestRemaining = remaining
		}
	}
	if bestRemaining == nil {
		return hand[len(hand)-1], hand[:len(hand)-1]
	}
	return bestTile, bestRemaining
}

func cheapDiscardTile(hand []entity.Tile) entity.Tile {
	if len(hand) == 0 {
		return entity.Tile{}
	}
	counts := countKinds(hand)
	best := hand[len(hand)-1]
	bestLinks := 99
	for kind := 0; kind < tileKindCount; kind++ {
		if counts[kind] == 0 {
			continue
		}
		links := counts[kind] - 1
		rank := kind % 9
		if rank > 0 {
			links += counts[kind-1]
		}
		if rank < 8 {
			links += counts[kind+1]
		}
		if rank > 1 {
			links += counts[kind-2]
		}
		if rank < 7 {
			links += counts[kind+2]
		}
		if links < bestLinks {
			bestLinks = links
			best = kindTile(kind)
		}
	}
	return best
}

func (st *pimcState) activeOpponents() int {
	count := 0
	for seat := 0; seat < constant.SeatCount; seat++ {
		if seat != st.ourSeat && !st.won[seat] {
			count++
		}
	}
	return count
}

func (st *pimcState) seatObservation(seat int) Observation {
	observation := st.session.observation
	observation.Seat = seat
	observation.UserId = int64(10_000 + seat)
	observation.OwnDingqueSuit = st.dingque[seat]
	observation.OwnHasDingque = st.hasDingque[seat]
	observation.OwnTiles = st.hands[seat]
	observation.OwnMelds = st.melds[seat]
	observation.Won[seat] = st.won[seat]
	return observation
}

func (st *pimcState) wonCount() int {
	count := 0
	for seat := 0; seat < constant.SeatCount; seat++ {
		if st.won[seat] {
			count++
		}
	}
	return count
}

func (st *pimcState) runEndgame() float64 {
	seat := (st.ourSeat + 1) % constant.SeatCount
	for {
		if st.won[st.ourSeat] || st.wonCount() >= constant.SeatCount-1 {
			break
		}
		if len(st.wall) == 0 {
			st.value += st.checkValue()
			break
		}
		for st.won[seat] {
			seat = (seat + 1) % constant.SeatCount
		}
		actor := seat
		claim := st.takeTurn(actor, false)
		for claim != nil {
			actor = claim.seat
			if claim.kong {
				if len(st.wall) == 0 {
					st.value += st.checkValue()
					return st.value
				}
				claim = st.takeTurn(actor, true)
				continue
			}
			claim = st.discardOnly(actor)
		}
		seat = (actor + 1) % constant.SeatCount
	}
	return st.value
}

func (st *pimcState) settleCheck() {
	st.value += st.checkValue()
}

func (st *pimcState) checkValue() float64 {
	if st.session.engine.rules != nil {
		return st.exactCheckValue()
	}
	return st.legacyCheckValue()
}

func (st *pimcState) exactCheckValue() float64 {
	players := make(map[int]*entity.HandPlayer, constant.SeatCount)
	for seat := 0; seat < constant.SeatCount; seat++ {
		players[seat] = &entity.HandPlayer{
			UserId:      int64(10_000 + seat),
			Tiles:       append([]entity.Tile{}, st.hands[seat]...),
			DingqueSuit: st.dingque[seat],
			HasDingque:  st.hasDingque[seat],
			Melds:       copyMelds(st.melds[seat]),
			Won:         st.won[seat],
		}
	}
	hand := &entity.Hand{Id: "endgame-check", Players: players}
	settlement := st.session.engine.rules.Settle(nil, hand, constant.HandEndReasonWallEmpty, 0)
	if settlement == nil {
		return 0
	}
	return float64(settlement.Entries[st.ourSeat].DeltaCoins)
}

func (st *pimcState) legacyCheckValue() float64 {
	delta := 0.0
	pigs := make([]int, 0, constant.SeatCount)
	nonPigs := make([]int, 0, constant.SeatCount)
	for seat := 0; seat < constant.SeatCount; seat++ {
		if st.won[seat] {
			continue
		}
		if st.hasDingque[seat] && hasDingqueTiles(st.dingque[seat], st.hands[seat], st.melds[seat]) {
			pigs = append(pigs, seat)
			continue
		}
		nonPigs = append(nonPigs, seat)
	}
	if !st.won[st.ourSeat] {
		if st.hasDingque[st.ourSeat] && hasDingqueTiles(st.dingque[st.ourSeat], st.hands[st.ourSeat], st.melds[st.ourSeat]) {
			delta -= float64(flowerPigPayment * len(nonPigs))
		} else {
			delta += float64(flowerPigPayment * len(pigs))
		}
	}

	listeners := make([]int, 0, len(nonPigs))
	listenerMultipliers := make([]int64, 0, len(nonPigs))
	nonListeners := make([]int, 0, len(nonPigs))
	for _, seat := range nonPigs {
		observation := st.seatObservation(seat)
		waits := waitsFor(observation, st.hands[seat], st.melds[seat])
		if len(waits) == 0 {
			nonListeners = append(nonListeners, seat)
			continue
		}
		_, multiplier, _ := st.session.engine.bestWaitFan(
			st.session.engine.rules, observation, st.hands[seat], st.melds[seat], waits)
		listeners = append(listeners, seat)
		listenerMultipliers = append(listenerMultipliers, multiplier)
	}

	ourListener := -1
	for index, seat := range listeners {
		if seat == st.ourSeat {
			ourListener = index
			break
		}
	}
	if ourListener >= 0 {
		delta += float64(listenerMultipliers[ourListener] * int64(len(nonListeners)))
		return delta
	}
	for _, seat := range nonListeners {
		if seat != st.ourSeat {
			continue
		}
		for _, multiplier := range listenerMultipliers {
			delta -= float64(multiplier)
		}
		return delta
	}
	return delta
}

func (st *pimcState) potentialValue() float64 {
	value := 0.0
	for seat := 0; seat < constant.SeatCount; seat++ {
		if st.won[seat] {
			continue
		}
		observation := st.seatObservation(seat)
		assessment := st.session.engine.assessLight(observation, st.hands[seat], st.melds[seat])
		potential := float64(8 - assessment.Shanten)
		if assessment.Ting {
			potential += float64(heuristicFan(st.hands[seat], st.melds[seat])) + 2
		}
		if seat == st.ourSeat {
			value += 0.3 * potential
		} else {
			value -= 0.2 * potential
		}
	}
	return value
}
