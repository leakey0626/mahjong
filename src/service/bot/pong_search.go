package bot

import (
	"context"
	"math"
	"math/bits"

	"mahjong/src/constant"
)

const (
	pongPassShapeGap     = 1.25
	pongFollowupShapeGap = 0.85
	pongPassEdge         = 0.35
	pongFollowupEdge     = 0.20
	pongFollowupWidth    = 3
)

// IsPongPassObservation identifies an ordinary window with only Pong and Pass.
func IsPongPassObservation(observation Observation) bool {
	window := observation.CurrentClaimWindow
	if observation.Phase != constant.HandPhaseClaiming || observation.WallRemaining <= 0 ||
		window == nil || window.Responded || window.AfterKong || window.RobKong || !window.Tile.Valid() ||
		window.FromSeat < 0 || window.FromSeat >= len(observation.Won) || observation.Won[window.FromSeat] ||
		window.FromSeat == observation.Seat || !pongSearchClearHand(observation) ||
		window.Tile.Suit == observation.OwnDingqueSuit {
		return false
	}
	pong := false
	for _, option := range window.MyOptions {
		switch option.Kind {
		case constant.ClaimKindPong:
			pong = option.Tile == window.Tile
		case constant.ClaimKindPass:
		default:
			return false
		}
	}
	if !pong {
		return false
	}
	held := 0
	for _, tile := range observation.OwnTiles {
		if tile == window.Tile {
			held++
		}
	}
	return held >= 2
}

// IsPostPongDiscardObservation identifies the immediate own discard after Pong.
func IsPostPongDiscardObservation(observation Observation) bool {
	if observation.Phase != constant.HandPhasePlaying || observation.ActingSeat != observation.Seat ||
		observation.OwnDrawn != nil || observation.OwnAfterKong || len(observation.TurnOptions) != 0 ||
		len(observation.OwnMelds) == 0 || len(observation.DiscardHistory) == 0 ||
		!pongSearchClearHand(observation) {
		return false
	}
	meld := observation.OwnMelds[len(observation.OwnMelds)-1]
	discard := observation.DiscardHistory[len(observation.DiscardHistory)-1]
	// Match the public discard that produced the newest meld, as in policyPositionFrom.
	if meld.Kind != constant.MeldKindPong || len(meld.Tiles) == 0 ||
		meld.FromSeat != discard.Seat || discard.Seat == observation.Seat ||
		meld.Tiles[0] != discard.Tile || discard.TurnSeq+1 != observation.TurnSeq {
		return false
	}
	for _, tile := range observation.OwnTiles[1:] {
		if tile != observation.OwnTiles[0] {
			return true
		}
	}
	return false
}

func pongSearchClearHand(observation Observation) bool {
	if observation.Seat < 0 || observation.Seat >= len(observation.Won) || observation.Won[observation.Seat] ||
		!observation.OwnHasDingque || !observation.OwnDingqueSuit.Valid() || len(observation.OwnTiles) == 0 {
		return false
	}
	for _, tile := range observation.OwnTiles {
		if !tile.Valid() || tile.Suit == observation.OwnDingqueSuit {
			return false
		}
	}
	return true
}

func (p *policy) searchPongWithOptions(ctx context.Context, actions []policyAction, incumbent int, trace *DecisionTrace, options PongSearchOptions) int {
	if p.active == 0 || p.position.wall <= p.active || p.voidTiles(&p.hand) != 0 || ctx.Err() != nil {
		return incumbent
	}
	if p.position.task == policyTaskClaim {
		return p.searchPongPass(ctx, actions, incumbent, trace, options)
	}
	if p.position.task == policyTaskTurn && p.position.afterPong != 0 && allDiscardActions(actions) {
		return p.searchPostPong(ctx, actions, incumbent, trace, options.SecondDrawBranches)
	}
	return incumbent
}

