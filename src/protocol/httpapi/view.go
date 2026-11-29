package httpapi

// GetViewResponse 是牌桌视图响应。
type GetViewResponse struct {
	BaseResp *BaseResp     `json:"base_resp"`
	View     *TableViewDTO `json:"view,omitempty"`
}

// GetBaseResp 返回响应信封。
func (r *GetViewResponse) GetBaseResp() *BaseResp {
	return r.BaseResp
}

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
	SpectatorSeat  *int            `json:"spectator_seat_index,omitempty"`
	TableClosing   bool            `json:"table_closing,omitempty"`
	Seats          []SeatViewDTO   `json:"seats"`
	Hand           *HandViewDTO    `json:"hand"`
	PreHand        *PreHandViewDTO `json:"prehand,omitempty"`
	TableEnded     bool            `json:"table_ended"`
	Config         *TableConfigDTO `json:"config"`
	MyCoins        *int64          `json:"my_coins,omitempty"`
	Events         []EventDTO      `json:"events"`

	AvatarGiftCooldownMS int64 `json:"avatar_gift_cooldown_ms"`
}

// PreHandViewDTO 是发牌前的公开掷骰状态。
type PreHandViewDTO struct {
	HandId               string        `json:"hand_id"`
	Stage                int64         `json:"stage"`
	DealerSeat           int           `json:"dealer_seat"`
	RollingSeat          int           `json:"rolling_seat"`
	Rolling              bool          `json:"rolling,omitempty"`
	AnimationRemainingMS int64         `json:"animation_remaining_ms,omitempty"`
	Round                int           `json:"round"`
	Deadline             int64         `json:"deadline"`
	Rolls                []DiceRollDTO `json:"rolls"`
	ExchangeDirection    *int64        `json:"exchange_direction,omitempty"`
}

// DiceRollDTO 是某个座位的公开掷骰结果。
type DiceRollDTO struct {
	SeatIndex int    `json:"seat_index"`
	Stage     int64  `json:"stage"`
	Round     int    `json:"round"`
	Dice      [2]int `json:"dice"`
}

// SeatViewDTO 是牌桌座位的公开信息。
type SeatViewDTO struct {
	SeatIndex    int    `json:"seat_index"`
	UserId       int64  `json:"user_id"`
	Nickname     string `json:"nickname"`
	Avatar       string `json:"avatar"`
	IsBot        bool   `json:"is_bot"`
	PendingLeave bool   `json:"pending_leave"`
	Ready        bool   `json:"ready"`
	Status       int64  `json:"status"`
	DingqueSuit  int64  `json:"dingque_suit"`
	HasDingque   bool   `json:"has_dingque"`
	SessionDelta int64  `json:"session_delta"`
}

// DiscardViewDTO 是一条公开弃牌。
type DiscardViewDTO struct {
	SeatIndex int     `json:"seat_index"`
	Tile      TileDTO `json:"tile"`
	TurnSeq   int64   `json:"turn_seq"`
	Forced    bool    `json:"forced"`
}

// MeldDTO 是一副公开副露。
type MeldDTO struct {
	Kind     int64     `json:"kind"`
	Tiles    []TileDTO `json:"tiles"`
	FromSeat int       `json:"from_seat"`
}

// HandPlayerViewDTO 是其他玩家在一手牌中的公开信息。
type HandPlayerViewDTO struct {
	SeatIndex     int       `json:"seat_index"`
	UserId        int64     `json:"user_id"`
	Nickname      string    `json:"nickname"`
	Avatar        string    `json:"avatar"`
	IsBot         bool      `json:"is_bot"`
	TileCount     int       `json:"tile_count"`
	DingqueSuit   int64     `json:"dingque_suit"`
	HasDingque    bool      `json:"has_dingque"`
	HasExchanged  bool      `json:"has_exchanged"`
	IsDealer      bool      `json:"is_dealer"`
	IsActing      bool      `json:"is_acting"`
	IsWon         bool      `json:"is_won"`
	Melds         []MeldDTO `json:"melds"`
	RevealedTiles []TileDTO `json:"revealed_tiles"`
}

// HandViewDTO 是一手牌的视图。
type HandViewDTO struct {
	HandId              string               `json:"hand_id"`
	Phase               int64                `json:"phase"`
	DealerSeat          int                  `json:"dealer_seat"`
	ActingSeat          int                  `json:"acting_seat"`
	Deadline            int64                `json:"deadline"`
	DingqueDeadline     int64                `json:"dingque_deadline"`
	ExchangeDeadline    int64                `json:"exchange_deadline"`
	WallRemaining       int                  `json:"wall_remaining"`
	Discards            [4][]TileDTO         `json:"discards"`
	LastDiscard         *DiscardViewDTO      `json:"last_discard"`
	MyTiles             []TileDTO            `json:"my_tiles"`
	MyDrawnTile         *TileDTO             `json:"my_drawn_tile"`
	MyExchangeTiles     []TileDTO            `json:"my_exchange_tiles"`
	MyReceivedTiles     []TileDTO            `json:"my_received_tiles"`
	Players             []HandPlayerViewDTO  `json:"players"`
	Settlement          *SettlementDTO       `json:"settlement"`
	ClaimWindow         *ClaimWindowDTO      `json:"claim_window"`
	Wins                []WinDTO             `json:"wins"`
	TurnOptions         []ClaimOptionDTO     `json:"turn_options"`
	TurnOptionsDeadline int64                `json:"turn_options_deadline,omitempty"`
	Scoreboard          []ScoreboardEntryDTO `json:"scoreboard"`
	ActionHint          *ActionHintDTO       `json:"action_hint,omitempty"`
}

