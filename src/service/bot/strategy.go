package bot

import (
	"context"
	"errors"
	"math/rand"
	"sort"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

const (
	shantenWeight = 10.0
	ukeireWeight  = 0.15
	pigPenalty    = -1000.0
)

// ErrNoDecision 表示当前 Observation 没有可执行的决策。
var ErrNoDecision = errors.New("bot has no decision for this observation")

type decisionSession struct {
	engine      *Engine
	ctx         context.Context
	observation Observation
	deadline    time.Time
	sampler     *safetySampler
}

type discardOption struct {
	tile       entity.Tile
	assessment handAssessment
	fan        int64
	multiplier int64
	offense    float64
	danger     float64
	score      float64
}

// Decide 根据阶段把决策分派给定缺、自己回合或鸣牌窗口。
func (e *Engine) Decide(ctx context.Context, observation Observation) (Decision, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return Decision{}, err
	}
	limit := time.Duration(e.config.Budget.DecisionLimitMS) * time.Millisecond
	session := &decisionSession{
		engine:      e,
		ctx:         ctx,
		observation: observation,
		deadline:    time.Now().Add(limit),
	}
	switch {
	case observation.Phase == constant.HandPhaseExchange:
		return session.decideExchange()
	case observation.Phase == constant.HandPhaseDingque:
		return session.decideDingque()
	case observation.Phase == constant.HandPhasePlaying && observation.ActingSeat == observation.Seat:
		return session.decideTurn()
	case observation.Phase == constant.HandPhaseClaiming && observation.CurrentClaimWindow != nil:
		return session.decideClaim()
	}
	return Decision{}, ErrNoDecision
}

func (s *decisionSession) expired() bool {
	if s.ctx.Err() != nil {
		return true
	}
	if s.engine.config.Budget.Deterministic {
		return false
	}
	return time.Now().After(s.deadline)
}

func (s *decisionSession) safety() *safetySampler {
	if s.sampler == nil {
		s.sampler = newSafetySamplerWithRules(s.ctx, s.observation, s.engine.config, s.engine.rules, "safety")
	}
	return s.sampler
}

func (s *decisionSession) decideDingque() (Decision, error) {
	return Decision{Kind: TaskKindDingque, Suit: s.chooseDingque()}, nil
}

func (s *decisionSession) chooseDingque() constant.Suit {
	observation := s.observation
	if s.engine.config.EnableShapeDingque {
		suit, _ := s.bestOpeningSuit(observation.OwnTiles, true)
		return suit
	}
	var counts [constant.SuitCount + 1]int
	for _, tile := range observation.OwnTiles {
		if tile.Suit.Valid() {
			counts[tile.Suit]++
		}
	}
	bestSuit := constant.SuitWan
	bestScore := pigPenalty
	first := true
	for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
		var score float64
		if s.engine.config.EnableDingqueMC {
			score = s.dingqueMonteCarlo(suit, counts[suit])
		} else {
			score = s.dingqueCheapScore(suit, counts[suit])
		}
		if first || score > bestScore {
			first = false
			bestScore = score
			bestSuit = suit
		}
	}
	return bestSuit
}

func (s *decisionSession) dingqueCheapScore(suit constant.Suit, count int) float64 {
	var counts [constant.SuitCount + 1]int
	for _, tile := range s.observation.OwnTiles {
		if tile.Suit.Valid() {
			counts[tile.Suit]++
		}
	}
	largest := 0
	remaining := 0
	for other := constant.SuitWan; other <= constant.SuitTong; other++ {
		if other == suit {
			continue
		}
		remaining += counts[other]
		if counts[other] > largest {
			largest = counts[other]
		}
	}
	score := -float64(count) * shantenWeight
	if remaining > 0 {
		score += 5 * float64(largest) / float64(remaining)
	}
	return score
}

