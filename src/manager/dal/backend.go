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

// Backend 汇总持久化能力；上层只依赖该接口。
type Backend interface {
	Users() user.Repo
	Resources() player_resource.Repo
	Stints() stint.Repo
	Settlements() handsettlement.Repo
	Txn() txn.Service
	Ledger() LedgerReader
	Health(ctx context.Context) error
	Close() error
}
