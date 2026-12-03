package bot

import "context"

// Engine 是纯后端机器人决策引擎；无可变状态，可被多桌并发共享。
type Engine struct {
	config             Config
	weights            weightSet
	discardSearch      discardSearchMode
	defenseCalibration *DefenseCalibration
	pongSearch         bool
	pongOptions        PongSearchOptions
	impactRefinement   bool
	tripletRoots       bool
	tripletEvents      bool
}

// PongSearchOptions controls optional refinements of the one-draw pong search.
// SecondDrawBranches bounds the number of shared first draws refined near a tie.
type PongSearchOptions struct {
	CompetingHu        bool
	SecondDrawBranches int
}

// DecisionTrace records which optional searches ran and changed the decision.
type DecisionTrace struct {
	SecondDraw             bool
	SecondDrawChanged      bool
	PongPassCompared       bool
	PongPassChanged        bool
	PongPassSecondDraw     bool
	PongFollowupCompared   bool
	PongFollowupChanged    bool
	PongFollowupSecondDraw bool
	TripletRootCompared    bool
	TripletRootChanged     bool
	TripletEventCompared   bool
	TripletEventChanged    bool
}

// NewEngine 构造机器人决策引擎；非法配置回落到默认权重。
func NewEngine(config Config) *Engine {
	arenaWarmup()
	if err := config.Validate(); err != nil {
		config = DefaultConfig()
	}
	return &Engine{config: config.Clone(), weights: config.weights()}
}

// NewBalancedEngine 构造均衡型引擎：在自适应弃牌搜索中加入活刻子路线候选、
// 对手放牌与自摸事件估值，并使用内建的点炮风险校准。
func NewBalancedEngine(config Config) *Engine {
	return NewCalibratedDiscardSearchEngine(config, DefaultDiscardDefenseCalibration).WithTripletSearch(true)
}

// NewDiscardSearchEngine enables lookahead for ordinary discards. Extra lookahead
// checks a second own draw when the leading first-draw values are close.
func NewDiscardSearchEngine(config Config, extraLookahead bool) *Engine {
	engine := NewEngine(config)
	engine.discardSearch = discardSearchOneDraw
	if extraLookahead {
		engine.discardSearch = discardSearchTwoDraws
	}
	return engine
}

// NewCalibratedDiscardSearchEngine enables adaptive lookahead and calibrates
// explicit discard payments in that search using the supplied model.
func NewCalibratedDiscardSearchEngine(config Config, calibration DefenseCalibration) *Engine {
	engine := NewDiscardSearchEngine(config, true)
	if calibration.hasAdjustments() {
		engine.defenseCalibration = &calibration
	}
	return engine
}

// NewPongSearchEngine adds a shared one-draw valuation for pong and its followup.
func NewPongSearchEngine(config Config, calibration DefenseCalibration) *Engine {
	return NewCalibratedDiscardSearchEngine(config, calibration).WithPongSearch(PongSearchOptions{})
}

// NewImpactDiscardSearchEngine prioritizes the second draw by its expected impact.
func NewImpactDiscardSearchEngine(config Config, calibration DefenseCalibration) *Engine {
	return NewCalibratedDiscardSearchEngine(config, calibration).WithImpactDiscardSearch()
}

// WithPongSearch derives a candidate with pong search enabled.
func (e *Engine) WithPongSearch(options PongSearchOptions) *Engine {
	next := *e
	next.pongSearch = true
	options.SecondDrawBranches = max(0, min(4, options.SecondDrawBranches))
	next.pongOptions = options
	return &next
}

// WithImpactDiscardSearch derives a candidate with impact-based adaptive second draw.
func (e *Engine) WithImpactDiscardSearch() *Engine {
	next := *e
	next.impactRefinement = true
	return &next
}

// WithTripletSearch admits an additional live triplet discard candidate.
// includeEvents also compares future opponent releases and own draws.
func (e *Engine) WithTripletSearch(includeEvents bool) *Engine {
	next := *e
	next.tripletRoots = true
	next.tripletEvents = includeEvents
	return &next
}

// Config 返回引擎使用的参数副本。
func (e *Engine) Config() Config {
	return e.config.Clone()
}

// Decide 根据观察生成决策；任务与观察不一致或找不到合法动作时返回错误。
func (e *Engine) Decide(ctx context.Context, observation Observation) (Decision, error) {
	return e.decide(ctx, observation, nil)
}

// DecideWithTrace makes the same decision as Decide and reports the optional searches used.
func (e *Engine) DecideWithTrace(ctx context.Context, observation Observation) (Decision, DecisionTrace, error) {
	var trace DecisionTrace
	decision, err := e.decide(ctx, observation, &trace)
	return decision, trace, err
}

func (e *Engine) decide(ctx context.Context, observation Observation, trace *DecisionTrace) (Decision, error) {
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
	p := newPolicy(&position, policyEventsFrom(observation), &e.weights)
	ordinary := e.discardSearch != discardSearchOff && IsOrdinaryDiscardObservation(observation)
	pongWindow := (e.pongSearch || e.tripletEvents) && (IsPongPassObservation(observation) || IsPostPongDiscardObservation(observation))
	if (ordinary || pongWindow) && e.defenseCalibration != nil {
		p.calibratedDanger = &calibratedDiscardDanger{model: e.defenseCalibration}
	}
	var chosen int
	if ordinary {
		chosen = p.searchDiscardWithRefinement(ctx, actions, e.discardSearch, e.impactRefinement, trace, e.tripletRoots)
	} else {
		chosen = p.decide(actions)
		if e.pongSearch && pongWindow {
			chosen = p.searchPongWithOptions(ctx, actions, chosen, trace, e.pongOptions)
		}
	}
	if e.tripletEvents && (ordinary || pongWindow) {
		chosen = p.searchTripletEvents(ctx, actions, chosen, trace)
	}
	return policyDecision(observation, task, actions, chosen)
}
