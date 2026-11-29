// Package login 提供注册、登录、登出、头像管理与账本查询。
package login

import (
	"context"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/log"
	"mahjong/src/kit/password"
	"mahjong/src/kit/status_code"
)

const (
	nicknameMaxRunes = 24
	passwordMinBytes = 6
	passwordMaxBytes = 64
	avatarCount      = 9
)

// UserRepo 是登录服务需要的账号读写能力。
type UserRepo interface {
	MGetById(ctx context.Context, id int64) (*entity.User, value.Error)
	MGetByNickname(ctx context.Context, nickname string) (*entity.User, value.Error)
	Create(ctx context.Context, user *entity.User) (int64, value.Error)
	UpdateAvatar(ctx context.Context, userId int64, avatar string, now int64) value.Error
}

// SessionStore 是登录服务需要的会话能力。
type SessionStore interface {
	Create(userId int64) (string, error)
	Delete(token string)
}

// TableViewer 返回玩家当前牌桌视图；登录服务只依赖该只读边界。
type TableViewer interface {
	View(ctx context.Context, param value.ViewQueryParam) (*value.TableView, value.Error)
}

// Ledger 是玩家金币与在座历史。
type Ledger struct {
	Coins  int64
	Stints []*entity.Stint
}

// Deps 是登录服务的外部依赖。
type Deps struct {
	Users           UserRepo
	Sessions        SessionStore
	Tables          TableViewer
	InviteCode      string
	Now             func() int64
	HashPassword    func(plain string) (string, error)
	VerifyPassword  func(encoded string, plain string) bool
	LoadLedger      func(ctx context.Context, userId int64) (int64, []*entity.Stint, value.Error)
	LoadSettlements func(ctx context.Context, userId int64, limit int) ([]*entity.HandSettlement, value.Error)
}

// Service 实现注册、登录、登出、头像管理与账本查询。
type Service struct {
	deps Deps
}

// New 使用默认时钟与密码实现构造登录服务。
func New(deps Deps) *Service {
	if deps.Now == nil {
		deps.Now = func() int64 { return time.Now().Unix() }
	}
	if deps.HashPassword == nil {
		deps.HashPassword = password.Hash
	}
	if deps.VerifyPassword == nil {
		deps.VerifyPassword = password.Verify
	}
	if deps.LoadLedger == nil {
		deps.LoadLedger = func(context.Context, int64) (int64, []*entity.Stint, value.Error) {
			return 0, nil, status_code.InternalError.ToError("ledger is not configured")
		}
	}
	if deps.LoadSettlements == nil {
		deps.LoadSettlements = func(context.Context, int64, int) ([]*entity.HandSettlement, value.Error) {
			return nil, status_code.InternalError.ToError("settlements are not configured")
		}
	}
	return &Service{deps: deps}
}

// Register 创建账号并返回会话与初始视图。
func (s *Service) Register(ctx context.Context, param value.RegisterParam) (*value.LoginResult, value.Error) {
	nickname := strings.TrimSpace(param.Nickname)
	if utf8.RuneCountInString(nickname) < 1 || utf8.RuneCountInString(nickname) > nicknameMaxRunes {
		return nil, status_code.ParamInvalid.ToError("nickname length must be 1-24 characters")
	}
	if len(param.Password) < passwordMinBytes || len(param.Password) > passwordMaxBytes {
		return nil, status_code.ParamInvalid.ToError("password length must be 6-64 bytes")
	}
	if s.deps.InviteCode != "" && param.InviteCode != s.deps.InviteCode {
		return nil, status_code.PermissionDenied.ToError("invalid invite code")
	}
	if s.deps.Users == nil {
		return nil, status_code.InternalError.ToError("user storage is not configured")
	}
	encoded, err := s.deps.HashPassword(param.Password)
	if err != nil {
		return nil, status_code.InternalError.WithError(err)
	}
	now := s.deps.Now()
	user := &entity.User{
		Nickname:     nickname,
		PasswordHash: encoded,
		Base:         entity.Base{CreateTime: now, ModifyTime: now},
	}
	userId, createErr := s.deps.Users.Create(ctx, user)
	if createErr != nil {
		return nil, createErr
	}
	return s.issue(ctx, userId, user.Avatar)
}