func (s *decisionSession) dingqueMonteCarlo(suit constant.Suit, count int) float64 {
	observation := s.observation
	if observation.WallRemaining <= 0 {
		return s.dingqueCheapScore(suit, count)
	}
	pool := physicalUnseen(observation)
	if len(pool) == 0 {
		return s.dingqueCheapScore(suit, count)
	}
	base := make([]entity.Tile, 0, constant.HandSize)
	for _, tile := range observation.OwnTiles {
		if tile.Suit != suit {
			base = append(base, tile)
		}
	}
	if len(base) != constant.HandSize-count {
		return s.dingqueCheapScore(suit, count)
	}
	rng := rand.New(rand.NewSource(decisionSeed(observation, "dingque")))
	budget := s.engine.config.Budget
	horizon := budget.DingqueHorizon
	if horizon > observation.WallRemaining {
		horizon = observation.WallRemaining
	}
	total := 0.0
	samples := 0
	for sample := 0; sample < budget.DingqueSamples; sample++ {
		if s.expired() {
			break
		}
		wall := append([]entity.Tile{}, pool...)
		rng.Shuffle(len(wall), func(i, j int) {
			wall[i], wall[j] = wall[j], wall[i]
		})
		hand := append([]entity.Tile{}, base...)
		remaining := count
		draws := 0
		for draws < horizon && draws < len(wall) {
			tile := wall[draws]
			draws++
			if tile.Suit == suit {
				continue
			}
			hand = append(hand, tile)
			if remaining > 0 {
				remaining--
				continue
			}
			hand = simulationDiscard(hand)
		}
		total += s.dingqueFinalScore(suit, hand, remaining)
		samples++
	}
	if samples == 0 {
		return s.dingqueCheapScore(suit, count)
	}
	return total / float64(samples)
}

func simulationDiscard(hand []entity.Tile) []entity.Tile {
	if len(hand) != constant.HandSize+1 {
		return hand
	}
	best := hand
	bestShanten := 99
	for _, candidate := range uniqueTiles(hand) {
		remaining, ok := removeOneTile(hand, candidate)
		if !ok {
			continue
		}
		if shanten := shantenOf(remaining, 0); shanten < bestShanten {
			bestShanten = shanten
			best = remaining
		}
	}
	return best
}

func (s *decisionSession) dingqueFinalScore(suit constant.Suit, hand []entity.Tile, remaining int) float64 {
	if remaining > 0 || len(hand) != constant.HandSize {
		return pigPenalty
	}
	observation := s.observation
	observation.OwnDingqueSuit = suit
	observation.OwnHasDingque = true
	observation.OwnTiles = hand
	assessment := s.engine.assess13(observation, hand, nil)
	score := s.fullOffense(assessment)
	firstSuit := constant.Suit(0)
	sameSuit := true
	for _, tile := range hand {
		if firstSuit == 0 {
			firstSuit = tile.Suit
			continue
		}
		if tile.Suit != firstSuit {
			sameSuit = false
			break
		}
	}
	if sameSuit && firstSuit.Valid() {
		score += 5
	}
	return score
}

func (s *decisionSession) decideTurn() (Decision, error) {
	observation := s.observation
	for _, option := range observation.TurnOptions {
		if option.Kind == constant.ClaimKindHu {
			if continuation, ok := s.continueInsteadOfWin(option, nil); ok {
				return continuation, nil
			}
			return Decision{Kind: TaskKindTurn, ClaimKind: constant.ClaimKindHu, Tile: option.Tile}, nil
		}
	}
	if len(observation.OwnTiles) == 0 {
		return Decision{}, ErrNoDecision
	}
	melds := observation.OwnMelds
	options := s.discardOptions(observation, observation.OwnTiles, melds)
	discard := s.pickDiscard(options)
	stillDingque := observation.OwnHasDingque &&
		hasDingqueTiles(observation.OwnDingqueSuit, observation.OwnTiles, melds)
	canKong := !stillDingque && s.engine.config.EnableKongs
	if decision, ok := s.endgameTurnAction(options, discard, canKong); ok {
		return decision, nil
	}
	if chosen, ok := s.pimcChoose(observation, options); ok {
		discard = chosen
	}
	if chosen, ok := s.lookaheadChoose(observation, options, discard); ok {
		discard = chosen
	}
	if chosen, ok := s.endgameChoose(observation, options, discard); ok {
		discard = chosen
	}
	if !discard.tile.Valid() {
		return Decision{}, ErrNoDecision
	}
	if !canKong {
		return Decision{Kind: TaskKindTurn, Tile: discard.tile}, nil
	}
	bestValue := discard.score
	bestKong := entity.ClaimOption{}
	hasKong := false
	for _, option := range observation.TurnOptions {
		switch option.Kind {
		case constant.ClaimKindConcealedKong, constant.ClaimKindAddedKong:
		default:
			continue
		}
		kongValue, ok := s.selfKongValue(option)
		if !ok || kongValue <= bestValue+s.engine.config.ClaimMargin {
			continue
		}
		bestValue = kongValue
		bestKong = option
		hasKong = true
	}
	if hasKong {
		return Decision{Kind: TaskKindTurn, ClaimKind: bestKong.Kind, Tile: bestKong.Tile}, nil
	}
	return Decision{Kind: TaskKindTurn, Tile: discard.tile}, nil
}

