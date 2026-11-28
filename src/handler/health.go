package handler

import (
	"context"
	"net/http"

	"mahjong/src/kit/status_code"
)

// Health 处理健康检查请求。
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	if h.health != nil {
		ctx, cancel := context.WithTimeout(r.Context(), healthCheckTimeout)
		defer cancel()
		if err := h.health(ctx); err != nil {
			h.writeError(w, r, status_code.InternalError.WithError(err))
			return
		}
	}
	h.writeSuccess(w, r, map[string]string{"status": "ok"})
}
