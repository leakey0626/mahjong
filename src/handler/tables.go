package handler

import (
	"net/http"

	"mahjong/src/converter"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	"mahjong/src/manager/dal/botprofile"
	"mahjong/src/protocol/httpapi"
)

// CreateTable 处理开桌请求。
func (h *Handler) CreateTable(w http.ResponseWriter, r *http.Request) {
	resp := &httpapi.CreateTableResponse{BaseResp: &httpapi.BaseResp{}}
	info, ok := authFrom(r.Context())
	if !ok {
		h.writeBaseError(w, r, resp, status_code.Unauthorized.ToError("missing session"))
		return
	}
	var request httpapi.CreateTableRequest
	if err := decodeJSON(w, r, &request, true); err != nil {
		h.writeBaseError(w, r, resp, err)
		return
	}
	if h.tables == nil {
		h.writeBaseError(w, r, resp, status_code.InternalError.ToError("table service is not configured"))
		return
	}
	view, err := h.tables.Create(r.Context(), info.userId, value.CreateTableOptions{BotCount: request.BotCount})
	if err != nil {
		h.writeBaseError(w, r, resp, err)
		return
	}
	resp.View = converter.ToTableView(view)
	h.writeResponse(w, r, resp)
}

// ListTables 处理牌桌列表请求。
func (h *Handler) ListTables(w http.ResponseWriter, r *http.Request) {
	resp := &httpapi.ListTablesResponse{BaseResp: &httpapi.BaseResp{}}
	info, ok := authFrom(r.Context())
	if !ok {
		h.writeBaseError(w, r, resp, status_code.Unauthorized.ToError("missing session"))
		return
	}
	if h.tables == nil {
		h.writeBaseError(w, r, resp, status_code.InternalError.ToError("table service is not configured"))
		return
	}
	tables, err := h.tables.List(r.Context(), info.userId)
	if err != nil {
		h.writeBaseError(w, r, resp, err)
		return
	}
	resp.Tables = converter.ToTableSummaryList(tables)
	h.writeResponse(w, r, resp)
}

// SystemBots 处理系统机器人列表请求。
func (h *Handler) SystemBots(w http.ResponseWriter, r *http.Request) {
	resp := &httpapi.SystemBotsResponse{BaseResp: &httpapi.BaseResp{}, Bots: make([]httpapi.SystemBotDTO, 0)}
	if _, ok := authFrom(r.Context()); !ok {
		h.writeBaseError(w, r, resp, status_code.Unauthorized.ToError("missing session"))
		return
	}
	for _, bot := range h.systemBots() {
		if bot == nil {
			continue
		}
		resp.Bots = append(resp.Bots, httpapi.SystemBotDTO{
			BotId:  bot.BotID,
			UserId: botprofile.BotUserId(bot.BotID),
			Name:   bot.Name,
			Avatar: bot.Avatar,
			Tier:   string(bot.Tier),
		})
	}
	h.writeResponse(w, r, resp)
}
