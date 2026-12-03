package bot

import (
	"context"
	"math"
	"math/bits"

	"mahjong/src/constant"
)

type discardSearchMode uint8

const (
	discardSearchOff discardSearchMode = iota
	discardSearchOneDraw
	discardSearchTwoDraws
)

const (
	discardSearchRoots      = 4
	discardSearchDeepDraws  = 3
	discardSearchDeepGap    = 0.35
	discardSearchReplaceGap = 0.20
	tripletRootMaxDraws     = 3
	tripletRootMinOfferRate = 0.01
	tripletRootProgressEdge = 0.02
)

// IsOrdinaryDiscardObservation identifies own draws with a choice of discards
// and no competing win or kong. Post-pong and post-kong turns have their own policy.
func IsOrdinaryDiscardObservation(observation Observation) bool {
	if observation.Phase != constant.HandPhasePlaying || observation.ActingSeat != observation.Seat ||
		observation.Seat < 0 || observation.Seat >= len(observation.Won) || observation.Won[observation.Seat] ||
		observation.OwnDrawn == nil || observation.OwnAfterKong || !observation.OwnHasDingque {
		return false
	}
	for _, option := range observation.TurnOptions {
		if option.Kind == constant.ClaimKindHu || option.Kind == constant.ClaimKindConcealedKong ||
			option.Kind == constant.ClaimKindAddedKong {
			return false
		}
	}
	voidSuit := policyVoidSuit(observation.OwnDingqueSuit)
	if voidSuit < 0 {
		return false
	}
	var distinct uint32
	for _, tile := range observation.OwnTiles {
		id, ok := policyTileID(tile)
		if !ok || id/9 == voidSuit {
			return false
		}
		distinct |= 1 << uint(id)
	}
	return bits.OnesCount32(distinct) > 1
}

type discardSearch struct {
	policy   *policy
	next     int
	circuit  int
	mass     float64
	drawMass [27]float64
}

type discardSearchRoot struct {
	index    int
	hand     handState
	value    float64
	branches [27]discardSearchBranch
	survival float64
}

type discardSearchReply struct {
	tile  int
	value float64
}

type discardSearchBranch struct {
	value   float64
	replies [2]discardSearchReply
	count   int
}

func (p *policy) searchDiscardWithRefinement(ctx context.Context, actions []policyAction, mode discardSearchMode, impact bool, trace *DecisionTrace, tripletRoots bool) int {
	if trace != nil {
		trace.SecondDraw = false
		trace.SecondDrawChanged = false
		trace.TripletRootCompared = false
		trace.TripletRootChanged = false
	}
	var ordinary [27]policyValue
	incumbent := p.decideWithDiscardValues(actions, ordinary[:])
	if p.active == 0 || p.position.wall <= p.active || ordinary[incumbent].distance > 2 || ctx.Err() != nil {
		return incumbent
	}
	p.initializeNetWorld()
	search := discardSearch{
		policy: p, next: p.nextActiveSeat(p.position.seat), circuit: p.active + 1,
	}
	for tile := range search.drawMass {
		search.drawMass[tile] = p.drawCopies(tile, 0)
		search.mass += search.drawMass[tile]
	}
	if search.mass <= 0 {
		return incumbent
	}
	indices := search.rootIndices(actions, ordinary[:], incumbent)
	tripletRoot := -1
	if tripletRoots {
		tripletRoot = search.tripletRoot(actions, ordinary[:], indices)
		if tripletRoot >= 0 {
			indices = append(indices, tripletRoot)
		}
	}
	if len(indices) < 2 {
		return incumbent
	}
	var roots [discardSearchRoots + 1]discardSearchRoot
	firstWall := p.position.wall - search.circuit
	for slot, index := range indices {
		if ctx.Err() != nil {
			return incumbent
		}
		tile := actions[index].a
		root := &roots[slot]
		root.index, root.hand = index, p.hand
		root.hand.change(tile, -1)
		value := 0.0
		for draw := 0; draw < 27; draw++ {
			chance := search.drawMass[draw] / search.mass
			if chance > 0 {
				branch := search.afterDraw(&root.hand, draw, firstWall, -1)
				root.branches[draw] = branch
				value += chance * branch.value
			}
		}
		before := search.beforeDraw(&root.hand, p.position.wall, -1)
		root.survival = before.survives
		root.value = before.score + root.survival*value - search.danger(tile)
	}
	choice := search.chooseDiscard(ctx, roots[:len(indices)], mode, firstWall, impact, trace)
	if trace != nil && tripletRoot >= 0 {
		trace.TripletRootCompared = true
		trace.TripletRootChanged = choice == tripletRoot
	}
	return choice
}

