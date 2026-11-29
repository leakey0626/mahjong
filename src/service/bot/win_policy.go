package bot

import (
	"errors"
	"math"
	"math/rand"
	"sort"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

// WinPolicyConfig controls when the bot may continue instead of accepting a small win.
type WinPolicyConfig struct {
	MinWall                int     `json:"min_wall,omitempty"`
	MaxImmediateMultiplier int64   `json:"max_immediate_multiplier,omitempty"`
	MinUpgradeMultiple     float64 `json:"min_upgrade_multiple,omitempty"`
	MinEdge                float64 `json:"min_edge,omitempty"`
	Rollouts               int     `json:"rollouts,omitempty"`
}

func (c WinPolicyConfig) validate() error {
	if c.MinWall < 0 || c.MinWall > constant.WallSize || c.MaxImmediateMultiplier < 0 ||
		(c.MinUpgradeMultiple != 0 && c.MinUpgradeMultiple <= 1) || c.MinEdge < 0 ||
		math.IsNaN(c.MinUpgradeMultiple) || math.IsInf(c.MinUpgradeMultiple, 0) ||
		math.IsNaN(c.MinEdge) || math.IsInf(c.MinEdge, 0) || (c.Rollouts != 0 && (c.Rollouts < 8 || c.Rollouts > 128)) {
		return errors.New("invalid small win policy")
	}
	return nil
}

func (c WinPolicyConfig) withDefaults() WinPolicyConfig {
	if c.MinWall == 0 {
		c.MinWall = 18
	}
	if c.MaxImmediateMultiplier == 0 {
		c.MaxImmediateMultiplier = 4
	}
	if c.MinUpgradeMultiple == 0 {
		c.MinUpgradeMultiple = 2
	}
	if c.MinEdge == 0 {
		c.MinEdge = 0.5
	}
	if c.Rollouts == 0 {
		c.Rollouts = 32
	}
	return c
}

type winContinuation struct {
	decision Decision
	priority float64
	trials   winTrials
}

type winTrials struct {
	count    int
	upgrades int
	total    float64
	squares  float64
}

func (t *winTrials) record(net float64, upgrade bool) {
	t.count++
	if upgrade {
		t.upgrades++
	}
	t.total += net
	t.squares += net * net
}

func (t winTrials) conservativeValue() float64 {
	if t.count < 8 || t.upgrades*8 < t.count {
		return math.Inf(-1)
	}
	n := float64(t.count)
	mean := t.total / n
	variance := max(0, (t.squares-t.total*t.total/n)/(n-1))
	return mean - math.Sqrt(variance/n)
}

func (s *decisionSession) continueInsteadOfWin(option entity.ClaimOption, window *ObservedClaimWindow) (Decision, bool) {
	policy := s.engine.config.WinPolicy
	if policy == nil || s.engine.rules == nil || option.Multiplier <= 0 || (window != nil && window.RobKong) {
		return Decision{}, false
	}
	config := policy.withDefaults()
	observation := s.observation
	if observation.WallRemaining < config.MinWall || option.Multiplier > config.MaxImmediateMultiplier || s.expired() {
		return Decision{}, false
	}
	if window == nil {
		option.FromSeat = -1
	} else {
		option.FromSeat = window.FromSeat
	}
	immediate := float64(claimPayout(observation, option))
	if immediate <= 0 {
		return Decision{}, false
	}
	upgrade := config.MinUpgradeMultiple * immediate
	candidates := s.winContinuations(window, upgrade)
	if len(candidates) == 0 || s.expired() {
		return Decision{}, false
	}
	physics := s.engine.config
	physics.Budget.SafetySamples = config.Rollouts
	physics.Danger.Sampling = "informed"
	sampler := newSafetySampler(s.ctx, observation, physics, "small-win-hands")
	if len(sampler.sets) != config.Rollouts {
		return Decision{}, false
	}
	seed := decisionSeed(observation, "small-win-wall")
	for sample, hands := range sampler.sets {
		if s.expired() {
			return Decision{}, false
		}
		rng := rand.New(rand.NewSource(seed + int64(sample+1)*104729))
		wall, ok := pimcWall(observation, hands, rng)
		if !ok || len(wall) != observation.WallRemaining {
			return Decision{}, false
		}
		for index := range candidates {
			candidate := &candidates[index]
			state := newPIMCState(s, hands, wall, observation.OwnTiles)
			state.precise = true
			state.claims = true
			net, ok := state.rolloutAfterDecliningWin(candidate.decision, window)
			if !ok {
				return Decision{}, false
			}
			candidate.trials.record(net, state.won[observation.Seat] && net >= upgrade)
		}
	}
	if s.expired() {
		return Decision{}, false
	}
	bestValue := immediate + config.MinEdge
	var best Decision
	for _, candidate := range candidates {
		if value := candidate.trials.conservativeValue(); value > bestValue {
			bestValue, best = value, candidate.decision
		}
	}
	return best, best.Kind != 0
}

func (s *decisionSession) winContinuations(window *ObservedClaimWindow, target float64) []winContinuation {
	observation := s.observation
	visible := remainingCounts(observation)
	if window != nil {
		if s.liveUpgradePriority(observation.OwnTiles, visible, target) > 0 {
			return []winContinuation{{decision: Decision{Kind: TaskKindClaim, ClaimKind: constant.ClaimKindPass, Tile: window.Tile}}}
		}
		return nil
	}
	candidates := make([]winContinuation, 0, len(observation.OwnTiles))
	for _, discard := range s.discardCandidates(observation, observation.OwnTiles, observation.OwnMelds) {
		hand, _ := removeOneTile(observation.OwnTiles, discard)
		if priority := s.liveUpgradePriority(hand, visible, target); priority > 0 {
			candidates = append(candidates, winContinuation{
				decision: Decision{Kind: TaskKindTurn, Tile: discard},
				priority: priority,
			})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].priority > candidates[j].priority })
	return candidates[:min(len(candidates), 2)]
}

