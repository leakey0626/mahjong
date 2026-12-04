package httpapi

// CreateTableRequest 是开桌请求。
type CreateTableRequest struct {
	BotCount int `json:"bot_count"`
}

// TableSummaryDTO 是牌桌列表中的一项。
type TableSummaryDTO struct {
	TableId       string                  `json:"table_id"`
	Status        int64                   `json:"status"`
	Phase         int64                   `json:"phase"`
	SeatCount     int                     `json:"seat_count"`
	HumanCount    int                     `json:"human_count"`
	BotCount      int                     `json:"bot_count"`
	WallRemaining int                     `json:"wall_remaining"`
	HostSeat      int                     `json:"host_seat"`
	HostUserId    int64                   `json:"host_user_id"`
	CreatedAt     int64                   `json:"created_at"`
	Joinable      bool                    `json:"joinable"`
	Players       []TablePlayerSummaryDTO `json:"players"`
}

// TablePlayerSummaryDTO 是房间列表中的座位玩家资料。
type TablePlayerSummaryDTO struct {
	SeatIndex int    `json:"seat_index"`
	UserId    int64  `json:"user_id"`
	Nickname  string `json:"nickname"`
	Avatar    string `json:"avatar"`
	IsBot     bool   `json:"is_bot"`
}

// CreateTableResponse 是开桌响应。
type CreateTableResponse struct {
	BaseResp *BaseResp     `json:"base_resp"`
	View     *TableViewDTO `json:"view,omitempty"`
}

// GetBaseResp 返回响应信封。
func (r *CreateTableResponse) GetBaseResp() *BaseResp {
	return r.BaseResp
}

// ListTablesResponse 是牌桌列表响应。
type ListTablesResponse struct {
	BaseResp *BaseResp         `json:"base_resp"`
	Tables   []TableSummaryDTO `json:"tables"`
}

// GetBaseResp 返回响应信封。
func (r *ListTablesResponse) GetBaseResp() *BaseResp {
	return r.BaseResp
}

// SystemBotDTO 是一只系统机器人。
type SystemBotDTO struct {
	BotId  int64  `json:"bot_id"`
	UserId int64  `json:"user_id"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	Tier   string `json:"tier"`
}

// SystemBotsResponse 是系统机器人列表。
type SystemBotsResponse struct {
	BaseResp *BaseResp      `json:"base_resp"`
	Bots     []SystemBotDTO `json:"bots"`
}

// GetBaseResp 返回响应信封。
func (r *SystemBotsResponse) GetBaseResp() *BaseResp {
	return r.BaseResp
}

// SettlementHistoryDTO 是已落库的一手结算明细。
type SettlementHistoryDTO struct {
	HandId     string `json:"hand_id"`
	TableId    string `json:"table_id"`
	StintId    string `json:"stint_id"`
	SeatIndex  int    `json:"seat_index"`
	DeltaCoins int64  `json:"delta_coins"`
	EndReason  int64  `json:"end_reason"`
	Won        bool   `json:"won"`
	FanTotal   int64  `json:"fan_total"`
	Multiplier int64  `json:"multiplier"`
	HuaZhu     bool   `json:"hua_zhu"`
	CreateTime int64  `json:"create_time"`
}

// SettlementsResponse 是本人的结算历史。
type SettlementsResponse struct {
	BaseResp    *BaseResp              `json:"base_resp"`
	Settlements []SettlementHistoryDTO `json:"settlements"`
}

// GetBaseResp 返回响应信封。
func (r *SettlementsResponse) GetBaseResp() *BaseResp {
	return r.BaseResp
}
