package bot

import (
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

func TestLiveTripletWaitUsesPublicStock(t *testing.T) {
	observation := discardSearchObservation()
	discard := tile(constant.SuitTiao, 8)
	observation.OwnTiles = append(tilesOf(constant.SuitWan, 2, 2, 5, 5), discard)
	observation.OwnDrawn = &discard
	observation.OwnMelds = []entity.Meld{
		{Kind: constant.MeldKindPong, Tiles: tilesOf(constant.SuitWan, 1, 1, 1), FromSeat: 1},
		{Kind: constant.MeldKindPong, Tiles: tilesOf(constant.SuitTiao, 7, 7, 7), FromSeat: 2},
		{Kind: constant.MeldKindPong, Tiles: tilesOf(constant.SuitTiao, 9, 9, 9), FromSeat: 3},
	}
	observation.Melds[0] = observation.OwnMelds
	if !HasLiveTripletWaitAfterDiscard(observation, discard) {
		t.Fatal("discard should leave two live triplet waits")
	}
	observation.Discards[1] = tilesOf(constant.SuitWan, 2, 2, 5, 5)
	if HasLiveTripletWaitAfterDiscard(observation, discard) {
		t.Fatal("waits with every copy visible should not count as live")
	}
	observation.Discards[1] = observation.Discards[1][:3]
	if !HasLiveTripletWaitAfterDiscard(observation, discard) {
		t.Fatal("one live wait is sufficient")
	}
	if HasLiveTripletWaitAfterDiscard(observation, tile(constant.SuitWan, 5)) {
		t.Fatal("breaking the pair should leave no triplet wait")
	}
}
