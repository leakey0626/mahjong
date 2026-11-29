package bot

import (
	"context"
	"hash/fnv"
	"math"
	"math/rand"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
)

type sampleReady [constant.SeatCount][tileKindCount]bool

type sampledHolding struct {
	counts      [tileKindCount]int
	winEligible bool
}

type safetySampler struct {
	observation  Observation
	config       Config
	rules        rule.Engine
	active       []int
	threat       [constant.SeatCount]float64
	sets         [][constant.SeatCount][]entity.Tile
	valid        []bool
	discarded    [constant.SeatCount][tileKindCount]int
	meldSuits    [constant.SeatCount][constant.SuitCount + 1]int
	suitDiscard  [constant.SeatCount][constant.SuitCount + 1]int
	discardCount [constant.SeatCount]int
	ready        []sampleReady
	readyBuilt   bool
	holdings     [][constant.SeatCount]sampledHolding
}

func newSafetySampler(ctx context.Context, observation Observation, config Config, salt string) *safetySampler {
	return newSafetySamplerWithRules(ctx, observation, config, nil, salt)
}

func newSafetySamplerWithRules(
	ctx context.Context,
	observation Observation,
	config Config,
	rules rule.Engine,
	salt string,
) *safetySampler {
	sampler := &safetySampler{observation: observation, config: config, rules: rules}
	informed := dangerSampling(config) == "informed"
	progress := 1 - float64(observation.WallRemaining)/float64(constant.WallSize)
	for seat := 0; seat < constant.SeatCount; seat++ {
		if seat == observation.Seat || observation.Won[seat] {
			continue
		}
		sampler.active = append(sampler.active, seat)
		prior := 0.08 +
			float64(len(observation.Melds[seat]))*config.ThreatMeldWeight +
			progress*config.ThreatWallWeight +
			float64(len(observation.Discards[seat]))*config.ThreatDiscardWeight
		if prior > config.ThreatCap {
			prior = config.ThreatCap
		}
		sampler.threat[seat] = prior
		if !informed || len(observation.DiscardHistory) == 0 {
			for _, tile := range observation.Discards[seat] {
				sampler.recordDiscard(seat, tile)
			}
			if !informed {
				sampler.discardCount[seat] = len(observation.Discards[seat])
			}
		}
		for _, meld := range observation.Melds[seat] {
			for _, tile := range meld.Tiles {
				if tile.Valid() {
					sampler.meldSuits[seat][tile.Suit]++
				}
			}
		}
	}
	if informed {
		for _, discard := range observation.DiscardHistory {
			seat := discard.Seat
			if seat >= 0 && seat < constant.SeatCount &&
				(!observation.SeatHasDingque[seat] || discard.Tile.Suit != observation.SeatDingqueSuit[seat]) {
				sampler.recordDiscard(seat, discard.Tile)
			}
		}
	}
	if len(sampler.active) == 0 {
		return sampler
	}
	pool := physicalUnseen(observation)
	rng := rand.New(rand.NewSource(decisionSeed(observation, salt)))
	samples := config.Budget.SafetySamples
	sampler.sets = make([][constant.SeatCount][]entity.Tile, 0, samples)
	sampler.valid = make([]bool, 0, samples)
	if informed {
		sampler.sampleInformed(ctx, rng, pool)
		return sampler
	}
	conditioned := dangerSampling(config) == "conditioned"
	for sample := 0; sample < samples; sample++ {
		if ctx.Err() != nil {
			break
		}
		local := append([]entity.Tile{}, pool...)
		var hands [constant.SeatCount][]entity.Tile
		valid := true
		for _, seat := range sampler.active {
			size := constant.HandSize - 3*len(observation.Melds[seat])
			if size <= 0 {
				continue
			}
			if conditioned {
				hands[seat] = sampler.conditionedHand(rng, &local, seat, size)
				if len(hands[seat]) < size {
					valid = false
				}
				continue
			}
			dingque := observation.SeatDingqueSuit[seat]
			hasDingque := observation.SeatHasDingque[seat]
			hand := make([]entity.Tile, 0, size)
			for attempts := 0; len(hand) < size && len(local) > 0 && attempts <= len(local)*4; attempts++ {
				pick := rng.Intn(len(local))
				if hasDingque && local[pick].Suit == dingque {
					continue
				}
				hand = append(hand, local[pick])
				local[pick] = local[len(local)-1]
				local = local[:len(local)-1]
			}
			hands[seat] = hand
		}
		sampler.sets = append(sampler.sets, hands)
		sampler.valid = append(sampler.valid, valid)
	}
	return sampler
}

