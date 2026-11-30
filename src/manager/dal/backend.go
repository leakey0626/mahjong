package dal

import (
	"context"

	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/manager/dal/repo/handsettlement"
	"mahjong/src/manager/dal/repo/player_resource"
	"mahjong/src/manager/dal/repo/stint"
	"mahjong/src/manager/dal/repo/user"
	"mahjong/src/manager/dal/txn"
)

// Ledger 是玩家金币与在座历史。
type Ledger struct {
	Coins  int64
	Stints []*entity.Stint
}

// LedgerReader 读取玩家账本。
type LedgerReader interface {
	Load(ctx context.Context, userId int64) (*Ledger, value.Error)
}

// LeaderboardEntry 是排行榜上的一名玩家或机器人。
type LeaderboardEntry struct {
	Rank     int
	UserId   int64
	Nickname string
	Avatar   string
	IsBot    bool
	Score    int64
}

// LeaderboardReader 读取正分排行榜。
type LeaderboardReader interface {
	Top(ctx context.Context, limit int) ([]*LeaderboardEntry, value.Error)
}

// Backend 汇总持久化能力；上层只依赖该接口。
type Backend interface {
	Users() user.Repo
	Resources() player_resource.Repo
	Stints() stint.Repo
	Settlements() handsettlement.Repo
	Txn() txn.Service
	Ledger() LedgerReader
	Leaderboard() LeaderboardReader
	Health(ctx context.Context) error
	Close() error
}
