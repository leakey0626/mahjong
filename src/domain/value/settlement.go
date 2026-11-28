package value

import "mahjong/src/constant"

// FanItem 是一种番型的名称与倍数。
type FanItem struct {
	Name       string
	Multiplier int64
}

// SettlementEntry 是一名玩家在本手中的结算结果。
type SettlementEntry struct {
	SeatIndex  int
	UserId     int64
	IsBot      bool
	DeltaCoins int64
	Fans       []FanItem
}

// Settlement 是一手牌的结算汇总；本期规则 stub 只返回空明细。
type Settlement struct {
	HandId  string
	Reason  constant.HandEndReason
	Entries []SettlementEntry
}
