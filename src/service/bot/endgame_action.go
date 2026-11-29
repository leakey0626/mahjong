package bot

import (
	"math/rand"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

func (s *decisionSession) endgameTurnAction(options []discardOption, fallback discardOption, canKong bool) (Decision, bool) {
	if !s.useEndgameActionEV() || !fallback.tile.Valid() {
		return Decision{}, false
	}
	observation := s.observation
	limit := s.engine.config.Endgame.Candidates
	actions := make([]Decision, 0, limit+len(observation.TurnOptions))
	addDiscard := func(option discardOption) {
		if len(actions) >= limit || !option.tile.Valid() {
			return
		}
		for _, action := range actions {
			if action.Tile.Equal(option.tile) {
				return
			}
		}
		actions = append(actions, Decision{Kind: TaskKindTurn, Tile: option.tile})
	}
	addDiscard(fallback)

	var safe, live discardOption
	remaining := remainingCounts(observation)
	bestCopies := 0
	for _, option := range options {
		if option.assessment.Pig && !fallback.assessment.Pig {
			continue
		}
		if !safe.tile.Valid() || option.danger < safe.danger ||
			(option.danger == safe.danger && option.offense > safe.offense) {
			safe = option
		}
		copies := 0
		for _, wait := range option.assessment.Waits {
			copies += remaining[kindIndex(wait)]
		}
		if copies > bestCopies || (copies > 0 && copies == bestCopies && option.fan > live.fan) {
			live, bestCopies = option, copies
		}
	}
	if fallback.assessment.Ting {
		addDiscard(safe)
		addDiscard(live)
	} else {
		addDiscard(live)
		addDiscard(safe)
	}
	for _, option := range options {
		if !option.assessment.Pig || fallback.assessment.Pig {
			addDiscard(option)
		}
	}
	if canKong && observation.WallRemaining > 0 {
		for _, option := range observation.TurnOptions {
			switch option.Kind {
			case constant.ClaimKindConcealedKong, constant.ClaimKindAddedKong:
				actions = append(actions, Decision{Kind: TaskKindTurn, ClaimKind: option.Kind, Tile: option.Tile})
			}
		}
	}
	return s.bestEndgameAction(actions)
}

func (s *decisionSession) endgameClaimAction(pass Decision, pong, kong *entity.ClaimOption) (Decision, bool) {
	if !s.useEndgameActionEV() || s.observation.WallRemaining == 0 {
		return Decision{}, false
	}
	actions := []Decision{pass}
	if pong != nil {
		actions = append(actions, Decision{Kind: TaskKindClaim, ClaimKind: constant.ClaimKindPong, Tile: pass.Tile})
	}
	if kong != nil {
		actions = append(actions, Decision{Kind: TaskKindClaim, ClaimKind: constant.ClaimKindKong, Tile: pass.Tile})
	}
	return s.bestEndgameAction(actions)
}

func (s *decisionSession) useEndgameActionEV() bool {
	return s.endgame() && s.engine.config.Endgame.ActionEV && s.engine.rules != nil
}

func (s *decisionSession) bestEndgameAction(actions []Decision) (Decision, bool) {
	if len(actions) < 2 {
		return Decision{}, false
	}
	observation := s.observation
	config := s.engine.config.Endgame
	sampler := s.safety()
	seed := decisionSeed(observation, "endgame-actions")
	totals := make([]float64, len(actions))
	values := make([]float64, len(actions))
	used := 0
	for i, hands := range sampler.sets {
		if used >= config.Rollouts || s.expired() {
			break
		}
		if !sampler.valid[i] {
			continue
		}
		rng := rand.New(rand.NewSource(seed + int64(i+1)*104729))
		wall, ok := pimcWall(observation, hands, rng)
		if !ok || len(wall) != observation.WallRemaining {
			continue
		}
		for index, action := range actions {
			if s.expired() {
				break
			}
			state := newPIMCState(s, hands, wall, observation.OwnTiles)
			state.claims = config.SimulateClaims
			state.precise = true
			values[index], ok = state.runEndgameAction(action)
			if !ok {
				break
			}
		}
		if !ok || s.expired() {
			continue
		}
		for index, current := range values {
			totals[index] += current
		}
		used++
	}
	if used == 0 {
		return Decision{}, false
	}
	best := 0
	for index := 1; index < len(actions); index++ {
		if totals[index] > totals[best]+1e-9 {
			best = index
		}
	}
	return actions[best], true
}

func (st *pimcState) runEndgameAction(action Decision) (float64, bool) {
	observation := st.session.observation
	seat := st.ourSeat
	if action.Kind == TaskKindClaim {
		window := observation.CurrentClaimWindow
		claim := st.resolveDiscard(window.FromSeat, window.Tile, window.AfterKong, action.ClaimKind)
		return st.runEndgameFrom(window.FromSeat, claim), true
	}

	switch action.ClaimKind {
	case constant.ClaimKindConcealedKong, constant.ClaimKindAddedKong:
		claim, ok := st.declareKong(seat, action.ClaimKind, action.Tile)
		if !ok {
			return 0, false
		}
		return st.runEndgameFrom(seat, claim), true
	default:
		hand, ok := removeOneTile(st.hands[seat], action.Tile)
		if !ok {
			return 0, false
		}
		st.hands[seat] = hand
		claim := st.resolveDiscard(seat, action.Tile, observation.OwnAfterKong, 0)
		return st.runEndgameFrom(seat, claim), true
	}
}

func (st *pimcState) trySimulatedKong(seat int, hand []entity.Tile) (*discardClaim, bool) {
	melds := st.melds[seat]
	if st.hasDingque[seat] && hasDingqueTiles(st.dingque[seat], hand, melds) {
		return nil, false
	}
	engine := st.session.engine
	var bestDiscardShanten *int
	keepsShape := func(tile entity.Tile, copies, meldCount int) bool {
		if bestDiscardShanten == nil {
			_, remaining := engine.simulationDiscardTile(hand, len(melds))
			shanten := engine.shanten(remaining, len(melds))
			bestDiscardShanten = &shanten
		}
		remaining, ok := removeTiles(hand, tile, copies)
		return ok && engine.shanten(remaining, meldCount) <= *bestDiscardShanten
	}
	if len(melds) < meldLimit {
		for kind, copies := range countKinds(hand) {
			tile := kindTile(kind)
			if copies == constant.CopiesPerTile && keepsShape(tile, copies, len(melds)+1) {
				st.hands[seat] = hand
				return st.declareKong(seat, constant.ClaimKindConcealedKong, tile)
			}
		}
	}
	for _, meld := range melds {
		if meld.Kind == constant.MeldKindPong && len(meld.Tiles) > 0 &&
			tileCount(hand, meld.Tiles[0]) > 0 && keepsShape(meld.Tiles[0], 1, len(melds)) {
			st.hands[seat] = hand
			return st.declareKong(seat, constant.ClaimKindAddedKong, meld.Tiles[0])
		}
	}
	return nil, false
}

func (st *pimcState) declareKong(seat int, kind constant.ClaimKind, tile entity.Tile) (*discardClaim, bool) {
	switch kind {
	case constant.ClaimKindConcealedKong:
		hand, ok := removeTiles(st.hands[seat], tile, constant.CopiesPerTile)
		if !ok {
			return nil, false
		}
		st.hands[seat] = hand
		st.melds[seat] = append(st.melds[seat], entity.Meld{
			Kind:     constant.MeldKindKongConcealed,
			Tiles:    []entity.Tile{tile, tile, tile, tile},
			FromSeat: -1,
		})
		st.applyKongPayments(seat, kongConcealedPayment)
	case constant.ClaimKindAddedKong:
		hand, ok := removeOneTile(st.hands[seat], tile)
		if !ok {
			return nil, false
		}
		for index, meld := range st.melds[seat] {
			if meld.Kind != constant.MeldKindPong || len(meld.Tiles) == 0 || !meld.Tiles[0].Equal(tile) {
				continue
			}
			st.hands[seat] = hand
			if st.resolveWinClaims(seat, tile, false, true) {
				return nil, true
			}
			st.melds[seat][index].Kind = constant.MeldKindKongAdded
			st.melds[seat][index].Tiles = append(meld.Tiles, tile)
			st.applyKongPayments(seat, kongAddedPayment)
			return st.takeTurn(seat, true), true
		}
		return nil, false
	}
	return st.takeTurn(seat, true), true
}

func (st *pimcState) applyKongPayments(seat, amount int) {
	if seat == st.ourSeat {
		st.value += float64(amount * st.activeOpponents())
	} else if !st.won[st.ourSeat] {
		st.value -= float64(amount)
	}
}
