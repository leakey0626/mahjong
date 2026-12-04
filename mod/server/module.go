// Package server 装配并运行 HTTP 服务。
package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	"mahjong/src/config"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
	"mahjong/src/handler"
	"mahjong/src/kit/log"
	"mahjong/src/manager/dal/storage"
	"mahjong/src/service/auth"
	"mahjong/src/service/bot"
	"mahjong/src/service/bot/decisionroutesettlement"
	"mahjong/src/service/login"
	"mahjong/src/service/table"
)

const (
	sessionTTL        = 7 * 24 * time.Hour
	initTimeout       = 15 * time.Second
	shutdownTimeout   = 10 * time.Second
	stopTimeout       = 10 * time.Second
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 60 * time.Second
)

// Options 是服务启动参数。
type Options struct {
	Addr       string
	DataDir    string
	MySQLDSN   string
	InviteCode string
	TrustProxy bool
	MaxTables  int
}

// Module 持有服务运行期的全部资源。
type Module struct {
	options  Options
	bundle   *storage.Bundle
	settings *config.Loader
	manager  *table.Manager
	sessions *auth.Store
	login    *login.Service
	handler  *handler.Handler
	server   *http.Server
}

// NewModule 校验启动参数并构造服务模块。
func NewModule(options Options) (*Module, error) {
	if options.Addr == "" {
		return nil, errors.New("http address is required")
	}
	if options.DataDir == "" {
		return nil, errors.New("data directory is required")
	}
	if options.MySQLDSN == "" {
		return nil, errors.New("mysql dsn is required")
	}
	return &Module{options: options}, nil
}

// Init 连接存储、对账遗留 stint 并装配登录与牌桌服务。
func (m *Module) Init() error {
	ctx, cancel := context.WithTimeout(context.Background(), initTimeout)
	defer cancel()

	settings := config.NewLoader(filepath.Join(m.options.DataDir, "config.json"))
	if _, err := settings.Load(); err != nil {
		return fmt.Errorf("load table config: %w", err)
	}

	bundle, err := storage.Open(ctx, m.options.MySQLDSN)
	if err != nil {
		return fmt.Errorf("open storage: %w", err)
	}
	reconcileOpenStints(ctx, bundle.Core)
	tableIdFloor, floorErr := bundle.Core.Stints().MaxNumericTableId(ctx)
	if floorErr != nil {
		return errors.Join(fmt.Errorf("load table number sequence: %w", floorErr), bundle.Close())
	}

	rules := rule.NewSichuan()
	balanced := bot.NewBalancedEngine(bot.DefaultConfig())
	settlement := decisionroutesettlement.New()
	manager := table.NewManager(table.Deps{
		TableIdFloor: tableIdFloor,
		LoadConfig:   settings.Load,
		Rules:        rules,
		BotDecider:   newSystemBotDecider(bundle.Profiles, settlement, balanced),
		HintDecider:  settlement,
		BotAdvanced:  true,
		BotProfiles:  bundle.Profiles,
		LoadUsers:    bundle.Core.Users().MGetByIds,
		CreateStint:  bundle.Core.Txn().CreateStint,
		SettleHand:   bundle.Core.Txn().SettleHand,
		CloseStint:   bundle.Core.Txn().CloseStint,
		CloseTable:   bundle.Core.Txn().CloseTable,
	}, m.options.MaxTables)

	sessions := auth.NewStore(sessionTTL)
	loginService := login.New(login.Deps{
		Users:      bundle.Core.Users(),
		Sessions:   sessions,
		Tables:     manager,
		InviteCode: m.options.InviteCode,
		LoadLedger: func(ctx context.Context, userId int64) (int64, []*entity.Stint, value.Error) {
			ledger, ledgerErr := bundle.Core.Ledger().Load(ctx, userId)
			if ledgerErr != nil {
				return 0, nil, ledgerErr
			}
			return ledger.Coins, ledger.Stints, nil
		},
		LoadSettlements: bundle.Core.Settlements().ListByUser,
	})

	httpHandler := handler.New(handler.Deps{
		Sessions:    sessions,
		Login:       loginService,
		Tables:      manager,
		Health:      bundle.Health,
		SystemBots:  bundle.Profiles.List,
		Leaderboard: bundle.Core.Leaderboard().Top,
		TrustProxy:  m.options.TrustProxy,
	})

	m.bundle = bundle
	m.settings = settings
	m.manager = manager
	m.sessions = sessions
	m.login = loginService
	m.handler = httpHandler
	m.server = &http.Server{
		Addr:              m.options.Addr,
		Handler:           newRouter(httpHandler),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
	return nil
}

// Run 启动 HTTP 服务并在上下文取消或监听失败时优雅退出。
func (m *Module) Run(ctx context.Context) error {
	if m.server == nil {
		return errors.New("module is not initialized")
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- m.server.ListenAndServe()
	}()

	var runErr error
	select {
	case <-ctx.Done():
	case runErr = <-errCh:
		if errors.Is(runErr, http.ErrServerClosed) {
			runErr = nil
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := m.server.Shutdown(shutdownCtx); err != nil && runErr == nil {
		runErr = err
	}
	if runErr != nil {
		log.CtxErrorFmt(ctx, "http server stopped: %v", runErr)
	}
	return runErr
}

// Destroy 停止所有牌桌并释放存储资源。
func (m *Module) Destroy() error {
	if m.manager != nil {
		ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
		m.manager.Stop(ctx)
		cancel()
	}
	if m.bundle != nil {
		return m.bundle.Close()
	}
	return nil
}
