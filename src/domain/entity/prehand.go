package entity

import "mahjong/src/constant"

// DiceRoll 是一次公开的双骰结果。
type DiceRoll struct {
	SeatIndex int
	Stage     constant.PreHandStage
	Round     int
	Dice      [2]int
}

// PreHand 保存选庄与换三张方向的公开状态，直到下一手开始。
type PreHand struct {
	HandId               string
	Stage                constant.PreHandStage
	DealerSeat           int
	RollingSeat          int
	Rolling              bool
	AnimationRemainingMS int64
	Round                int
	Deadline             int64
	Rolls                []DiceRoll
	ExchangeDirection    constant.ExchangeDirection
	RoundSeats           []int
	RoundIndex           int
}
