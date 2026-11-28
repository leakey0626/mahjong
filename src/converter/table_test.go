package converter

import (
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

func TestToTableViewCoinsAndSessionDelta(t *testing.T) {
	coins := int64(-42)
	view := &value.TableView{
		TableId: "t1",
		MyCoins: &coins,
		Seats: []value.SeatView{
			{SeatIndex: 0, SessionDelta: -30},
			{SeatIndex: 1, SessionDelta: 15},
		},
	}
	dto := ToTableView(view)
	if dto.MyCoins == nil || *dto.MyCoins != -42 {
		t.Fatalf("my coins = %v, want -42", dto.MyCoins)
	}
	if len(dto.Seats) != 2 || dto.Seats[0].SessionDelta != -30 || dto.Seats[1].SessionDelta != 15 {
		t.Fatalf("seats = %+v", dto.Seats)
	}

	unset := ToTableView(&value.TableView{TableId: "t1"})
	if unset.MyCoins != nil {
		t.Fatalf("my coins = %v, want nil", *unset.MyCoins)
	}
}

func TestToLedgerStints(t *testing.T) {
	rows := []*entity.Stint{
		nil,
		{Id: "s1", TableId: "t1", UserId: 7, SeatIndex: 2, Entry: 0, ExitCoins: -30, StartTime: 10, EndTime: 20},
		{Id: "s2", TableId: "t1", UserId: 7, SeatIndex: 1},
	}
	got := ToLedgerStints(rows)
	if len(got) != 2 {
		t.Fatalf("stints = %+v", got)
	}
	first := got[0]
	if first.Id != "s1" || first.TableId != "t1" || first.SeatIndex != 2 || first.Entry != 0 ||
		first.ExitResources != -30 || first.StartTime != 10 || first.EndTime != 20 {
		t.Fatalf("first stint = %+v", first)
	}
	if got[1].ExitResources != 0 || got[1].EndTime != 0 {
		t.Fatalf("open stint = %+v", got[1])
	}
}

func TestToSettlementHistory(t *testing.T) {
	rows := []*entity.HandSettlement{
		nil,
		{
			HandId:     "h1",
			TableId:    "t1",
			StintId:    "s1",
			UserId:     7,
			SeatIndex:  2,
			DeltaCoins: -30,
			EndReason:  constant.HandEndReasonAllWon,
			Won:        true,
			FanTotal:   3,
			Multiplier: 4,
			HuaZhu:     true,
			CreateTime: 100,
		},
	}
	got := ToSettlementHistory(rows)
	if len(got) != 1 {
		t.Fatalf("settlements = %+v", got)
	}
	row := got[0]
	if row.HandId != "h1" || row.TableId != "t1" || row.StintId != "s1" || row.SeatIndex != 2 ||
		row.DeltaCoins != -30 || row.EndReason != int64(constant.HandEndReasonAllWon) ||
		!row.Won || row.FanTotal != 3 || row.Multiplier != 4 || !row.HuaZhu || row.CreateTime != 100 {
		t.Fatalf("settlement = %+v", row)
	}
}
