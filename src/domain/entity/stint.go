package entity

// Stint 是玩家在一张牌桌上的一次在座记录。
type Stint struct {
	Id        string
	TableId   string
	UserId    int64
	SeatIndex int
	Entry     int64
	ExitCoins int64
	StartTime int64
	EndTime   int64
	Base
}

// IsOpen 报告这次在座记录是否仍未关闭。
func (s *Stint) IsOpen() bool {
	return s.EndTime == 0
}