func (search *discardSearch) chooseDiscard(ctx context.Context, roots []discardSearchRoot, mode discardSearchMode, wall int, impact bool, trace *DecisionTrace) int {
	best, runnerUp := bestDiscardSearchRoots(roots)
	shallow := [2]float64{roots[best].value, roots[runnerUp].value}
	incumbentValue := roots[0].value
	bestValue := shallow[0]
	incumbent := roots[0].index
	choice := incumbent
	if bestValue > incumbentValue+discardSearchReplaceGap {
		choice = roots[best].index
	}
	// When the incumbent is outside the pair, only the shallow values can
	// clear the replacement margin. Swapping the pair is then immaterial.
	const incumbentSlot = 0
	canReplace := choice != incumbent || best == incumbentSlot || runnerUp == incumbentSlot
	if mode == discardSearchTwoDraws && (!impact || canReplace) && search.refine(ctx, &roots[best], &roots[runnerUp], wall, impact) {
		// Only compare descendants evaluated at the same horizon. The incumbent
		// margin stays at the original horizon when the incumbent was not refined.
		if roots[runnerUp].value > roots[best].value {
			best, runnerUp = runnerUp, best
			bestValue = shallow[1]
		}
		if best == incumbentSlot || runnerUp == incumbentSlot {
			bestValue, incumbentValue = roots[best].value, roots[incumbentSlot].value
		}
		refinedChoice := incumbent
		if bestValue > incumbentValue+discardSearchReplaceGap {
			refinedChoice = roots[best].index
		}
		if trace != nil {
			trace.SecondDraw = true
			trace.SecondDrawChanged = refinedChoice != choice
		}
		return refinedChoice
	}
	return choice
}

func (search *discardSearch) rootIndices(actions []policyAction, ordinary []policyValue, incumbent int) []int {
	result := make([]int, 1, discardSearchRoots)
	result[0] = incumbent
	possible := func(index int) bool {
		candidate := ordinary[index]
		return candidate.distance <= ordinary[incumbent].distance
	}
	// Reserve a slot for a plausible safer discard before selecting by shape score.
	safe := -1
	unsafePoints := search.danger(actions[incumbent].a)
	for index, action := range actions {
		if index == incumbent || !possible(index) || search.danger(action.a) >= unsafePoints-0.20 {
			continue
		}
		if safe < 0 || search.danger(action.a) < search.danger(actions[safe].a) {
			safe = index
		}
	}
	if safe >= 0 {
		result = append(result, safe)
	}
	selected := (uint32(1) << uint(incumbent))
	if safe >= 0 {
		selected |= uint32(1) << uint(safe)
	}
	for len(result) < discardSearchRoots {
		best := -1
		for index := range actions {
			if selected&(uint32(1)<<uint(index)) == 0 && possible(index) &&
				(best < 0 || ordinary[index].score > ordinary[best].score) {
				best = index
			}
		}
		if best < 0 {
			break
		}
		result = append(result, best)
		selected |= uint32(1) << uint(best)
	}
	return result
}

