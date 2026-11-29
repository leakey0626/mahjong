package entity

import "mahjong/src/constant"

// Seat 是牌桌上的一个座位；空座位只保留零值。
type Seat struct {
	UserId       int64
	IsBot        bool
	Status       constant.SeatStatus
	PendingLeave bool
	Ready        bool
	StintId      string
	Entry        int64
	Score        int64
	LastActiveAt int64
}

// Occupied 报告座位是否有人。
func (s *Seat) Occupied() bool {
	return s != nil && s.Status == constant.SeatStatusActive
}
