package discardroutepreservation

import (
	"context"
	"math"
	"math/bits"

	"mahjong/src/service/bot"
)

const (
	discardSearchRoots      = 4
	discardSearchDeepDraws  = 3
	discardSearchDeepGap    = 0.35
	discardSearchReplaceGap = 0.20
	discardFinishExtraRoots = 2
	tripletRootMaxDraws     = 3
	tripletRootMinOfferRate = 0.01
	tripletRootProgressEdge = 0.02
)

type discardSearch struct {
	policy   *policy
	next     int
	circuit  int
	mass     float64
	drawMass [27]float64
}

type discardSearchRoot struct {
	index                 int
	hand                  handState
	value                 float64
	branches              [27]discardSearchBranch
	survival              float64
	ordinaryValue         float64
	settlementValue       float64
	branchSettlementValue float64
	settlementDraws       [27]float64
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

func (p *policy) newDiscardSearch() discardSearch {
	p.initializeNetWorld()
	search := discardSearch{
		policy: p, next: p.nextActiveSeat(p.position.seat), circuit: p.active + 1,
	}
	for tile := range search.drawMass {
		search.drawMass[tile] = p.drawCopies(tile, 0)
		search.mass += search.drawMass[tile]
	}
	return search
}

func (p *policy) searchDiscard(ctx context.Context, observation bot.Observation, actions []policyAction) int {
	var ordinary [27]policyValue
	incumbent := p.decideWithDiscardValues(actions, ordinary[:])
	var search discardSearch
	finish := func(choice int, roots []discardSearchRoot) int {
		if !p.options.highBudgetDiscard || p.active == 0 || ctx.Err() != nil {
			return choice
		}
		if search.policy == nil {
			search = p.newDiscardSearch()
		}
		return search.chooseHighBudgetDiscard(ctx, observation, actions, ordinary[:len(actions)], roots, choice)
	}
	if p.active == 0 || p.position.wall <= p.active || ordinary[incumbent].distance > 2 || ctx.Err() != nil {
		return finish(p.searchTripletEvents(ctx, actions, incumbent), nil)
	}
	search = p.newDiscardSearch()
	if search.mass <= 0 {
		return finish(p.searchTripletEvents(ctx, actions, incumbent), nil)
	}
	indices := search.rootIndices(actions, ordinary[:], incumbent)
	if tripletRoot := search.tripletRoot(actions, ordinary[:], indices); tripletRoot >= 0 {
		indices = append(indices, tripletRoot)
	}
	ordinaryRoots := len(indices)
	if extra := settlementTripletRoot(ordinary[:len(actions)], indices); extra >= 0 {
		indices = append(indices, extra)
	}
	var roots [discardSearchRoots + 3 + discardFinishExtraRoots]discardSearchRoot
	if len(indices) < 2 {
		triplet := p.searchTripletEvents(ctx, actions, incumbent)
		if triplet == incumbent || ctx.Err() != nil {
			return finish(triplet, nil)
		}
		return finish(search.finishDiscard(ctx, actions, roots[:0], search.settlementClock(), triplet, incumbent), nil)
	}
	firstWall := p.position.wall - search.circuit
	settlement := search.settlementClock()
	for slot, index := range indices {
		root := &roots[slot]
		root.index = index
		if !search.priceDiscardRoot(ctx, root, actions[index].a, ordinary[index].shapeBonus, settlement) {
			return incumbent
		}
	}
	ordinaryChoice := incumbent
	if ordinaryRoots > 1 {
		ordinaryChoice = search.chooseDiscard(ctx, roots[:ordinaryRoots], firstWall)
	}
	tripletChoice := p.searchTripletEvents(ctx, actions, ordinaryChoice)
	if ctx.Err() != nil {
		return tripletChoice
	}
	settlementChoice := chooseSettlementDiscard(roots[:len(indices)], tripletChoice)
	legacyChoice := search.preserveDiscardRoute(actions, ordinary[:len(actions)], settlementChoice)
	if tripletChoice != ordinaryChoice || legacyChoice != settlementChoice {
		legacyChoice = search.finishDiscard(ctx, actions, roots[:len(indices)], settlement, legacyChoice,
			ordinaryChoice, tripletChoice, settlementChoice)
	}
	if p.options.expandBigHands {
		protected := search.chooseProgressProtectedBigHand(ctx, actions, ordinary[:len(actions)], indices, roots[:len(indices)], settlement, legacyChoice)
		if p.options.bigHandInitiative {
			protected = search.chooseBigHandInitiative(ctx, actions, ordinary[:len(actions)], indices, roots[:len(indices)], settlement, protected)
		}
		return finish(protected, roots[:len(indices)])
	}
	return finish(legacyChoice, roots[:len(indices)])
}

func (search *discardSearch) chooseHighBudgetDiscard(ctx context.Context, observation bot.Observation, actions []policyAction,
	ordinary []policyValue, roots []discardSearchRoot, incumbent int) int {
	ctx, cancel := highBudgetSearchContext(ctx)
	defer cancel()
	search.policy.shapeSearch.ctx = ctx
	finalists := search.highBudgetFinalists(ctx, actions, ordinary, roots, incumbent)
	if len(finalists) < 2 || ctx.Err() != nil {
		return incumbent
	}
	return highBudgetRollout(ctx, observation, actions, finalists, incumbent,
		func(ctx context.Context, world *highBudgetWorld, action policyAction) (float64, bool) {
			return playHighBudgetWorld(ctx, world, action.a)
		})
}

func (search *discardSearch) priceDiscardRoot(ctx context.Context, root *discardSearchRoot, tile int,
	shapeBonus float64, settlement discardSettlementClock) bool {
	if ctx.Err() != nil {
		return false
	}
	p := search.policy
	firstWall := p.position.wall - search.circuit
	root.hand = p.hand
	root.hand.change(tile, -1)
	danger := search.danger(tile)
	route := search.discardRouteSettlement(&root.hand, settlement)
	value, additional := 0.0, 0.0
	for draw := 0; draw < 27; draw++ {
		if ctx.Err() != nil {
			return false
		}
		chance := search.drawMass[draw] / search.mass
		if chance > 0 {
			branch := search.afterDraw(&root.hand, draw, firstWall, -1)
			root.branches[draw] = branch
			value += chance * branch.value
			if branch.count > 0 {
				additional += chance * max(0, route.draw[draw]-branch.value)
			}
		}
	}
	before := search.beforeDraw(&root.hand, p.position.wall, -1)
	root.survival = before.survives
	root.ordinaryValue = before.score + root.survival*value - danger
	root.value = root.ordinaryValue + 0.5*shapeBonus
	branchSettlement := root.ordinaryValue + root.survival*additional
	root.settlementValue = max(branchSettlement, route.value-danger)
	if p.options.expandBigHands {
		root.branchSettlementValue = branchSettlement
		root.settlementDraws = route.draw
	}
	return ctx.Err() == nil
}

// The late triplet and preservation heuristics may select discards outside the
// initial shortlist. Compare their finalists using the same settlement horizon.
func (search *discardSearch) finishDiscard(ctx context.Context, actions []policyAction, roots []discardSearchRoot,
	settlement discardSettlementClock, legacyChoice int, finalists ...int) int {
	extraRoots := 0
	valueFor := func(index int) (float64, bool) {
		if ctx.Err() != nil {
			return 0, false
		}
		for i := range roots {
			if roots[i].index == index {
				return roots[i].settlementValue, true
			}
		}
		if extraRoots == discardFinishExtraRoots {
			return 0, false
		}
		roots = append(roots, discardSearchRoot{index: index})
		root := &roots[len(roots)-1]
		if !search.priceDiscardRoot(ctx, root, actions[index].a, 0, settlement) {
			return 0, false
		}
		extraRoots++
		return root.settlementValue, true
	}
	baseline, ok := valueFor(legacyChoice)
	if !ok {
		return legacyChoice
	}
	best, bestValue := legacyChoice, baseline+discardSearchReplaceGap
	for _, finalist := range finalists {
		if finalist == legacyChoice || finalist == best {
			continue
		}
		value, ok := valueFor(finalist)
		if !ok {
			return legacyChoice
		}
		if value > bestValue {
			best, bestValue = finalist, value
		}
	}
	if ctx.Err() != nil {
		return legacyChoice
	}
	return best
}

func (search *discardSearch) chooseDiscard(ctx context.Context, roots []discardSearchRoot, wall int) int {
	const incumbentSlot = 0
	best, runnerUp := bestDiscardSearchRoots(roots)
	bestValue, runnerUpValue := roots[best].value, roots[runnerUp].value
	incumbentValue := roots[incumbentSlot].value
	if search.refine(ctx, &roots[best], &roots[runnerUp], wall) {
		// Only compare descendants evaluated at the same horizon. The incumbent
		// margin stays at the original horizon when the incumbent was not refined.
		if roots[runnerUp].value > roots[best].value {
			best, runnerUp = runnerUp, best
			bestValue = runnerUpValue
		}
		if best == incumbentSlot || runnerUp == incumbentSlot {
			bestValue, incumbentValue = roots[best].value, roots[incumbentSlot].value
		}
	}
	if bestValue > incumbentValue+discardSearchReplaceGap {
		return roots[best].index
	}
	return roots[incumbentSlot].index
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

func (search *discardSearch) refine(ctx context.Context, best, runnerUp *discardSearchRoot, wall int) bool {
	if wall <= search.policy.active || best.value-runnerUp.value > discardSearchDeepGap {
		return false
	}
	roots := [2]*discardSearchRoot{best, runnerUp}
	var corrections [2]float64
	refined := false
	for _, draw := range search.refinementOrder(best, runnerUp) {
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
				payers := -1.0
				for next := 0; next < 27; next++ {
					chance := search.drawChance(next, draw, -1)
					if chance > 0 {
						total += chance * search.afterSecondDraw(&root.hand, next, wall-search.circuit, draw, reply.tile, &payers).value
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

func (search *discardSearch) refinementOrder(best, runnerUp *discardSearchRoot) [discardSearchDeepDraws]int {
	var priorities [27]float64
	for tile, mass := range search.drawMass {
		if mass <= 0 || (best.branches[tile].count < 2 && runnerUp.branches[tile].count < 2) {
			continue
		}
		priorities[tile] = mass / search.mass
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
