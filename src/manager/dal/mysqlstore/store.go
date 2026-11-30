package mysqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	dal "mahjong/src/manager/dal"
	"mahjong/src/manager/dal/botprofile"
	dalinternal "mahjong/src/manager/dal/internal"
	"mahjong/src/manager/dal/repo/handsettlement"
	"mahjong/src/manager/dal/repo/player_resource"
	"mahjong/src/manager/dal/repo/stint"
	"mahjong/src/manager/dal/repo/user"
	"mahjong/src/manager/dal/txn"
)

const (
	lockRetryTimeoutSeconds = 0
	maxOpenConnections      = 10
	maxIdleConnections      = 10
	connectionMaxLifetime   = time.Hour
)

// Store 是基于 MySQL 的持久化后端，并持有一个保证单实例运行的命名锁。
type Store struct {
	db       *sql.DB
	lockConn *sql.Conn
	lockName string

	users       user.Repo
	resources   player_resource.Repo
	stints      stint.Repo
	settlements handsettlement.Repo
	txns        txn.Service
	profiles    *botprofile.Store

	closeOnce sync.Once
	closeErr  error
}

// Open 连接数据库、获取进程锁并补齐系统机器人身份。
func Open(ctx context.Context, dsn string) (*Store, error) {
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse mysql dsn: %w", err)
	}
	if strings.TrimSpace(cfg.DBName) == "" {
		return nil, errors.New("mysql dsn must include database name")
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}
	db.SetMaxOpenConns(maxOpenConnections)
	db.SetMaxIdleConns(maxIdleConnections)
	db.SetConnMaxLifetime(connectionMaxLifetime)

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping mysql: %w", err)
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("reserve mysql lock connection: %w", err)
	}
	lockName := "mahjong-server:" + cfg.DBName
	var acquired sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, ?)", lockName, lockRetryTimeoutSeconds).Scan(&acquired); err != nil {
		conn.Close()
		db.Close()
		return nil, fmt.Errorf("acquire mysql lock %s: %w", lockName, err)
	}
	if !acquired.Valid || acquired.Int64 != 1 {
		conn.Close()
		db.Close()
		return nil, fmt.Errorf("another mahjong server holds mysql lock %s", lockName)
	}

	store := &Store{
		db:          db,
		lockConn:    conn,
		lockName:    lockName,
		users:       user.NewSQLRepo(db),
		resources:   player_resource.NewSQLRepo(db),
		stints:      stint.NewSQLRepo(db),
		settlements: handsettlement.NewSQLRepo(db),
		txns:        newTxnService(db),
		profiles:    botprofile.New(),
	}
	if err := seedSystemBots(ctx, db, time.Now().Unix()); err != nil {
		store.Close()
		return nil, err
	}
	return store, nil
}

func seedSystemBots(ctx context.Context, db *sql.DB, now int64) error {
	for _, bot := range botprofile.Identities() {
		if _, err := db.ExecContext(ctx,
			"INSERT INTO system_bots (bot_id, name, avatar, version, create_time, modify_time) VALUES (?, ?, ?, 1, ?, ?) ON DUPLICATE KEY UPDATE name = VALUES(name), avatar = VALUES(avatar), modify_time = VALUES(modify_time)",
			bot.BotID, bot.Name, bot.Avatar, now, now); err != nil {
			return fmt.Errorf("seed system bot %d: %w", bot.BotID, err)
		}
	}
	return nil
}

// Users 返回账号仓储。
func (s *Store) Users() user.Repo {
	return s.users
}

// Resources 返回玩家资源仓储。
func (s *Store) Resources() player_resource.Repo {
	return s.resources
}

// Stints 返回在座记录仓储。
func (s *Store) Stints() stint.Repo {
	return s.stints
}

// Settlements 返回已落库的单手结算仓储。
func (s *Store) Settlements() handsettlement.Repo {
	return s.settlements
}

// Txn 返回跨表事务服务。
func (s *Store) Txn() txn.Service {
	return s.txns
}

// Ledger 返回玩家账本读取器。
func (s *Store) Ledger() dal.LedgerReader {
	return s
}

