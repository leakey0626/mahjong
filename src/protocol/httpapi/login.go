package httpapi

// RegisterRequest 是注册请求。
type RegisterRequest struct {
	Nickname   string `json:"nickname"`
	Password   string `json:"password"`
	Mode       string `json:"mode,omitempty"`
	InviteCode string `json:"invite_code"`
}

// LoginRequest 是登录请求；nickname 与 tex-fe 对齐，account 作为保留别名。
type LoginRequest struct {
	Nickname string `json:"nickname,omitempty"`
	Account  string `json:"account,omitempty"`
	Password string `json:"password"`
	Mode     string `json:"mode,omitempty"`
}

// LoginResponse 是注册或登录成功后的会话与视图。
type LoginResponse struct {
	BaseResp *BaseResp     `json:"base_resp"`
	UserId   int64         `json:"user_id"`
	Token    string        `json:"token"`
	Avatar   string        `json:"avatar"`
	View     *TableViewDTO `json:"view,omitempty"`
}

// GetBaseResp 返回响应信封。
func (r *LoginResponse) GetBaseResp() *BaseResp {
	return r.BaseResp
}

// UpdateAvatarRequest 是头像更新请求；用指针区分首个头像与缺失字段。
type UpdateAvatarRequest struct {
	Avatar *int `json:"avatar"`
}

// AvatarResponse 是当前账号保存的头像。
type AvatarResponse struct {
	BaseResp *BaseResp `json:"base_resp"`
	Avatar   string    `json:"avatar"`
}

// GetBaseResp 返回响应信封。
func (r *AvatarResponse) GetBaseResp() *BaseResp {
	return r.BaseResp
}

// LogoutResponse 是登出响应。
type LogoutResponse struct {
	BaseResp *BaseResp `json:"base_resp"`
}

// GetBaseResp 返回响应信封。
func (r *LogoutResponse) GetBaseResp() *BaseResp {
	return r.BaseResp
}

// StintDTO 是一条在座记录；exit_resources 为每手结算累加后的净分。
type StintDTO struct {
	Id            string `json:"id"`
	TableId       string `json:"table_id"`
	SeatIndex     int    `json:"seat_index"`
	Entry         int64  `json:"entry"`
	ExitResources int64  `json:"exit_resources"`
	StartTime     int64  `json:"start_time"`
	EndTime       int64  `json:"end_time"`
}

// LedgerResponse 是玩家金币与在座历史。
type LedgerResponse struct {
	BaseResp *BaseResp  `json:"base_resp"`
	Resource int64      `json:"resource"`
	Stints   []StintDTO `json:"stints"`
}

// GetBaseResp 返回响应信封。
func (r *LedgerResponse) GetBaseResp() *BaseResp {
	return r.BaseResp
}
