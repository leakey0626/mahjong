// Package decisionroutesettlement implements the default decision-route-settlement
// model from mahjong-bot-debugger (713b5b19e79ab5c6824b7b51225633d1f165590a).
package decisionroutesettlement

import (
	"context"

	"mahjong/src/service/bot"
)

// Engine evaluates legal actions using hand-shape routes and expected settlement
// points. One instance can be shared by all rooms and hint requests.
type Engine struct {
	weights weightSet
	defense bot.DefenseCalibration
}

// New constructs the debugger's default decision-route-settlement model.
func New() *Engine {
	arenaWarmup()
	return &Engine{
		weights: defaultWeights(),
		defense: bot.DefaultDiscardDefenseCalibration,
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
	if task == policyTaskDingque {
		position.exchangeRetained = retainedExchangeTiles(observation, &position)
	}
	p := newPolicy(&position, policyEventsFrom(observation), &e.weights)
	p.shapeSearch.ctx = ctx
	ordinary := bot.IsOrdinaryDiscardObservation(observation)
	pongWindow := bot.IsPongPassObservation(observation) || bot.IsPostPongDiscardObservation(observation)
	battle := task == policyTaskClaim || task == policyTaskTurn
	if battle {
		p.calibratedDanger = &calibratedDiscardDanger{model: &e.defense}
	}
	var chosen int
	if ordinary {
		chosen = p.searchDiscard(ctx, actions)
	} else {
		chosen = p.decide(actions)
	}
	if pongWindow {
		chosen = p.searchTripletEvents(ctx, actions, chosen)
	}
	if battle && !ordinary && ctx.Err() == nil {
		chosen = p.chooseClaimRoutes(ctx, actions, chosen, pongWindow)
	}
	return policyDecision(observation, task, actions, chosen)
}

type calibratedDiscardDanger struct {
	model  *bot.DefenseCalibration
	points [27]float64
}
