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
// Nil fields take the legacy defaults; explicit zero values are honored.
type WinPolicyConfig struct {
	MinWall                        *int     `json:"min_wall,omitempty"`
	MaxImmediateMultiplier         *int64   `json:"max_immediate_multiplier,omitempty"`
	MaxImmediateMultiplierRon      *int64   `json:"max_immediate_multiplier_ron,omitempty"`
	MaxImmediateMultiplierSelfDraw *int64   `json:"max_immediate_multiplier_self_draw,omitempty"`
	MinUpgradeMultiple             *float64 `json:"min_upgrade_multiple,omitempty"`
	MinEdge                        *float64 `json:"min_edge,omitempty"`
	Rollouts                       *int     `json:"rollouts,omitempty"`
	MinUpgradeRate                 *float64 `json:"min_upgrade_rate,omitempty"`
	UseLowerBound                  *bool    `json:"use_lower_bound,omitempty"`
	BreakTenpaiCandidates          *int     `json:"break_tenpai_candidates,omitempty"`
	FanAwareRollout                *bool    `json:"fan_aware_rollout,omitempty"`
}

type resolvedWinPolicy struct {
	minWall               int
	maxRon                int64
	maxSelfDraw           int64
	minUpgradeMultiple    float64
	minEdge               float64
	rollouts              int
	minUpgradeRate        float64
	useLowerBound         bool
	breakTenpaiCandidates int
	fanAwareRollout       bool
}

func (c WinPolicyConfig) validate() error {
	if c.MinWall != nil && (*c.MinWall < 0 || *c.MinWall > constant.WallSize) {
		return errors.New("win policy min wall out of range")
	}
	if c.MaxImmediateMultiplier != nil && *c.MaxImmediateMultiplier < 0 {
		return errors.New("win policy max immediate multiplier must not be negative")
	}
	if c.MaxImmediateMultiplierRon != nil && *c.MaxImmediateMultiplierRon < 0 {
		return errors.New("win policy ron multiplier cap must not be negative")
	}
	if c.MaxImmediateMultiplierSelfDraw != nil && *c.MaxImmediateMultiplierSelfDraw < 0 {
		return errors.New("win policy self-draw multiplier cap must not be negative")
	}
	if c.MinUpgradeMultiple != nil {
		value := *c.MinUpgradeMultiple
		if math.IsNaN(value) || math.IsInf(value, 0) || (value != 0 && value <= 1) {
			return errors.New("win policy upgrade multiple must be zero or greater than one")
		}
	}
	if c.MinEdge != nil && (*c.MinEdge < 0 || math.IsNaN(*c.MinEdge) || math.IsInf(*c.MinEdge, 0)) {
		return errors.New("win policy edge must be finite and nonnegative")
	}
	if c.Rollouts != nil && (*c.Rollouts < 8 || *c.Rollouts > 128) {
		return errors.New("win policy rollouts must be in [8,128]")
	}
	if c.MinUpgradeRate != nil &&
		(*c.MinUpgradeRate < 0 || *c.MinUpgradeRate > 1 ||
			math.IsNaN(*c.MinUpgradeRate) || math.IsInf(*c.MinUpgradeRate, 0)) {
		return errors.New("win policy upgrade rate must be in [0,1]")
	}
	if c.BreakTenpaiCandidates != nil && (*c.BreakTenpaiCandidates < 0 || *c.BreakTenpaiCandidates > 8) {
		return errors.New("win policy break-tenpai candidates out of range")
	}
	return nil
}

