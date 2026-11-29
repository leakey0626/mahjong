package bot

import (
	"math/rand"
	"sort"

	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

func (s *decisionSession) lookaheadChoose(
	observation Observation,
	options []discardOption,
	best discardOption,
) (discardOption, bool) {
	config := s.engine.config.Lookahead
	if !config.Enabled || s.endgameFor(observation) || len(options) < 2 || !best.tile.Valid() {
		return discardOption{}, false
	}
	sampler := s.safety()
	if len(sampler.sets) == 0 {
		return discardOption{}, false
	}
	candidates := make([]discardOption, 0, config.TopCandidates)
	candidates = append(candidates, best)
	for _, option := range options {
		if len(candidates) >= config.TopCandidates {
			break
		}
		if option.tile.Equal(best.tile) || option.score < best.score-config.TieWindow {
			continue
		}
		duplicate := false
		for _, existing := range candidates {
			if existing.tile.Equal(option.tile) {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		candidates = append(candidates, option)
	}
	if len(candidates) < 2 {
		return discardOption{}, false
	}
	samples := config.Samples
	if samples > len(sampler.sets) {
		samples = len(sampler.sets)
	}
	if samples <= 0 {
		return discardOption{}, false
	}
	totals := make([]float64, len(candidates))
	used := 0
	baseSeed := decisionSeed(observation, "lookahead")
	for sample := 0; sample < samples; sample++ {
		if s.expired() {
			break
		}
		rng := rand.New(rand.NewSource(baseSeed + int64(sample+1)*104729))
		wall, ok := pimcWall(observation, sampler.sets[sample], rng)
		if !ok || len(wall) == 0 {
			continue
		}
		drawn := wall[0]
		for index := range candidates {
			if s.expired() {
				break
			}
			remaining, removed := removeOneTile(observation.OwnTiles, candidates[index].tile)
			if !removed {
				continue
			}
			loss := s.lookaheadLoss(sampler, candidates[index].tile, observation.OwnAfterKong)
			post := append(append([]entity.Tile{}, remaining...), drawn)
			totals[index] += s.bestPostDrawValue(observation, post, observation.OwnMelds, drawn) - loss
		}
		used++
	}
	if used == 0 {
		return discardOption{}, false
	}
	bestIndex := 0
	bestValue := totals[0] / float64(used)
	tied := []int{0}
	for index := 1; index < len(candidates); index++ {
		value := totals[index] / float64(used)
		switch {
		case value > bestValue+1e-9:
			bestIndex = index
			bestValue = value
			tied = append(tied[:0], index)
		case value > bestValue-1e-9:
			tied = append(tied, index)
		}
	}
	if len(tied) > 1 && config.TieRandomization {
		bestIndex = tied[tieChoice(observation, len(tied))]
	}
	return candidates[bestIndex], true
}

func (s *decisionSession) lookaheadLoss(sampler *safetySampler, tile entity.Tile, afterKong bool) float64 {
	if sampler.rules != nil {
		return sampler.exactDiscardLoss(tile, afterKong).mean
	}
	return s.engine.config.DefenseWeight * sampler.dangerAfterKong(tile, afterKong)
}

func (s *decisionSession) bestPostDrawValue(
	observation Observation,
	tiles []entity.Tile,
	melds []entity.Meld,
	drawn entity.Tile,
) float64 {
	if !observation.OwnHasDingque || !hasDingqueTiles(observation.OwnDingqueSuit, tiles, melds) {
		if drawn.Valid() && canWinShape(tiles, len(melds)) {
			win := evaluateSyntheticWinInput(s.engine.rules, observation, tiles, melds, value.WinInput{
				Tile:     drawn,
				SelfDraw: true,
			})
			if win != nil {
				return float64(win.Multiplier) * float64(len(activeOpponents(observation)))
			}
		}
	}
	return s.bestDiscardValue(observation, tiles, melds, s.engine.config.Lookahead.TopCandidates)
}

func (s *decisionSession) bestDiscardValue(
	observation Observation,
	tiles []entity.Tile,
	melds []entity.Meld,
	limit int,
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
	if limit > len(candidates) {
		limit = len(candidates)
	}
	best := pigPenalty
	for index := 0; index < limit; index++ {
		remaining, ok := removeOneTile(tiles, candidates[index].tile)
		if !ok {
			continue
		}
		assessment := candidates[index].assessment
		assessment.Ukeire = s.engine.ukeireOf(remaining, melds, assessment, observation)
		score, _, _ := s.offenseValue(observation, remaining, melds, assessment)
		if score > best {
			best = score
		}
	}
	return best
}

func tieChoice(observation Observation, size int) int {
	if size <= 1 {
		return 0
	}
	rng := rand.New(rand.NewSource(decisionSeed(observation, "lookahead-tie")))
	return rng.Intn(size)
}
