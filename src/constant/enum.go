package constant

// TableStatus 是牌桌的生命周期状态。
type TableStatus int64

const (
	TableStatusWaiting TableStatus = 1
	TableStatusRunning TableStatus = 2
)

// SeatStatus 是座位状态。
type SeatStatus int64

const (
	SeatStatusEmpty  SeatStatus = 0
	SeatStatusActive SeatStatus = 1
)

// HandPhase 是一手牌所处的阶段。
type HandPhase int64

const (
	HandPhaseDingque  HandPhase = 1
	HandPhasePlaying  HandPhase = 2
	HandPhaseClaiming HandPhase = 3
	HandPhaseEnded    HandPhase = 4
	HandPhaseExchange HandPhase = 5
)

// PreHandStage 是发牌前的掷骰步骤。
type PreHandStage int64

const (
	PreHandElectDealer  PreHandStage = 1
	PreHandRollExchange PreHandStage = 2
	PreHandDiceComplete PreHandStage = 3
)

// ExchangeDirection 表示每家送牌的方向，下一家按座位号递增。
type ExchangeDirection int64

const (
	ExchangeOpposite  ExchangeDirection = 0
	ExchangeNext      ExchangeDirection = 1
	ExchangePrevious  ExchangeDirection = 2
	ExchangeTileCount                   = 3
)

// Recipient 返回指定座位送牌的对象，无效座位返回 -1。
func (direction ExchangeDirection) Recipient(seat int) int {
	if seat < 0 || seat >= SeatCount {
		return -1
	}
	switch direction {
	case ExchangeNext:
		return (seat + 1) % SeatCount
	case ExchangePrevious:
		return (seat + SeatCount - 1) % SeatCount
	default:
		return (seat + 2) % SeatCount
	}
}

// HandEndReason 是一手牌结束的原因。
type HandEndReason int64

const (
	HandEndReasonWallEmpty   HandEndReason = 1
	HandEndReasonTableClosed HandEndReason = 2
	HandEndReasonAllWon      HandEndReason = 3
)

// CommandKind 是客户端命令类型。
type CommandKind int64

const (
	CommandKindJoinSeat  CommandKind = 1
	CommandKindLeaveSeat CommandKind = 2
	CommandKindStartHand CommandKind = 3
	CommandKindDingque   CommandKind = 4
	CommandKindDiscard   CommandKind = 5
	CommandKindEndTable  CommandKind = 6
	CommandKindAddBot    CommandKind = 7
	CommandKindRemoveBot CommandKind = 8
	CommandKindClaim     CommandKind = 9
	CommandKindPass      CommandKind = 10
	CommandKindRollDice  CommandKind = 11
	CommandKindExchange  CommandKind = 12
)

const (
	CommandKindAvatarInteraction CommandKind = 13
	CommandKindReserveBot        CommandKind = 14
	CommandKindFillBots          CommandKind = 15
)

// EventKind 是牌桌事件类型。
type EventKind int64

const (
	EventKindTableCreated       EventKind = 1
	EventKindPlayerSeated       EventKind = 2
	EventKindPlayerPendingLeave EventKind = 3
	EventKindPlayerLeft         EventKind = 4
	EventKindTableEnded         EventKind = 5
	EventKindHostChanged        EventKind = 6
	EventKindPlayerReady        EventKind = 7
	EventKindAvatarInteraction  EventKind = 8
	EventKindHandStarted        EventKind = 20
	EventKindTilesDealt         EventKind = 21
	EventKindDingqueChosen      EventKind = 22
	EventKindDingquePhaseEnded  EventKind = 23
	EventKindTileDrawn          EventKind = 24
	EventKindTileDiscarded      EventKind = 25
	EventKindTurnStarted        EventKind = 26
	EventKindHandEnded          EventKind = 27
	EventKindHandSettled        EventKind = 28
	EventKindClaimWindowStarted EventKind = 29
	EventKindClaimResolved      EventKind = 30
	EventKindMeldFormed         EventKind = 31
	EventKindHuDeclared         EventKind = 32
	EventKindDiceRolled         EventKind = 33
	EventKindExchangeSelected   EventKind = 34
	EventKindExchangeCompleted  EventKind = 35
)

// ClaimKind 是碰/杠/胡等鸣牌类型；ConcealedKong 与 AddedKong 只出现在自己回合。
type ClaimKind int64

const (
	ClaimKindPong          ClaimKind = 1
	ClaimKindKong          ClaimKind = 2
	ClaimKindHu            ClaimKind = 3
	ClaimKindPass          ClaimKind = 4
	ClaimKindConcealedKong ClaimKind = 5
	ClaimKindAddedKong     ClaimKind = 6
)

// HintTask 是打法提示对应的决策类型，数值与机器人任务类型一一对应。
type HintTask int64

const (
	HintTaskDingque  HintTask = 1
	HintTaskTurn     HintTask = 2
	HintTaskClaim    HintTask = 3
	HintTaskExchange HintTask = 4
)

// MeldKind 是副露类型。
type MeldKind int64

const (
	MeldKindPong          MeldKind = 1
	MeldKindKongExposed   MeldKind = 2
	MeldKindKongConcealed MeldKind = 3
	MeldKindKongAdded     MeldKind = 4
)

// ScoreKind 是一笔分数转账的类型。
type ScoreKind int64

const (
	ScoreKindKongExposed   ScoreKind = 1
	ScoreKindKongAdded     ScoreKind = 2
	ScoreKindKongConcealed ScoreKind = 3
	ScoreKindHu            ScoreKind = 4
	ScoreKindZimo          ScoreKind = 5
	ScoreKindCheckDajiao   ScoreKind = 6
	ScoreKindCheckHuazhu   ScoreKind = 7
)

// ActionKind 是手牌动作记录类型。
type ActionKind int64

const (
	ActionKindDingque ActionKind = 1
	ActionKindDiscard ActionKind = 2
)
