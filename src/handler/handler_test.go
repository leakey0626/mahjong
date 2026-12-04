package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	dal "mahjong/src/manager/dal"
	"mahjong/src/manager/dal/botprofile"
	"mahjong/src/protocol/httpapi"
	"mahjong/src/service/auth"
	"mahjong/src/service/login"
)

type fakeTables struct {
	create func(ctx context.Context, userId int64, options value.CreateTableOptions) (*value.TableView, value.Error)
	submit func(ctx context.Context, command value.Command) (value.CommandResult, value.Error)
	view   func(ctx context.Context, param value.ViewQueryParam) (*value.TableView, value.Error)
	list   func(ctx context.Context, userId int64) ([]value.TableSummary, value.Error)
	stop   func(ctx context.Context)
}

func (f *fakeTables) Create(ctx context.Context, userId int64, options value.CreateTableOptions) (*value.TableView, value.Error) {
	if f.create == nil {
		return nil, nil
	}
	return f.create(ctx, userId, options)
}

func (f *fakeTables) Submit(ctx context.Context, command value.Command) (value.CommandResult, value.Error) {
	if f.submit == nil {
		return value.CommandResult{}, nil
	}
	return f.submit(ctx, command)
}

func (f *fakeTables) View(ctx context.Context, param value.ViewQueryParam) (*value.TableView, value.Error) {
	if f.view == nil {
		return nil, nil
	}
	return f.view(ctx, param)
}

func (f *fakeTables) List(ctx context.Context, userId int64) ([]value.TableSummary, value.Error) {
	if f.list == nil {
		return nil, nil
	}
	return f.list(ctx, userId)
}

func (f *fakeTables) Stop(ctx context.Context) {
	if f.stop != nil {
		f.stop(ctx)
	}
}

type stubUsers struct {
	byNickname map[string]*entity.User
	nextId     int64
}

func (s *stubUsers) MGetByNickname(ctx context.Context, nickname string) (*entity.User, value.Error) {
	return s.byNickname[nickname], nil
}

func (s *stubUsers) MGetById(_ context.Context, id int64) (*entity.User, value.Error) {
	for _, user := range s.byNickname {
		if user.Id == id {
			return user, nil
		}
	}
	return nil, nil
}

func (s *stubUsers) UpdateAvatar(ctx context.Context, id int64, avatar string, now int64) value.Error {
	user, _ := s.MGetById(ctx, id)
	if user == nil {
		return status_code.RecordNotFound.ToError("user not found")
	}
	user.Avatar, user.ModifyTime = avatar, now
	return nil
}

func (s *stubUsers) Create(ctx context.Context, user *entity.User) (int64, value.Error) {
	s.nextId++
	user.Id = s.nextId
	s.byNickname[user.Nickname] = user
	return user.Id, nil
}

type baseResp struct {
	Code    int64  `json:"code"`
	Message string `json:"message"`
}

type envelope struct {
	BaseResp *baseResp `json:"base_resp"`
}

func newTestHandler(deps Deps) (*Handler, *auth.Store) {
	store := auth.NewStoreWithClock(time.Hour, func() int64 { return 1700 })
	deps.Sessions = store
	return New(deps), store
}

func newToken(t *testing.T, store *auth.Store, userId int64) string {
	t.Helper()
	token, err := store.Create(userId)
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	return token
}

func serve(t *testing.T, h http.Handler, req *http.Request) (*httptest.ResponseRecorder, envelope) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var env envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode envelope %q: %v", rec.Body.String(), err)
	}
	return rec, env
}

func decodeResponse[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var resp T
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
	return resp
}

func requireBaseCode(t *testing.T, env envelope, code status_code.Code) {
	t.Helper()
	if env.BaseResp == nil {
		t.Fatalf("missing base_resp")
	}
	if env.BaseResp.Code != int64(code) {
		t.Fatalf("base code = %d, want %d (%s)", env.BaseResp.Code, code, env.BaseResp.Message)
	}
}

