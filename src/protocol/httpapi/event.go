package httpapi

// EventDTO 是牌桌事件。
type EventDTO struct {
	TableId string `json:"table_id"`
	Seq     int64  `json:"seq"`
	Kind    int64  `json:"kind"`
	At      int64  `json:"at"`
	Payload any    `json:"payload"`
}

// TableCreatedPayload 是牌桌创建事件。
type TableCreatedPayload struct {
	HostSeat   int   `json:"host_seat"`
	HostUserId int64 `json:"host_user_id"`
}

// PlayerSeatedPayload 是玩家入座事件。
type PlayerSeatedPayload struct {
	SeatIndex int   `json:"seat_index"`
	UserId    int64 `json:"user_id"`
	IsBot     bool  `json:"is_bot"`
}

// PlayerPendingLeavePayload 是待离开事件。
type PlayerPendingLeavePayload struct {
	SeatIndex int   `json:"seat_index"`
	UserId    int64 `json:"user_id"`
}

// PlayerLeftPayload 是玩家离座事件。
type PlayerLeftPayload struct {
	SeatIndex int   `json:"seat_index"`
	UserId    int64 `json:"user_id"`
	IsBot     bool  `json:"is_bot"`
}

// TableEndedPayload 是牌桌关闭事件。
type TableEndedPayload struct{}

// HostChangedPayload 是 host 转移事件。
type HostChangedPayload struct {
	SeatIndex int   `json:"seat_index"`
	UserId    int64 `json:"user_id"`
}

// HandStartedPayload 是一手牌开始事件。
type HandStartedPayload struct {
	HandId          string `json:"hand_id"`
	DealerSeat      int    `json:"dealer_seat"`
	HandSize        int    `json:"hand_size"`
	WallRemaining   int    `json:"wall_remaining"`
	DingqueDeadline int64  `json:"dingque_deadline"`
}

// TilesDealtPayload 是私有发牌事件。
type TilesDealtPayload struct {
	HandId    string    `json:"hand_id"`
	SeatIndex int       `json:"seat_index"`
	Tiles     []TileDTO `json:"tiles"`
}

// DingqueChosenPayload 是定缺事件。
type DingqueChosenPayload struct {
	HandId    string `json:"hand_id"`
	SeatIndex int    `json:"seat_index"`
	Suit      int64  `json:"suit"`
	Forced    bool   `json:"forced"`
}

// DingquePhaseEndedPayload 是定缺阶段结束事件。
type DingquePhaseEndedPayload struct {
	HandId        string `json:"hand_id"`
	WallRemaining int    `json:"wall_remaining"`
}

// TileDrawnPayload 是私有摸牌事件。
type TileDrawnPayload struct {
	HandId        string  `json:"hand_id"`
	SeatIndex     int     `json:"seat_index"`
	Tile          TileDTO `json:"tile"`
	WallRemaining int     `json:"wall_remaining"`
}

// TileDiscardedPayload 是出牌事件。
type TileDiscardedPayload struct {
	HandId        string  `json:"hand_id"`
	SeatIndex     int     `json:"seat_index"`
	Tile          TileDTO `json:"tile"`
	TurnSeq       int64   `json:"turn_seq"`
	Forced        bool    `json:"forced"`
	WallRemaining int     `json:"wall_remaining"`
}

// TurnStartedPayload 是回合开始事件。
type TurnStartedPayload struct {
	HandId        string `json:"hand_id"`
	SeatIndex     int    `json:"seat_index"`
	Deadline      int64  `json:"deadline"`
	TurnSeq       int64  `json:"turn_seq"`
	WallRemaining int    `json:"wall_remaining"`
}

// HandEndedPayload 是一手牌结束事件。
type HandEndedPayload struct {
	HandId     string         `json:"hand_id"`
	Reason     int64          `json:"reason"`
	Settlement *SettlementDTO `json:"settlement"`
}

// HandSettledPayload 是结算事件的协议预留。
type HandSettledPayload struct {
	HandId     string         `json:"hand_id"`
	Settlement *SettlementDTO `json:"settlement"`
}

// ClaimWindowStartedPayload 是鸣牌窗口的协议预留。
type ClaimWindowStartedPayload struct {
	HandId   string  `json:"hand_id"`
	FromSeat int     `json:"from_seat"`
	Tile     TileDTO `json:"tile"`
	Deadline int64   `json:"deadline"`
}

// ClaimResolvedPayload 是鸣牌结果的协议预留。
type ClaimResolvedPayload struct {
	HandId    string `json:"hand_id"`
	SeatIndex int    `json:"seat_index"`
	Kind      int64  `json:"kind"`
}

// MeldFormedPayload 是副露形成的协议预留。
type MeldFormedPayload struct {
	HandId    string    `json:"hand_id"`
	SeatIndex int       `json:"seat_index"`
	Kind      int64     `json:"kind"`
	Tiles     []TileDTO `json:"tiles"`
}

// HuDeclaredPayload 是胡牌的协议预留。
type HuDeclaredPayload struct {
	HandId    string  `json:"hand_id"`
	SeatIndex int     `json:"seat_index"`
	FromSeat  int     `json:"from_seat"`
	Tile      TileDTO `json:"tile"`
}
