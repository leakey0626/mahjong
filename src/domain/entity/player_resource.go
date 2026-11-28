package entity

// PlayerResource 记录玩家金币，本期不随对局变动。
type PlayerResource struct {
	UserId int64
	Coins  int64
	Base
}