func (c WinPolicyConfig) resolve() resolvedWinPolicy {
	legacyCap := int64(4)
	if c.MaxImmediateMultiplier != nil {
		legacyCap = *c.MaxImmediateMultiplier
	}
	resolved := resolvedWinPolicy{
		minWall:               18,
		maxRon:                legacyCap,
		maxSelfDraw:           legacyCap,
		minUpgradeMultiple:    2,
		minEdge:               0.5,
		rollouts:              32,
		minUpgradeRate:        0.125,
		useLowerBound:         true,
		breakTenpaiCandidates: 0,
		fanAwareRollout:       false,
	}
	if c.MinWall != nil {
		resolved.minWall = *c.MinWall
	}
	if c.MaxImmediateMultiplierRon != nil {
		resolved.maxRon = *c.MaxImmediateMultiplierRon
	}
	if c.MaxImmediateMultiplierSelfDraw != nil {
		resolved.maxSelfDraw = *c.MaxImmediateMultiplierSelfDraw
	}
	if c.MinUpgradeMultiple != nil {
		resolved.minUpgradeMultiple = *c.MinUpgradeMultiple
	}
	if c.MinEdge != nil {
		resolved.minEdge = *c.MinEdge
	}
	if c.Rollouts != nil {
		resolved.rollouts = *c.Rollouts
	}
	if c.MinUpgradeRate != nil {
		resolved.minUpgradeRate = *c.MinUpgradeRate
	}
	if c.UseLowerBound != nil {
		resolved.useLowerBound = *c.UseLowerBound
	}
	if c.BreakTenpaiCandidates != nil {
		resolved.breakTenpaiCandidates = *c.BreakTenpaiCandidates
	}
	if c.FanAwareRollout != nil {
		resolved.fanAwareRollout = *c.FanAwareRollout
	}
	return resolved
}

