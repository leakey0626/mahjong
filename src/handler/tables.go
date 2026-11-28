package handler

import (
	"net/http"

	"mahjong/src/converter"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	"mahjong/src/protocol/httpapi"
)

// CreateTable 处理开桌请求。
func (h *Handler) CreateTable(w http.ResponseWriter, r *http.Request) {
	info, ok := authFrom(r.Context())
	if !ok {
		h.writeError(w, r, status_code.Unauthorized.ToError("missing session"))
		return
	}
	var request httpapi.CreateTableRequest
	if err := decodeJSON(w, r, &request, true); err != nil {
		h.writeError(w, r, err)
		return
	}
	if h.tables == nil {
		h.writeError(w, r, status_code.InternalError.ToError("table service is not configured"))
		return
	}
	view, err := h.tables.Create(r.Context(), info.userId, value.CreateTableOptions{BotCount: request.BotCount})
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	h.writeSuccess(w, r, converter.ToTableView(view))
}

// ListTables 处理牌桌列表请求。
func (h *Handler) ListTables(w http.ResponseWriter, r *http.Request) {
	info, ok := authFrom(r.Context())
	if !ok {
		h.writeError(w, r, status_code.Unauthorized.ToError("missing session"))
		return
	}
	if h.tables == nil {
		h.writeError(w, r, status_code.InternalError.ToError("table service is not configured"))
		return
	}
	tables, err := h.tables.List(r.Context(), info.userId)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	h.writeSuccess(w, r, httpapi.TableListData{Tables: converter.ToTableSummaryList(tables)})
}
