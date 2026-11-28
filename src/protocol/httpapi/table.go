package httpapi

// CreateTableRequest 是开桌请求。
type CreateTableRequest struct {
	BotCount int `json:"bot_count"`
}

// TableSummaryDTO 是牌桌列表中的一项。
type TableSummaryDTO struct {
	TableId       string `json:"table_id"`
	Status        int64  `json:"status"`
	Phase         int64  `json:"phase"`
	SeatCount     int    `json:"seat_count"`
	HumanCount    int    `json:"human_count"`
	BotCount      int    `json:"bot_count"`
	WallRemaining int    `json:"wall_remaining"`
	HostSeat      int    `json:"host_seat"`
	HostUserId    int64  `json:"host_user_id"`
	CreatedAt     int64  `json:"created_at"`
}

// TableListData 是牌桌列表响应。
type TableListData struct {
	Tables []TableSummaryDTO `json:"tables"`
}
