package login

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

type fakeUsers struct {
	byNickname map[string]*entity.User
	nextId     int64
	created    []*entity.User
	createErr  value.Error
}

func newFakeUsers() *fakeUsers {
	return &fakeUsers{byNickname: make(map[string]*entity.User)}
}

func (f *fakeUsers) MGetByNickname(ctx context.Context, nickname string) (*entity.User, value.Error) {
	return f.byNickname[nickname], nil
}

func (f *fakeUsers) MGetById(_ context.Context, id int64) (*entity.User, value.Error) {
	for _, user := range f.byNickname {
		if user.Id == id {
			return user, nil
		}
	}
	return nil, nil
}

func (f *fakeUsers) UpdateAvatar(ctx context.Context, id int64, avatar string, now int64) value.Error {
	user, _ := f.MGetById(ctx, id)
	if user == nil {
		return status_code.RecordNotFound.ToError("user not found")
	}
	user.Avatar, user.ModifyTime = avatar, now
	return nil
}

func (f *fakeUsers) Create(ctx context.Context, user *entity.User) (int64, value.Error) {
	if f.createErr != nil {
		return 0, f.createErr
	}
	f.nextId++
	user.Id = f.nextId
	f.byNickname[user.Nickname] = user
	f.created = append(f.created, user)
	return user.Id, nil
}

type fakeSessions struct {
	next      int64
	active    map[string]int64
	deleted   []string
	createErr error
}

func newFakeSessions() *fakeSessions {
	return &fakeSessions{active: make(map[string]int64)}
}

func (f *fakeSessions) Create(userId int64) (string, error) {
	if f.createErr != nil {
		return "", f.createErr
	}
	f.next++
	token := fmt.Sprintf("token-%d", f.next)
	f.active[token] = userId
	return token, nil
}

func (f *fakeSessions) Delete(token string) {
	delete(f.active, token)
	f.deleted = append(f.deleted, token)
}

type fakeViewer struct {
	views map[int64]*value.TableView
	err   value.Error
	calls int
}

func (f *fakeViewer) View(ctx context.Context, param value.ViewQueryParam) (*value.TableView, value.Error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.views[param.UserId], nil
}

func testService(users *fakeUsers, sessions *fakeSessions, viewer *fakeViewer, inviteCode string) *Service {
	return New(Deps{
		Users:      users,
		Sessions:   sessions,
		Tables:     viewer,
		InviteCode: inviteCode,
		Now:        func() int64 { return 5000 },
		HashPassword: func(plain string) (string, error) {
			return "hashed:" + plain, nil
		},
		VerifyPassword: func(encoded string, plain string) bool {
			return encoded == "hashed:"+plain
		},
	})
}

func TestRegisterRejectsInvalidParams(t *testing.T) {
	cases := []struct {
		name   string
		param  value.RegisterParam
		invite string
		want   status_code.Code
	}{
		{name: "empty nickname", param: value.RegisterParam{Nickname: "  ", Password: "123456"}, want: status_code.ParamInvalid},
		{name: "long nickname", param: value.RegisterParam{Nickname: strings.Repeat("麻", 25), Password: "123456"}, want: status_code.ParamInvalid},
		{name: "short password", param: value.RegisterParam{Nickname: "小明", Password: "12345"}, want: status_code.ParamInvalid},
		{name: "long password", param: value.RegisterParam{Nickname: "小明", Password: strings.Repeat("a", 65)}, want: status_code.ParamInvalid},
		{name: "missing invite", param: value.RegisterParam{Nickname: "小明", Password: "123456"}, invite: "right", want: status_code.PermissionDenied},
		{name: "wrong invite", param: value.RegisterParam{Nickname: "小明", Password: "123456", InviteCode: "wrong"}, invite: "right", want: status_code.PermissionDenied},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			users := newFakeUsers()
			sessions := newFakeSessions()
			service := testService(users, sessions, &fakeViewer{}, tc.invite)
			result, err := service.Register(context.Background(), tc.param)
			if result != nil {
				t.Fatalf("result = %+v, want nil", result)
			}
			if err == nil || err.Code() != tc.want {
				t.Fatalf("err = %v, want code %d", err, tc.want)
			}
			if len(users.created) != 0 || len(sessions.active) != 0 {
				t.Fatalf("side effects on rejected register: users=%d sessions=%d", len(users.created), len(sessions.active))
			}
		})
	}
}

