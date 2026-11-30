package server

import (
	"net/http"

	"mahjong/src/handler"
)

func newRouter(h *handler.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.Health)
	mux.HandleFunc("POST /register", h.Register)
	mux.HandleFunc("POST /login", h.Login)
	mux.Handle("POST /logout", h.Auth(http.HandlerFunc(h.Logout)))
	mux.Handle("GET /me/avatar", h.Auth(http.HandlerFunc(h.Avatar)))
	mux.Handle("PUT /me/avatar", h.Auth(http.HandlerFunc(h.UpdateAvatar)))
	mux.Handle("POST /tables", h.Auth(http.HandlerFunc(h.CreateTable)))
	mux.Handle("GET /tables", h.Auth(http.HandlerFunc(h.ListTables)))
	mux.Handle("POST /commands", h.Auth(http.HandlerFunc(h.Command)))
	mux.Handle("GET /view", h.Auth(http.HandlerFunc(h.View)))
	mux.Handle("GET /ledger", h.Auth(http.HandlerFunc(h.Ledger)))
	mux.Handle("GET /settlements", h.Auth(http.HandlerFunc(h.Settlements)))
	mux.Handle("GET /system-bots", h.Auth(http.HandlerFunc(h.SystemBots)))
	mux.Handle("GET /leaderboard", h.Auth(http.HandlerFunc(h.Leaderboard)))
	return mux
}