func (s *decisionSession) decideClaim() (Decision, error) {
	observation := s.observation
	window := observation.CurrentClaimWindow
	if window == nil || !window.Tile.Valid() {
		return Decision{}, ErrNoDecision
	}
	if window.Responded {
		return Decision{Kind: TaskKindClaim, ClaimKind: constant.ClaimKindPass, Tile: window.Tile}, nil
	}
	var hu, pong, kong *entity.ClaimOption
	for index := range window.MyOptions {
		option := &window.MyOptions[index]
		switch option.Kind {
		case constant.ClaimKindHu:
			if hu == nil {
				hu = option
			}
		case constant.ClaimKindPong:
			if pong == nil {
				pong = option
			}
		case constant.ClaimKindKong:
			if kong == nil {
				kong = option
			}
		}
	}
	if hu != nil {
		if continuation, ok := s.continueInsteadOfWin(*hu, window); ok {
			return continuation, nil
		}
		return Decision{Kind: TaskKindClaim, ClaimKind: constant.ClaimKindHu, Tile: window.Tile}, nil
	}
	pass := Decision{Kind: TaskKindClaim, ClaimKind: constant.ClaimKindPass, Tile: window.Tile}
	if window.RobKong || !s.engine.config.EnableClaims {
		return pass, nil
	}
	if observation.OwnHasDingque &&
		hasDingqueTiles(observation.OwnDingqueSuit, observation.OwnTiles, observation.OwnMelds) {
		return pass, nil
	}
	if pong == nil && kong == nil {
		return pass, nil
	}
	if decision, ok := s.endgameClaimAction(pass, pong, kong); ok {
		return decision, nil
	}
	passValue := s.handValue(observation, observation.OwnTiles, observation.OwnMelds)
	preempt := 0.0
	if s.engine.config.EnablePreemption {
		preempt = s.safety().preemptProbability(window.Tile)
	}
	if preempt < 0 {
		preempt = 0
	}
	if preempt > 1 {
		preempt = 1
	}
	bestValue := passValue
	bestKind := constant.ClaimKindPass
	if kong != nil {
		if kongValue, ok := s.directKongValue(*kong); ok {
			expected := (1-preempt)*kongValue + preempt*passValue
			if expected > bestValue+s.engine.config.ClaimMargin {
				bestValue = expected
				bestKind = constant.ClaimKindKong
			}
		}
	}
	if pong != nil {
		if pongValue, ok := s.pongValue(*pong); ok {
			expected := (1-preempt)*pongValue + preempt*passValue
			if expected > bestValue+s.engine.config.ClaimMargin {
				bestValue = expected
				bestKind = constant.ClaimKindPong
			}
		}
	}
	if bestKind == constant.ClaimKindPass {
		return pass, nil
	}
	return Decision{Kind: TaskKindClaim, ClaimKind: bestKind, Tile: window.Tile}, nil
}

func (s *decisionSession) chooseDiscard(observation Observation, tiles []entity.Tile, melds []entity.Meld) discardOption {
	options := s.discardOptions(observation, tiles, melds)
	return s.pickDiscard(options)
}

func (s *decisionSession) discardOptions(observation Observation, tiles []entity.Tile, melds []entity.Meld) []discardOption {
	candidates := s.discardCandidates(observation, tiles, melds)
	if len(candidates) == 0 {
		return nil
	}
	options := make([]discardOption, 0, len(candidates))
	for _, candidate := range candidates {
		remaining, ok := removeOneTile(tiles, candidate)
		if !ok {
			continue
		}
		assessment := s.engine.assessLight(observation, remaining, melds)
		options = append(options, discardOption{
			tile:       candidate,
			assessment: assessment,
			offense:    s.lightOffense(assessment),
		})
	}
	if len(options) == 0 {
		return nil
	}
	sort.SliceStable(options, func(i, j int) bool {
		if options[i].offense != options[j].offense {
			return options[i].offense > options[j].offense
		}
		return kindIndex(options[i].tile) < kindIndex(options[j].tile)
	})
	endgame := s.endgame()
	if endgame {
		for index := range options {
			if !options[index].assessment.Ting {
				continue
			}
			remaining, ok := removeOneTile(tiles, options[index].tile)
			if !ok {
				continue
			}
			fan, multiplier, _ := s.engine.bestWaitFan(
				s.engine.rules, observation, remaining, melds, options[index].assessment.Waits)
			options[index].fan = fan
			options[index].multiplier = multiplier
		}
	} else {
		limit := s.engine.config.Budget.TopCandidates
		if limit > len(options) {
			limit = len(options)
		}
		for index := 0; index < limit; index++ {
			remaining, ok := removeOneTile(tiles, options[index].tile)
			if !ok {
				continue
			}
			s.engine.assignUkeire(observation, remaining, melds, &options[index].assessment)
			var fan, multiplier int64
			options[index].offense, fan, multiplier = s.offenseValue(
				observation, remaining, melds, options[index].assessment)
			options[index].fan = fan
			options[index].multiplier = multiplier
		}
	}
	if endgame || s.engine.config.DefenseWeight > 0 {
		sampler := s.safety()
		for index := range options {
			options[index].danger = sampler.dangerAfterKong(options[index].tile, observation.OwnAfterKong)
		}
	}
	for index := range options {
		if endgame {
			options[index].score = options[index].offense
			continue
		}
		options[index].score = options[index].offense - s.engine.config.DefenseWeight*options[index].danger
	}
	return options
}

