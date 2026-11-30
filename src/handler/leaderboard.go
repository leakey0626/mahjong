package handler

import (
	"net/http"

	"mahjong/src/converter"
	"mahjong/src/kit/status_code"
	"mahjong/src/protocol/httpapi"
)

const leaderboardLimit = 5

// Leaderboard 返回金币为正的前五名玩家与机器人。
func (h *Handler) Leaderboard(w http.ResponseWriter, r *http.Request) {
	resp := &httpapi.LeaderboardResponse{BaseResp: &httpapi.BaseResp{}, Entries: []httpapi.LeaderboardEntryDTO{}}
	if _, ok := authFrom(r.Context()); !ok {
		h.writeBaseError(w, r, resp, status_code.Unauthorized.ToError("missing session"))
		return
	}
	if h.leaderboard == nil {
		h.writeBaseError(w, r, resp, status_code.InternalError.ToError("leaderboard service is not configured"))
		return
	}
	entries, err := h.leaderboard(r.Context(), leaderboardLimit)
	if err != nil {
		h.writeBaseError(w, r, resp, err)
		return
	}
	resp.Entries = converter.ToLeaderboardEntries(entries)
	h.writeResponse(w, r, resp)
}