// tripletRoot reserves a fifth slot only when the ordinary roots miss a live
// all-triplet route. The normal net search still decides whether to take it.
func (search *discardSearch) tripletRoot(actions []policyAction, ordinary []policyValue, indices []int) int {
	p := search.policy
	if p.position.wall < 2*search.circuit {
		return -1
	}
	hand := p.hand
	// Removing a tile cannot bring this route closer with the same stock.
	if arenaLiveTripletRoutes(hand.tiles, p.available, hand.melds, hand.voidSuit, hand.meldSuitMask).all.draws > tripletRootMaxDraws {
		return -1
	}
	incumbent := ordinary[indices[0]]
	maxDistance := incumbent.distance + 1
	if incumbent.distance == 0 && incumbent.copies > 0 {
		maxDistance = 0
	}
	var existing uint32
	for _, index := range indices {
		existing |= 1 << uint(index)
	}
	best, referenceDraws, bestDraws := -1, arenaUnreachable, arenaUnreachable
	referenceProgress, bestProgress := 0.0, 0.0
	for index, action := range actions {
		if ordinary[index].distance > maxDistance {
			continue
		}
		hand := p.hand
		hand.change(action.a, -1)
		route := arenaLiveTripletRoutes(hand.tiles, p.available, hand.melds, hand.voidSuit, hand.meldSuitMask).all
		if route.draws > tripletRootMaxDraws {
			continue
		}
		offers := 0.0
		for tiles := route.pongTiles; tiles != 0; tiles &= tiles - 1 {
			offers += p.releaseRates[bits.TrailingZeros32(tiles)]
		}
		progress := offers
		for tiles := route.improvingTiles; tiles != 0; tiles &= tiles - 1 {
			progress += search.drawMass[bits.TrailingZeros32(tiles)] / search.mass
		}
		if existing&(1<<uint(index)) != 0 {
			if route.draws < referenceDraws || (route.draws == referenceDraws && progress > referenceProgress) {
				referenceDraws, referenceProgress = route.draws, progress
			}
			continue
		}
		if offers < tripletRootMinOfferRate {
			continue
		}
		if route.draws < bestDraws || (route.draws == bestDraws && (progress > bestProgress ||
			(progress == bestProgress && search.danger(action.a) < search.danger(actions[best].a)))) {
			best, bestDraws, bestProgress = index, route.draws, progress
		}
	}
	if bestDraws < referenceDraws || (bestDraws == referenceDraws && bestProgress > referenceProgress+tripletRootProgressEdge) {
		return best
	}
	return -1
}

func bestDiscardSearchRoots(roots []discardSearchRoot) (best, runnerUp int) {
	best, runnerUp = 0, 1
	if roots[1].value > roots[0].value {
		best, runnerUp = 1, 0
	}
	for index := 2; index < len(roots); index++ {
		if roots[index].value > roots[best].value {
			best, runnerUp = index, best
		} else if roots[index].value > roots[runnerUp].value {
			runnerUp = index
		}
	}
	return best, runnerUp
}

func (search *discardSearch) danger(tile int) float64 {
	p := search.policy
	points := p.netDanger[tile]
	if p.calibratedDanger != nil {
		points = p.calibratedDanger.points[tile]
	}
	return p.weights[weightEVRisk] * points
}

func (search *discardSearch) drawChance(tile, observed, preceding int) float64 {
	p := search.policy
	used := arenaIntOf(tile == observed) + arenaIntOf(tile == preceding)
	mass := search.mass - p.observedDrawMass(observed, 1) - p.observedDrawMass(preceding, 1)
	if observed == preceding {
		mass = search.mass - p.observedDrawMass(observed, 2)
	}
	if mass <= 0 {
		return 0
	}
	if used == 0 {
		return search.drawMass[tile] / mass
	}
	return p.drawCopies(tile, used) / mass
}