func (s *decisionSession) discardCandidates(observation Observation, tiles []entity.Tile, melds []entity.Meld) []entity.Tile {
	unique := uniqueTiles(tiles)
	if len(unique) == 0 {
		return nil
	}
	if !observation.OwnHasDingque ||
		!hasDingqueTiles(observation.OwnDingqueSuit, tiles, melds) {
		return unique
	}
	dingqueTiles := make([]entity.Tile, 0, len(unique))
	for _, tile := range unique {
		if tile.Suit == observation.OwnDingqueSuit {
			dingqueTiles = append(dingqueTiles, tile)
		}
	}
	if len(dingqueTiles) > 0 {
		return dingqueTiles
	}
	return unique
}

func endgameRiskAdjusted(option discardOption, dangerWeight float64) float64 {
	multiplier := option.multiplier
	if multiplier < 1 {
		multiplier = 1
	}
	return float64(multiplier) - dangerWeight*option.danger
}

func (s *decisionSession) pickDiscard(options []discardOption) discardOption {
	if len(options) == 0 {
		return discardOption{}
	}
	if s.endgame() {
		nonPig := make([]discardOption, 0, len(options))
		for _, option := range options {
			if !option.assessment.Pig {
				nonPig = append(nonPig, option)
			}
		}
		if len(nonPig) > 0 {
			options = nonPig
		}
		ting := make([]discardOption, 0, len(options))
		for _, option := range options {
			if option.assessment.Ting {
				ting = append(ting, option)
			}
		}
		if len(ting) > 0 {
			best := ting[0]
			dangerWeight := s.engine.config.Endgame.DangerWeight
			if dangerWeight <= 0 {
				for _, option := range ting[1:] {
					switch {
					case option.fan != best.fan:
						if option.fan > best.fan {
							best = option
						}
					case option.danger != best.danger:
						if option.danger < best.danger {
							best = option
						}
					case option.offense > best.offense:
						best = option
					}
				}
				return best
			}
			bestValue := endgameRiskAdjusted(best, dangerWeight)
			for _, option := range ting[1:] {
				value := endgameRiskAdjusted(option, dangerWeight)
				switch {
				case value > bestValue+1e-9:
					bestValue = value
					best = option
				case value > bestValue-1e-9 && (option.danger < best.danger ||
					(option.danger == best.danger && option.offense > best.offense)):
					best = option
				}
			}
			return best
		}
		best := options[0]
		for _, option := range options[1:] {
			if option.danger < best.danger ||
				(option.danger == best.danger && option.offense > best.offense) {
				best = option
			}
		}
		return best
	}
	best := options[0]
	for _, option := range options[1:] {
		if option.score > best.score+1e-9 ||
			(option.score > best.score-1e-9 && option.offense > best.offense) {
			best = option
		}
	}
	return best
}

func (s *decisionSession) endgame() bool {
	return s.endgameFor(s.observation)
}

func (s *decisionSession) endgameFor(observation Observation) bool {
	return s.engine.config.EnableEndgameEV &&
		observation.WallRemaining <= s.engine.config.WallLowThreshold
}

func (s *decisionSession) lightOffense(assessment handAssessment) float64 {
	if assessment.Pig {
		return pigPenalty
	}
	score := -shantenWeight * float64(assessment.Shanten)
	if assessment.Ting {
		score += s.engine.config.TenpaiBonus
	}
	return score
}

func (s *decisionSession) fullOffense(assessment handAssessment) float64 {
	if assessment.Pig {
		return pigPenalty
	}
	score := s.lightOffense(assessment) + ukeireWeight*float64(assessment.Ukeire)
	return score
}