func TestAvatarEndpoint(t *testing.T) {
	users := &stubUsers{byNickname: map[string]*entity.User{
		"alice": {Id: 7},
		"bob":   {Id: 8, Avatar: "6"},
	}}
	handler, store := newTestHandler(Deps{Login: login.New(login.Deps{Users: users})})
	read := handler.Auth(http.HandlerFunc(handler.Avatar))
	update := handler.Auth(http.HandlerFunc(handler.UpdateAvatar))
	token := newToken(t, store, 7)

	rec, env := serve(t, read, httptest.NewRequest(http.MethodGet, "/me/avatar", nil))
	requireBaseCode(t, env, status_code.Unauthorized)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated read status = %d", rec.Code)
	}
	for _, body := range []string{`{}`, `{"avatar":null}`, `{"avatar":-1}`, `{"avatar":9}`} {
		req := httptest.NewRequest(http.MethodPut, "/me/avatar", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		_, env := serve(t, update, req)
		requireBaseCode(t, env, status_code.ParamInvalid)
	}
	req := httptest.NewRequest(http.MethodPut, "/me/avatar", strings.NewReader(`{"avatar":0}`))
	req.Header.Set("Authorization", "Bearer "+token)
	rec, env = serve(t, update, req)
	requireBaseCode(t, env, status_code.Success)
	if resp := decodeResponse[httpapi.AvatarResponse](t, rec); resp.Avatar != "0" {
		t.Fatalf("updated avatar = %q, want 0", resp.Avatar)
	}
	req = httptest.NewRequest(http.MethodGet, "/me/avatar", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec, env = serve(t, read, req)
	requireBaseCode(t, env, status_code.Success)
	if resp := decodeResponse[httpapi.AvatarResponse](t, rec); resp.Avatar != "0" || users.byNickname["bob"].Avatar != "6" {
		t.Fatalf("avatars after update: alice=%q bob=%q", resp.Avatar, users.byNickname["bob"].Avatar)
	}
}

func TestAuthMiddleware(t *testing.T) {
	seen := make(chan authInfo, 1)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info, _ := authFrom(r.Context())
		seen <- info
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte("{}"))
	})

	cases := []struct {
		name   string
		token  string
		header string
		status int
		code   int64
	}{
		{name: "bearer", token: "valid", header: "Authorization", status: http.StatusOK},
		{name: "x-token", token: "valid", header: "X-Token", status: http.StatusOK},
		{name: "missing", header: "", status: http.StatusUnauthorized, code: int64(status_code.Unauthorized)},
		{name: "unknown", token: "nope", header: "Authorization", status: http.StatusUnauthorized, code: int64(status_code.Unauthorized)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler, store := newTestHandler(Deps{})
			valid := newToken(t, store, 7)
			headerValue := tc.token
			if tc.token == "valid" {
				headerValue = valid
			}
			req := httptest.NewRequest(http.MethodGet, "/protected", nil)
			if tc.header != "" {
				prefix := ""
				if tc.header == "Authorization" {
					prefix = "Bearer "
				}
				req.Header.Set(tc.header, prefix+headerValue)
			}
			rec, env := serve(t, handler.Auth(next), req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			if tc.status == http.StatusOK {
				info := <-seen
				if info.userId != 7 || info.token != valid {
					t.Fatalf("identity = %+v, want user 7", info)
				}
				return
			}
			if env.BaseResp == nil || env.BaseResp.Code != tc.code {
				t.Fatalf("base_resp = %+v, want code %d", env.BaseResp, tc.code)
			}
		})
	}
}

