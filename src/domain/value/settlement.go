package value

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

// ScoreItem 是结算明细中的一笔有符号收支，收为正、付为负。
type ScoreItem struct {
	Kind             constant.ScoreKind
	Amount           int64
	CounterpartySeat *int
}

// SettlementEntry 是一名玩家在本手中的结算结果。
type SettlementEntry struct {
	SeatIndex      int
	UserId         int64
	IsBot          bool
	DeltaCoins     int64
	Won            bool
	FanTotal       int64
	Multiplier     int64
	Fans           []FanItem
	Items          []ScoreItem
	HuaZhu         bool
	Tings          []entity.Tile
	TingFanTotal   int64
	TingMultiplier int64
}

// Settlement 是一手牌的结算汇总。
type Settlement struct {
	HandId  string
	Reason  constant.HandEndReason
	Entries []SettlementEntry
}