func (s *decisionSession) offenseValue(
	observation Observation,
	tiles []entity.Tile,
	melds []entity.Meld,
	assessment handAssessment,
) (float64, int64, int64) {
	if assessment.Pig {
		return pigPenalty, 0, 0
	}
	payer := s.payerFactor(observation)
	score := s.fullOffense(assessment)
	if !assessment.Ting {
		score += ukeireWeight * assessment.SupplyUkeire
	}
	var fan, multiplier int64
	if assessment.Ting {
		if s.engine.config.EnableLiveWaitValue {
			var waitScore float64
			waitScore, fan, multiplier = s.engine.liveWaitValue(observation, tiles, melds, assessment.Waits)
			score += waitScore
		} else {
			score += payer * s.waitPayoff(observation, tiles, melds, assessment.Waits, &fan, &multiplier)
		}
	}
	var potential float64
	weight := s.engine.config.FanPotentialWeight
	switch {
	case s.engine.config.EnablePatternPayout && s.engine.config.EnablePatternTargets:
		potential = s.engine.patternPayoutPotential(observation, tiles, melds, assessment)
		weight = s.engine.config.PatternPayoutWeight
	case s.engine.config.EnablePatternTargets:
		potential = s.engine.patternPotential(observation, tiles, melds, assessment)
	default:
		potential = s.engine.fanPotential(observation, tiles, melds, assessment, s.engine.config.FanPotentialMaxShanten)
	}
	if discount := s.engine.config.Race.MeldPressureDiscount; discount > 0 && potential > 0 {
		maxRivalMelds := 0
		for seat, won := range observation.Won {
			if seat != observation.Seat && !won {
				maxRivalMelds = max(maxRivalMelds, len(observation.Melds[seat]))
			}
		}
		potential *= 1 - discount*float64(min(maxRivalMelds, 3))/3
	}
	score += payer * weight * potential
	return score, fan, multiplier
}

func (s *decisionSession) payerFactor(observation Observation) float64 {
	if !s.engine.config.Race.Enabled {
		return 1
	}
	active := constant.SeatCount - 1 - countWonOpponents(observation)
	if active >= constant.SeatCount-1 {
		return 1
	}
	factor := 1 - s.engine.config.Race.PayerScale*
		float64(constant.SeatCount-1-active)/float64(constant.SeatCount-1)
	if factor < 0 {
		return 0
	}
	return factor
}

func countWonOpponents(observation Observation) int {
	count := 0
	for seat := 0; seat < constant.SeatCount; seat++ {
		if seat != observation.Seat && observation.Won[seat] {
			count++
		}
	}
	return count
}

func (s *decisionSession) waitPayoff(
	observation Observation,
	tiles []entity.Tile,
	melds []entity.Meld,
	waits []entity.Tile,
	fanOut *int64,
	multiplierOut *int64,
) float64 {
	if s.engine.config.WaitFanMode == "copies" {
		fan, multiplier, bestFan, bestMultiplier := s.engine.waitValue(observation, tiles, melds, waits)
		*fanOut = bestFan
		*multiplierOut = bestMultiplier
		return s.fanPayoff(fan, multiplier)
	}
	fan, multiplier, _ := s.engine.bestWaitFan(s.engine.rules, observation, tiles, melds, waits)
	*fanOut = fan
	*multiplierOut = multiplier
	return s.fanPayoff(float64(fan), float64(multiplier))
}

func (s *decisionSession) fanPayoff(fan, multiplier float64) float64 {
	return s.engine.config.FanWeight*fan + s.engine.config.WaitPayoutWeight*(multiplier-1)
}

func (s *decisionSession) handValue(observation Observation, tiles []entity.Tile, melds []entity.Meld) float64 {
	assessment := s.engine.assess13(observation, tiles, melds)
	score, _, _ := s.offenseValue(observation, tiles, melds, assessment)
	return score
}