func (p *policy) searchPongPass(ctx context.Context, actions []policyAction, incumbent int, trace *DecisionTrace, options PongSearchOptions) int {
	if len(actions) != 2 || p.position.specialClaim != 0 || p.position.claimFrom < 0 {
		return incumbent
	}
	pongIndex, passIndex := 0, 1
	if actions[0].kind == policyKindPass {
		pongIndex, passIndex = 1, 0
	}
	claimTile := actions[pongIndex].a
	if actions[pongIndex].kind != policyKindPong || actions[passIndex].kind != policyKindPass ||
		p.hand.tiles[claimTile] < 2 {
		return incumbent
	}

	hold := p.hand
	melded := p.hand
	melded.declare(claimTile, policyKindPong)
	pass := p.evaluate(&hold, false, false)
	pong := p.bestPongFollowup(&melded, claimTile, nil, uint32(1<<27)-1)
	if pass.distance > 2 || pong.distance > 2 || pong.discard < 0 {
		return incumbent
	}
	pongShape := pong.score + p.weights[weightPongValue] +
		p.earlyPongBonus(&melded, claimTile, pong) + p.routePongAdjustment(&melded, pong)
	passNext := p.nextActiveSeat(p.position.claimFrom)
	if passNext == p.position.seat {
		pongShape -= 0.12
	}
	if math.Abs(pongShape-pass.score) > pongPassShapeGap {
		return incumbent
	}

	search := p.newPongLookahead()
	if search.mass <= 0 {
		return incumbent
	}
	discards, count := p.pongFollowupCandidates(&melded, pong, uint32(1<<27)-1)
	retainBranches := options.SecondDrawBranches > 0
	evaluations, ok := search.evaluatePongFollowup(ctx, &melded, discards[:count], retainBranches)
	if !ok {
		return incumbent
	}
	followup := &evaluations[pickPongFollowup(evaluations[:count])]
	var passLine pongDrawLine
	var passDetails *pongDrawLine
	if retainBranches {
		passDetails = &passLine
	}
	passLine.value = search.pongDrawScore(&hold, passNext, passDetails)
	if ctx.Err() != nil {
		return incumbent
	}
	if trace != nil {
		trace.PongPassCompared = true
	}
	pongMargin := pongPassEdge
	if pass.distance == 0 && pass.copies > 0 && followup.discard.distance > 0 {
		pongMargin += 1.7
	}
	unblocked := 1.0
	if options.CompetingHu {
		unblocked = p.pongUnblockedChance(claimTile)
	}
	decisionEdge := pongMargin
	if incumbent == pongIndex {
		decisionEdge = -pongPassEdge
	}
	if retainBranches && unblocked > 0 &&
		math.Abs((followup.line.value-passLine.value)*unblocked-decisionEdge) <= pongSecondDrawEdgeWindow {
		if search.refinePongPair(ctx, &followup.line, &passLine, options.SecondDrawBranches) && trace != nil {
			trace.PongPassSecondDraw = true
		}
	}
	if ctx.Err() != nil {
		return incumbent
	}
	pongPoints := followup.line.value
	passPoints := passLine.value
	if unblocked < 1 {
		// Both actions share the high-priority Hu outcome.
		pongPoints = passPoints + unblocked*(pongPoints-passPoints)
	}
	chosen := incumbent
	switch {
	case pongPoints > passPoints+pongMargin:
		chosen = pongIndex
	case passPoints > pongPoints+pongPassEdge:
		chosen = passIndex
	}
	if trace != nil {
		trace.PongPassChanged = chosen != incumbent
	}
	return chosen
}

func (p *policy) searchPostPong(ctx context.Context, actions []policyAction, incumbent int, trace *DecisionTrace, secondDrawBranches int) int {
	// The previous claim and this followup share the same public discard event.
	p.threat.turn--
	defer func() { p.threat.turn++ }()
	hand := p.hand
	baseline := p.discard(&hand, actions[incumbent].a, false, true)
	if baseline.distance > 2 {
		return incumbent
	}
	legal := uint32(0)
	for _, action := range actions {
		legal |= 1 << uint(action.a)
	}
	discards, count := p.pongFollowupCandidates(&hand, baseline, legal)
	if count < 2 {
		return incumbent
	}
	search := p.newPongLookahead()
	if search.mass <= 0 {
		return incumbent
	}
	evaluations, ok := search.evaluatePongFollowup(ctx, &hand, discards[:count], secondDrawBranches > 0)
	if !ok {
		return incumbent
	}
	chosen := pickPongFollowup(evaluations[:count])
	if secondDrawBranches > 0 {
		challenger := 1
		for index := 2; index < count; index++ {
			if evaluations[index].line.value > evaluations[challenger].line.value {
				challenger = index
			}
		}
		base, alternative := &evaluations[0].line, &evaluations[challenger].line
		if math.Abs(alternative.value-base.value-pongFollowupEdge) <= pongSecondDrawEdgeWindow &&
			search.refinePongPair(ctx, base, alternative, secondDrawBranches) {
			chosen = 0
			if alternative.value > base.value+pongFollowupEdge {
				chosen = challenger
			}
			if trace != nil {
				trace.PongFollowupSecondDraw = true
			}
		}
	}
	if ctx.Err() != nil {
		return incumbent
	}
	if trace != nil {
		trace.PongFollowupCompared = true
	}
	for index, action := range actions {
		if action.a == evaluations[chosen].discard.discard {
			if trace != nil {
				trace.PongFollowupChanged = index != incumbent
			}
			return index
		}
	}
	return incumbent
}

