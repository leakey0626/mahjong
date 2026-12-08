package discardroutepreservation

import (
	"context"
	"math"
	"sort"
)

const (
	highBudgetRootCount     = 4
	highBudgetRolloutRoots  = 3
	highBudgetFirstDraws    = 8
	highBudgetProgressDraws = 2
)

type highBudgetDiscard struct {
	index  int
	points float64
}

// highBudgetFinalists compares an incumbent and its best alternatives at the
// same horizon. Draws beyond the shared expansion retain their shallow values.
func (search *discardSearch) highBudgetFinalists(ctx context.Context, actions []policyAction, ordinary []policyValue,
	roots []discardSearchRoot, incumbent int) []highBudgetDiscard {
	p := search.policy
	if ctx.Err() != nil || search.mass <= 0 || p.active == 0 {
		return nil
	}
	var existing [27]*discardSearchRoot
	for i := range roots {
		existing[roots[i].index] = &roots[i]
	}
	indices := make([]int, 1, len(actions))
	indices[0] = incumbent
	reference := ordinary[incumbent]
	liveReference := reference.distance == 0 && reference.copies > 0
	for index, action := range actions {
		if index == incumbent || action.kind != policyKindDiscard {
			continue
		}
		value := ordinary[index]
		if liveReference && (value.distance > 0 || value.copies <= 0) {
			continue
		}
		// Preserve a previously admitted route with one extra step to tenpai.
		if value.distance <= reference.distance || (existing[index] != nil && value.distance == reference.distance+1) {
			indices = append(indices, index)
		}
	}
	firstWall := p.position.wall - search.circuit
	if firstWall >= 0 && p.options.expandBigHands {
		if extra := search.settlementBigHandRoot(actions, ordinary[:len(actions)], indices); extra >= 0 &&
			actions[extra].kind == policyKindDiscard {
			indices = append(indices, extra)
		}
	}
	if len(indices) < 2 || ctx.Err() != nil {
		return nil
	}
	finalists := make([]highBudgetDiscard, 0, len(indices))
	if firstWall < 0 {
		// The fixed-seat model has no more own draws. The real rollouts can
		// still reach a draw when a seat wins and leaves the table.
		forecast := p.terminalForecast()
		for _, index := range indices {
			points := p.terminalDiscardPoints(&p.hand, actions[index].a, &forecast)
			finalists = append(finalists, highBudgetDiscard{index: index, points: points})
		}
		return shortlistHighBudgetDiscards(finalists, incumbent, highBudgetRootCount)
	}
	clock := search.settlementClock()
	newRoots := make([]discardSearchRoot, len(indices))
	for slot, index := range indices {
		root := existing[index]
		if root == nil {
			root = &newRoots[slot]
			root.index = index
			if !search.priceDiscardRoot(ctx, root, actions[index].a, ordinary[index].shapeBonus, clock) {
				return nil
			}
			existing[index] = root
		}
		finalists = append(finalists, highBudgetDiscard{index: index, points: root.settlementValue})
	}
	finalists = shortlistHighBudgetDiscards(finalists, incumbent, highBudgetRootCount)
	secondWall := firstWall - search.circuit
	if secondWall < 0 {
		return finalists
	}
	firstDraws := search.highBudgetDrawOrder(finalists, &existing)
	deepSearch := highBudgetLookahead{discardSearch: search, leaves: make(map[highBudgetLeafKey]float64)}
	for i := range finalists {
		root := existing[finalists[i].index]
		finalists[i].points = deepSearch.rootValue(ctx, root, firstDraws, firstWall, secondWall)
		if ctx.Err() != nil {
			return nil
		}
	}
	return shortlistHighBudgetDiscards(finalists, incumbent, highBudgetRolloutRoots)
}

