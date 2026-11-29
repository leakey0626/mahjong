package httpapi

// CommandRequest 是牌桌命令的协议请求；不同 kind 只读取各自字段。
type CommandRequest struct {
	TableId     string    `json:"table_id"`
	Seq         int64     `json:"seq"`
	Kind        int64     `json:"kind"`
	SeatIndex   *int      `json:"seat_index,omitempty"`
	HandId      string    `json:"hand_id,omitempty"`
	DingqueSuit *int64    `json:"dingque_suit,omitempty"`
	Tile        *TileDTO  `json:"tile,omitempty"`
	Tiles       []TileDTO `json:"tiles,omitempty"`
	ViewSeq     int64     `json:"view_seq,omitempty"`
	BotId       int64     `json:"bot_id,omitempty"`
	BotUserId   *int64    `json:"bot_user_id,omitempty"`
	ClaimKind   int64     `json:"claim_kind,omitempty"`
	FromSeat    int       `json:"from_seat,omitempty"`
	WindowId    string    `json:"window_id,omitempty"`

	InteractionKind string `json:"interaction_kind,omitempty"`
	TargetUserId    int64  `json:"target_user_id,omitempty"`
}

// CommandResultDTO 是命令执行结果。
type CommandResultDTO struct {
	Seq      int64         `json:"seq"`
	Accepted bool          `json:"accepted"`
	TableId  string        `json:"table_id"`
	HandId   string        `json:"hand_id"`
	View     *TableViewDTO `json:"view"`
}

// SubmitCommandResponse 是命令响应；失败但已有新视图时仍填充 result。
type SubmitCommandResponse struct {
	BaseResp *BaseResp         `json:"base_resp"`
	Result   *CommandResultDTO `json:"result,omitempty"`
}

// GetBaseResp 返回响应信封。
func (r *SubmitCommandResponse) GetBaseResp() *BaseResp {
	return r.BaseResp
}