func TestCommandEndpoint(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		var captured value.Command
		tables := &fakeTables{submit: func(ctx context.Context, command value.Command) (value.CommandResult, value.Error) {
			captured = command
			return value.CommandResult{
				Seq:      command.Seq,
				Accepted: true,
				TableId:  "t1",
				HandId:   "h1",
				View:     &value.TableView{TableId: "t1", Seq: 4, NextCommandSeq: 4, HostSeat: 0, MySeat: 1},
			}, nil
		}}
		handler, store := newTestHandler(Deps{Tables: tables})
		token := newToken(t, store, 7)
		body := `{"table_id":"t1","seq":3,"kind":5,"hand_id":"h1","tile":{"suit":1,"rank":2},"view_seq":9}`
		req := httptest.NewRequest(http.MethodPost, "/commands", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.Command)), req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		requireBaseCode(t, env, status_code.Success)
		if captured.UserId != 7 || captured.TableId != "t1" || captured.Seq != 3 {
			t.Fatalf("command = %+v", captured)
		}
		discard, ok := captured.Payload.(*value.DiscardCommand)
		if !ok {
			t.Fatalf("payload type = %T, want *value.DiscardCommand", captured.Payload)
		}
		if discard.HandId != "h1" || discard.ViewSeq != 9 || discard.Tile.Suit != 1 || discard.Tile.Rank != 2 {
			t.Fatalf("payload = %+v", discard)
		}
		resp := decodeResponse[httpapi.SubmitCommandResponse](t, rec)
		if resp.Result == nil || !resp.Result.Accepted || resp.Result.TableId != "t1" ||
			resp.Result.View == nil || resp.Result.View.MySeat != 1 {
			t.Fatalf("result = %+v", resp.Result)
		}
	})

	t.Run("rejected with view", func(t *testing.T) {
		tables := &fakeTables{submit: func(ctx context.Context, command value.Command) (value.CommandResult, value.Error) {
			return value.CommandResult{
				Seq:     command.Seq,
				TableId: "t1",
				View:    &value.TableView{TableId: "t1", Seq: 8},
			}, status_code.StaleView.ToError("stale view")
		}}
		handler, store := newTestHandler(Deps{Tables: tables})
		token := newToken(t, store, 7)
		req := httptest.NewRequest(http.MethodPost, "/commands", strings.NewReader(`{"table_id":"t1","seq":1,"kind":2}`))
		req.Header.Set("X-Token", token)
		rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.Command)), req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		requireBaseCode(t, env, status_code.StaleView)
		resp := decodeResponse[httpapi.SubmitCommandResponse](t, rec)
		if resp.Result == nil || resp.Result.View == nil || resp.Result.View.TableId != "t1" {
			t.Fatalf("expected view in error result, got %+v", resp.Result)
		}
	})

	t.Run("rejected without view", func(t *testing.T) {
		tables := &fakeTables{submit: func(ctx context.Context, command value.Command) (value.CommandResult, value.Error) {
			return value.CommandResult{}, status_code.TableNotFound.ToError("gone")
		}}
		handler, store := newTestHandler(Deps{Tables: tables})
		token := newToken(t, store, 7)
		req := httptest.NewRequest(http.MethodPost, "/commands", strings.NewReader(`{"table_id":"t1","seq":1,"kind":2}`))
		req.Header.Set("X-Token", token)
		rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.Command)), req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 for 2xxxx business rejection", rec.Code)
		}
		requireBaseCode(t, env, status_code.TableNotFound)
		resp := decodeResponse[httpapi.SubmitCommandResponse](t, rec)
		if resp.Result != nil {
			t.Fatalf("result = %+v, want nil", resp.Result)
		}
	})

	t.Run("invalid payload", func(t *testing.T) {
		handler, store := newTestHandler(Deps{Tables: &fakeTables{}})
		token := newToken(t, store, 7)
		req := httptest.NewRequest(http.MethodPost, "/commands", strings.NewReader(`{"table_id":"t1","seq":1,"kind":5}`))
		req.Header.Set("X-Token", token)
		rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.Command)), req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
		requireBaseCode(t, env, status_code.ParamInvalid)
	})
}

func TestCommandEndpointClaimAndPass(t *testing.T) {
	t.Run("claim", func(t *testing.T) {
		var captured value.Command
		tables := &fakeTables{submit: func(ctx context.Context, command value.Command) (value.CommandResult, value.Error) {
			captured = command
			return value.CommandResult{Seq: command.Seq, Accepted: true, TableId: "t1", HandId: "h1"}, nil
		}}
		handler, store := newTestHandler(Deps{Tables: tables})
		token := newToken(t, store, 7)
		body := `{"table_id":"t1","seq":4,"kind":9,"hand_id":"h1","claim_kind":3,"tile":{"suit":2,"rank":5},"from_seat":2,"view_seq":11,"window_id":"h1-1-1"}`
		req := httptest.NewRequest(http.MethodPost, "/commands", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.Command)), req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		requireBaseCode(t, env, status_code.Success)
		claim, ok := captured.Payload.(*value.ClaimCommand)
		if !ok {
			t.Fatalf("payload type = %T, want *value.ClaimCommand", captured.Payload)
		}
		if claim.HandId != "h1" || claim.ClaimKind != constant.ClaimKindHu || claim.Tile.Suit != constant.SuitTiao ||
			claim.Tile.Rank != 5 || claim.FromSeat != 2 || claim.ViewSeq != 11 || claim.WindowId != "h1-1-1" {
			t.Fatalf("claim = %+v", claim)
		}
	})

	t.Run("pass", func(t *testing.T) {
		var captured value.Command
		tables := &fakeTables{submit: func(ctx context.Context, command value.Command) (value.CommandResult, value.Error) {
			captured = command
			return value.CommandResult{Seq: command.Seq, Accepted: true, TableId: "t1", HandId: "h1"}, nil
		}}
		handler, store := newTestHandler(Deps{Tables: tables})
		token := newToken(t, store, 7)
		body := `{"table_id":"t1","seq":5,"kind":10,"hand_id":"h1","view_seq":12,"window_id":"h1-1-2"}`
		req := httptest.NewRequest(http.MethodPost, "/commands", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.Command)), req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		requireBaseCode(t, env, status_code.Success)
		pass, ok := captured.Payload.(*value.PassCommand)
		if !ok {
			t.Fatalf("payload type = %T, want *value.PassCommand", captured.Payload)
		}
		if pass.HandId != "h1" || pass.ViewSeq != 12 || pass.WindowId != "h1-1-2" {
			t.Fatalf("pass = %+v", pass)
		}
	})

	invalid := []struct {
		name string
		body string
	}{
		{name: "missing tile", body: `{"table_id":"t1","seq":1,"kind":9,"hand_id":"h1","claim_kind":1,"window_id":"w1"}`},
		{name: "invalid tile", body: `{"table_id":"t1","seq":1,"kind":9,"hand_id":"h1","claim_kind":1,"tile":{"suit":4,"rank":5},"window_id":"w1"}`},
		{name: "pass via claim", body: `{"table_id":"t1","seq":1,"kind":9,"hand_id":"h1","claim_kind":4,"tile":{"suit":1,"rank":5},"window_id":"w1"}`},
		{name: "invalid from seat", body: `{"table_id":"t1","seq":1,"kind":9,"hand_id":"h1","claim_kind":1,"tile":{"suit":1,"rank":5},"from_seat":7,"window_id":"w1"}`},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			handler, store := newTestHandler(Deps{Tables: &fakeTables{}})
			token := newToken(t, store, 7)
			req := httptest.NewRequest(http.MethodPost, "/commands", strings.NewReader(tc.body))
			req.Header.Set("X-Token", token)
			rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.Command)), req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			requireBaseCode(t, env, status_code.ParamInvalid)
		})
	}
}

