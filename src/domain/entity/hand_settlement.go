package entity

import "mahjong/src/constant"

// HandSettlement 是一手牌中一名玩家已落库的结算明细。
type HandSettlement struct {
	HandId     string
	TableId    string
	StintId    string
	UserId     int64
	SeatIndex  int
	DeltaCoins int64
	EndReason  constant.HandEndReason
	Won        bool
	FanTotal   int64
	Multiplier int64
	HuaZhu     bool
	CreateTime int64
}
