package httpapi

// BaseResp 是所有 HTTP 接口的统一响应信封。
type BaseResp struct {
	Code       int64  `json:"code"`
	Message    string `json:"message"`
	Data       any    `json:"data"`
	ServerTime int64  `json:"server_time"`
}

// TileDTO 是一张麻将牌的协议表示。
type TileDTO struct {
	Suit int64 `json:"suit"`
	Rank int64 `json:"rank"`
}
