package discardroutepreservation

import (
	"cmp"
	"context"
	"slices"
)

const (
	initiativeExtraRoots = 2
	initiativeNetTie     = 0.05
	initiativeEpsilon    = 1e-9
)

func (search *discardSearch) chooseBigHandInitiative(ctx context.Context, actions []policyAction,
	ordinary []policyValue, indices []int, roots []discardSearchRoot, clock discardSettlementClock, baseline int) int {
	if ctx.Err() != nil || clock.circuits <= 1 {
		return baseline
	}
	p := search.policy
	deep := p.options.deepBigHandInitiative
	baselineWaits := uint32(0)
	if ordinary[baseline].distance == 0 && ordinary[baseline].copies > 0 {
		hand := p.hand
		hand.change(actions[baseline].a, -1)
		baselineWaits = p.acceptance(&hand, 0, false, false).mask
	}
	dangerLimit := search.danger(actions[baseline].a) + discardSearchReplaceGap
	var eligibleBuffer, outsideBuffer [27]int
	eligible, outside := eligibleBuffer[:0], outsideBuffer[:0]
	var priced uint32
	for _, index := range indices {
		priced |= 1 << uint(index)
	}
	for index, action := range actions {
		if ctx.Err() != nil {
			return baseline
		}
		if index == baseline || !keepsBigHandProgress(ordinary[baseline], ordinary[index]) || search.danger(action.a) > dangerLimit {
			continue
		}
		hand := p.hand
		hand.change(action.a, -1)
		if p.voidTiles(&hand) != 0 || !initiativeKeepsWaits(p, &hand, baselineWaits) || !hasInitiativeSuit(&hand) {
			continue
		}
		if priced&(1<<uint(index)) != 0 {
			eligible = append(eligible, index)
		} else {
			outside = append(outside, index)
		}
	}
	slices.SortStableFunc(outside, func(a, b int) int {
		if byShape := cmp.Compare(ordinary[b].bigHandValue, ordinary[a].bigHandValue); byShape != 0 {
			return byShape
		}
		return cmp.Compare(ordinary[b].score, ordinary[a].score)
	})
	// Shortlist only stock-backed outsiders. A large shape forecast alone
	// cannot reserve an extra root or preempt a live candidate.
	pricedCount := len(eligible)
	maxRoots := pricedCount + initiativeExtraRoots
	for _, index := range outside {
		if ctx.Err() != nil {
			return baseline
		}
		hand := p.hand
		hand.change(actions[index].a, -1)
		if search.hasLiveInitiativeRoute(ctx, &hand) {
			eligible = append(eligible, index)
			if len(eligible) == maxRoots {
				break
			}
		}
	}
	if len(eligible) == 0 || ctx.Err() != nil {
		return baseline
	}

	rootFor := func(index int, extra *discardSearchRoot) *discardSearchRoot {
		for i := range roots {
			if roots[i].index == index {
				return &roots[i]
			}
		}
		*extra = discardSearchRoot{index: index}
		if !search.priceDiscardRoot(ctx, extra, actions[index].a, ordinary[index].shapeBonus, clock) {
			return nil
		}
		return extra
	}
	var referenceSpare, candidateSpare discardSearchRoot
	reference := rootFor(baseline, &referenceSpare)
	if reference == nil {
		return baseline
	}
	ordinaryFloor := reference.ordinaryValue - discardSearchReplaceGap
	var values [27]initiativeValue
	var deepRoots [27]*discardSearchRoot
	var outsideRoots [initiativeExtraRoots]discardSearchRoot
	found := false
	for slot, index := range eligible {
		if ctx.Err() != nil {
			return baseline
		}
		spare := &candidateSpare
		if deep && slot >= pricedCount {
			spare = &outsideRoots[slot-pricedCount]
		}
		root := rootFor(index, spare)
		if root == nil {
			return baseline
		}
		if root.ordinaryValue+initiativeEpsilon >= ordinaryFloor {
			values[index] = search.initiativeRootValue(root, clock)
			found = found || (values[index].available && values[index].targeted)
			if deep {
				deepRoots[index] = root
			}
		}
	}
	if !found || ctx.Err() != nil {
		return baseline
	}
	referenceValue := search.initiativeRootValue(reference, clock)
	if ctx.Err() != nil || !referenceValue.available {
		return baseline
	}
	if deep {
		deepRoots[baseline] = reference
		return chooseDeepInitiativeValue(ctx, baseline, referenceValue, reference.settlementValue, values[:len(actions)],
			func(index int, shallow initiativeValue) initiativeValue {
				return search.initiativeDeepValue(ctx, deepRoots[index], clock, shallow)
			})
	}
	// Protect the incumbent's standalone route as well as its draw branches.
	referenceValue.settlement = max(referenceValue.settlement, reference.settlementValue)
	return chooseInitiativeValue(baseline, referenceValue, values[:len(actions)])
}