// Keep the incumbent even when it falls outside the highest shallow scores.
func shortlistHighBudgetDiscards(discards []highBudgetDiscard, incumbent, limit int) []highBudgetDiscard {
	sort.SliceStable(discards, func(i, j int) bool {
		if discards[i].points == discards[j].points {
			return discards[i].index == incumbent && discards[j].index != incumbent
		}
		return discards[i].points > discards[j].points
	})
	limit = min(limit, len(discards))
	for _, discard := range discards[limit:] {
		if discard.index == incumbent {
			discards[limit-1] = discard
			break
		}
	}
	return discards[:limit]
}

func (search *discardSearch) highBudgetDrawOrder(finalists []highBudgetDiscard, roots *[27]*discardSearchRoot) []int {
	tiles := search.initiativeDeepDrawOrder(-1)
	expandable := tiles[:0]
	var impact [27]float64
	for _, tile := range tiles {
		lowest, highest := math.Inf(1), math.Inf(-1)
		var replyAmbiguity float64
		canExpand := false
		for _, finalist := range finalists {
			branch := &roots[finalist.index].branches[tile]
			lowest = min(lowest, branch.value)
			highest = max(highest, branch.value)
			canExpand = canExpand || branch.count > 0
			if branch.count == 2 {
				gap := branch.replies[0].value - branch.replies[1].value
				replyAmbiguity = max(replyAmbiguity, 1/(1+gap))
			}
		}
		if canExpand {
			expandable = append(expandable, tile)
			impact[tile] = search.drawMass[tile] * (1 + min(2, highest-lowest) + replyAmbiguity)
		}
	}
	// Reserve the first half by mass. Use the other half for draws that may
	// change the root ranking or the choice of a first reply.
	if len(expandable) > highBudgetFirstDraws {
		rest := expandable[highBudgetFirstDraws/2:]
		sort.SliceStable(rest, func(i, j int) bool { return impact[rest[i]] > impact[rest[j]] })
		return expandable[:highBudgetFirstDraws]
	}
	return expandable
}

// Melds and the second-draw wall count are fixed throughout this decision.
// The two observed draws determine stock depletion regardless of their order.
type highBudgetLeafKey struct {
	codes         arenaSuitCodes
	first, second int
}

type highBudgetLookahead struct {
	*discardSearch
	leaves map[highBudgetLeafKey]float64
}

func (search *highBudgetLookahead) rootValue(ctx context.Context, root *discardSearchRoot, firstDraws []int,
	firstWall, secondWall int) float64 {
	value := root.ordinaryValue
	withRoutes := search.policy.options.expandBigHands
	if withRoutes {
		value = root.branchSettlementValue
	}
	for _, first := range firstDraws {
		if ctx.Err() != nil {
			return root.settlementValue
		}
		branch := root.branches[first]
		if branch.count == 0 {
			continue
		}
		hand := root.hand
		hand.change(first, 1)
		next := policyWorst
		for _, reply := range branch.replies[:branch.count] {
			hand.change(reply.tile, -1)
			rolled := search.secondRoundValue(ctx, &hand, first, reply.tile, firstWall, secondWall)
			next = max(next, rolled)
			hand.change(reply.tile, 1)
		}
		original := branch.value
		if withRoutes {
			original = max(original, root.settlementDraws[first])
			next = max(next, root.settlementDraws[first])
		}
		value += root.survival * search.drawMass[first] / search.mass * (next - original)
	}
	// If a standalone concrete route originally beat the branch estimate, its
	// value is still available independently of the refined ordinary branches.
	if (withRoutes && root.settlementValue > root.branchSettlementValue) ||
		(!withRoutes && root.settlementValue > root.ordinaryValue) {
		value = max(value, root.settlementValue)
	}
	return value
}