// beforeDraw accounts for wins and payments on the opponents' intervening
// turns. With multiple opponents, their exit still leaves a continuation.
func (search *discardSearch) beforeDraw(hand *handState, wall, observed int) readyStep {
	p := search.policy
	position := readyRaceContext{seats: p.netSeats}
	if hand.distance() == 0 {
		position = p.readyContext(hand, search.next, wall, observed, -1, nil, nil, nil, nil)
	}
	result := readyStep{survives: 1}
	rates := readyForecasts(&position, p.position.wall-wall)
	seat := search.next
	for offset := 0; offset < p.active && seat != p.position.seat; offset++ {
		rate := rates[seat]
		ron := (1 - rate.selfDraw) * readyProbability(position.seats[seat].ronChance)
		step := readyStep{
			score:    ron*position.seats[seat].ronPoints - rate.selfDraw*rate.selfDrawTax,
			survives: 1 - ron,
		}
		if p.active == 1 {
			step.survives -= rate.selfDraw
		}
		result.append(step)
		seat = p.nextActiveSeat(seat)
	}
	return result
}

func (search *discardSearch) afterDraw(hand *handState, draw, wall, previous int) discardSearchBranch {
	p := search.policy
	hand.change(draw, 1)
	defer hand.change(draw, -1)
	if draw/9 != hand.voidSuit && hand.distance() < 0 {
		fan := arenaBaseFan(hand.tiles, hand.meldTiles, hand.melds, hand.exposed) + 1
		if wall == 0 {
			fan++
		}
		return discardSearchBranch{value: arenaEstimatedMultiplier(fan) * float64(p.active)}
	}
	if draw/9 == hand.voidSuit {
		hand.change(draw, -1)
		value := search.leaf(hand, hand.distance(), wall, draw, previous) - search.danger(draw)
		hand.change(draw, 1)
		return discardSearchBranch{value: value, count: 1, replies: [2]discardSearchReply{{tile: draw, value: value}}}
	}
	var distances [27]int
	minimum := arenaUnreachable
	for discard, count := range hand.tiles {
		if count > 0 {
			hand.change(discard, -1)
			distances[discard] = hand.distance()
			minimum = min(minimum, distances[discard])
			hand.change(discard, 1)
		}
	}
	result := discardSearchBranch{value: policyWorst}
	for discard, count := range hand.tiles {
		if count == 0 || distances[discard] > minimum+1 {
			continue
		}
		hand.change(discard, -1)
		value := search.leaf(hand, distances[discard], wall, draw, previous) - search.danger(discard)
		hand.change(discard, 1)
		if result.count == 0 || value > result.replies[0].value {
			result.replies[1] = result.replies[0]
			result.replies[0] = discardSearchReply{tile: discard, value: value}
			result.count = min(2, result.count+1)
		} else if result.count == 1 || value > result.replies[1].value {
			result.replies[1] = discardSearchReply{tile: discard, value: value}
			result.count = 2
		}
	}
	if result.count != 0 {
		result.value = result.replies[0].value
	}
	return result
}

func (search *discardSearch) leaf(hand *handState, distance, wall, observed, preceding int) float64 {
	p := search.policy
	if distance <= 0 {
		context := p.readyContext(hand, search.next, wall, observed, preceding, nil, nil, nil, nil)
		return arenaReadyQuick(&context)
	}
	probability := 0.0
	if wall > p.active {
		for tile := 0; tile < 27; tile++ {
			if tile/9 == hand.voidSuit || hand.tiles[tile]+hand.meldTiles[tile] >= 4 {
				continue
			}
			chance := search.drawChance(tile, observed, preceding)
			if chance <= 0 {
				continue
			}
			hand.change(tile, 1)
			if hand.distance() < distance {
				probability += chance
			}
			hand.change(tile, -1)
		}
	}
	forecast := p.routeForecast(search.next, wall, probability)
	intoReady := arenaAdvanceToTenpai(forecast)
	if intoReady.drawTenpaiProbability == 0 {
		return intoReady.netValue
	}
	// Use a typical wait width, with payouts scaled by the current shape. The
	// actual wait distribution replaces this estimate as soon as a branch is ready.
	multiplier := arenaEstimatedMultiplier(arenaBaseFan(hand.tiles, hand.meldTiles, hand.melds, hand.exposed))
	wait := readyRaceContext{
		self: p.position.seat, next: search.next, opponents: p.opponents, seats: p.netSeats,
		wallReady: true, settlement: multiplier, drawChance: 0.07, drawPoints: 2 * multiplier,
	}
	for seats := p.opponents; seats != 0; seats &= seats - 1 {
		seat := bits.TrailingZeros32(seats)
		wait.seats[seat].ronChance = 0.035
		wait.seats[seat].ronPoints = multiplier
	}
	meanAdvance := max(1, int(math.Round(1+intoReady.meanTenpaiDelay*float64(search.circuit))))
	wait.wall = max(0, wall-distance*meanAdvance)
	// More than one missing step still needs progress after the first advance.
	arrival := intoReady.drawTenpaiProbability
	for step := 1; step < distance; step++ {
		arrival *= intoReady.drawTenpaiProbability
	}
	return intoReady.netValue + arrival*arenaReadyQuick(&wait) +
		(intoReady.drawTenpaiProbability-arrival)*forecast.unresolvedValue
}

