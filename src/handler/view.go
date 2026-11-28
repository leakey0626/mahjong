package handler

import (
	"net/http"
	"strconv"

	"mahjong/src/converter"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

// View 处理牌桌视图请求。
func (h *Handler) View(w http.ResponseWriter, r *http.Request) {
	info, ok := authFrom(r.Context())
	if !ok {
		h.writeError(w, r, status_code.Unauthorized.ToError("missing session"))
		return
	}
	query := r.URL.Query()
	tableId := query.Get("tableId")
	if tableId == "" {
		tableId = query.Get("table_id")
	}
	sinceSeq := int64(0)
	sinceRaw := query.Get("sinceSeq")
	if sinceRaw == "" {
		sinceRaw = query.Get("since_seq")
	}
	if sinceRaw != "" {
		parsed, err := strconv.ParseInt(sinceRaw, 10, 64)
		if err != nil || parsed < 0 {
			h.writeError(w, r, status_code.ParamInvalid.ToError("invalid since_seq"))
			return
		}
		sinceSeq = parsed
	}
	if h.tables == nil {
		h.writeError(w, r, status_code.InternalError.ToError("table service is not configured"))
		return
	}
	view, err := h.tables.View(r.Context(), value.ViewQueryParam{
		UserId:   info.userId,
		TableId:  tableId,
		SinceSeq: sinceSeq,
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	h.writeSuccess(w, r, converter.ToTableView(view))
}
