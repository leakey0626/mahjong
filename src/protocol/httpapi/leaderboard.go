package httpapi

// LeaderboardEntryDTO 是排行榜上的一名玩家或机器人。
type LeaderboardEntryDTO struct {
	Rank     int    `json:"rank"`
	UserId   int64  `json:"user_id"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
	IsBot    bool   `json:"is_bot"`
	Score    int64  `json:"score"`
}

// LeaderboardResponse 是正分排行榜响应。
type LeaderboardResponse struct {
	BaseResp *BaseResp             `json:"base_resp"`
	Entries  []LeaderboardEntryDTO `json:"entries"`
}

// GetBaseResp 返回响应信封。
func (r *LeaderboardResponse) GetBaseResp() *BaseResp {
	return r.BaseResp
}
