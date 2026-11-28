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
	HandId    string
	SeatIndex int
	Tiles     []Tile
}

func (TilesDealtEvent) eventKind() constant.EventKind { return constant.EventKindTilesDealt }

// DingqueChosenEvent 某座位完成定缺。
type DingqueChosenEvent struct {
	HandId    string
	SeatIndex int
	Suit      constant.Suit
	Forced    bool
}

func (DingqueChosenEvent) eventKind() constant.EventKind { return constant.EventKindDingqueChosen }

// DingquePhaseEndedEvent 全部座位完成定缺。
type DingquePhaseEndedEvent struct {
	HandId        string
	WallRemaining int
}

func (DingquePhaseEndedEvent) eventKind() constant.EventKind {
	return constant.EventKindDingquePhaseEnded
}

// TileDrawnEvent 摸牌，只对本人可见。
type TileDrawnEvent struct {
	HandId        string
	SeatIndex     int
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

// ClaimWindowStartedEvent 是碰/杠/胡窗口的协议预留。
type ClaimWindowStartedEvent struct {
	HandId   string
	FromSeat int
	Tile     Tile
	Deadline int64
}

func (ClaimWindowStartedEvent) eventKind() constant.EventKind {
	return constant.EventKindClaimWindowStarted
}

// ClaimResolvedEvent 是鸣牌结果的协议预留。
type ClaimResolvedEvent struct {
	HandId    string
	SeatIndex int
	Kind      constant.ClaimKind
}

func (ClaimResolvedEvent) eventKind() constant.EventKind { return constant.EventKindClaimResolved }

// MeldFormedEvent 是副露形成的协议预留。
type MeldFormedEvent struct {
	HandId    string
	SeatIndex int
	Kind      constant.ClaimKind
	Tiles     []Tile
}

func (MeldFormedEvent) eventKind() constant.EventKind { return constant.EventKindMeldFormed }

// HuDeclaredEvent 是胡牌的协议预留。
type HuDeclaredEvent struct {
	HandId    string
	SeatIndex int
	FromSeat  int
	Tile      Tile
}

func (HuDeclaredEvent) eventKind() constant.EventKind { return constant.EventKindHuDeclared }