func TestRegisterIssuesSessionAndView(t *testing.T) {
	users := newFakeUsers()
	sessions := newFakeSessions()
	viewer := &fakeViewer{views: map[int64]*value.TableView{1: {TableId: "table-1", Seq: 3}}}
	service := testService(users, sessions, viewer, "")

	result, err := service.Register(context.Background(), value.RegisterParam{
		Nickname: "  小明  ",
		Password: "123456",
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if result.UserId != 1 || result.Token != "token-1" {
		t.Fatalf("result = %+v, want user 1 token-1", result)
	}
	if result.Table == nil || result.Table.TableId != "table-1" {
		t.Fatalf("view = %+v, want table-1", result.Table)
	}
	if len(users.created) != 1 {
		t.Fatalf("created users = %d, want 1", len(users.created))
	}
	stored := users.created[0]
	if stored.Nickname != "小明" {
		t.Fatalf("nickname = %q, want trimmed", stored.Nickname)
	}
	if stored.PasswordHash != "hashed:123456" {
		t.Fatalf("password hash = %q", stored.PasswordHash)
	}
	if stored.CreateTime != 5000 || stored.ModifyTime != 5000 {
		t.Fatalf("timestamps = (%d, %d), want 5000", stored.CreateTime, stored.ModifyTime)
	}
	if sessions.active[result.Token] != 1 {
		t.Fatal("session not stored")
	}
}

func TestRegisterCreateFailureSkipsSession(t *testing.T) {
	users := newFakeUsers()
	users.createErr = status_code.AlreadyExists.ToError("nickname taken")
	sessions := newFakeSessions()
	service := testService(users, sessions, &fakeViewer{}, "")

	result, err := service.Register(context.Background(), value.RegisterParam{Nickname: "小明", Password: "123456"})
	if result != nil {
		t.Fatalf("result = %+v, want nil", result)
	}
	if err == nil || err.Code() != status_code.AlreadyExists {
		t.Fatalf("err = %v, want AlreadyExists", err)
	}
	if len(sessions.active) != 0 {
		t.Fatal("session issued despite create failure")
	}
}

func TestRegisterToleratesViewFailure(t *testing.T) {
	users := newFakeUsers()
	sessions := newFakeSessions()
	viewer := &fakeViewer{err: status_code.InternalError.ToError("view broke")}
	service := testService(users, sessions, viewer, "")

	result, err := service.Register(context.Background(), value.RegisterParam{Nickname: "小明", Password: "123456"})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if result.Token == "" {
		t.Fatal("session token missing")
	}
	if result.Table != nil {
		t.Fatalf("view = %+v, want nil", result.Table)
	}
}

func TestLoginValidatesCredentials(t *testing.T) {
	users := newFakeUsers()
	sessions := newFakeSessions()
	service := testService(users, sessions, &fakeViewer{}, "")
	if _, err := service.Register(context.Background(), value.RegisterParam{Nickname: "小明", Password: "123456"}); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	cases := []struct {
		name  string
		param value.LoginParam
	}{
		{name: "empty account", param: value.LoginParam{Account: "  ", Password: "123456"}},
		{name: "empty password", param: value.LoginParam{Account: "小明"}},
		{name: "unknown account", param: value.LoginParam{Account: "小红", Password: "123456"}},
		{name: "wrong password", param: value.LoginParam{Account: "小明", Password: "654321"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := service.Login(context.Background(), tc.param)
			if result != nil {
				t.Fatalf("result = %+v, want nil", result)
			}
			if err == nil || err.Code() != status_code.Unauthorized {
				t.Fatalf("err = %v, want Unauthorized", err)
			}
		})
	}
	if len(sessions.active) != 1 {
		t.Fatalf("sessions = %d, want only the registration session", len(sessions.active))
	}
}

func TestLoginIssuesFreshSessionAndLogoutDeletesIt(t *testing.T) {
	users := newFakeUsers()
	sessions := newFakeSessions()
	viewer := &fakeViewer{views: map[int64]*value.TableView{1: {TableId: "table-1"}}}
	service := testService(users, sessions, viewer, "")
	if _, err := service.Register(context.Background(), value.RegisterParam{Nickname: "小明", Password: "123456"}); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	result, err := service.Login(context.Background(), value.LoginParam{Account: " 小明 ", Password: "123456"})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if result.UserId != 1 || result.Token != "token-2" {
		t.Fatalf("result = %+v, want user 1 token-2", result)
	}
	if result.Table == nil || result.Table.TableId != "table-1" {
		t.Fatalf("view = %+v, want table-1", result.Table)
	}

	service.Logout(result.Token)
	if len(sessions.deleted) != 1 || sessions.deleted[0] != "token-2" {
		t.Fatalf("deleted = %v, want token-2", sessions.deleted)
	}
	if _, ok := sessions.active["token-2"]; ok {
		t.Fatal("logout did not delete session")
	}
}

func TestLedgerReturnsStintsAndCoins(t *testing.T) {
	stints := []*entity.Stint{{Id: "stint-1", UserId: 5}}
	service := New(Deps{
		LoadLedger: func(ctx context.Context, userId int64) (int64, []*entity.Stint, value.Error) {
			if userId != 5 {
				return 0, nil, status_code.RecordNotFound.ToError("unknown user")
			}
			return 120, stints, nil
		},
	})

	ledger, err := service.Ledger(context.Background(), 5)
	if err != nil {
		t.Fatalf("ledger: %v", err)
	}
	if ledger.Coins != 120 || len(ledger.Stints) != 1 || ledger.Stints[0].Id != "stint-1" {
		t.Fatalf("ledger = %+v", ledger)
	}

	if _, err := service.Ledger(context.Background(), 0); err == nil || err.Code() != status_code.Unauthorized {
		t.Fatalf("err = %v, want Unauthorized", err)
	}
	if _, err := service.Ledger(context.Background(), 9); err == nil || err.Code() != status_code.RecordNotFound {
		t.Fatalf("err = %v, want RecordNotFound", err)
	}
}

func TestLedgerWithoutLoaderFails(t *testing.T) {
	service := New(Deps{})
	_, err := service.Ledger(context.Background(), 1)
	if err == nil || err.Code() != status_code.InternalError {
		t.Fatalf("err = %v, want InternalError", err)
	}
}

func TestLoginWithDefaultPasswordHashing(t *testing.T) {
	users := newFakeUsers()
	sessions := newFakeSessions()
	service := New(Deps{
		Users:    users,
		Sessions: sessions,
		Now:      func() int64 { return 1 },
	})

	if _, err := service.Register(context.Background(), value.RegisterParam{Nickname: "小明", Password: "correct-horse"}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if len(users.created) != 1 || !strings.HasPrefix(users.created[0].PasswordHash, "pbkdf2-sha256$") {
		t.Fatalf("password hash = %q", users.created[0].PasswordHash)
	}
	if _, err := service.Login(context.Background(), value.LoginParam{Account: "小明", Password: "correct-horse"}); err != nil {
		t.Fatalf("login: %v", err)
	}
	if _, err := service.Login(context.Background(), value.LoginParam{Account: "小明", Password: "wrong"}); err == nil || err.Code() != status_code.Unauthorized {
		t.Fatalf("err = %v, want Unauthorized", err)
	}
}
