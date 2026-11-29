package handler

import (
	"net/http"
	"strconv"

	"mahjong/src/constant"
	"mahjong/src/converter"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	"mahjong/src/protocol/httpapi"
)

// View 处理牌桌视图请求。
func (h *Handler) View(w http.ResponseWriter, r *http.Request) {
	resp := &httpapi.GetViewResponse{BaseResp: &httpapi.BaseResp{}}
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
		parsed, parseErr := strconv.ParseInt(sinceRaw, 10, 64)
		if parseErr != nil || parsed < 0 {
			h.writeBaseError(w, r, resp, status_code.ParamInvalid.ToError("invalid since_seq"))
			return
		}
		sinceSeq = parsed
	}
	snapshot := false
	if raw := query.Get("snapshot"); raw != "" {
		parsed, parseErr := strconv.ParseBool(raw)
		if parseErr != nil {
			h.writeBaseError(w, r, resp, status_code.ParamInvalid.ToError("invalid snapshot"))
			return
		}
		snapshot = parsed
	}
	var spectatorSeat *int
	if raw := query.Get("spectatorSeat"); raw != "" {
		seat := -1
		if raw != "auto" {
			parsed, parseErr := strconv.Atoi(raw)
			if parseErr != nil || parsed < 0 || parsed >= constant.SeatCount {
				h.writeBaseError(w, r, resp, status_code.ParamInvalid.ToError("invalid spectator seat"))
				return
			}
			seat = parsed
		}
		spectatorSeat = &seat
	}
	if h.tables == nil {
		h.writeBaseError(w, r, resp, status_code.InternalError.ToError("table service is not configured"))
		return
	}
	view, viewErr := h.tables.View(r.Context(), value.ViewQueryParam{
		UserId:        userId,
		TableId:       tableId,
		SinceSeq:      sinceSeq,
		Snapshot:      snapshot,
		SpectatorSeat: spectatorSeat,
	})
	if viewErr != nil {
		h.writeBaseError(w, r, resp, viewErr)
		return
	}
	resp.View = converter.ToTableView(view)
	h.writeResponse(w, r, resp)
}