func (s *safetySampler) recordDiscard(seat int, tile entity.Tile) {
	if tile.Valid() {
		s.discarded[seat][kindIndex(tile)]++
		s.suitDiscard[seat][tile.Suit]++
		s.discardCount[seat]++
	}
}

func (s *safetySampler) conditionedHand(rng *rand.Rand, local *[]entity.Tile, seat, size int) []entity.Tile {
	dingque := s.observation.SeatDingqueSuit[seat]
	hasDingque := s.observation.SeatHasDingque[seat]
	hand := make([]entity.Tile, 0, size)
	for len(hand) < size {
		total := 0.0
		for _, tile := range *local {
			if hasDingque && tile.Suit == dingque {
				continue
			}
			total += s.sampleWeight(seat, tile)
		}
		if total <= 0 {
			break
		}
		target := rng.Float64() * total
		pick := -1
		for index, tile := range *local {
			if hasDingque && tile.Suit == dingque {
				continue
			}
			target -= s.sampleWeight(seat, tile)
			if target <= 0 {
				pick = index
				break
			}
		}
		if pick < 0 {
			for index, tile := range *local {
				if hasDingque && tile.Suit == dingque {
					continue
				}
				pick = index
			}
		}
		if pick < 0 {
			break
		}
		hand = append(hand, (*local)[pick])
		(*local)[pick] = (*local)[len(*local)-1]
		*local = (*local)[:len(*local)-1]
	}
	return hand
}

func (s *safetySampler) sampleWeight(seat int, tile entity.Tile) float64 {
	if !tile.Valid() {
		return 0
	}
	weight := 1.0
	danger := s.config.Danger
	kind := kindIndex(tile)
	if s.discarded[seat][kind] > 0 {
		weight *= 1 - danger.DiscardSameKindPenalty
	}
	if discards := s.discardCount[seat]; discards > 0 {
		share := float64(s.suitDiscard[seat][tile.Suit]) / float64(discards)
		weight *= 1 - danger.DiscardSuitPenalty*share
	}
	if s.meldSuits[seat][tile.Suit] > 0 {
		weight *= 1 + danger.MeldSuitBoost
	}
	if weight < danger.MinSampleWeight {
		weight = danger.MinSampleWeight
	}
	return weight
}

func dangerModel(config Config) string {
	if config.Danger.Model == "" {
		return "max"
	}
	return config.Danger.Model
}

func dangerSampling(config Config) string {
	if config.Danger.Sampling == "" {
		return "uniform"
	}
	return config.Danger.Sampling
}

func physicalUnseen(observation Observation) []entity.Tile {
	visible := visibleCounts(observation)
	pool := make([]entity.Tile, 0, constant.WallSize)
	for kind := 0; kind < tileKindCount; kind++ {
		for count := visible[kind]; count < constant.CopiesPerTile; count++ {
			pool = append(pool, kindTile(kind))
		}
	}
	return pool
}

func decisionSeed(observation Observation, salt string) int64 {
	hash := fnv.New64a()
	writeString := func(value string) {
		_, _ = hash.Write([]byte(value))
		_, _ = hash.Write([]byte{0})
	}
	writeString(observation.HandId)
	writeString(salt)
	writeString(string(rune(observation.Seat + 1)))
	writeString(string(rune(observation.TurnSeq)))
	if observation.CurrentClaimWindow != nil {
		writeString(observation.CurrentClaimWindow.WindowId)
	}
	return int64(hash.Sum64())
}

func (s *safetySampler) opponentReady(seat int, hand []entity.Tile, tile entity.Tile) bool {
	if !tile.Valid() || len(hand) == 0 {
		return false
	}
	melds := s.observation.Melds[seat]
	if s.observation.SeatHasDingque[seat] {
		dingque := s.observation.SeatDingqueSuit[seat]
		if dingque == tile.Suit || (dangerSampling(s.config) == "informed" && hasDingqueTiles(dingque, hand, melds)) {
			return false
		}
	}
	concealed := append(append([]entity.Tile{}, hand...), tile)
	return canWinShape(concealed, len(melds))
}

func (s *safetySampler) danger(tile entity.Tile) float64 {
	return s.dangerAfterKong(tile, false)
}

func (s *safetySampler) dangerAfterKong(tile entity.Tile, afterKong bool) float64 {
	if s.rules != nil {
		threshold := s.config.Danger.ExactWallThreshold
		if dangerModel(s.config) == "exact" ||
			(threshold > 0 && s.observation.WallRemaining <= threshold) {
			return s.exactDanger(tile, afterKong)
		}
	}
	return s.maxDanger(tile)
}