func (search *highBudgetLookahead) secondRoundValue(ctx context.Context, hand *handState, first, discard,
	firstWall, secondWall int) float64 {
	var total float64
	payers := -1.0
	for second := range search.drawMass {
		if ctx.Err() != nil {
			break
		}
		chance := search.drawChance(second, first, -1)
		if chance <= 0 {
			continue
		}
		branch := search.afterSecondDraw(hand, second, secondWall, first, discard, &payers)
		value := branch.value
		if branch.count > 0 {
			hand.change(second, 1)
			value = policyWorst
			for _, reply := range branch.replies[:branch.count] {
				hand.change(reply.tile, -1)
				leaf := search.leafValue(hand, secondWall, first, second)
				value = max(value, leaf-search.danger(reply.tile))
				hand.change(reply.tile, 1)
			}
			hand.change(second, -1)
		}
		total += chance * value
	}
	before := search.beforeDraw(hand, firstWall, first)
	return before.score + before.survives*total - search.danger(discard)
}

func (search *highBudgetLookahead) leafValue(hand *handState, wall, first, second int) float64 {
	key := highBudgetLeafKey{codes: hand.codes, first: min(first, second), second: max(first, second)}
	if value, ok := search.leaves[key]; ok {
		return value
	}
	p := search.policy
	distance := hand.distance()
	var value float64
	switch {
	case distance == 0:
		ready := p.readyContext(hand, search.next, wall, second, first, nil, nil, nil, nil)
		value = arenaReadyRace(&ready)
	case distance == 1 && wall > p.active:
		value = search.oneShantenLeaf(hand, wall, first, second)
	default:
		value = search.leaf(hand, distance, wall, second, first)
	}
	search.leaves[key] = value
	return value
}

// Count every effective draw, then use the actual waits after the highest-mass
// improvements to estimate the value of attaining tenpai.
func (search *highBudgetLookahead) oneShantenLeaf(hand *handState, wall, first, second int) float64 {
	var best [highBudgetProgressDraws]struct {
		tile   int
		chance float64
	}
	var mass float64
	for draw := range search.drawMass {
		if draw/9 == hand.voidSuit || hand.tiles[draw]+hand.meldTiles[draw] >= 4 {
			continue
		}
		chance := search.drawChance(draw, first, second)
		if chance <= 0 {
			continue
		}
		hand.change(draw, 1)
		advances := hand.distance() == 0
		hand.change(draw, -1)
		if !advances {
			continue
		}
		mass += chance
		for slot := range best {
			if chance > best[slot].chance {
				copy(best[slot+1:], best[slot:])
				best[slot].tile = draw
				best[slot].chance = chance
				break
			}
		}
	}
	forecast := search.policy.routeForecast(search.next, wall, mass)
	advance := arenaAdvanceToTenpai(forecast)
	if advance.drawTenpaiProbability == 0 {
		return advance.netValue
	}
	lag := int(math.Round(1 + advance.meanTenpaiDelay*float64(search.circuit)))
	childWall := max(0, wall-lag)
	var points, covered float64
	for _, draw := range best {
		if draw.chance == 0 {
			break
		}
		value := search.projectedWait(hand, childWall, first, second, draw.tile)
		if value > policyWorst {
			points += draw.chance * value
			covered += draw.chance
		}
	}
	if covered > 0 {
		return advance.netValue + advance.drawTenpaiProbability*points/covered
	}
	return advance.netValue
}

func (search *highBudgetLookahead) projectedWait(hand *handState, wall, first, second, arrival int) float64 {
	// readyContext accounts for two observed draws. Apply the third draw's
	// stock change to a local policy copy so all three copies are excluded.
	p := *search.policy
	before := p.available[arrival]
	drawable := p.drawStock(arrival)
	p.available[arrival]--
	p.unseen -= drawable - p.drawStock(arrival)
	for seat := range p.releaseBySeat {
		p.releaseBySeat[seat][arrival] *= float64(before-1) / float64(before)
	}
	hand.change(arrival, 1)
	best := policyWorst
	for discard, copies := range hand.tiles {
		if copies <= 0 || discard == arrival {
			continue
		}
		hand.change(discard, -1)
		if hand.distance() == 0 {
			ready := p.readyContext(hand, search.next, wall, second, first, nil, nil, nil, nil)
			best = max(best, arenaReadyQuick(&ready)-search.danger(discard))
		}
		hand.change(discard, 1)
	}
	hand.change(arrival, -1)
	return best
}
