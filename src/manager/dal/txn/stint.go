package txn

import "mahjong/src/domain/entity"

// StintCreateParam 新建一条在座记录。
type StintCreateParam struct {
	Stint *entity.Stint
}

// StintSettleParam 关闭一条在座记录并按差额更新玩家资源。
type StintSettleParam struct {
	StintId   string
	ExitCoins int64
	Now       int64
}