func (s *safetySampler) maxDanger(tile entity.Tile) float64 {
	if !tile.Valid() || len(s.sets) == 0 {
		return 0
	}
	s.ensureHoldings()
	kind := kindIndex(tile)
	payoutScale := s.config.Danger.PayoutScale
	var (
		bestWinRate      float64
		bestThreat       float64
		bestSeat         = -1
		bestPayoutFactor = 1.0
		bestScore        = -1.0
		pongRisk         float64
		kongRisk         float64
	)
	for _, seat := range s.active {
		if s.observation.SeatHasDingque[seat] && s.observation.SeatDingqueSuit[seat] == tile.Suit {
			continue
		}
		wins := 0
		var multiplierSum int64
		holdsPair := 0
		holdsTriplet := 0
		meldCount := len(s.observation.Melds[seat])
		winningSize := sevenPairsTileCount - 3*meldCount
		for sample := range s.holdings {
			hand := &s.holdings[sample][seat]
			held := hand.counts[kind]
			if hand.winEligible {
				hand.counts[kind]++
				if canWinCounts(&hand.counts, winningSize, meldCount) {
					wins++
					if payoutScale > 0 {
						multiplierSum += s.sampleMultiplier(seat, sample, tile)
					}
				}
				hand.counts[kind]--
			}
			if held >= 2 {
				holdsPair++
			}
			if held >= 3 {
				holdsTriplet++
			}
		}
		total := float64(len(s.sets))
		rate := float64(wins) / total
		if payoutScale > 0 {
			factor := 1.0
			if wins > 0 {
				if mean := float64(multiplierSum) / float64(wins); mean > 1 {
					factor = 1 + payoutScale*math.Log2(mean)
				}
			}
			if score := rate * s.threat[seat] * factor; score > bestScore {
				bestScore = score
				bestWinRate = rate
				bestThreat = s.threat[seat]
				bestSeat = seat
				bestPayoutFactor = factor
			}
		} else if rate > bestWinRate {
			bestWinRate = rate
			bestThreat = s.threat[seat]
			bestSeat = seat
		}
		if rate := float64(holdsPair) / total; rate > pongRisk {
			pongRisk = rate
		}
		if rate := float64(holdsTriplet) / total; rate > kongRisk {
			kongRisk = rate
		}
	}
	value := bestWinRate * bestThreat * s.config.ThreatMultiplier
	if payoutScale > 0 {
		value *= bestPayoutFactor
	}
	if dangerSampling(s.config) != "informed" || s.observation.WallRemaining > 0 {
		value += pongRisk*s.config.Danger.PongRiskWeight + kongRisk*s.config.Danger.KongRiskWeight
	}
	for _, seat := range s.active {
		if s.discarded[seat][kind] > 0 {
			value *= 0.85
			break
		}
	}
	if tile.Rank == constant.RankMin || tile.Rank == constant.RankMax {
		value *= 0.85
	}
	for _, seat := range s.active {
		if s.meldSuits[seat][tile.Suit] > 0 {
			value *= 1.1
			break
		}
	}
	return s.applyReadMultipliers(value, bestSeat, tile)
}

func (s *safetySampler) sampleMultiplier(seat, sample int, tile entity.Tile) int64 {
	hand := make([]entity.Tile, 0, len(s.sets[sample][seat])+1)
	hand = append(hand, s.sets[sample][seat]...)
	hand = append(hand, tile)
	return ruleFanMultiplier(heuristicFan(hand, s.observation.Melds[seat]))
}

func (s *safetySampler) ensureHoldings() {
	if s.holdings != nil {
		return
	}
	s.holdings = make([][constant.SeatCount]sampledHolding, len(s.sets))
	informed := dangerSampling(s.config) == "informed"
	for _, seat := range s.active {
		melds := s.observation.Melds[seat]
		dingque := s.observation.SeatDingqueSuit[seat]
		checkDingque := informed && s.observation.SeatHasDingque[seat]
		handSize := constant.HandSize - 3*len(melds)
		for sample := range s.sets {
			hand := s.sets[sample][seat]
			winEligible := len(hand) > 0 && len(hand) == handSize
			if winEligible && checkDingque {
				winEligible = !hasDingqueTiles(dingque, hand, melds)
			}
			s.holdings[sample][seat] = sampledHolding{counts: countKinds(hand), winEligible: winEligible}
		}
	}
}

