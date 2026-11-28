package handler

import (
	"context"
	"net/http"
)

// Health 处理健康检查请求；与 tex 一致，直接返回 status 字段而非 base_resp。
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	if h.health != nil {
		ctx, cancel := context.WithTimeout(r.Context(), healthCheckTimeout)
		defer cancel()
		if err := h.health(ctx); err != nil {
			writeJSONStatus(w, r, http.StatusServiceUnavailable, map[string]string{
				"status":  "degraded",
				"message": "MySQL health check is failing",
			})
			return
		}
	}
	writeJSONStatus(w, r, http.StatusOK, map[string]string{"status": "ok"})
}
