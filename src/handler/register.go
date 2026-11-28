package handler

import (
	"net/http"

	"mahjong/src/converter"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	"mahjong/src/protocol/httpapi"
)

// Register 处理注册请求。
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	if !h.registerIPLimiter.Take(h.clientIP(r)) {
		h.writeError(w, r, status_code.TooManyRequests.ToError("too many registration attempts"))
		return
	}
	var request httpapi.RegisterRequest
	if err := decodeJSON(w, r, &request, false); err != nil {
		h.writeError(w, r, err)
		return
	}
	if h.login == nil {
		h.writeError(w, r, status_code.InternalError.ToError("login service is not configured"))
		return
	}
	result, err := h.login.Register(r.Context(), value.RegisterParam{
		Nickname:   request.Nickname,
		Password:   request.Password,
		InviteCode: request.InviteCode,
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	h.writeSuccess(w, r, httpapi.LoginData{
		UserId: result.UserId,
		Token:  result.Token,
		View:   converter.ToTableView(result.Table),
	})
}