// Leaderboard 返回正分排行榜读取器。
func (s *Store) Leaderboard() dal.LeaderboardReader {
	return s
}

// Load 读取玩家金币与在座历史；没有资源记录时金币为 0。
func (s *Store) Load(ctx context.Context, userId int64) (*dal.Ledger, value.Error) {
	if userId <= 0 {
		return nil, status_code.ParamInvalid.ToError("invalid user id")
	}
	resources, err := s.resources.MGetByUserIds(ctx, []int64{userId})
	if err != nil {
		return nil, err
	}
	coins := int64(0)
	if current := resources[userId]; current != nil {
		coins = current.Coins
	}
	stints, err := s.stints.MGetByUserId(ctx, userId)
	if err != nil {
		return nil, err
	}
	return &dal.Ledger{Coins: coins, Stints: stints}, nil
}

// Top 返回金币为正且最高的若干玩家与机器人，机器人与真人一起排名。
func (s *Store) Top(ctx context.Context, limit int) ([]*dal.LeaderboardEntry, value.Error) {
	if limit <= 0 {
		return nil, status_code.ParamInvalid.ToError("invalid leaderboard limit")
	}
	rows, err := s.db.QueryContext(ctx,
		"SELECT user_id, coins FROM player_resources WHERE coins > 0 ORDER BY coins DESC, user_id ASC LIMIT ?", limit)
	if err != nil {
		return nil, dalinternal.SQLInternal("list leaderboard", err)
	}
	defer rows.Close()

	type leaderboardRow struct {
		userId int64
		coins  int64
	}
	scores := make([]leaderboardRow, 0, limit)
	humanIds := make([]int64, 0, limit)
	for rows.Next() {
		var row leaderboardRow
		if err := rows.Scan(&row.userId, &row.coins); err != nil {
			return nil, dalinternal.SQLInternal("scan leaderboard", err)
		}
		scores = append(scores, row)
		if s.profiles.ByUserId(row.userId) == nil {
			humanIds = append(humanIds, row.userId)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, dalinternal.SQLInternal("iterate leaderboard", err)
	}

	users := map[int64]*entity.User{}
	if len(humanIds) > 0 {
		loaded, loadErr := s.users.MGetByIds(ctx, humanIds)
		if loadErr != nil {
			return nil, loadErr
		}
		users = loaded
	}
	entries := make([]*dal.LeaderboardEntry, 0, len(scores))
	for _, row := range scores {
		entry := &dal.LeaderboardEntry{UserId: row.userId, Score: row.coins}
		if bot := s.profiles.ByUserId(row.userId); bot != nil {
			entry.Nickname = bot.Name
			entry.Avatar = bot.Avatar
			entry.IsBot = true
		} else if current := users[row.userId]; current != nil {
			entry.Nickname = current.Nickname
			entry.Avatar = current.Avatar
		} else {
			continue
		}
		entry.Rank = len(entries) + 1
		entries = append(entries, entry)
	}
	return entries, nil
}

// Health 检查数据库连通性。
func (s *Store) Health(ctx context.Context) error {
	if s == nil || s.db == nil {
		return errors.New("mysql store is not open")
	}
	return s.db.PingContext(ctx)
}

// Close 释放命名锁并关闭连接池，可重复调用。
func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	s.closeOnce.Do(func() {
		if s.lockConn != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			if _, err := s.lockConn.ExecContext(ctx, "SELECT RELEASE_LOCK(?)", s.lockName); err != nil {
				s.closeErr = errors.Join(s.closeErr, fmt.Errorf("release mysql lock: %w", err))
			}
			cancel()
			s.closeErr = errors.Join(s.closeErr, s.lockConn.Close())
		}
		if s.db != nil {
			s.closeErr = errors.Join(s.closeErr, s.db.Close())
		}
	})
	return s.closeErr
}

var _ dal.Backend = (*Store)(nil)
var _ dal.LedgerReader = (*Store)(nil)
var _ dal.LeaderboardReader = (*Store)(nil)
