package handler

import (
	"net/http"

	"mahjong/src/converter"
	"mahjong/src/kit/status_code"
	"mahjong/src/protocol/httpapi"
)

// Ledger 处理账本查询请求。
func (h *Handler) Ledger(w http.ResponseWriter, r *http.Request) {
	resp := &httpapi.LedgerResponse{BaseResp: &httpapi.BaseResp{}}
	info, ok := authFrom(r.Context())
	if !ok {
		h.writeBaseError(w, r, resp, status_code.Unauthorized.ToError("missing session"))
		return
	}
	userId, err := requestedUserId(r, info.userId)
	if err != nil {
		h.writeBaseError(w, r, resp, err)
		return
	}
	if h.login == nil {
		h.writeBaseError(w, r, resp, status_code.InternalError.ToError("login service is not configured"))
		return
	}
	ledger, ledgerErr := h.login.Ledger(r.Context(), userId)
	if ledgerErr != nil {
		h.writeBaseError(w, r, resp, ledgerErr)
		return
	}
	resp.Resource = ledger.Coins
	resp.Stints = converter.ToLedgerStints(ledger.Stints)
	h.writeResponse(w, r, resp)
}