func (s *safetySampler) sujiSafe(seat int, tile entity.Tile) bool {
	if !tile.Valid() || seat < 0 || seat >= constant.SeatCount {
		return false
	}
	for _, discard := range s.observation.Discards[seat] {
		if !discard.Valid() || discard.Suit != tile.Suit {
			continue
		}
		diff := int(discard.Rank) - int(tile.Rank)
		if diff == 3 || diff == -3 {
			return true
		}
	}
	return false
}

func (s *safetySampler) applyReadMultipliers(value float64, sujiSeat int, tile entity.Tile) float64 {
	if value == 0 || !tile.Valid() {
		return value
	}
	danger := s.config.Danger
	if danger.SujiPenalty > 0 && s.sujiSafe(sujiSeat, tile) {
		value *= 1 - danger.SujiPenalty
	}
	if danger.VisibleWallPenalty > 0 && visibleCounts(s.observation)[kindIndex(tile)] >= 3 {
		value *= 1 - danger.VisibleWallPenalty
	}
	if danger.ProgressWeight > 0 {
		progress := 1 - float64(s.observation.WallRemaining)/float64(constant.WallSize)
		if progress < 0 {
			progress = 0
		}
		if progress > 1 {
			progress = 1
		}
		value *= 1 + danger.ProgressWeight*progress
	}
	return value
}

type exactLossResult struct {
	hitRate  float64
	mean     float64
	max      float64
	seatMean [constant.SeatCount]float64
}

func (s *safetySampler) exactDiscardLoss(tile entity.Tile, afterKong bool) exactLossResult {
	var result exactLossResult
	if !tile.Valid() || len(s.sets) == 0 || s.rules == nil {
		return result
	}
	s.ensureReady()
	kind := kindIndex(tile)
	used := 0
	for index, set := range s.sets {
		if !s.valid[index] {
			continue
		}
		used++
		loss := 0.0
		for _, seat := range s.active {
			if !s.ready[index][seat][kind] {
				continue
			}
			observation := s.opponentObservation(seat, set[seat])
			win := evaluateSyntheticWinInput(s.rules, observation, set[seat], s.observation.Melds[seat],
				value.WinInput{Tile: tile, FromSeat: s.observation.Seat, AfterKong: afterKong})
			if win == nil {
				continue
			}
			multiplier := float64(win.Multiplier)
			loss += multiplier
			result.seatMean[seat] += multiplier
		}
		if loss > 0 {
			result.hitRate++
		}
		if loss > result.max {
			result.max = loss
		}
		result.mean += loss
	}
	if used == 0 {
		return exactLossResult{}
	}
	result.hitRate /= float64(used)
	result.mean /= float64(used)
	for seat := 0; seat < constant.SeatCount; seat++ {
		result.seatMean[seat] /= float64(used)
	}
	return result
}

func (s *safetySampler) exactDanger(tile entity.Tile, afterKong bool) float64 {
	if !tile.Valid() || len(s.sets) == 0 {
		return 0
	}
	loss := s.exactDiscardLoss(tile, afterKong)
	value := loss.mean
	if s.config.Danger.ThreatFeatures {
		value = 0
		progress := 1 - float64(s.observation.WallRemaining)/float64(constant.WallSize)
		for _, seat := range s.active {
			factor := 1 +
				s.config.ThreatMeldWeight*float64(len(s.observation.Melds[seat])) +
				s.config.ThreatDiscardWeight*float64(len(s.observation.Discards[seat])) +
				s.config.ThreatWallWeight*progress
			if factor < 0.5 {
				factor = 0.5
			}
			if factor > 2 {
				factor = 2
			}
			value += loss.seatMean[seat] * factor
		}
	}
	value *= s.config.Danger.ExactScale
	pongRisk, kongRisk := s.claimRisks(tile)
	value += pongRisk*s.config.Danger.PongRiskWeight + kongRisk*s.config.Danger.KongRiskWeight
	return s.applyReadMultipliers(value, -1, tile)
}

