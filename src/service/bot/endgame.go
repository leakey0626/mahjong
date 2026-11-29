package bot

import (
	"math/rand"
)

func (s *decisionSession) endgameChoose(
	observation Observation,
	options []discardOption,
	best discardOption,
) (discardOption, bool) {
	config := s.engine.config.Endgame
	if !s.endgameFor(observation) || config.Mode != "rollout" || len(options) == 0 || !best.tile.Valid() {
		return discardOption{}, false
	}
	sampler := s.safety()
	if len(sampler.sets) == 0 {
		return discardOption{}, false
	}
	candidates := make([]discardOption, 0, config.Candidates)
	add := func(option discardOption) {
		for _, existing := range candidates {
			if existing.tile.Equal(option.tile) {
				return
			}
		}
		candidates = append(candidates, option)
	}
	add(best)
	for _, option := range options {
		if len(candidates) >= config.Candidates {
			break
		}
		if option.assessment.Pig {
			continue
		}
		add(option)
	}
	for _, option := range options {
		if len(candidates) >= config.Candidates {
			break
		}
		add(option)
	}
	if len(candidates) < 2 {
		return discardOption{}, false
	}
	rollouts := config.Rollouts
	if rollouts <= 0 {
		return discardOption{}, false
	}
	baseSeed := decisionSeed(observation, "endgame")
	values := make([]float64, len(candidates))
	used := 0
	for sample := 0; sample < rollouts; sample++ {
		if s.expired() {
			break
		}
		set := sampler.sets[sample%len(sampler.sets)]
		rng := rand.New(rand.NewSource(baseSeed + int64(sample+1)*104729))
		wall, ok := pimcWall(observation, set, rng)
		if !ok {
			continue
		}
		complete := true
		delta := make([]float64, len(candidates))
		for index := range candidates {
			if s.expired() {
				complete = false
				break
			}
			hand, removed := removeOneTile(observation.OwnTiles, candidates[index].tile)
			if !removed {
				continue
			}
			state := newPIMCState(s, set, wall, hand)
			state.claims = config.SimulateClaims
			state.afterDiscard(observation.Seat, candidates[index].tile)
			value, ok := state.runEndgame()
			if !ok {
				complete = false
				break
			}
			delta[index] = value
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
	bestValue := values[0] / float64(used)
	tied := make([]discardOption, 0, len(candidates))
	tied = append(tied, candidates[0])
	for index := 1; index < len(candidates); index++ {
		value := values[index] / float64(used)
		switch {
		case value > bestValue+1e-9:
			bestValue = value
			tied = append(tied[:0], candidates[index])
		case value > bestValue-1e-9:
			tied = append(tied, candidates[index])
		}
	}
	if len(tied) == 1 {
		return tied[0], true
	}
	return s.pickDiscard(tied), true
}
