package handler

import (
	"net/http"
	"strings"

	"mahjong/src/converter"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	"mahjong/src/protocol/httpapi"
)

// Login 处理登录请求。
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	ip := h.clientIP(r)
	if !h.loginIPLimiter.Take(ip) {
		h.writeError(w, r, status_code.TooManyRequests.ToError("too many login attempts"))
		return
	}
	var request httpapi.LoginRequest
	if err := decodeJSON(w, r, &request, false); err != nil {
		h.writeError(w, r, err)
		return
	}
	accountKey := ip + "|" + strings.ToLower(strings.TrimSpace(request.Account))
	if !h.loginAccountLimiter.Take(accountKey) {
		h.writeError(w, r, status_code.TooManyRequests.ToError("too many login attempts"))
		return
	}
	if h.login == nil {
		h.writeError(w, r, status_code.InternalError.ToError("login service is not configured"))
		return
	}
	result, err := h.login.Login(r.Context(), value.LoginParam{
		Account:  request.Account,
		Password: request.Password,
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

// Logout 处理登出请求。
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	info, ok := authFrom(r.Context())
	if !ok {
		h.writeError(w, r, status_code.Unauthorized.ToError("missing session"))
		return
	}
	if h.login != nil {
		h.login.Logout(info.token)
	} else if h.sessions != nil {
		h.sessions.Delete(info.token)
	}
	h.writeSuccess(w, r, nil)
}
