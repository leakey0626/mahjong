package httpapi

// RegisterRequest 是注册请求。
type RegisterRequest struct {
	Nickname   string `json:"nickname"`
	Password   string `json:"password"`
	InviteCode string `json:"invite_code"`
}

// LoginRequest 是登录请求。
type LoginRequest struct {
	Account  string `json:"account"`
	Password string `json:"password"`
}

// LoginData 是注册或登录成功后的会话与视图。
type LoginData struct {
	UserId int64         `json:"user_id"`
	Token  string        `json:"token"`
	View   *TableViewDTO `json:"view"`
}

// StintDTO 是一条在座记录。
type StintDTO struct {
	Id        string `json:"id"`
	TableId   string `json:"table_id"`
	UserId    int64  `json:"user_id"`
	SeatIndex int    `json:"seat_index"`
	Entry     int64  `json:"entry"`
	ExitCoins int64  `json:"exit_coins"`
	StartTime int64  `json:"start_time"`
	EndTime   int64  `json:"end_time"`
}

// LedgerData 是玩家金币与在座历史。
type LedgerData struct {
	Coins  int64      `json:"coins"`
	Stints []StintDTO `json:"stints"`
}
