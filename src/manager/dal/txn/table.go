package txn

import "mahjong/src/domain/entity"

// TableEndParam 在一个事务内关闭整桌所有在座记录；只读取 Stints 的 Id 与 ExitCoins。
type TableEndParam struct {
	Stints []*entity.Stint
	Now    int64
}
