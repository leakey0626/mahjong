package handler

import (
	"net/http"
	"strconv"

	"mahjong/src/converter"
	"mahjong/src/kit/status_code"
	"mahjong/src/protocol/httpapi"
)

const (
	defaultSettlementLimit = 20
	maxSettlementLimit     = 100
)

// Settlements 返回本人的结算历史。
func (h *Handler) Settlements(w http.ResponseWriter, r *http.Request) {
	resp := &httpapi.SettlementsResponse{BaseResp: &httpapi.BaseResp{}, Settlements: make([]httpapi.SettlementHistoryDTO, 0)}
	info, ok := authFrom(r.Context())
	if !ok {
		h.writeBaseError(w, r, resp, status_code.Unauthorized.ToError("missing session"))
		return
	}
	limit := defaultSettlementLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			h.writeBaseError(w, r, resp, status_code.ParamInvalid.ToError("limit is invalid"))
			return
		}
		if parsed > maxSettlementLimit {
			parsed = maxSettlementLimit
		}
		limit = parsed
	}
	if h.login == nil {
		h.writeBaseError(w, r, resp, status_code.InternalError.ToError("login service is not configured"))
		return
	}
	rows, err := h.login.Settlements(r.Context(), info.userId, limit)
	if err != nil {
		h.writeBaseError(w, r, resp, err)
		return
	}
	resp.Settlements = converter.ToSettlementHistory(rows)
	h.writeResponse(w, r, resp)
}