func (s *decisionSession) selfKongValue(option entity.ClaimOption) (float64, bool) {
	observation := s.observation
	if !option.Tile.Valid() {
		return 0, false
	}
	switch option.Kind {
	case constant.ClaimKindConcealedKong:
		if len(observation.OwnMelds) >= meldLimit || tileCount(observation.OwnTiles, option.Tile) < 4 {
			return 0, false
		}
		hand, ok := removeTiles(observation.OwnTiles, option.Tile, 4)
		if !ok {
			return 0, false
		}
		melds := append(copyMelds(observation.OwnMelds), entity.Meld{
			Kind:     constant.MeldKindKongConcealed,
			Tiles:    []entity.Tile{option.Tile, option.Tile, option.Tile, option.Tile},
			FromSeat: -1,
		})
		payment := s.engine.kongPayment(observation, constant.MeldKindKongConcealed, -1)
		return float64(payment) + s.kongReplacementValue(observation, hand, melds, true), true
	case constant.ClaimKindAddedKong:
		index := -1
		for meldIndex, meld := range observation.OwnMelds {
			if meld.Kind == constant.MeldKindPong && len(meld.Tiles) > 0 && meld.Tiles[0].Equal(option.Tile) {
				index = meldIndex
				break
			}
		}
		if index < 0 || tileCount(observation.OwnTiles, option.Tile) == 0 {
			return 0, false
		}
		hand, ok := removeOneTile(observation.OwnTiles, option.Tile)
		if !ok {
			return 0, false
		}
		melds := copyMelds(observation.OwnMelds)
		melds[index].Kind = constant.MeldKindKongAdded
		melds[index].Tiles = append(append([]entity.Tile{}, melds[index].Tiles...), option.Tile)
		payment := s.engine.kongPayment(observation, constant.MeldKindKongAdded, -1)
		notRobbed := float64(payment) + s.kongReplacementValue(observation, hand, melds, true)
		robProbability, loss := s.safety().robRisk(option.Tile)
		var robbedValue float64
		if s.engine.config.Kong.ExactRob && s.engine.rules != nil {
			robProbability, loss = s.safety().robStrike(option.Tile)
			robbedValue = s.handValue(observation, hand, observation.OwnMelds) - loss
		} else {
			robbedValue = s.handValue(observation, hand, observation.OwnMelds) -
				loss*(1+s.engine.config.KongRiskAverse)
		}
		value := (1-robProbability)*notRobbed + robProbability*robbedValue
		return value, true
	}
	return 0, false
}

func (s *decisionSession) directKongValue(option entity.ClaimOption) (float64, bool) {
	observation := s.observation
	if len(observation.OwnMelds) >= meldLimit || !option.Tile.Valid() {
		return 0, false
	}
	hand, ok := removeTiles(observation.OwnTiles, option.Tile, 3)
	if !ok {
		return 0, false
	}
	melds := append(copyMelds(observation.OwnMelds), entity.Meld{
		Kind:     constant.MeldKindKongExposed,
		Tiles:    []entity.Tile{option.Tile, option.Tile, option.Tile, option.Tile},
		FromSeat: option.FromSeat,
	})
	payment := s.engine.kongPayment(observation, constant.MeldKindKongExposed, option.FromSeat)
	return float64(payment) + s.kongReplacementValue(observation, hand, melds, true), true
}

func (s *decisionSession) pongValue(option entity.ClaimOption) (float64, bool) {
	observation := s.observation
	if len(observation.OwnMelds) >= meldLimit || !option.Tile.Valid() {
		return 0, false
	}
	hand, ok := removeTiles(observation.OwnTiles, option.Tile, 2)
	if !ok {
		return 0, false
	}
	melds := append(copyMelds(observation.OwnMelds), entity.Meld{
		Kind:     constant.MeldKindPong,
		Tiles:    []entity.Tile{option.Tile, option.Tile, option.Tile},
		FromSeat: option.FromSeat,
	})
	tempo := s.pongTempoBonus(option.FromSeat)
	if s.engine.config.Claim.RebuildPostClaim {
		post := postClaimObservation(observation, hand, melds, option)
		session := *s
		session.observation = post
		session.sampler = newSafetySamplerWithRules(s.ctx, post, s.engine.config, s.engine.rules, "post-claim")
		best := session.chooseDiscard(post, hand, melds)
		if !best.tile.Valid() {
			return 0, false
		}
		return best.score + tempo + s.patternPongBonus(hand, melds, best.tile), true
	}
	best := s.chooseDiscard(observation, hand, melds)
	if !best.tile.Valid() {
		return 0, false
	}
	return best.score + tempo + s.patternPongBonus(hand, melds, best.tile), true
}

func (s *decisionSession) patternPongBonus(tiles []entity.Tile, melds []entity.Meld, discard entity.Tile) float64 {
	config := s.engine.config
	bonus := config.Claim.PatternPongBonus
	if !config.EnablePatternPayout || bonus <= 0 {
		return 0
	}
	observation := s.observation
	remaining, ok := removeOneTile(tiles, discard)
	if !ok {
		return 0
	}
	assessment := s.engine.assessLight(observation, remaining, melds)
	if len(melds) == meldLimit && assessment.Ting {
		return bonus
	}
	pass := s.engine.patternPayoutInfo(
		observation,
		observation.OwnTiles,
		observation.OwnMelds,
		s.engine.assessLight(observation, observation.OwnTiles, observation.OwnMelds),
	)
	if pass.route == patternRouteSevenPairs {
		return 0
	}
	post := s.engine.patternPayoutInfo(observation, remaining, melds, assessment)
	if post.route == patternRouteTriplet {
		return bonus
	}
	return 0
}

