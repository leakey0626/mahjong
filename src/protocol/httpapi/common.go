package httpapi

// BaseResp 是 tex 风格的响应业务状态，所有响应都以 base_resp 嵌套返回。
type BaseResp struct {
	Code    int64  `json:"code"`
	Message string `json:"message"`
}

// ErrorResponse 用于中间件等无法预知具体响应结构的错误。
type ErrorResponse struct {
	BaseResp *BaseResp `json:"base_resp"`
}

// GetBaseResp 返回响应信封。
func (r *ErrorResponse) GetBaseResp() *BaseResp {
	return r.BaseResp
}

// TileDTO 是一张麻将牌的协议表示。
type TileDTO struct {
	Suit int64 `json:"suit"`
	Rank int64 `json:"rank"`
}
