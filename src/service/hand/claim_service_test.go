package hand_test

import (
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	svchand "mahjong/src/service/hand"
)

func TestSichuanAutoPassInactiveSeatsRespectsBots(t *testing.T) {
	wall := riggedWall(t, specHands(t, pongDealerHand, pongHand, tongHandA, tongHandB), tile(constant.SuitTiao, 9), tile(constant.SuitTiao, 9))
	f := newFixtureWithRules(t, rule.NewSichuan(), func() (*entity.Wall, svchand.Error) {
		return wall, nil
	})
	f.table.Seats[1].IsBot = true
	f.startHand(t, "hand-1", testNow)
	f.table.Seats[1].PendingLeave = true
	f.dingqueAll(t, testNow, constant.SuitTong)
	current := f.table.Hand

	requireNoError(t, f.actions.Discard(f.table, 0, tile(constant.SuitWan, 5), false, testNow, f.rec))
	if current.Phase != constant.HandPhaseClaiming || current.ClaimWindow == nil {
		t.Fatalf("phase=%d window=%+v, want claiming", current.Phase, current.ClaimWindow)
	}
	window := current.ClaimWindow
	requireSeats(t, window.Eligible, 1)

	requireNoError(t, f.actions.AutoPassInactiveSeats(f.table, testNow+1, f.rec, false))
	if current.Phase != constant.HandPhaseClaiming || current.ClaimWindow == nil {
		t.Fatalf("exclude bots resolved the window: phase=%d window=%+v", current.Phase, current.ClaimWindow)
	}
	if len(window.Responses) != 0 {
		t.Fatalf("exclude bots recorded responses: %+v", window.Responses)
	}

	requireNoError(t, f.actions.AutoPassInactiveSeats(f.table, testNow+1, f.rec, true))
	if current.Phase != constant.HandPhasePlaying || current.ActingSeat != 1 {
		t.Fatalf("include bots phase=%d acting=%d, want playing/1", current.Phase, current.ActingSeat)
	}
	if current.ClaimWindow != nil || len(window.Responses) != 1 {
		t.Fatalf("include bots window=%+v responses=%+v", current.ClaimWindow, window.Responses)
	}
	assertConservation(t, f.table)
}
