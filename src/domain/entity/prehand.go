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

// ExchangeDirectionFromTotal gives the exchange direction for a completed roll.
func ExchangeDirectionFromTotal(total int) (constant.ExchangeDirection, bool) {
	switch total {
	case 1, 3, 7, 11:
		return constant.ExchangeOpposite, true
	case 2, 6, 10:
		return constant.ExchangeNext, true
	case 4, 8, 12:
		return constant.ExchangePrevious, true
	default:
		return 0, false
	}
}

// HighestDiceSeats returns the seats with the highest total in roll order.
func HighestDiceSeats(rolls []DiceRoll) []int {
	maximum := 0
	seats := make([]int, 0, len(rolls))
	for _, roll := range rolls {
		sum := roll.Dice[0] + roll.Dice[1]
		if sum > maximum {
			maximum = sum
			seats = seats[:0]
		}
		if sum == maximum {
			seats = append(seats, roll.SeatIndex)
		}
	}
	return seats
}