func initiativeKeepsWaits(p *policy, hand *handState, baseline uint32) bool {
	return baseline == 0 || p.acceptance(hand, 0, false, false).mask&baseline == baseline
}

func hasInitiativeSuit(hand *handState) bool {
	for suit := 0; suit < 3; suit++ {
		if initiativeCanReachSuit(hand, suit) {
			return true
		}
	}
	return false
}

func initiativeCanReachSuit(hand *handState, suit int) bool {
	needed, ok := concreteRouteMelds(hand, suit)
	if !ok {
		return false
	}
	held := 0
	for _, copies := range hand.tiles[suit*arenaRankCount : (suit+1)*arenaRankCount] {
		held += copies
	}
	return held >= needed*3 // The winning concealed hand needs two more tiles for its pair.
}

func (search *discardSearch) hasLiveInitiativeRoute(ctx context.Context, hand *handState) bool {
	p := search.policy
	s := &p.shapeSearch
	s.initialize(p)
	wins := uint32(0)
	if hand.distance() == 0 {
		wins = p.acceptance(hand, 0, false, false).mask
	}
	found := false
	visitInitiativePureTargets(hand, &p.available, func(target *concreteRouteTarget, fan int) bool {
		if ctx.Err() != nil {
			return false
		}
		for i, first := range target.needs[:target.count] {
			drawable, _ := s.targetDrawableStock(first)
			if drawable <= 0 || s.draw[first.tile] <= 0 || wins&(1<<uint(first.tile)) != 0 {
				continue
			}
			last := advanceRouteNeed(first, false)
			if target.count == 2 {
				last = target.needs[1-i]
			}
			drawable, _ = s.targetDrawableStock(last)
			if last.stock > 0 && ((drawable > 0 && s.draw[last.tile] > 0) || (fan >= 5 && s.ron[last.tile] > 0)) {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func chooseInitiativeValue(baseline int, reference initiativeValue, values []initiativeValue) int {
	return rankInitiativeValues(baseline, reference, values)[0]
}

func rankInitiativeValues(baseline int, reference initiativeValue, values []initiativeValue) [2]int {
	allowed := func(value initiativeValue) bool {
		return value.available && value.targeted && value.settlement+initiativeEpsilon >= reference.settlement &&
			value.highFan > reference.highFan+initiativeEpsilon
	}
	maxNet := reference.settlement
	for _, value := range values {
		if allowed(value) {
			maxNet = max(maxNet, value.settlement)
		}
	}
	finalists := [2]int{baseline, baseline}
	best, second := reference, reference
	for index, value := range values {
		if !allowed(value) || value.settlement < maxNet-initiativeNetTie-initiativeEpsilon {
			continue
		}
		if prefersInitiativeValue(value, best) {
			finalists[1], second = finalists[0], best
			finalists[0], best = index, value
		} else if prefersInitiativeValue(value, second) {
			finalists[1], second = index, value
		}
	}
	return finalists
}

func prefersInitiativeValue(value, current initiativeValue) bool {
	return value.highFan > current.highFan+initiativeEpsilon ||
		(value.highFan >= current.highFan-initiativeEpsilon && value.settlement > current.settlement+initiativeEpsilon)
}

func chooseDeepInitiativeValue(ctx context.Context, baseline int, reference initiativeValue, standaloneFloor float64,
	shallow []initiativeValue, evaluate func(int, initiativeValue) initiativeValue) int {
	// Use the existing shallow gate for both finalists, including the same
	// near-net band. Do not refill the shortlist after deeper evaluation.
	shortlistReference := reference
	shortlistReference.settlement = max(reference.settlement, standaloneFloor)
	finalists := rankInitiativeValues(baseline, shortlistReference, shallow)
	if finalists[0] == baseline || ctx.Err() != nil {
		return baseline
	}
	deepReference := evaluate(baseline, reference)
	if !deepReference.available || ctx.Err() != nil {
		return baseline
	}
	deepReference.settlement = max(deepReference.settlement, shortlistReference.settlement)
	var values [27]initiativeValue
	for _, index := range finalists {
		if index == baseline {
			continue
		}
		values[index] = evaluate(index, shallow[index])
		if ctx.Err() != nil {
			return baseline
		}
	}
	return chooseInitiativeValue(baseline, deepReference, values[:len(shallow)])
}
