package value

import "mahjong/src/constant"

// EventPayload 是所有牌桌事件载荷的封闭接口。
type EventPayload interface {
	eventKind() constant.EventKind
}

// Event 是牌桌事件总线中的一条公开或私有事件。
type Event struct {
	TableId string
	Seq     int64
	Kind    constant.EventKind
	At      int64
	Payload EventPayload
}

// TableCreatedEvent 牌桌创建。
type TableCreatedEvent struct {
	HostSeat   int
	HostUserId int64
}

func (TableCreatedEvent) eventKind() constant.EventKind { return constant.EventKindTableCreated }

// PlayerSeatedEvent 玩家入座。
type PlayerSeatedEvent struct {
	SeatIndex int
	UserId    int64
	IsBot     bool
}

func (PlayerSeatedEvent) eventKind() constant.EventKind { return constant.EventKindPlayerSeated }

// PlayerPendingLeaveEvent 玩家手内申请离开，等待本手结束后释放。
type PlayerPendingLeaveEvent struct {
	SeatIndex int
	UserId    int64
}

func (PlayerPendingLeaveEvent) eventKind() constant.EventKind {
	return constant.EventKindPlayerPendingLeave
}

// PlayerLeftEvent 玩家离座。
type PlayerLeftEvent struct {
	SeatIndex int
	UserId    int64
	IsBot     bool
}

func (PlayerLeftEvent) eventKind() constant.EventKind { return constant.EventKindPlayerLeft }

// TableEndedEvent 牌桌关闭。
type TableEndedEvent struct{}

func (TableEndedEvent) eventKind() constant.EventKind { return constant.EventKindTableEnded }

// HostChangedEvent host 转移。
type HostChangedEvent struct {
	SeatIndex int
	UserId    int64
}

func (HostChangedEvent) eventKind() constant.EventKind { return constant.EventKindHostChanged }

// HandStartedEvent 一手牌开始。
type HandStartedEvent struct {
	HandId          string
	DealerSeat      int
	HandSize        int
	WallRemaining   int
	DingqueDeadline int64
}

func (HandStartedEvent) eventKind() constant.EventKind { return constant.EventKindHandStarted }

// TilesDealtEvent 发牌，只对本人可见。
type TilesDealtEvent struct {
	HandId      string
	SeatIndex   int
	OwnerUserId int64
	Tiles       []Tile
}

func (TilesDealtEvent) eventKind() constant.EventKind { return constant.EventKindTilesDealt }

// DingqueChosenEvent 某座位完成定缺。
type DingqueChosenEvent struct {
	HandId      string
	SeatIndex   int
	OwnerUserId int64
	Suit        constant.Suit
	Forced      bool
}

func (DingqueChosenEvent) eventKind() constant.EventKind { return constant.EventKindDingqueChosen }

// DingquePhaseEndedEvent 全部座位完成定缺。
type DingquePhaseEndedEvent struct {
	HandId        string
	WallRemaining int
	Suits         [constant.SeatCount]constant.Suit
}

func (DingquePhaseEndedEvent) eventKind() constant.EventKind {
	return constant.EventKindDingquePhaseEnded
}

// TileDrawnEvent 摸牌，只对本人可见。
type TileDrawnEvent struct {
	HandId        string
	SeatIndex     int
	OwnerUserId   int64
	Tile          Tile
	WallRemaining int
}

func (TileDrawnEvent) eventKind() constant.EventKind { return constant.EventKindTileDrawn }

// TileDiscardedEvent 出牌。
type TileDiscardedEvent struct {
	HandId        string
	SeatIndex     int
	Tile          Tile
	TurnSeq       int64
	Forced        bool
	WallRemaining int
}

func (TileDiscardedEvent) eventKind() constant.EventKind { return constant.EventKindTileDiscarded }

// TurnStartedEvent 轮到某座位行动。
type TurnStartedEvent struct {
	HandId        string
	SeatIndex     int
	Deadline      int64
	TurnSeq       int64
	WallRemaining int
}

func (TurnStartedEvent) eventKind() constant.EventKind { return constant.EventKindTurnStarted }

// HandEndedEvent 一手牌结束。
type HandEndedEvent struct {
	HandId     string
	Reason     constant.HandEndReason
	Settlement *Settlement
}

func (HandEndedEvent) eventKind() constant.EventKind { return constant.EventKindHandEnded }

// HandSettledEvent 是结算事件的协议预留。
type HandSettledEvent struct {
	HandId     string
	Settlement *Settlement
}

func (HandSettledEvent) eventKind() constant.EventKind { return constant.EventKindHandSettled }

// ClaimWindowStartedEvent 是碰/杠/胡窗口开始事件。
type ClaimWindowStartedEvent struct {
	HandId   string
	WindowId string
	FromSeat int
	Tile     Tile
	TurnSeq  int64
	RobKong  bool
	Deadline int64
}

func (ClaimWindowStartedEvent) eventKind() constant.EventKind {
	return constant.EventKindClaimWindowStarted
}

// ClaimResolvedEvent 是鸣牌结果事件；全体过牌时 SeatIndex 为 -1 且 AllPass 为真。
type ClaimResolvedEvent struct {
	HandId    string
	WindowId  string
	FromSeat  int
	Tile      Tile
	SeatIndex int
	Kind      constant.ClaimKind
	AllPass   bool
}

func (ClaimResolvedEvent) eventKind() constant.EventKind { return constant.EventKindClaimResolved }

// MeldFormedEvent 是副露形成事件。
type MeldFormedEvent struct {
	HandId    string
	SeatIndex int
	Kind      constant.MeldKind
	Tiles     []Tile
	FromSeat  int
}

func (MeldFormedEvent) eventKind() constant.EventKind { return constant.EventKindMeldFormed }

// HuDeclaredEvent 是胡牌事件。
type HuDeclaredEvent struct {
	HandId     string
	SeatIndex  int
	FromSeat   int
	Tile       Tile
	SelfDraw   bool
	RobKong    bool
	AfterKong  bool
	LastTile   bool
	Fans       []FanItem
	FanTotal   int64
	Multiplier int64
}

func (HuDeclaredEvent) eventKind() constant.EventKind { return constant.EventKindHuDeclared }

// PlayerReadyEvent 表示真人座位已为下一手准备。
type PlayerReadyEvent struct {
	SeatIndex int
}

func (PlayerReadyEvent) eventKind() constant.EventKind { return constant.EventKindPlayerReady }

// DiceRolledEvent 是本次服务端掷骰的公开结果。
type DiceRolledEvent struct {
	HandId    string
	SeatIndex int
	Stage     constant.PreHandStage
	Round     int
	Dice      [2]int
	Forced    bool
}

func (DiceRolledEvent) eventKind() constant.EventKind { return constant.EventKindDiceRolled }

// ExchangeSelectedEvent 公开提交状态。
type ExchangeSelectedEvent struct {
	HandId    string
	SeatIndex int
	Forced    bool
}

func (ExchangeSelectedEvent) eventKind() constant.EventKind {
	return constant.EventKindExchangeSelected
}

// ExchangeCompletedEvent 表示三张牌已在四家之间同时交换。
type ExchangeCompletedEvent struct {
	HandId          string
	Direction       constant.ExchangeDirection
	DingqueDeadline int64
}

func (ExchangeCompletedEvent) eventKind() constant.EventKind {
	return constant.EventKindExchangeCompleted
}
