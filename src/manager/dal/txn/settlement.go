package txn

import "mahjong/src/constant"

// HandSettleEntry 是一手牌中一名真人的结算明细；StintId 用于精确累加展示值。
type HandSettleEntry struct {
	StintId    string
	UserId     int64
	SeatIndex  int
	DeltaCoins int64
	Won        bool
	FanTotal   int64
	Multiplier int64
	HuaZhu     bool
}

// HandSettleParam 落库一手牌的全部真人结算。
type HandSettleParam struct {
	HandId  string
	TableId string
	Reason  constant.HandEndReason
	Now     int64
	Entries []HandSettleEntry
}
