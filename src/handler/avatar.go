package handler

import (
	"net/http"

	"mahjong/src/kit/status_code"
	"mahjong/src/protocol/httpapi"
)

// Avatar 处理读取当前账号头像的请求。
func (h *Handler) Avatar(w http.ResponseWriter, r *http.Request) {
	resp := &httpapi.AvatarResponse{BaseResp: &httpapi.BaseResp{}}
	info, ok := authFrom(r.Context())
	if !ok {
		h.writeBaseError(w, r, resp, status_code.Unauthorized.ToError("missing session"))
		return
	}
	if h.login == nil {
		h.writeBaseError(w, r, resp, status_code.InternalError.ToError("login service is not configured"))
		return
	}
	avatar, err := h.login.Avatar(r.Context(), info.userId)
	if err != nil {
		h.writeBaseError(w, r, resp, err)
		return
	}
	resp.Avatar = avatar
	h.writeResponse(w, r, resp)
}

// UpdateAvatar 处理更换当前账号头像的请求。
func (h *Handler) UpdateAvatar(w http.ResponseWriter, r *http.Request) {
	resp := &httpapi.AvatarResponse{BaseResp: &httpapi.BaseResp{}}
	info, ok := authFrom(r.Context())
	if !ok {
		h.writeBaseError(w, r, resp, status_code.Unauthorized.ToError("missing session"))
		return
	}
	var request httpapi.UpdateAvatarRequest
	if err := decodeJSON(w, r, &request, false); err != nil {
		h.writeBaseError(w, r, resp, err)
		return
	}
	if request.Avatar == nil {
		h.writeBaseError(w, r, resp, status_code.ParamInvalid.ToError("missing avatar"))
		return
	}
	if h.login == nil {
		h.writeBaseError(w, r, resp, status_code.InternalError.ToError("login service is not configured"))
		return
	}
	avatar, err := h.login.UpdateAvatar(r.Context(), info.userId, *request.Avatar)
	if err != nil {
		h.writeBaseError(w, r, resp, err)
		return
	}
	resp.Avatar = avatar
	h.writeResponse(w, r, resp)
}