func TestCreateTableEndpoint(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		botCount int
	}{
		{name: "with bots", body: `{"bot_count":2}`, botCount: 2},
		{name: "empty body", body: "", botCount: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotOptions value.CreateTableOptions
			tables := &fakeTables{create: func(ctx context.Context, userId int64, options value.CreateTableOptions) (*value.TableView, value.Error) {
				if userId != 7 {
					t.Fatalf("userId = %d, want 7", userId)
				}
				gotOptions = options
				return &value.TableView{TableId: "t9", NextCommandSeq: 1, HostSeat: 0, MySeat: 0}, nil
			}}
			handler, store := newTestHandler(Deps{Tables: tables})
			token := newToken(t, store, 7)
			req := httptest.NewRequest(http.MethodPost, "/tables", strings.NewReader(tc.body))
			req.Header.Set("X-Token", token)
			rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.CreateTable)), req)
			requireBaseCode(t, env, status_code.Success)
			if gotOptions.BotCount != tc.botCount {
				t.Fatalf("bot count = %d, want %d", gotOptions.BotCount, tc.botCount)
			}
			resp := decodeResponse[httpapi.CreateTableResponse](t, rec)
			if resp.View == nil || resp.View.TableId != "t9" || resp.View.NextCommandSeq != 1 || resp.View.HostSeat != 0 {
				t.Fatalf("view = %+v", resp.View)
			}
		})
	}
}

func TestListTablesEndpoint(t *testing.T) {
	tables := &fakeTables{list: func(ctx context.Context, userId int64) ([]value.TableSummary, value.Error) {
		return []value.TableSummary{{
			TableId:       "t1",
			Status:        2,
			Phase:         2,
			SeatCount:     4,
			HumanCount:    2,
			BotCount:      2,
			WallRemaining: 30,
			HostSeat:      0,
			HostUserId:    7,
			CreatedAt:     100,
			Players: []value.TablePlayerSummary{
				{SeatIndex: 0, UserId: 7, Nickname: "bob", Avatar: "portrait"},
				{SeatIndex: 1, UserId: 42, Nickname: "bot", Avatar: "bot-portrait", IsBot: true},
			},
		}, {
			TableId:  "t2",
			Joinable: true,
		}}, nil
	}}
	handler, store := newTestHandler(Deps{Tables: tables})
	token := newToken(t, store, 7)
	req := httptest.NewRequest(http.MethodGet, "/tables", nil)
	req.Header.Set("X-Token", token)
	rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.ListTables)), req)
	requireBaseCode(t, env, status_code.Success)
	resp := decodeResponse[httpapi.ListTablesResponse](t, rec)
	if len(resp.Tables) != 2 || resp.Tables[0].TableId != "t1" || resp.Tables[0].BotCount != 2 ||
		resp.Tables[0].WallRemaining != 30 || resp.Tables[0].Joinable || !resp.Tables[1].Joinable {
		t.Fatalf("tables = %+v", resp.Tables)
	}
	players := resp.Tables[0].Players
	if len(players) != 2 || players[0] != (httpapi.TablePlayerSummaryDTO{SeatIndex: 0, UserId: 7, Nickname: "bob", Avatar: "portrait"}) ||
		players[1] != (httpapi.TablePlayerSummaryDTO{SeatIndex: 1, UserId: 42, Nickname: "bot", Avatar: "bot-portrait", IsBot: true}) {
		t.Fatalf("players = %+v", players)
	}
}