// ActionHintDTO 是当前行动真人的私有打法建议。
type ActionHintDTO struct {
	Task      int64     `json:"task"`
	Suit      int64     `json:"suit,omitempty"`
	Tiles     []TileDTO `json:"tiles,omitempty"`
	Tile      *TileDTO  `json:"tile,omitempty"`
	ClaimKind int64     `json:"claim_kind,omitempty"`
	WindowId  string    `json:"window_id,omitempty"`
	TurnSeq   int64     `json:"turn_seq,omitempty"`
}

// WinDTO 是一次胡牌的公开记录。
type WinDTO struct {
	Seat       int          `json:"seat"`
	FromSeat   int          `json:"from_seat"`
	Tile       TileDTO      `json:"tile"`
	SelfDraw   bool         `json:"self_draw"`
	RobKong    bool         `json:"rob_kong"`
	AfterKong  bool         `json:"after_kong"`
	LastTile   bool         `json:"last_tile"`
	Fans       []FanItemDTO `json:"fans"`
	FanTotal   int64        `json:"fan_total"`
	Multiplier int64        `json:"multiplier"`
	Payers     []int        `json:"payers"`
}

// ScoreboardEntryDTO 是一名玩家在本手中的实时分数。
type ScoreboardEntryDTO struct {
	SeatIndex int   `json:"seat_index"`
	Delta     int64 `json:"delta"`
}

// ClaimWindowDTO 是碰/杠/胡窗口；Options 只对观察者本人且尚未响应时填充。
type ClaimWindowDTO struct {
	HandId     string           `json:"hand_id"`
	WindowId   string           `json:"window_id"`
	FromSeat   int              `json:"from_seat"`
	Tile       TileDTO          `json:"tile"`
	TurnSeq    int64            `json:"turn_seq"`
	RobKong    bool             `json:"rob_kong"`
	Deadline   int64            `json:"deadline"`
	Options    []ClaimOptionDTO `json:"options"`
	Responded  bool             `json:"responded"`
	MyResponse int64            `json:"my_response"`
}

// ClaimOptionDTO 是一个可执行鸣牌选项。
type ClaimOptionDTO struct {
	Kind       int64        `json:"kind"`
	Tile       TileDTO      `json:"tile"`
	FromSeat   int          `json:"from_seat"`
	Fans       []FanItemDTO `json:"fans"`
	FanTotal   int64        `json:"fan_total"`
	Multiplier int64        `json:"multiplier"`
}

// SettlementDTO 是一手牌的结算。
type SettlementDTO struct {
	HandId  string               `json:"hand_id"`
	Reason  int64                `json:"reason"`
	Entries []SettlementEntryDTO `json:"entries"`
}

// SettlementEntryDTO 是一名玩家的结算明细。
type SettlementEntryDTO struct {
	SeatIndex      int            `json:"seat_index"`
	UserId         int64          `json:"user_id"`
	IsBot          bool           `json:"is_bot"`
	DeltaCoins     int64          `json:"delta_coins"`
	Won            bool           `json:"won"`
	FanTotal       int64          `json:"fan_total"`
	Multiplier     int64          `json:"multiplier"`
	Fans           []FanItemDTO   `json:"fans"`
	Items          []ScoreItemDTO `json:"items"`
	HuaZhu         bool           `json:"hua_zhu"`
	Tings          []TileDTO      `json:"tings"`
	TingFanTotal   int64          `json:"ting_fan_total"`
	TingMultiplier int64          `json:"ting_multiplier"`
}

// ScoreItemDTO 是一笔有符号收支。
type ScoreItemDTO struct {
	Kind             int64 `json:"kind"`
	Amount           int64 `json:"amount"`
	CounterpartySeat *int  `json:"counterparty_seat,omitempty"`
}

// FanItemDTO 是一种番型的名称与番数。
type FanItemDTO struct {
	Name string `json:"name"`
	Fan  int64  `json:"fan"`
}

// TableConfigDTO 是建桌时快照的配置。
type TableConfigDTO struct {
	ActionTimeoutSeconds           int  `json:"action_timeout_seconds"`
	DingqueTimeoutSeconds          int  `json:"dingque_timeout_seconds"`
	ClaimTimeoutSeconds            int  `json:"claim_timeout_seconds"`
	DiceTimeoutSeconds             int  `json:"dice_timeout_seconds"`
	ExchangeTimeoutSeconds         int  `json:"exchange_timeout_seconds"`
	DisconnectLeaveSeconds         int  `json:"disconnect_leave_seconds"`
	PendingLeaveActionDelaySeconds int  `json:"pending_leave_action_delay_seconds"`
	DisconnectScanIntervalSeconds  int  `json:"disconnect_scan_interval_seconds"`
	EnableBots                     bool `json:"enable_bots"`
}
