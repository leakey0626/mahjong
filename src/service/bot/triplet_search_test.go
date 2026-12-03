package bot

import (
	"context"
	"testing"
)

func TestTripletContinuationValuesOpponentPong(t *testing.T) {
	const offered = 1 // 2 wan
	hand := handState{melds: 2, exposed: 2, meldSuitMask: 3}
	hand.setVoid(2)
	hand.meldTiles[0], hand.meldTiles[15] = 3, 3
	for _, tile := range []int{offered, offered, 4, 4, 10, 10, 16} {
		hand.change(tile, 1)
	}
	position := policyPosition{wall: 33}
	weights := DefaultConfig().weights()
	p := policy{position: &position, weights: &weights, hand: hand, active: 3, opponents: 0b1110}
	for tile := range p.available {
		p.available[tile] = 4 - hand.tiles[tile] - hand.meldTiles[tile]
		p.unseen += p.available[tile]
		p.drawBias[tile] = 1
	}
	search := p.newPongLookahead()
	ctx := context.Background()
	withoutOffer := search.tripletContinuation(ctx, &hand, search.next, position.wall, -1, -1, 2)
	// The opponent releases 2 wan, enabling immediate tenpai by
	// discarding 8 tiao and waiting on 5 wan or 2 tiao.
	p.releaseBySeat[1][offered] = 0.35
	withOffer := search.tripletContinuation(ctx, &hand, search.next, position.wall, -1, -1, 2)
	if withOffer <= withoutOffer {
		t.Fatalf("offer points = %g, want greater than no-offer points %g", withOffer, withoutOffer)
	}
	if hand != p.hand {
		t.Fatal("event search changed the original hand")
	}

	if got := p.tripletReleaseRate(offered, offered, offered); got != 0 {
		t.Fatalf("release after both unseen copies were used = %g, want zero", got)
	}
	p.threat.opponents[2] = defenseOpponent{
		dingque: 2, knownSingleton: offered, knownSingletonSet: true, knownWaitPoints: 2,
	}
	if got := p.tripletReleaseRate(offered, -1, -1); got != 0 {
		t.Fatalf("release scoring with another seat certain to Hu = %g, want zero", got)
	}
}
