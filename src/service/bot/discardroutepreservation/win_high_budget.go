package discardroutepreservation

import (
	"context"

	"mahjong/src/service/bot"
)

func (p *policy) chooseHighBudgetSelfDraw(ctx context.Context, observation bot.Observation,
	actions []policyAction, incumbent int) int {
	if ctx.Err() != nil {
		return incumbent
	}
	var finalists []highBudgetDiscard
	for index, action := range actions {
		if action.kind == policyKindHu {
			payout := float64(action.multiplier) * float64(p.active)
			finalists = append(finalists, highBudgetDiscard{index: index, points: payout})
		}
	}
	if len(finalists) == 0 {
		return incumbent
	}

	ctx, cancel := highBudgetSearchContext(ctx)
	defer cancel()
	p.shapeSearch.ctx = ctx
	if p.position.wall == 0 {
		finalists = append(finalists, p.highBudgetLastWallDeclines(actions, incumbent)...)
	} else {
		finalists = append(finalists, p.highBudgetKongFinalists(ctx, actions, incumbent)...)
	}
	includesIncumbent := false
	for _, finalist := range finalists {
		if finalist.index == incumbent {
			includesIncumbent = true
			break
		}
	}
	if !includesIncumbent {
		finalists = append(finalists, highBudgetDiscard{index: incumbent})
	}
	chosen := highBudgetRollout(ctx, observation, actions, finalists, incumbent,
		func(ctx context.Context, world *highBudgetWorld, action policyAction) (float64, bool) {
			if action.kind == policyKindHu && action.multiplier > 0 {
				// The offered score, including last-tile or kong bonuses,
				// is paid by every remaining opponent before we leave.
				return float64(action.multiplier) * float64(p.active), true
			}
			return playHighBudgetTurnWorld(ctx, world, action)
		})
	return highBudgetWinChoice(actions, incumbent, chosen)
}

// The wall check counts a dead wait as listening. Rank every legal last-wall
// discard by terminal value before taking the best declines into the rollout.
func (p *policy) highBudgetLastWallDeclines(actions []policyAction, incumbent int) []highBudgetDiscard {
	forecast := p.terminalForecast()
	var discards []highBudgetDiscard
	for index, action := range actions {
		if action.kind == policyKindDiscard {
			points := p.terminalDiscardPoints(&p.hand, action.a, &forecast)
			discards = append(discards, highBudgetDiscard{index: index, points: points})
		}
	}
	return shortlistHighBudgetDiscards(discards, incumbent, 2)
}

// Leave choices between two ways of declining Hu to the underlying strategy.
func highBudgetWinChoice(actions []policyAction, incumbent, chosen int) int {
	if actions[incumbent].kind == policyKindHu || actions[chosen].kind == policyKindHu {
		return chosen
	}
	return incumbent
}
