package httpapi

// TableViewDTO 是发给单个观察者的牌桌视图。
type TableViewDTO struct {
	Seq            int64           `json:"seq"`
	NextCommandSeq int64           `json:"next_command_seq"`
	ServerTime     int64           `json:"server_time"`
	TableId        string          `json:"table_id"`
	Status         int64           `json:"status"`
	Phase          int64           `json:"phase"`
	HostSeat       int             `json:"host_seat"`
	HostUserId     int64           `json:"host_user_id"`
	MySeat         int             `json:"my_seat"`
	Seats          []SeatViewDTO   `json:"seats"`
	Hand           *HandViewDTO    `json:"hand"`
	TableEnded     bool            `json:"table_ended"`
	Config         *TableConfigDTO `json:"config"`
	Events         []EventDTO      `json:"events"`
}

// SeatViewDTO 是牌桌座位的公开信息。
type SeatViewDTO struct {
	SeatIndex    int    `json:"seat_index"`
	UserId       int64  `json:"user_id"`
	Nickname     string `json:"nickname"`
	Avatar       string `json:"avatar"`
	IsBot        bool   `json:"is_bot"`
	PendingLeave bool   `json:"pending_leave"`
	Status       int64  `json:"status"`
	DingqueSuit  int64  `json:"dingque_suit"`
	HasDingque   bool   `json:"has_dingque"`
}

// DiscardViewDTO 是一条公开弃牌。
type DiscardViewDTO struct {
	SeatIndex int     `json:"seat_index"`
	Tile      TileDTO `json:"tile"`
	TurnSeq   int64   `json:"turn_seq"`
	Forced    bool    `json:"forced"`
}

// HandPlayerViewDTO 是其他玩家在一手牌中的公开信息。
type HandPlayerViewDTO struct {
	SeatIndex   int    `json:"seat_index"`
	UserId      int64  `json:"user_id"`
	Nickname    string `json:"nickname"`
	Avatar      string `json:"avatar"`
	IsBot       bool   `json:"is_bot"`
	TileCount   int    `json:"tile_count"`
	DingqueSuit int64  `json:"dingque_suit"`
	HasDingque  bool   `json:"has_dingque"`
	IsDealer    bool   `json:"is_dealer"`
	IsActing    bool   `json:"is_acting"`
}

// HandViewDTO 是一手牌的视图。
type HandViewDTO struct {
	HandId          string              `json:"hand_id"`
	Phase           int64               `json:"phase"`
	DealerSeat      int                 `json:"dealer_seat"`
	ActingSeat      int                 `json:"acting_seat"`
	Deadline        int64               `json:"deadline"`
	DingqueDeadline int64               `json:"dingque_deadline"`
	WallRemaining   int                 `json:"wall_remaining"`
	Discards        [4][]TileDTO        `json:"discards"`
	LastDiscard     *DiscardViewDTO     `json:"last_discard"`
	MyTiles         []TileDTO           `json:"my_tiles"`
	MyDrawnTile     *TileDTO            `json:"my_drawn_tile"`
	Players         []HandPlayerViewDTO `json:"players"`
	Settlement      *SettlementDTO      `json:"settlement"`
	ClaimWindow     *ClaimWindowDTO     `json:"claim_window"`
}

// ClaimWindowDTO 是碰/杠/胡窗口的协议预留。
type ClaimWindowDTO struct {
	HandId   string           `json:"hand_id"`
	FromSeat int              `json:"from_seat"`
	Tile     TileDTO          `json:"tile"`
	Options  []ClaimOptionDTO `json:"options"`
	Deadline int64            `json:"deadline"`
}

// ClaimOptionDTO 是一个可执行鸣牌选项。
type ClaimOptionDTO struct {
	Kind     int64   `json:"kind"`
	Tile     TileDTO `json:"tile"`
	FromSeat int     `json:"from_seat"`
}

// SettlementDTO 是一手牌的结算。
type SettlementDTO struct {
	HandId  string               `json:"hand_id"`
	Reason  int64                `json:"reason"`
	Entries []SettlementEntryDTO `json:"entries"`
}

// SettlementEntryDTO 是一名玩家的结算明细。
type SettlementEntryDTO struct {
	SeatIndex  int          `json:"seat_index"`
	UserId     int64        `json:"user_id"`
	IsBot      bool         `json:"is_bot"`
	DeltaCoins int64        `json:"delta_coins"`
	Fans       []FanItemDTO `json:"fans"`
}

// FanItemDTO 是一种番型。
type FanItemDTO struct {
	Name       string `json:"name"`
	Multiplier int64  `json:"multiplier"`
}

// TableConfigDTO 是建桌时快照的配置。
type TableConfigDTO struct {
	ActionTimeoutSeconds           int  `json:"action_timeout_seconds"`
	DingqueTimeoutSeconds          int  `json:"dingque_timeout_seconds"`
	AutoStartDelaySeconds          int  `json:"auto_start_delay_seconds"`
	DisconnectLeaveSeconds         int  `json:"disconnect_leave_seconds"`
	PendingLeaveActionDelaySeconds int  `json:"pending_leave_action_delay_seconds"`
	DisconnectScanIntervalSeconds  int  `json:"disconnect_scan_interval_seconds"`
	EnableBots                     bool `json:"enable_bots"`
}
