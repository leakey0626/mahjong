package handler

import (
	"net/http"

	"mahjong/src/converter"
	"mahjong/src/kit/status_code"
)

// Ledger 处理账本查询请求。
func (h *Handler) Ledger(w http.ResponseWriter, r *http.Request) {
	info, ok := authFrom(r.Context())
	if !ok {
		h.writeError(w, r, status_code.Unauthorized.ToError("missing session"))
		return
	}
	if h.login == nil {
		h.writeError(w, r, status_code.InternalError.ToError("login service is not configured"))
		return
	}
	ledger, err := h.login.Ledger(r.Context(), info.userId)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	h.writeSuccess(w, r, converter.ToLedgerData(ledger.Coins, ledger.Stints))
}
