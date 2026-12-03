package bot

import (
	"math/bits"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

// HasLiveTripletWaitAfterDiscard reports whether a discard leaves a four-triplet
// wait with a copy outside the player's hand and publicly visible tiles.
func HasLiveTripletWaitAfterDiscard(observation Observation, discard entity.Tile) bool {
	if observation.Phase != constant.HandPhasePlaying || observation.WallRemaining <= 0 ||
		!observation.OwnHasDingque || !observation.OwnDingqueSuit.Valid() ||
		len(observation.OwnTiles) != 14-3*len(observation.OwnMelds) {
		return false
	}
	discardID, ok := policyTileID(discard)
	if !ok {
		return false
	}
	var counts arenaCounts
	for _, tile := range observation.OwnTiles {
		id, valid := policyTileID(tile)
		if !valid {
			return false
		}
		counts[id]++
	}
	if counts[discardID] == 0 {
		return false
	}
	counts[discardID]--
	voidSuit := policyVoidSuit(observation.OwnDingqueSuit)
	var singles, pairs uint32
	for tile, count := range counts {
		if count == 0 {
			continue
		}
		if tile/9 == voidSuit || count > 3 {
			return false
		}
		switch count {
		case 1:
			singles |= 1 << uint(tile)
		case 2:
			pairs |= 1 << uint(tile)
		}
	}
	var waits uint32
	switch {
	case pairs == 0 && bits.OnesCount32(singles) == 1:
		waits = singles
	case singles == 0 && bits.OnesCount32(pairs) == 2:
		waits = pairs
	default:
		return false
	}
	position, err := policyPositionFrom(observation, policyTaskTurn)
	if err != nil {
		return false
	}
	for waits != 0 {
		tile := bits.TrailingZeros32(waits)
		waits &= waits - 1
		// The tile about to be discarded is still counted in the observed hand.
		if position.hand[tile]+position.publicTiles[tile] < constant.CopiesPerTile {
			return true
		}
	}
	return false
}
