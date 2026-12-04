package decisionroutesettlement

// chooseWinRoute values keeping play alive against the points secured by Hu.
// A claim window can continue by passing, while a self-draw must name the
// discard that leaves the continuation in the hand.
func (p *policy) chooseWinRoute(actions []policyAction, win int) int {
	offer := actions[win]
	if p.position.task == policyTaskTurn {
		return p.chooseSelfDrawRoute(actions, win)
	}
	if p.position.task != policyTaskClaim || p.position.specialClaim != 0 || p.takeWin(offer) {
		return win
	}
	if ctx := p.shapeSearch.ctx; ctx != nil && ctx.Err() != nil {
		return win
	}
	for index, action := range actions {
		if action.kind != policyKindPass {
			continue
		}
		next := p.nextActiveSeat(p.position.claimFrom)
		// Confirm the existing pass decision against the actual live waits,
		// without relying on further optional passes or the route multiplier.
		race := p.readyContext(&p.hand, next, p.position.wall, -1, -1, nil, nil, nil, nil)
		receipt := float64(offer.multiplier)
		points := arenaReadyRace(&race)
		if ctx := p.shapeSearch.ctx; ctx != nil && ctx.Err() != nil {
			return win
		}
		if points > receipt+0.20+0.05*receipt {
			return index
		}
		break
	}
	return win
}

func (p *policy) chooseSelfDrawRoute(actions []policyAction, win int) int {
	multiplier := actions[win].multiplier
	if !p.canCompareSelfDrawWin(multiplier) {
		return win
	}
	p.prepareSelfDrawRead()
	next := p.nextActiveSeat(p.position.seat)
	best := win
	bestPoints := float64(multiplier*p.active) + p.weights[weightSelfDrawMargin]
	for index, action := range actions {
		if action.kind != policyKindDiscard {
			continue
		}
		hand := p.hand
		hand.change(action.a, -1)
		points := p.decisionRoutePoints(&hand, next, p.position.wall, action.a)
		if p.shapeSearch.ctx != nil && p.shapeSearch.ctx.Err() != nil {
			return win
		}
		if points > bestPoints {
			best = index
			bestPoints = points
		}
	}
	return best
}
