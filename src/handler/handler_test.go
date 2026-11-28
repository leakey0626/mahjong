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

func (s *stubUsers) Create(ctx context.Context, user *entity.User) (int64, value.Error) {
	s.nextId++
	user.Id = s.nextId
	s.byNickname[user.Nickname] = user
	return user.Id, nil
}

type envelope struct {
	Code       int64           `json:"code"`
	Message    string          `json:"message"`
	Data       json.RawMessage `json:"data"`
	ServerTime int64           `json:"server_time"`
}

func newTestHandler(deps Deps) (*Handler, *auth.Store) {
	store := auth.NewStoreWithClock(time.Hour, func() int64 { return 1700 })
	deps.Sessions = store
	deps.Now = func() int64 { return 1700 }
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
			if env.Code != tc.code {
				t.Fatalf("code = %d, want %d", env.Code, tc.code)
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

		if rec.Code != http.StatusOK || env.Code != 0 {
			t.Fatalf("status=%d code=%d, want 200/0", rec.Code, env.Code)
		}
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
		var data httpapi.CommandResultDTO
		if err := json.Unmarshal(env.Data, &data); err != nil {
			t.Fatalf("decode data: %v", err)
		}
		if !data.Accepted || data.TableId != "t1" || data.View == nil || data.View.MySeat != 1 {
			t.Fatalf("data = %+v", data)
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

		if rec.Code != http.StatusOK || env.Code != int64(status_code.StaleView) {
			t.Fatalf("status=%d code=%d", rec.Code, env.Code)
		}
		var data httpapi.CommandResultDTO
		if err := json.Unmarshal(env.Data, &data); err != nil {
			t.Fatalf("decode data: %v", err)
		}
		if data.View == nil || data.View.TableId != "t1" {
			t.Fatalf("expected view in error data, got %+v", data)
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
		_, env := serve(t, handler.Auth(http.HandlerFunc(handler.Command)), req)
		if env.Code != int64(status_code.TableNotFound) {
			t.Fatalf("code = %d", env.Code)
		}
		if string(env.Data) != "null" {
			t.Fatalf("data = %s, want null", env.Data)
		}
	})

	t.Run("invalid payload", func(t *testing.T) {
		handler, store := newTestHandler(Deps{Tables: &fakeTables{}})
		token := newToken(t, store, 7)
		req := httptest.NewRequest(http.MethodPost, "/commands", strings.NewReader(`{"table_id":"t1","seq":1,"kind":5}`))
		req.Header.Set("X-Token", token)
		rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.Command)), req)
		if rec.Code != http.StatusOK || env.Code != int64(status_code.ParamInvalid) {
			t.Fatalf("status=%d code=%d, want 200/10001", rec.Code, env.Code)
		}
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
		if rec.Code != http.StatusOK || env.Code != 0 {
			t.Fatalf("status=%d code=%d, want 200/0", rec.Code, env.Code)
		}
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
		if rec.Code != http.StatusOK || env.Code != 0 {
			t.Fatalf("status=%d code=%d, want 200/0", rec.Code, env.Code)
		}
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
			if rec.Code != http.StatusOK || env.Code != int64(status_code.ParamInvalid) {
				t.Fatalf("status=%d code=%d, want 200/%d", rec.Code, env.Code, status_code.ParamInvalid)
			}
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
			_, env := serve(t, handler.Auth(http.HandlerFunc(handler.CreateTable)), req)
			if env.Code != 0 {
				t.Fatalf("code = %d, message = %s", env.Code, env.Message)
			}
			if gotOptions.BotCount != tc.botCount {
				t.Fatalf("bot count = %d, want %d", gotOptions.BotCount, tc.botCount)
			}
			var view httpapi.TableViewDTO
			if err := json.Unmarshal(env.Data, &view); err != nil {
				t.Fatalf("decode view: %v", err)
			}
			if view.TableId != "t9" || view.NextCommandSeq != 1 || view.HostSeat != 0 {
				t.Fatalf("view = %+v", view)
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
		}}, nil
	}}
	handler, store := newTestHandler(Deps{Tables: tables})
	token := newToken(t, store, 7)
	req := httptest.NewRequest(http.MethodGet, "/tables", nil)
	req.Header.Set("X-Token", token)
	_, env := serve(t, handler.Auth(http.HandlerFunc(handler.ListTables)), req)
	if env.Code != 0 {
		t.Fatalf("code = %d", env.Code)
	}
	var data httpapi.TableListData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode data: %v", err)
	}
	if len(data.Tables) != 1 || data.Tables[0].TableId != "t1" || data.Tables[0].BotCount != 2 || data.Tables[0].WallRemaining != 30 {
		t.Fatalf("data = %+v", data)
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

	req := httptest.NewRequest(http.MethodGet, "/view?tableId=t1&sinceSeq=5", nil)
	req.Header.Set("X-Token", token)
	rec, env := serve(t, handler.Auth(http.HandlerFunc(handler.View)), req)
	if rec.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("status=%d code=%d", rec.Code, env.Code)
	}
	if got.UserId != 7 || got.TableId != "t1" || got.SinceSeq != 5 {
		t.Fatalf("param = %+v", got)
	}

	req = httptest.NewRequest(http.MethodGet, "/view?table_id=t2&since_seq=3", nil)
	req.Header.Set("X-Token", token)
	_, env = serve(t, handler.Auth(http.HandlerFunc(handler.View)), req)
	if env.Code != 0 || got.TableId != "t2" || got.SinceSeq != 3 {
		t.Fatalf("snake_case param = %+v, code = %d", got, env.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/view?tableId=t1&sinceSeq=abc", nil)
	req.Header.Set("X-Token", token)
	rec, env = serve(t, handler.Auth(http.HandlerFunc(handler.View)), req)
	if rec.Code != http.StatusOK || env.Code != int64(status_code.ParamInvalid) {
		t.Fatalf("invalid since status=%d code=%d", rec.Code, env.Code)
	}
}

func TestLogoutEndpointWithoutLoginService(t *testing.T) {
	handler, store := newTestHandler(Deps{})
	token := newToken(t, store, 7)
	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	req.Header.Set("X-Token", token)
	_, env := serve(t, handler.Auth(http.HandlerFunc(handler.Logout)), req)
	if env.Code != 0 {
		t.Fatalf("code = %d", env.Code)
	}
	if _, ok := store.Validate(token); ok {
		t.Fatal("token still valid after logout")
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
	handler := New(Deps{Sessions: store, Login: loginService, Now: func() int64 { return 1700 }})

	req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(`{"nickname":"bob","password":"123456","invite_code":"invite"}`))
	rec, env := serve(t, http.HandlerFunc(handler.Register), req)
	if rec.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("register status=%d code=%d message=%s", rec.Code, env.Code, env.Message)
	}
	var loginData httpapi.LoginData
	if err := json.Unmarshal(env.Data, &loginData); err != nil {
		t.Fatalf("decode login data: %v", err)
	}
	if loginData.UserId != 1 || loginData.Token == "" {
		t.Fatalf("login data = %+v", loginData)
	}

	req = httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(`{"nickname":"amy","password":"123456","invite_code":"wrong"}`))
	_, env = serve(t, http.HandlerFunc(handler.Register), req)
	if env.Code != int64(status_code.PermissionDenied) {
		t.Fatalf("wrong invite code = %d", env.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"account":"bob","password":"wrong"}`))
	rec, env = serve(t, http.HandlerFunc(handler.Login), req)
	if rec.Code != http.StatusUnauthorized || env.Code != int64(status_code.Unauthorized) {
		t.Fatalf("bad password status=%d code=%d", rec.Code, env.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"account":"bob","password":"123456"}`))
	rec, env = serve(t, http.HandlerFunc(handler.Login), req)
	if rec.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("login status=%d code=%d", rec.Code, env.Code)
	}
	if err := json.Unmarshal(env.Data, &loginData); err != nil {
		t.Fatalf("decode login data: %v", err)
	}
	if loginData.UserId != 1 || loginData.Token == "" {
		t.Fatalf("login data = %+v", loginData)
	}
}