func TestViewEndpoint(t *testing.T) {
	var got value.ViewQueryParam
	tables := &fakeTables{view: func(ctx context.Context, param value.ViewQueryParam) (*value.TableView, value.Error) {
		got = param
		return &value.TableView{TableId: param.TableId, Seq: param.SinceSeq, MySeat: -1}, nil
	}}
	handler, store := newTestHandler(Deps{Tables: tables})
	token := newToken(t, store, 7)

	req := httptest.NewRequest(http.MethodGet, "/view?tableId=t1&sinceSeq=5&userId=7&snapshot=1", nil)
	req.Header.Set("X-Token", token)
	rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.View)), req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	requireBaseCode(t, env, status_code.Success)
	if got.UserId != 7 || got.TableId != "t1" || got.SinceSeq != 5 || !got.Snapshot {
		t.Fatalf("param = %+v", got)
	}

	req = httptest.NewRequest(http.MethodGet, "/view?table_id=t2&since_seq=3", nil)
	req.Header.Set("X-Token", token)
	_, env = serve(t, handler.Auth(http.HandlerFunc(handler.View)), req)
	requireBaseCode(t, env, status_code.Success)
	if got.TableId != "t2" || got.SinceSeq != 3 || got.Snapshot {
		t.Fatalf("snake_case param = %+v", got)
	}

	req = httptest.NewRequest(http.MethodGet, "/view?tableId=t1&sinceSeq=abc", nil)
	req.Header.Set("X-Token", token)
	rec, env = serve(t, handler.Auth(http.HandlerFunc(handler.View)), req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	requireBaseCode(t, env, status_code.ParamInvalid)

	req = httptest.NewRequest(http.MethodGet, "/view?snapshot=abc", nil)
	req.Header.Set("X-Token", token)
	rec, env = serve(t, handler.Auth(http.HandlerFunc(handler.View)), req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	requireBaseCode(t, env, status_code.ParamInvalid)

	req = httptest.NewRequest(http.MethodGet, "/view?userId=8", nil)
	req.Header.Set("X-Token", token)
	rec, env = serve(t, handler.Auth(http.HandlerFunc(handler.View)), req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	requireBaseCode(t, env, status_code.PermissionDenied)

	req = httptest.NewRequest(http.MethodGet, "/view?userId=abc", nil)
	req.Header.Set("X-Token", token)
	rec, env = serve(t, handler.Auth(http.HandlerFunc(handler.View)), req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	requireBaseCode(t, env, status_code.ParamInvalid)
}

func TestLogoutEndpointWithoutLoginService(t *testing.T) {
	handler, store := newTestHandler(Deps{})
	token := newToken(t, store, 7)
	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	req.Header.Set("X-Token", token)
	rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.Logout)), req)
	requireBaseCode(t, env, status_code.Success)
	if _, ok := store.Validate(token); ok {
		t.Fatal("token still valid after logout")
	}
	resp := decodeResponse[httpapi.LogoutResponse](t, rec)
	if resp.BaseResp == nil {
		t.Fatalf("missing base_resp")
	}
}