func (s *decisionSession) pongTempoBonus(fromSeat int) float64 {
	config, observation := s.engine.config, s.observation
	bonus := config.ClaimTempoBonus
	if config.Claim.SkippedDrawWeight == 0 || observation.WallRemaining <= 0 ||
		fromSeat < 0 || fromSeat >= constant.SeatCount || observation.Seat < 0 ||
		observation.Seat >= constant.SeatCount || fromSeat == observation.Seat {
		return bonus
	}

	// Without the pong, intervening active players draw before our next turn.
	skipped := 0
	for seat := (fromSeat + 1) % constant.SeatCount; seat != observation.Seat; seat = (seat + 1) % constant.SeatCount {
		if !observation.Won[seat] {
			skipped++
		}
	}
	return bonus + config.Claim.SkippedDrawWeight*float64(min(skipped, observation.WallRemaining))
}

func postClaimObservation(
	observation Observation,
	hand []entity.Tile,
	melds []entity.Meld,
	option entity.ClaimOption,
) Observation {
	post := observation
	post.Phase = constant.HandPhasePlaying
	post.ActingSeat = observation.Seat
	post.OwnTiles = append([]entity.Tile{}, hand...)
	post.OwnMelds = copyMelds(melds)
	post.Melds[observation.Seat] = copyMelds(melds)
	post.OwnDrawn = nil
	post.OwnAfterKong = false
	post.CurrentClaimWindow = nil
	post.TurnOptions = nil
	if option.FromSeat >= 0 && option.FromSeat < constant.SeatCount && option.FromSeat != observation.Seat {
		post.Discards[option.FromSeat] = removeRiverTile(post.Discards[option.FromSeat], option.Tile)
		if post.LastDiscard != nil && post.LastDiscard.Seat == option.FromSeat &&
			post.LastDiscard.Tile.Equal(option.Tile) {
			post.LastDiscard = nil
		}
	}
	return post
}

func removeRiverTile(tiles []entity.Tile, target entity.Tile) []entity.Tile {
	if count := tileCount(tiles, target); count == 0 {
		return tiles
	}
	removed := false
	result := make([]entity.Tile, 0, len(tiles))
	for index := len(tiles) - 1; index >= 0; index-- {
		if !removed && tiles[index].Equal(target) {
			removed = true
			continue
		}
		result = append(result, tiles[index])
	}
	for left, right := 0, len(result)-1; left < right; left, right = left+1, right-1 {
		result[left], result[right] = result[right], result[left]
	}
	return result
}

func (s *decisionSession) kongReplacementValue(observation Observation, hand []entity.Tile, melds []entity.Meld, afterKong bool) float64 {
	if len(hand) == 0 {
		return 0
	}
	if s.engine.config.Kong.ConditionedReplacement {
		if value, ok := s.conditionedKongReplacement(observation, hand, melds, afterKong); ok {
			return value
		}
	}
	return s.uniformKongReplacement(observation, hand, melds, afterKong)
}

func (s *decisionSession) conditionedKongReplacement(
	observation Observation,
	hand []entity.Tile,
	melds []entity.Meld,
	afterKong bool,
) (float64, bool) {
	sampler := s.safety()
	if len(sampler.sets) == 0 {
		return 0, false
	}
	rng := rand.New(rand.NewSource(decisionSeed(observation, "kong-replacement")))
	samples := s.engine.config.Budget.KongSamples
	total := 0.0
	count := 0
	for sample := 0; sample < samples; sample++ {
		if s.expired() {
			break
		}
		wall, ok := pimcWall(observation, sampler.sets[sample%len(sampler.sets)], rng)
		if !ok || len(wall) == 0 {
			continue
		}
		drawn := wall[0]
		post := append(append([]entity.Tile{}, hand...), drawn)
		total += s.postDrawOffense(observation, post, melds, drawn, afterKong)
		count++
	}
	if count == 0 {
		return 0, false
	}
	return total / float64(count), true
}

func (s *decisionSession) uniformKongReplacement(
	observation Observation,
	hand []entity.Tile,
	melds []entity.Meld,
	afterKong bool,
) float64 {
	pool := physicalUnseen(observation)
	if len(pool) == 0 {
		return 0
	}
	rng := rand.New(rand.NewSource(decisionSeed(observation, "kong-replacement")))
	samples := s.engine.config.Budget.KongSamples
	total := 0.0
	count := 0
	for sample := 0; sample < samples; sample++ {
		if s.expired() {
			break
		}
		drawn := pool[rng.Intn(len(pool))]
		post := append(append([]entity.Tile{}, hand...), drawn)
		total += s.postDrawOffense(observation, post, melds, drawn, afterKong)
		count++
	}
	if count == 0 {
		return 0
	}
	return total / float64(count)
}

