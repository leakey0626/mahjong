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
	resp := &httpapi.LoginResponse{BaseResp: &httpapi.BaseResp{}}
	ip := h.clientIP(r)
	if !h.loginIPLimiter.Take(ip) {
		h.writeBaseError(w, r, resp, status_code.TooManyRequests.ToError("too many login attempts"))
		return
	}
	var request httpapi.LoginRequest
	if err := decodeJSON(w, r, &request, false); err != nil {
		h.writeBaseError(w, r, resp, err)
		return
	}
	nickname := strings.TrimSpace(request.Nickname)
	if nickname == "" {
		nickname = strings.TrimSpace(request.Account)
	}
	accountKey := ip + "|" + strings.ToLower(nickname)
	if !h.loginAccountLimiter.Take(accountKey) {
		h.writeBaseError(w, r, resp, status_code.TooManyRequests.ToError("too many login attempts"))
		return
	}
	if h.login == nil {
		h.writeBaseError(w, r, resp, status_code.InternalError.ToError("login service is not configured"))
		return
	}
	result, err := h.login.Login(r.Context(), value.LoginParam{
		Account:  nickname,
		Password: request.Password,
	})
	if err != nil {
		h.writeBaseError(w, r, resp, err)
		return
	}
	resp.UserId = result.UserId
	resp.Token = result.Token
	resp.Avatar = result.Avatar
	resp.View = converter.ToTableView(result.Table)
	h.writeResponse(w, r, resp)
}

// Logout 处理登出请求。
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	resp := &httpapi.LogoutResponse{BaseResp: &httpapi.BaseResp{}}
	info, ok := authFrom(r.Context())
	if !ok {
		h.writeBaseError(w, r, resp, status_code.Unauthorized.ToError("missing session"))
		return
	}
	if h.login != nil {
		h.login.Logout(info.token)
	} else if h.sessions != nil {
		h.sessions.Delete(info.token)
	}
	h.writeResponse(w, r, resp)
}