func (search *discardSearch) refine(ctx context.Context, best, runnerUp *discardSearchRoot, wall int, impact bool) bool {
	if wall <= search.policy.active || best.value-runnerUp.value > discardSearchDeepGap {
		return false
	}
	roots := [2]*discardSearchRoot{best, runnerUp}
	var corrections [2]float64
	refined := false
	for _, draw := range search.refinementOrder(best, runnerUp, impact) {
		if draw < 0 || ctx.Err() != nil {
			break
		}
		refined = true
		chance := search.drawMass[draw] / search.mass
		for index, root := range roots {
			branch := &root.branches[draw]
			if branch.count == 0 {
				continue
			}
			root.hand.change(draw, 1)
			value := policyWorst
			for _, reply := range branch.replies[:branch.count] {
				root.hand.change(reply.tile, -1)
				total := 0.0
				for next := 0; next < 27; next++ {
					chance := search.drawChance(next, draw, -1)
					if chance > 0 {
						total += chance * search.afterDraw(&root.hand, next, wall-search.circuit, draw).value
					}
				}
				before := search.beforeDraw(&root.hand, wall, draw)
				total = before.score + before.survives*total - search.danger(reply.tile)
				value = max(value, total)
				root.hand.change(reply.tile, 1)
			}
			root.hand.change(draw, -1)
			corrections[index] += root.survival * chance * (value - branch.value)
		}
	}
	if !refined || ctx.Err() != nil {
		return false
	}
	for index, root := range roots {
		root.value += corrections[index]
	}
	return true
}

func (search *discardSearch) refinementOrder(best, runnerUp *discardSearchRoot, impact bool) [discardSearchDeepDraws]int {
	var priorities [27]float64
	for tile, mass := range search.drawMass {
		if mass <= 0 || (best.branches[tile].count < 2 && runnerUp.branches[tile].count < 2) {
			continue
		}
		priority := mass / search.mass
		if impact {
			priority *= discardDrawSensitivity(best, runnerUp, tile)
		}
		priorities[tile] = priority
	}
	var order [discardSearchDeepDraws]int
	for slot := range order {
		draw, largest := -1, 0.0
		for tile, priority := range priorities {
			if priority > largest {
				draw, largest = tile, priority
			}
		}
		order[slot] = draw
		if draw >= 0 {
			priorities[draw] = 0
		}
	}
	return order
}

func discardDrawSensitivity(best, runnerUp *discardSearchRoot, tile int) float64 {
	var sensitivity float64
	for _, root := range [2]*discardSearchRoot{best, runnerUp} {
		branch := &root.branches[tile]
		if branch.count >= 2 {
			// Nearly tied replies are more likely to swap after one more draw.
			margin := max(0, branch.replies[0].value-branch.replies[1].value)
			sensitivity += root.survival / (1 + margin)
		}
	}
	first, second := &best.branches[tile], &runnerUp.branches[tile]
	spread := math.Abs(best.survival*first.value - runnerUp.survival*second.value)
	// Limit the influence of a single high-fan branch. Keep a small probability
	// term so similar replies can still use the remaining budget.
	return 0.25 + sensitivity*(1+min(spread, 4))
}
