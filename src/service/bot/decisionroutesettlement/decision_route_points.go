package decisionroutesettlement

const decisionRouteMaxDraws = 4

// decisionRoutePoints compares the live ordinary and target continuations of a
// hand awaiting its next arrival. The caller supplies the actual next actor,
// remaining wall and immediate discard, if the action involves one.
func (p *policy) decisionRoutePoints(hand *handState, next, wall, riskTile int) float64 {
	if p.active == 0 {
		return 0
	}
	search := p.newDiscardSearch()
	search.next = next
	distance := hand.distance()
	voidTiles := p.voidTiles(hand)
	var points float64
	switch {
	case distance == 0 && voidTiles == 0:
		context := p.readyContext(hand, next, wall, -1, -1, nil, nil, nil, nil)
		points = arenaReadyRace(&context)
	case distance == 1 && wall > readyBeforeOwnDraw(p.opponents|readyBit(p.position.seat), next, p.position.seat):
		points = p.advanceNet(hand, next, wall)
	default:
		points = search.leaf(hand, max(1, distance), wall, -1, -1)
	}
	if distance <= 2 && voidTiles == 0 && wall > p.active {
		clock := search.settlementClockAt(wall)
		// Target arrival rates are per circuit. Discount the fraction of a
		// circuit before our first draw for a branch that starts further away.
		clock.circuits = max(0, clock.circuits-p.routeForecast(next, wall, 0).firstDrawDelay)
		points = max(points, search.routeSettlement(hand, clock, decisionRouteMaxDraws, true).value)
	}
	if riskTile >= 0 {
		multiplier := 1 + arenaIntOf(p.position.afterKong != 0)
		points -= float64(multiplier) * search.danger(riskTile)
	}
	return points
}