// Clone 返回策略配置的深拷贝。
func (c *WinPolicyConfig) Clone() *WinPolicyConfig {
	if c == nil {
		return nil
	}
	clone := *c
	if c.MinWall != nil {
		clone.MinWall = intPtr(*c.MinWall)
	}
	if c.MaxImmediateMultiplier != nil {
		clone.MaxImmediateMultiplier = int64Ptr(*c.MaxImmediateMultiplier)
	}
	if c.MaxImmediateMultiplierRon != nil {
		clone.MaxImmediateMultiplierRon = int64Ptr(*c.MaxImmediateMultiplierRon)
	}
	if c.MaxImmediateMultiplierSelfDraw != nil {
		clone.MaxImmediateMultiplierSelfDraw = int64Ptr(*c.MaxImmediateMultiplierSelfDraw)
	}
	if c.MinUpgradeMultiple != nil {
		clone.MinUpgradeMultiple = float64Ptr(*c.MinUpgradeMultiple)
	}
	if c.MinEdge != nil {
		clone.MinEdge = float64Ptr(*c.MinEdge)
	}
	if c.Rollouts != nil {
		clone.Rollouts = intPtr(*c.Rollouts)
	}
	if c.MinUpgradeRate != nil {
		clone.MinUpgradeRate = float64Ptr(*c.MinUpgradeRate)
	}
	if c.UseLowerBound != nil {
		clone.UseLowerBound = boolPtr(*c.UseLowerBound)
	}
	if c.BreakTenpaiCandidates != nil {
		clone.BreakTenpaiCandidates = intPtr(*c.BreakTenpaiCandidates)
	}
	if c.FanAwareRollout != nil {
		clone.FanAwareRollout = boolPtr(*c.FanAwareRollout)
	}
	return &clone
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

func (t winTrials) conservativeValue(minUpgradeRate float64, useLowerBound bool) float64 {
	if t.count < 8 {
		return math.Inf(-1)
	}
	if minUpgradeRate > 0 && float64(t.upgrades) < minUpgradeRate*float64(t.count) {
		return math.Inf(-1)
	}
	n := float64(t.count)
	mean := t.total / n
	if !useLowerBound {
		return mean
	}
	variance := max(0, (t.squares-t.total*t.total/n)/(n-1))
	return mean - math.Sqrt(variance/n)
}

func (s *decisionSession) continueInsteadOfWin(option entity.ClaimOption, window *ObservedClaimWindow) (Decision, bool) {
	policy := s.engine.config.WinPolicy
	if policy == nil || s.engine.rules == nil || option.Multiplier <= 0 || (window != nil && window.RobKong) {
		return Decision{}, false
	}
	config := policy.resolve()
	observation := s.observation
	cap := config.maxRon
	if window == nil {
		cap = config.maxSelfDraw
	}
	if observation.WallRemaining < config.minWall || (cap > 0 && option.Multiplier > cap) || s.expired() {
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
	upgrade := config.minUpgradeMultiple * immediate
	candidates := s.winContinuations(window, upgrade, config.breakTenpaiCandidates)
	if len(candidates) == 0 || s.expired() {
		return Decision{}, false
	}
	physics := s.engine.config
	physics.Budget.SafetySamples = config.rollouts
	physics.Danger.Sampling = "informed"
	sampler := newSafetySampler(s.ctx, observation, physics, "small-win-hands")
	if len(sampler.sets) != config.rollouts {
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
			state.fanAware = config.fanAwareRollout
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
	bestValue := immediate + config.minEdge
	var best Decision
	for _, candidate := range candidates {
		if value := candidate.trials.conservativeValue(config.minUpgradeRate, config.useLowerBound); value > bestValue {
			bestValue, best = value, candidate.decision
		}
	}
	return best, best.Kind != 0
}

const maxWinContinuations = 5

func (s *decisionSession) winContinuations(window *ObservedClaimWindow, target float64, breakCandidates int) []winContinuation {
	observation := s.observation
	visible := remainingCounts(observation)
	if window != nil {
		if s.liveUpgradePriority(observation.OwnTiles, visible, target) > 0 {
			return []winContinuation{{decision: Decision{Kind: TaskKindClaim, ClaimKind: constant.ClaimKindPass, Tile: window.Tile}}}
		}
		return nil
	}
	melds := observation.OwnMelds
	discards := s.discardCandidates(observation, observation.OwnTiles, melds)
	candidates := make([]winContinuation, 0, maxWinContinuations)
	seen := make(map[int]bool, len(discards))
	for _, discard := range discards {
		hand, _ := removeOneTile(observation.OwnTiles, discard)
		if priority := s.liveUpgradePriority(hand, visible, target); priority > 0 {
			candidates = append(candidates, winContinuation{
				decision: Decision{Kind: TaskKindTurn, Tile: discard},
				priority: priority,
			})
			seen[kindIndex(discard)] = true
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].priority != candidates[j].priority {
			return candidates[i].priority > candidates[j].priority
		}
		return kindIndex(candidates[i].decision.Tile) < kindIndex(candidates[j].decision.Tile)
	})
	candidates = candidates[:min(len(candidates), 2)]
	if breakCandidates <= 0 || len(candidates) >= maxWinContinuations {
		return candidates
	}
	breaks := make([]winContinuation, 0, breakCandidates)
	for _, discard := range discards {
		if seen[kindIndex(discard)] {
			continue
		}
		hand, ok := removeOneTile(observation.OwnTiles, discard)
		if !ok {
			continue
		}
		assessment := s.engine.assessLight(observation, hand, melds)
		if assessment.Pig || assessment.Shanten > 2 || assessment.Ting {
			continue
		}
		potential := 0.0
		if s.engine.config.EnablePatternPayout && s.engine.config.EnablePatternTargets {
			potential = s.engine.patternPayoutPotential(observation, hand, melds, assessment)
		} else {
			if s.engine.config.EnablePatternTargets {
				potential = s.engine.patternPotential(observation, hand, melds, assessment)
			}
			if potential <= 0 {
				potential = s.engine.fanPotential(
					observation, hand, melds, assessment, s.engine.config.FanPotentialMaxShanten)
			}
		}
		if potential <= 0 {
			continue
		}
		breaks = append(breaks, winContinuation{
			decision: Decision{Kind: TaskKindTurn, Tile: discard},
			priority: potential,
		})
	}
	sort.SliceStable(breaks, func(i, j int) bool {
		if breaks[i].priority != breaks[j].priority {
			return breaks[i].priority > breaks[j].priority
		}
		return kindIndex(breaks[i].decision.Tile) < kindIndex(breaks[j].decision.Tile)
	})
	remaining := maxWinContinuations - len(candidates)
	breaks = breaks[:min(len(breaks), min(breakCandidates, remaining))]
	return append(candidates, breaks...)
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
		claim := st.resolveDiscard(window.FromSeat, window.Tile, window.AfterKong, constant.ClaimKindPass, seat)
		st.won[seat] = false
		return st.runEndgameFrom(window.FromSeat, claim)
	}
	hand, ok := removeOneTile(st.hands[seat], decision.Tile)
	if !ok {
		return 0, false
	}
	st.hands[seat] = hand
	claim := st.resolveDiscard(seat, decision.Tile, st.session.observation.OwnAfterKong, 0, -1)
	return st.runEndgameFrom(seat, claim)
}