func (p *policy) pongFollowupCandidates(hand *handState, incumbent policyValue, legal uint32) ([pongFollowupWidth]policyValue, int) {
	var options [pongFollowupWidth]policyValue
	options[0] = incumbent
	count := 1
	if p.voidTiles(hand) != 0 {
		return options, count
	}
	for tiles := legal &^ (1 << uint(incumbent.discard)); tiles != 0; tiles &= tiles - 1 {
		tile := bits.TrailingZeros32(tiles)
		if hand.tiles[tile] == 0 {
			continue
		}
		candidate := p.discard(hand, tile, false, true)
		if candidate.distance > incumbent.distance || incumbent.score-candidate.score > pongFollowupShapeGap {
			continue
		}
		slot := min(count, len(options)-1)
		if count == len(options) && candidate.score <= options[slot].score {
			continue
		}
		for slot > 1 && candidate.score > options[slot-1].score {
			options[slot] = options[slot-1]
			slot--
		}
		options[slot] = candidate
		count = min(count+1, len(options))
	}
	return options, count
}

type pongFollowupEvaluation struct {
	discard policyValue
	line    pongDrawLine
}

func (p *policy) newPongLookahead() discardSearch {
	p.initializeNetWorld()
	search := discardSearch{policy: p, next: p.nextActiveSeat(p.position.seat), circuit: p.active + 1}
	for tile := range search.drawMass {
		search.drawMass[tile] = p.drawCopies(tile, 0)
		search.mass += search.drawMass[tile]
	}
	return search
}

func (search *discardSearch) evaluatePongFollowup(ctx context.Context, hand *handState, discards []policyValue, retainBranches bool) ([pongFollowupWidth]pongFollowupEvaluation, bool) {
	var evaluations [pongFollowupWidth]pongFollowupEvaluation
	for index, discard := range discards {
		if ctx.Err() != nil {
			return evaluations, false
		}
		candidate := *hand
		candidate.change(discard.discard, -1)
		value := &evaluations[index]
		value.discard = discard
		var details *pongDrawLine
		if retainBranches {
			details = &value.line
		}
		value.line.value = search.pongDrawScore(&candidate, search.next, details) - search.danger(discard.discard)
	}
	return evaluations, ctx.Err() == nil
}

func pickPongFollowup(evaluations []pongFollowupEvaluation) int {
	best := 0
	for index := 1; index < len(evaluations); index++ {
		if evaluations[index].line.value > evaluations[best].line.value {
			best = index
		}
	}
	if evaluations[best].line.value <= evaluations[0].line.value+pongFollowupEdge {
		return 0
	}
	return best
}

func (search *discardSearch) pongDrawScore(hand *handState, firstActor int, details *pongDrawLine) float64 {
	p := search.policy
	// The return path after our simulated draw starts after us on both branches.
	// Only the initial interval starts after the discarder when we pass.
	interval := *search
	interval.next = firstActor
	before := interval.beforeDraw(hand, p.position.wall, -1)
	nextWall := p.position.wall - pongDrawsToSelf(p, firstActor)
	if details != nil {
		details.hand = *hand
		details.survival = before.survives
		details.wall = nextWall
	}
	points := 0.0
	for tile, mass := range search.drawMass {
		if mass > 0 {
			branch := search.afterDraw(hand, tile, nextWall, -1)
			points += mass / search.mass * branch.value
			if details != nil {
				details.branches[tile] = branch
			}
		}
	}
	return before.score + before.survives*points
}

func pongDrawsToSelf(p *policy, firstActor int) int {
	draws := 1
	for seat := firstActor; seat != p.position.seat && draws <= p.active; seat = p.nextActiveSeat(seat) {
		draws++
	}
	return draws
}