func (s *decisionSession) postDrawOffense(
	observation Observation,
	tiles []entity.Tile,
	melds []entity.Meld,
	drawn entity.Tile,
	afterKong bool,
) float64 {
	trackDraw := s.engine.config.EnableLiveWaitValue || s.engine.config.EnablePatternTargets
	if trackDraw {
		observation = projectReplacementDraw(observation, tiles, melds, drawn)
	}
	if !observation.OwnHasDingque ||
		!hasDingqueTiles(observation.OwnDingqueSuit, tiles, melds) {
		if drawn.Valid() && canWinShape(tiles, len(melds)) {
			win := evaluateSyntheticWinInput(s.engine.rules, observation, tiles, melds, value.WinInput{
				Tile:      drawn,
				SelfDraw:  true,
				AfterKong: afterKong,
				LastTile:  trackDraw && observation.WallRemaining == 0,
			})
			if win != nil {
				return float64(win.Multiplier) * float64(len(activeOpponents(observation)))
			}
		}
	}
	if !s.engine.config.Kong.FullContinuation && !s.engine.config.Kong.PostKongDanger {
		best := pigPenalty
		for _, candidate := range uniqueTiles(tiles) {
			remaining, ok := removeOneTile(tiles, candidate)
			if !ok {
				continue
			}
			assessment := s.engine.assessLight(observation, remaining, melds)
			if score := s.lightOffense(assessment); score > best {
				best = score
			}
		}
		return best
	}
	return s.continuedPostDrawOffense(observation, tiles, melds, afterKong)
}

func projectReplacementDraw(observation Observation, tiles []entity.Tile, melds []entity.Meld, drawn entity.Tile) Observation {
	if window := observation.CurrentClaimWindow; window != nil && len(melds) > len(observation.OwnMelds) &&
		window.FromSeat >= 0 && window.FromSeat < constant.SeatCount {
		observation.Discards[window.FromSeat] = removeRiverTile(observation.Discards[window.FromSeat], window.Tile)
	}
	observation.OwnTiles = tiles
	observation.OwnMelds = melds
	observation.OwnDrawn = &drawn
	observation.Melds[observation.Seat] = melds
	observation.WallRemaining = max(0, observation.WallRemaining-1)
	return observation
}

func (s *decisionSession) continuedPostDrawOffense(
	observation Observation,
	tiles []entity.Tile,
	melds []entity.Meld,
	afterKong bool,
) float64 {
	type candidate struct {
		tile       entity.Tile
		assessment handAssessment
		score      float64
	}
	candidates := make([]candidate, 0, len(tiles))
	for _, current := range uniqueTiles(tiles) {
		remaining, ok := removeOneTile(tiles, current)
		if !ok {
			continue
		}
		assessment := s.engine.assessLight(observation, remaining, melds)
		candidates = append(candidates, candidate{
			tile:       current,
			assessment: assessment,
			score:      s.lightOffense(assessment),
		})
	}
	if len(candidates) == 0 {
		return pigPenalty
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return kindIndex(candidates[i].tile) < kindIndex(candidates[j].tile)
	})
	limit := s.engine.config.Kong.TopCandidates
	if limit > len(candidates) {
		limit = len(candidates)
	}
	var sampler *safetySampler
	if s.engine.config.Kong.PostKongDanger {
		sampler = s.safety()
	}
	best := pigPenalty
	for index := 0; index < limit; index++ {
		remaining, ok := removeOneTile(tiles, candidates[index].tile)
		if !ok {
			continue
		}
		assessment := candidates[index].assessment
		score := candidates[index].score
		if s.engine.config.Kong.FullContinuation {
			s.engine.assignUkeire(observation, remaining, melds, &assessment)
			score, _, _ = s.offenseValue(observation, remaining, melds, assessment)
		}
		if sampler != nil {
			score -= s.engine.config.DefenseWeight * sampler.dangerAfterKong(candidates[index].tile, afterKong)
		}
		if score > best {
			best = score
		}
	}
	return best
}

func removeTiles(tiles []entity.Tile, target entity.Tile, count int) ([]entity.Tile, bool) {
	if count <= 0 || tileCount(tiles, target) < count {
		return nil, false
	}
	remaining := append([]entity.Tile{}, tiles...)
	for removed := 0; removed < count; removed++ {
		next, ok := removeOneTile(remaining, target)
		if !ok {
			return nil, false
		}
		remaining = next
	}
	return remaining, true
}