func (s *decisionSession) liveUpgradePriority(hand []entity.Tile, remaining [tileKindCount]int, target float64) float64 {
	observation := s.observation
	melds := observation.OwnMelds
	opponents := activeOpponents(observation)
	if len(opponents) == 0 {
		return 0
	}
	var priority float64
	liveCopies := 0
	for _, wait := range waitsFor(observation, hand, melds) {
		copies := remaining[kindIndex(wait)]
		if copies == 0 {
			continue
		}
		full := append(append([]entity.Tile(nil), hand...), wait)
		self := evaluateSyntheticWinInput(s.engine.rules, observation, full, melds, value.WinInput{
			Tile: wait, SelfDraw: true, FromSeat: -1,
		})
		ron := evaluateSyntheticWinInput(s.engine.rules, observation, hand, melds, value.WinInput{
			Tile: wait, FromSeat: opponents[0],
		})
		if self == nil || ron == nil {
			continue
		}
		selfPayout := float64(self.Multiplier) * float64(len(opponents))
		if max(selfPayout, float64(ron.Multiplier)) >= target {
			liveCopies += copies
			priority += float64(copies) * (selfPayout + float64(ron.Multiplier))
		}
	}
	if liveCopies < 2 {
		return 0
	}
	return priority
}

func (st *pimcState) rolloutAfterDecliningWin(decision Decision, window *ObservedClaimWindow) (float64, bool) {
	seat := st.ourSeat
	if window != nil {
		// Exclude our pass from the current win window, while letting other
		// seats win on this discard and leave the continuation immediately.
		st.won[seat] = true
		claim := st.resolveDiscard(window.FromSeat, window.Tile, window.AfterKong, 0)
		st.won[seat] = false
		return st.runEndgameFrom(window.FromSeat, claim), true
	}
	hand, ok := removeOneTile(st.hands[seat], decision.Tile)
	if !ok {
		return 0, false
	}
	st.hands[seat] = hand
	claim := st.resolveDiscard(seat, decision.Tile, st.session.observation.OwnAfterKong, 0)
	return st.runEndgameFrom(seat, claim), true
}