func TestRegisterAndLoginEndpoints(t *testing.T) {
	users := &stubUsers{byNickname: make(map[string]*entity.User)}
	store := auth.NewStoreWithClock(time.Hour, func() int64 { return 1700 })
	loginService := login.New(login.Deps{
		Users:      users,
		Sessions:   store,
		InviteCode: "invite",
		Now:        func() int64 { return 1700 },
		HashPassword: func(plain string) (string, error) {
			return "hashed:" + plain, nil
		},
		VerifyPassword: func(encoded string, plain string) bool {
			return encoded == "hashed:"+plain
		},
	})
	handler := New(Deps{Sessions: store, Login: loginService})

	req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(`{"nickname":"bob","password":"123456","invite_code":"invite"}`))
	rec, env := serve(t, http.HandlerFunc(handler.Register), req)
	if rec.Code != http.StatusOK {
		t.Fatalf("register status = %d", rec.Code)
	}
	requireBaseCode(t, env, status_code.Success)
	loginData := decodeResponse[httpapi.LoginResponse](t, rec)
	if loginData.UserId != 1 || loginData.Token == "" {
		t.Fatalf("login data = %+v", loginData)
	}

	req = httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(`{"nickname":"amy","password":"123456","invite_code":"wrong"}`))
	rec, env = serve(t, http.HandlerFunc(handler.Register), req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("wrong invite status = %d, want 403", rec.Code)
	}
	requireBaseCode(t, env, status_code.PermissionDenied)

	req = httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"nickname":"bob","password":"wrong"}`))
	rec, env = serve(t, http.HandlerFunc(handler.Login), req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad password status = %d, want 401", rec.Code)
	}
	requireBaseCode(t, env, status_code.Unauthorized)

	req = httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"nickname":"bob","password":"123456"}`))
	rec, env = serve(t, http.HandlerFunc(handler.Login), req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d", rec.Code)
	}
	requireBaseCode(t, env, status_code.Success)
	loginData = decodeResponse[httpapi.LoginResponse](t, rec)
	if loginData.UserId != 1 || loginData.Token == "" {
		t.Fatalf("login data = %+v", loginData)
	}

	req = httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"account":"bob","password":"123456"}`))
	rec, env = serve(t, http.HandlerFunc(handler.Login), req)
	if rec.Code != http.StatusOK {
		t.Fatalf("account alias status = %d", rec.Code)
	}
	requireBaseCode(t, env, status_code.Success)
}

func TestLedgerEndpoint(t *testing.T) {
	store := auth.NewStoreWithClock(time.Hour, func() int64 { return 1700 })
	loginService := login.New(login.Deps{
		LoadLedger: func(ctx context.Context, userId int64) (int64, []*entity.Stint, value.Error) {
			return 250, []*entity.Stint{{Id: "s1", TableId: "t1", UserId: userId, SeatIndex: 2, Entry: 0, ExitCoins: -30}}, nil
		},
	})
	handler := New(Deps{Sessions: store, Login: loginService})
	token := newToken(t, store, 7)
	req := httptest.NewRequest(http.MethodGet, "/ledger?userId=7", nil)
	req.Header.Set("X-Token", token)
	rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.Ledger)), req)
	requireBaseCode(t, env, status_code.Success)
	resp := decodeResponse[httpapi.LedgerResponse](t, rec)
	if resp.Resource != 250 || len(resp.Stints) != 1 || resp.Stints[0].Id != "s1" ||
		resp.Stints[0].SeatIndex != 2 || resp.Stints[0].ExitResources != -30 {
		t.Fatalf("ledger = %+v", resp)
	}

	req = httptest.NewRequest(http.MethodGet, "/ledger?userId=8", nil)
	req.Header.Set("X-Token", token)
	rec, env = serve(t, handler.Auth(http.HandlerFunc(handler.Ledger)), req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("mismatched userId status = %d, want 403", rec.Code)
	}
	requireBaseCode(t, env, status_code.PermissionDenied)
}

func TestSettlementsEndpoint(t *testing.T) {
	store := auth.NewStoreWithClock(time.Hour, func() int64 { return 1700 })
	gotLimit := 0
	loginService := login.New(login.Deps{
		LoadSettlements: func(ctx context.Context, userId int64, limit int) ([]*entity.HandSettlement, value.Error) {
			if userId != 7 {
				t.Fatalf("userId = %d, want 7", userId)
			}
			gotLimit = limit
			return []*entity.HandSettlement{{
				HandId:     "h1",
				TableId:    "t1",
				StintId:    "s1",
				UserId:     userId,
				SeatIndex:  2,
				DeltaCoins: -30,
				EndReason:  constant.HandEndReasonWallEmpty,
				CreateTime: 100,
			}}, nil
		},
	})
	handler := New(Deps{Sessions: store, Login: loginService})
	token := newToken(t, store, 7)

	req := httptest.NewRequest(http.MethodGet, "/settlements", nil)
	req.Header.Set("X-Token", token)
	rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.Settlements)), req)
	requireBaseCode(t, env, status_code.Success)
	if gotLimit != defaultSettlementLimit {
		t.Fatalf("default limit = %d, want %d", gotLimit, defaultSettlementLimit)
	}
	resp := decodeResponse[httpapi.SettlementsResponse](t, rec)
	if len(resp.Settlements) != 1 || resp.Settlements[0].HandId != "h1" ||
		resp.Settlements[0].DeltaCoins != -30 || resp.Settlements[0].EndReason != int64(constant.HandEndReasonWallEmpty) {
		t.Fatalf("settlements = %+v", resp.Settlements)
	}

	req = httptest.NewRequest(http.MethodGet, "/settlements?limit=500", nil)
	req.Header.Set("X-Token", token)
	_, env = serve(t, handler.Auth(http.HandlerFunc(handler.Settlements)), req)
	requireBaseCode(t, env, status_code.Success)
	if gotLimit != maxSettlementLimit {
		t.Fatalf("clamped limit = %d, want %d", gotLimit, maxSettlementLimit)
	}

	req = httptest.NewRequest(http.MethodGet, "/settlements?limit=abc", nil)
	req.Header.Set("X-Token", token)
	rec, env = serve(t, handler.Auth(http.HandlerFunc(handler.Settlements)), req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid limit status = %d, want 400", rec.Code)
	}
	requireBaseCode(t, env, status_code.ParamInvalid)
}

func TestSystemBotsEndpoint(t *testing.T) {
	handler, store := newTestHandler(Deps{SystemBots: botprofile.New().List})
	token := newToken(t, store, 7)
	req := httptest.NewRequest(http.MethodGet, "/system-bots", nil)
	req.Header.Set("X-Token", token)
	rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.SystemBots)), req)
	requireBaseCode(t, env, status_code.Success)
	resp := decodeResponse[httpapi.SystemBotsResponse](t, rec)
	want := botprofile.Identities()
	if len(resp.Bots) != len(want) {
		t.Fatalf("bots = %+v", resp.Bots)
	}
	for index, profile := range want {
		bot := resp.Bots[index]
		if bot.BotId != profile.BotID || bot.UserId != constant.BotUserIDBase+profile.BotID ||
			bot.Name != profile.Name || bot.Avatar != profile.Avatar || bot.Tier != string(profile.Tier) {
			t.Fatalf("bot %d = %+v, want %+v", index, bot, profile)
		}
	}
}

func TestHealthEndpoint(t *testing.T) {
	handler, _ := newTestHandler(Deps{})
	rec := httptest.NewRecorder()
	handler.Health(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("healthy status = %d", rec.Code)
	}
	var healthy map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &healthy); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if healthy["status"] != "ok" {
		t.Fatalf("health = %+v", healthy)
	}

	handler, _ = newTestHandler(Deps{Health: func(ctx context.Context) error {
		return context.DeadlineExceeded
	}})
	rec = httptest.NewRecorder()
	handler.Health(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unhealthy status = %d, want 503", rec.Code)
	}
	var degraded map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &degraded); err != nil {
		t.Fatalf("decode degraded health: %v", err)
	}
	if degraded["status"] != "degraded" || degraded["message"] == "" {
		t.Fatalf("degraded health = %+v", degraded)
	}
}

func TestStatusForCode(t *testing.T) {
	cases := []struct {
		code   status_code.Code
		status int
	}{
		{code: status_code.Success, status: http.StatusOK},
		{code: status_code.ParamInvalid, status: http.StatusBadRequest},
		{code: status_code.PermissionDenied, status: http.StatusForbidden},
		{code: status_code.RequestCanceled, status: http.StatusRequestTimeout},
		{code: status_code.RecordNotFound, status: http.StatusNotFound},
		{code: status_code.Unauthorized, status: http.StatusUnauthorized},
		{code: status_code.AlreadyExists, status: http.StatusConflict},
		{code: status_code.TooManyRequests, status: http.StatusTooManyRequests},
		{code: status_code.InternalError, status: http.StatusInternalServerError},
		{code: status_code.TableNotFound, status: http.StatusOK},
		{code: status_code.StaleView, status: http.StatusOK},
	}
	for _, tc := range cases {
		if got := statusForCode(tc.code); got != tc.status {
			t.Fatalf("statusForCode(%d) = %d, want %d", tc.code, got, tc.status)
		}
	}
}

func TestDecodeJSON(t *testing.T) {
	cases := []struct {
		name       string
		body       string
		allowEmpty bool
		wantCode   status_code.Code
	}{
		{name: "valid", body: `{"nickname":"a"}`, allowEmpty: false},
		{name: "empty allowed", body: "", allowEmpty: true},
		{name: "empty rejected", body: "", allowEmpty: false, wantCode: status_code.ParamInvalid},
		{name: "malformed", body: `{`, allowEmpty: false, wantCode: status_code.ParamInvalid},
		{name: "trailing value", body: `{"nickname":"a"}{}`, allowEmpty: false, wantCode: status_code.ParamInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var dst struct {
				Nickname string `json:"nickname"`
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(tc.body))
			err := decodeJSON(rec, req, &dst, tc.allowEmpty)
			if tc.wantCode == status_code.Success {
				if err != nil {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err == nil || err.Code() != tc.wantCode {
				t.Fatalf("err = %v, want code %d", err, tc.wantCode)
			}
		})
	}
}

func TestLeaderboardEndpoint(t *testing.T) {
	requestedLimit := 0
	handler, store := newTestHandler(Deps{Leaderboard: func(_ context.Context, limit int) ([]*dal.LeaderboardEntry, value.Error) {
		requestedLimit = limit
		return []*dal.LeaderboardEntry{
			{Rank: 1, UserId: botprofile.BotUserId(botprofile.BotIDCat), Nickname: "猫咪", Avatar: "telescope-cat", IsBot: true, Score: 120},
			{Rank: 2, UserId: 7, Nickname: "alice", Avatar: "avatar-7", Score: 80},
		}, nil
	}})
	token := newToken(t, store, 7)
	req := httptest.NewRequest(http.MethodGet, "/leaderboard", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.Leaderboard)), req)
	if rec.Code != http.StatusOK || env.BaseResp == nil || env.BaseResp.Code != int64(status_code.Success) {
		t.Fatalf("unexpected leaderboard response %d %+v", rec.Code, env.BaseResp)
	}
	if requestedLimit != leaderboardLimit {
		t.Fatalf("leaderboard limit = %d, want %d", requestedLimit, leaderboardLimit)
	}
	resp := decodeResponse[httpapi.LeaderboardResponse](t, rec)
	if len(resp.Entries) != 2 {
		t.Fatalf("expected 2 leaderboard entries, got %+v", resp.Entries)
	}
	first := resp.Entries[0]
	if first.Rank != 1 || first.UserId != botprofile.BotUserId(botprofile.BotIDCat) ||
		first.Nickname != "猫咪" || first.Avatar != "telescope-cat" || !first.IsBot || first.Score != 120 {
		t.Fatalf("unexpected first entry %+v", first)
	}
	if second := resp.Entries[1]; second.Rank != 2 || second.UserId != 7 || second.Nickname != "alice" || second.IsBot || second.Score != 80 {
		t.Fatalf("unexpected second entry %+v", second)
	}
}

func TestLeaderboardEndpointRequiresService(t *testing.T) {
	handler, store := newTestHandler(Deps{})
	token := newToken(t, store, 7)
	req := httptest.NewRequest(http.MethodGet, "/leaderboard", nil)
	rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.Leaderboard)), req)
	if env.BaseResp == nil || env.BaseResp.Code != int64(status_code.Unauthorized) {
		t.Fatalf("unexpected authorized request envelope %+v", env.BaseResp)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	rec, env = serve(t, handler.Auth(http.HandlerFunc(handler.Leaderboard)), req)
	if rec.Code != http.StatusInternalServerError || env.BaseResp == nil || env.BaseResp.Code != int64(status_code.InternalError) {
		t.Fatalf("unexpected unconfigured service response %d %+v", rec.Code, env.BaseResp)
	}
}

func TestClientIP(t *testing.T) {
	handler, _ := newTestHandler(Deps{TrustProxy: true})
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.RemoteAddr = "10.0.0.1:1234"
	req.Header.Set("X-Forwarded-For", "1.2.3.4, 5.6.7.8")
	if ip := handler.clientIP(req); ip != "1.2.3.4" {
		t.Fatalf("forwarded ip = %q", ip)
	}

	req.Header.Del("X-Forwarded-For")
	req.Header.Set("X-Real-IP", "2.3.4.5")
	if ip := handler.clientIP(req); ip != "2.3.4.5" {
		t.Fatalf("real ip = %q", ip)
	}

	untrusted, _ := newTestHandler(Deps{})
	if ip := untrusted.clientIP(req); ip != "10.0.0.1" {
		t.Fatalf("remote ip = %q", ip)
	}

	req.RemoteAddr = "not-a-host-port"
	if ip := untrusted.clientIP(req); ip != "not-a-host-port" {
		t.Fatalf("raw remote = %q", ip)
	}
}