func TestLedgerEndpoint(t *testing.T) {
	store := auth.NewStoreWithClock(time.Hour, func() int64 { return 1700 })
	loginService := login.New(login.Deps{
		LoadLedger: func(ctx context.Context, userId int64) (int64, []*entity.Stint, value.Error) {
			return 250, []*entity.Stint{{Id: "s1", TableId: "t1", UserId: userId, SeatIndex: 2, Entry: 0, ExitCoins: 0}}, nil
		},
	})
	handler := New(Deps{Sessions: store, Login: loginService, Now: func() int64 { return 1700 }})
	token := newToken(t, store, 7)
	req := httptest.NewRequest(http.MethodGet, "/ledger", nil)
	req.Header.Set("X-Token", token)
	_, env := serve(t, handler.Auth(http.HandlerFunc(handler.Ledger)), req)
	if env.Code != 0 {
		t.Fatalf("code = %d", env.Code)
	}
	var data httpapi.LedgerData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode data: %v", err)
	}
	if data.Coins != 250 || len(data.Stints) != 1 || data.Stints[0].Id != "s1" || data.Stints[0].SeatIndex != 2 {
		t.Fatalf("data = %+v", data)
	}
}

func TestHealthEndpoint(t *testing.T) {
	handler, _ := newTestHandler(Deps{})
	rec, env := serve(t, http.HandlerFunc(handler.Health), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK || env.Code != 0 {
		t.Fatalf("healthy status=%d code=%d", rec.Code, env.Code)
	}
	if string(env.Data) != `{"status":"ok"}` {
		t.Fatalf("data = %s", env.Data)
	}

	handler, _ = newTestHandler(Deps{Health: func(ctx context.Context) error {
		return context.DeadlineExceeded
	}})
	rec, env = serve(t, http.HandlerFunc(handler.Health), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusInternalServerError || env.Code != int64(status_code.InternalError) {
		t.Fatalf("unhealthy status=%d code=%d", rec.Code, env.Code)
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
