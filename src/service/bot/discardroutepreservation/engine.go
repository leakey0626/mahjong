// Package discardroutepreservation implements the
// mahjong-s-high-budget-discard policy for S-tier bots and action hints.
package discardroutepreservation

import (
	"context"

	"mahjong/src/service/bot"
)

// searchOptions controls the refinements over the discard-finish search.
type searchOptions struct {
	expandBigHands           bool // Search additional big-hand routes with progress protection.
	bigHandInitiative        bool
	deepBigHandInitiative    bool
	adjustSecondDrawPayers   bool
	openingDingqueSettlement bool
	highBudgetDiscard        bool // Refine exchanges, discards, claims and wins with additional samples.
}

// Engine evaluates legal actions using hand-shape routes and expected settlement
// points. One instance can be shared by all rooms and hint requests.
type Engine struct {
	weights weightSet
	defense bot.DefenseCalibration
	options searchOptions
}

// New constructs the default candidate from mahjong-bot-debugger at 9b485f9.
func New() *Engine {
	engine := newEngine(searchOptions{
		expandBigHands:           true,
		bigHandInitiative:        true,
		deepBigHandInitiative:    true,
		adjustSecondDrawPayers:   true,
		openingDingqueSettlement: true,
		highBudgetDiscard:        true,
	})
	engine.weights[weightFan] = 1.05
	engine.weights[weightPure] = 2.10
	engine.weights[weightPairs] = baselinePairsWeight
	engine.weights[weightTripletFollow] = baselineTripletFollowWeight
	return engine
}

func newEngine(options searchOptions) *Engine {
	arenaWarmup()
	return &Engine{
		weights: defaultWeights(),
		defense: bot.DefaultDiscardDefenseCalibration,
		options: options,
	}
}

var _ bot.Decider = (*Engine)(nil)

// Decide evaluates the actions visible to the acting player.
func (e *Engine) Decide(ctx context.Context, observation bot.Observation) (bot.Decision, error) {
	if err := ctx.Err(); err != nil {
		return bot.Decision{}, err
	}
	task, ok := policyTaskOf(observation.Phase)
	if !ok {
		return bot.Decision{}, bot.ErrNoDecision
	}
	actions, err := policyActionsFor(observation, task)
	if err != nil {
		return bot.Decision{}, err
	}
	if len(actions) == 1 {
		return policyDecision(observation, task, actions, 0)
	}
	position, err := policyPositionFrom(observation, task)
	if err != nil {
		return bot.Decision{}, err
	}
	p := newPolicy(&position, policyEventsFrom(observation), &e.weights)
	p.options = e.options
	p.shapeSearch.ctx = ctx
	if task == policyTaskExchange && e.options.highBudgetDiscard {
		return policyDecision(observation, task, actions, p.adaptiveExchange(ctx, actions))
	}
	if task == policyTaskDingque && e.options.openingDingqueSettlement {
		return policyDecision(observation, task, actions, p.chooseSettlementDingque(ctx, actions, observation))
	}
	ordinary := bot.IsOrdinaryDiscardObservation(observation)
	pongPass := bot.IsPongPassObservation(observation)
	pongWindow := pongPass || bot.IsPostPongDiscardObservation(observation)
	if ordinary || pongWindow {
		p.calibratedDanger = &calibratedDiscardDanger{model: &e.defense}
	}
	var chosen int
	if ordinary {
		chosen = p.searchDiscard(ctx, observation, actions)
	} else {
		chosen = p.decide(actions)
	}
	if pongWindow {
		chosen = p.searchTripletEvents(ctx, actions, chosen)
	}
	if e.options.highBudgetDiscard {
		win := false
		for _, action := range actions {
			win = win || action.kind == policyKindHu
		}
		switch {
		case win && task == policyTaskClaim && !observation.CurrentClaimWindow.Responded:
			chosen = e.chooseHighBudgetClaim(ctx, p, observation, actions, chosen, policyKindHu)
		case win && task == policyTaskTurn:
			chosen = p.chooseHighBudgetSelfDraw(ctx, observation, actions, chosen)
		case pongPass:
			chosen = e.chooseHighBudgetClaim(ctx, p, observation, actions, chosen, policyKindPong)
		case task == policyTaskClaim && isHighBudgetExposedKong(observation, actions):
			chosen = e.chooseHighBudgetClaim(ctx, p, observation, actions, chosen, policyKindExposedKong)
		case task == policyTaskTurn && isHighBudgetTurnKong(observation, actions):
			chosen = p.chooseHighBudgetTurnKong(ctx, observation, actions, chosen)
		}
	}
	return policyDecision(observation, task, actions, chosen)
}

type calibratedDiscardDanger struct {
	model  *bot.DefenseCalibration
	points [27]float64
}
