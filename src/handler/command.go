package handler

import (
	"net/http"

	"mahjong/src/converter"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	"mahjong/src/protocol/httpapi"
)

// Command 处理牌桌命令请求。
func (h *Handler) Command(w http.ResponseWriter, r *http.Request) {
	resp := &httpapi.SubmitCommandResponse{BaseResp: &httpapi.BaseResp{}}
	info, ok := authFrom(r.Context())
	if !ok {
		h.writeBaseError(w, r, resp, status_code.Unauthorized.ToError("missing session"))
		return
	}
	var request httpapi.CommandRequest
	if err := decodeJSON(w, r, &request, false); err != nil {
		h.writeBaseError(w, r, resp, err)
		return
	}
	payload, err := converter.ToCommandPayload(request)
	if err != nil {
		h.writeBaseError(w, r, resp, err)
		return
	}
	if h.tables == nil {
		h.writeBaseError(w, r, resp, status_code.InternalError.ToError("table service is not configured"))
		return
	}
	result, submitErr := h.tables.Submit(r.Context(), value.Command{
		UserId:  info.userId,
		TableId: request.TableId,
		Seq:     request.Seq,
		Payload: payload,
	})
	data := converter.ToCommandResult(result)
	if submitErr != nil {
		if result.View != nil {
			resp.Result = &data
		}
		h.writeBaseError(w, r, resp, submitErr)
		return
	}
	resp.Result = &data
	h.writeResponse(w, r, resp)
}