// Login 校验账号密码并返回会话与当前视图。
func (s *Service) Login(ctx context.Context, param value.LoginParam) (*value.LoginResult, value.Error) {
	account := strings.TrimSpace(param.Account)
	if account == "" || param.Password == "" {
		return nil, status_code.Unauthorized.ToError("invalid account or password")
	}
	if s.deps.Users == nil {
		return nil, status_code.InternalError.ToError("user storage is not configured")
	}
	user, err := s.deps.Users.MGetByNickname(ctx, account)
	if err != nil {
		return nil, err
	}
	if user == nil || !s.deps.VerifyPassword(user.PasswordHash, param.Password) {
		return nil, status_code.Unauthorized.ToError("invalid account or password")
	}
	return s.issue(ctx, user.Id, user.Avatar)
}

// Avatar 返回账号已保存的头像。
func (s *Service) Avatar(ctx context.Context, userId int64) (string, value.Error) {
	if s.deps.Users == nil {
		return "", status_code.InternalError.ToError("user storage is not configured")
	}
	user, err := s.deps.Users.MGetById(ctx, userId)
	if err != nil {
		return "", err
	}
	if user == nil {
		return "", status_code.RecordNotFound.ToError("user not found")
	}
	return user.Avatar, nil
}

// UpdateAvatar 保存账号选择的头像编号。
func (s *Service) UpdateAvatar(ctx context.Context, userId int64, index int) (string, value.Error) {
	if index < 0 || index >= avatarCount {
		return "", status_code.ParamInvalid.ToError("avatar must be between 0 and 8")
	}
	if s.deps.Users == nil {
		return "", status_code.InternalError.ToError("user storage is not configured")
	}
	avatar := strconv.Itoa(index)
	if err := s.deps.Users.UpdateAvatar(ctx, userId, avatar, s.deps.Now()); err != nil {
		return "", err
	}
	return avatar, nil
}

// Logout 使会话立即失效。
func (s *Service) Logout(token string) {
	if s.deps.Sessions == nil {
		return
	}
	s.deps.Sessions.Delete(token)
}

// Ledger 返回玩家金币与在座记录。
func (s *Service) Ledger(ctx context.Context, userId int64) (*Ledger, value.Error) {
	if userId <= 0 {
		return nil, status_code.Unauthorized.ToError("invalid user")
	}
	coins, stints, err := s.deps.LoadLedger(ctx, userId)
	if err != nil {
		return nil, err
	}
	return &Ledger{Coins: coins, Stints: stints}, nil
}

// Settlements 返回玩家最近的已落库结算。
func (s *Service) Settlements(ctx context.Context, userId int64, limit int) ([]*entity.HandSettlement, value.Error) {
	if userId <= 0 {
		return nil, status_code.Unauthorized.ToError("invalid user")
	}
	return s.deps.LoadSettlements(ctx, userId, limit)
}

func (s *Service) issue(ctx context.Context, userId int64, avatar string) (*value.LoginResult, value.Error) {
	if s.deps.Sessions == nil {
		return nil, status_code.InternalError.ToError("session storage is not configured")
	}
	token, err := s.deps.Sessions.Create(userId)
	if err != nil {
		return nil, status_code.InternalError.WithError(err)
	}
	result := &value.LoginResult{UserId: userId, Token: token, Avatar: avatar}
	if s.deps.Tables != nil {
		view, viewErr := s.deps.Tables.View(ctx, value.ViewQueryParam{UserId: userId, Snapshot: true})
		if viewErr != nil {
			log.CtxErrorFmt(ctx, "load login view user=%d: %v", userId, viewErr)
		} else {
			result.Table = view
		}
	}
	return result, nil
}
