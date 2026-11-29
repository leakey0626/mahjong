package arena

import (
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

func TestHighFanDealInLossOnlyCountsOrdinaryDiscards(t *testing.T) {
	var result GameResult
	recordWins(&result, []entity.Win{
		{Seat: 1, FromSeat: 0, FanTotal: 4, Multiplier: 8, Payers: []int{0}, At: 1},
		{Seat: 1, FromSeat: 0, FanTotal: 5, Multiplier: 16, Payers: []int{0}, At: 2},
		{Seat: 2, FromSeat: 0, FanTotal: 7, Multiplier: 64, Payers: []int{0}, At: 2},
		{Seat: 3, FromSeat: 3, FanTotal: 6, Multiplier: 32, Payers: []int{0, 1}, SelfDraw: true, At: 3},
		{Seat: 3, FromSeat: 0, FanTotal: 6, Multiplier: 32, Payers: []int{0}, RobKong: true, At: 4},
	})

	payer := result.Seats[0]
	wantByWinner := [constant.SeatCount]int64{0, 16, 64, 0}
	if payer.HighFanDealIns != 2 || payer.HighFanDealInLoss != 80 ||
		payer.HighFanDealInLossByWinner != wantByWinner {
		t.Fatalf("unexpected high-fan deal-in metrics: %+v", payer)
	}
	if payer.DealInLoss != 88 || payer.HighFanLoss != 144 || payer.MultiDealIns != 1 {
		t.Fatalf("broader payout metrics changed: %+v", payer)
	}
	summary := SummarizeSeats(result.Seats[:], 1)
	if summary.HighFanDealIns != 2 || summary.HighFanDealInLoss != 80 || summary.HighFanDealInLossPerSeat != 20 {
		t.Fatalf("unexpected summarized high-fan deal-in metrics: %+v", summary)
	}
}
