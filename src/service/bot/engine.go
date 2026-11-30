package bot

import "context"

// Engine 是纯后端机器人决策引擎；无可变状态，可被多桌并发共享。
type Engine struct {
	config  Config
	weights weightSet
}

// NewEngine 构造机器人决策引擎；非法配置回落到默认权重。
func NewEngine(config Config) *Engine {
	arenaWarmup()
	if err := config.Validate(); err != nil {
		config = DefaultConfig()
	}
	return &Engine{config: config.Clone(), weights: config.weights()}
}

// Config 返回引擎使用的参数副本。
func (e *Engine) Config() Config {
	return e.config.Clone()
}

// Decide 根据观察生成决策；任务与观察不一致或找不到合法动作时返回错误。
func (e *Engine) Decide(ctx context.Context, observation Observation) (Decision, error) {
	if err := ctx.Err(); err != nil {
		return Decision{}, err
	}
	task, ok := policyTaskOf(observation.Phase)
	if !ok {
		return Decision{}, ErrNoDecision
	}
	actions, err := policyActionsFor(observation, task)
	if err != nil {
		return Decision{}, err
	}
	if len(actions) == 1 {
		return policyDecision(observation, task, actions, 0)
	}
	position, err := policyPositionFrom(observation, task)
	if err != nil {
		return Decision{}, err
	}
	chosen := newPolicy(&position, policyEventsFrom(observation), &e.weights).decide(actions)
	return policyDecision(observation, task, actions, chosen)
}