func (s *safetySampler) claimRisks(tile entity.Tile) (float64, float64) {
	if !tile.Valid() || len(s.sets) == 0 {
		return 0, 0
	}
	if dangerSampling(s.config) == "informed" && s.observation.WallRemaining == 0 {
		return 0, 0
	}
	var pongRisk, kongRisk float64
	for _, seat := range s.active {
		if s.observation.SeatHasDingque[seat] && s.observation.SeatDingqueSuit[seat] == tile.Suit {
			continue
		}
		holdsPair := 0
		holdsTriplet := 0
		used := 0
		for index, set := range s.sets {
			if !s.valid[index] {
				continue
			}
			used++
			held := tileCount(set[seat], tile)
			if held >= 2 {
				holdsPair++
			}
			if held >= 3 {
				holdsTriplet++
			}
		}
		if used == 0 {
			continue
		}
		total := float64(used)
		if rate := float64(holdsPair) / total; rate > pongRisk {
			pongRisk = rate
		}
		if rate := float64(holdsTriplet) / total; rate > kongRisk {
			kongRisk = rate
		}
	}
	return pongRisk, kongRisk
}

func (s *safetySampler) ensureReady() {
	if s.readyBuilt {
		return
	}
	s.readyBuilt = true
	if len(s.sets) == 0 {
		return
	}
	s.ready = make([]sampleReady, len(s.sets))
	for index, set := range s.sets {
		if !s.valid[index] {
			continue
		}
		for _, seat := range s.active {
			observation := s.opponentObservation(seat, set[seat])
			for _, wait := range waitsFor(observation, set[seat], s.observation.Melds[seat]) {
				s.ready[index][seat][kindIndex(wait)] = true
			}
		}
	}
}

func (s *safetySampler) opponentObservation(seat int, hand []entity.Tile) Observation {
	observation := s.observation
	observation.Seat = seat
	observation.UserId = int64(10_000 + seat)
	observation.OwnTiles = hand
	observation.OwnMelds = s.observation.Melds[seat]
	observation.OwnDingqueSuit = s.observation.SeatDingqueSuit[seat]
	observation.OwnHasDingque = s.observation.SeatHasDingque[seat]
	observation.CurrentClaimWindow = nil
	observation.TurnOptions = nil
	observation.Won[seat] = false
	return observation
}

func (s *safetySampler) preemptProbability(tile entity.Tile) float64 {
	if !tile.Valid() || len(s.sets) == 0 {
		return 0
	}
	preempted := 0
	fromSeat := -1
	if dangerSampling(s.config) == "informed" && s.observation.CurrentClaimWindow != nil {
		fromSeat = s.observation.CurrentClaimWindow.FromSeat
	}
	for _, set := range s.sets {
		for _, seat := range s.active {
			if seat != fromSeat && s.opponentReady(seat, set[seat], tile) {
				preempted++
				break
			}
		}
	}
	return float64(preempted) / float64(len(s.sets))
}

func (s *safetySampler) robStrike(tile entity.Tile) (float64, float64) {
	if !tile.Valid() || len(s.sets) == 0 || s.rules == nil {
		return 0, 0
	}
	s.ensureReady()
	kind := kindIndex(tile)
	used := 0
	hits := 0
	total := 0.0
	for index, set := range s.sets {
		if !s.valid[index] {
			continue
		}
		used++
		loss := 0.0
		for _, seat := range s.active {
			if !s.ready[index][seat][kind] {
				continue
			}
			observation := s.opponentObservation(seat, set[seat])
			win := evaluateSyntheticWinInput(s.rules, observation, set[seat], s.observation.Melds[seat],
				value.WinInput{Tile: tile, FromSeat: s.observation.Seat, RobKong: true})
			if win == nil {
				continue
			}
			loss += float64(win.Multiplier)
		}
		if loss > 0 {
			hits++
			total += loss
		}
	}
	if used == 0 || hits == 0 {
		return 0, 0
	}
	return float64(hits) / float64(used), total / float64(hits)
}

func (s *safetySampler) robRisk(tile entity.Tile) (float64, float64) {
	if !tile.Valid() || len(s.sets) == 0 {
		return 0, 0
	}
	robbed := 0
	var totalLoss float64
	for _, set := range s.sets {
		loss := int64(0)
		for _, seat := range s.active {
			hand := set[seat]
			if !s.opponentReady(seat, hand, tile) {
				continue
			}
			fan := heuristicFan(append(append([]entity.Tile{}, hand...), tile), s.observation.Melds[seat]) + 1
			loss += ruleFanMultiplier(fan)
		}
		if loss > 0 {
			robbed++
			totalLoss += float64(loss)
		}
	}
	return float64(robbed) / float64(len(s.sets)), totalLoss / float64(len(s.sets))
}

func ruleFanMultiplier(fan int64) int64 {
	if fan <= 0 {
		return 1
	}
	if fan > 62 {
		fan = 62
	}
	return int64(1) << uint(fan-1)
}
