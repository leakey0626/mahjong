package discardroutepreservation

import (
	"math/bits"
	"slices"
	"sync"

	"mahjong/src/service/bot/internal/handprofile"
)

type concreteRouteTarget struct {
	needs [arenaRankCount]targetNeed
	count int
	draws int
	// Final concealed counts before any future claims. Counts use four unary
	// bits per rank, with the hand's current melds stored separately.
	terminal [3]uint64
}

func (target *concreteRouteTarget) terminalFan(hand *handState) int {
	var concealed arenaCounts
	for suit, mask := range target.terminal {
		for rank := 0; mask != 0; rank++ {
			concealed[suit*arenaRankCount+rank] = bits.OnesCount64(mask & 15)
			mask >>= 4
		}
	}
	return arenaBaseFan(concealed, hand.meldTiles, hand.melds, hand.exposed)
}

// A count vector may have multiple decompositions. Keep the triplet masks
// separate because the claims allowed by different decompositions can conflict.
var arenaFlushTargetDecompositions = sync.OnceValue(func() [arenaMeldsPerHand + 1][]uint64 {
	var targets [arenaMeldsPerHand + 1][]uint64
	handprofile.VisitTargets(func(counts *[arenaRankCount]int, _, melds, pair int, triplets uint32) {
		if pair == 1 {
			target := liveSuitMask(*counts) | uint64(triplets)<<liveSuitTargetBits
			targets[melds] = append(targets[melds], target)
		}
	})
	for melds := range targets {
		slices.Sort(targets[melds])
		targets[melds] = slices.Compact(targets[melds])
	}
	return targets
})

func concreteRouteMelds(hand *handState, suit int) (int, bool) {
	needed := arenaMeldsPerHand - hand.melds
	if needed < 0 || needed > arenaMeldsPerHand ||
		(hand.voidSuit >= 0 && hand.meldSuitMask&(1<<uint(hand.voidSuit)) != 0) {
		return 0, false
	}
	if suit == -1 {
		return needed, true
	}
	return needed, suit >= 0 && suit < 3 && suit != hand.voidSuit &&
		(hand.melds == 0 || hand.meldSuitMask == 1<<uint(suit))
}

// arenaVisitConcreteFlushTargets visits each usable decomposition within the
// supplied arrival budget. A false visit return stops enumeration.
func arenaVisitConcreteFlushTargets(hand *handState, stock *arenaCounts, suit, maxDraws int, visit func(*concreteRouteTarget) bool) {
	needed, ok := concreteRouteMelds(hand, suit)
	if !ok || suit < 0 || maxDraws < 0 {
		return
	}
	var held, possible [arenaRankCount]int
	first := suit * arenaRankCount
	for rank := range held {
		tile := first + rank
		held[rank] = hand.tiles[tile]
		possible[rank] = min(4-hand.meldTiles[tile], held[rank]+max(0, stock[tile]))
	}
	heldMask, possibleMask := liveSuitMask(held), liveSuitMask(possible)
	var target concreteRouteTarget
	for _, encoded := range arenaFlushTargetDecompositions()[needed] {
		mask := encoded & liveSuitTargetMask
		if mask&^possibleMask != 0 {
			continue
		}
		missing := mask &^ heldMask
		draws := bits.OnesCount64(missing)
		if draws > maxDraws {
			continue
		}
		target.count, target.draws = 0, draws
		target.terminal[suit] = mask
		triplets := uint32(encoded >> liveSuitTargetBits)
		for missing != 0 {
			rank := bits.TrailingZeros64(missing) / 4
			rankMask := uint64(15) << uint(4*rank)
			target.needs[target.count] = targetNeed{
				tile: first + rank, copies: bits.OnesCount64(missing & rankMask),
				held: held[rank], stock: possible[rank] - held[rank],
				pong: triplets&(1<<uint(rank)) != 0,
			}
			target.count++
			missing &^= rankMask
		}
		if !visit(&target) {
			return
		}
	}
}

// arenaVisitConcreteTripletTargets visits four-triplet targets (or the remaining
// triplets of an open hand) in all legal suits or in a requested flush suit.
func arenaVisitConcreteTripletTargets(hand *handState, stock *arenaCounts, suit, maxDraws int, visit func(*concreteRouteTarget) bool) {
	needed, ok := concreteRouteMelds(hand, suit)
	if !ok || maxDraws < 0 {
		return
	}
	var triplets, eyes [27]targetNeed
	numTriplets, numEyes := 0, 0
	for tile, held := range hand.tiles {
		tileSuit := tile / arenaRankCount
		if tileSuit == hand.voidSuit || (suit >= 0 && tileSuit != suit) {
			continue
		}
		capacity := 4 - hand.meldTiles[tile]
		available := min(capacity-held, max(0, stock[tile]))
		if missing := max(0, 3-held); capacity >= 3 && missing <= min(available, maxDraws) {
			triplets[numTriplets] = targetNeed{tile: tile, copies: missing, held: held, stock: available, pong: true}
			numTriplets++
		}
		if missing := max(0, 2-held); capacity >= 2 && missing <= min(available, maxDraws) {
			eyes[numEyes] = targetNeed{tile: tile, copies: missing, held: held, stock: available}
			numEyes++
		}
	}
	byCost := func(a, b targetNeed) int {
		if a.copies != b.copies {
			return a.copies - b.copies
		}
		return a.tile - b.tile
	}
	slices.SortFunc(triplets[:numTriplets], byCost)
	slices.SortFunc(eyes[:numEyes], byCost)
	var target concreteRouteTarget
	var visitTriplets func(first, remaining int, used uint32) bool
	visitTriplets = func(first, remaining int, used uint32) bool {
		if remaining == 0 {
			for _, eye := range eyes[:numEyes] {
				if target.draws+eye.copies > maxDraws {
					break
				}
				if used&(1<<uint(eye.tile)) != 0 {
					continue
				}
				if !visitConcreteTargetNeed(&target, eye, 2, visit) {
					return false
				}
			}
			return true
		}
		for index := first; index+remaining <= numTriplets; index++ {
			need := triplets[index]
			if target.draws+remaining*need.copies > maxDraws {
				break
			}
			if !visitConcreteTargetNeed(&target, need, 3, func(*concreteRouteTarget) bool {
				return visitTriplets(index+1, remaining-1, used|(1<<uint(need.tile)))
			}) {
				return false
			}
		}
		return true
	}
	visitTriplets(0, needed, 0)
}

func visitConcreteTargetNeed(target *concreteRouteTarget, need targetNeed, targetCopies int, visit func(*concreteRouteTarget) bool) bool {
	suit, rank := need.tile/arenaRankCount, need.tile%arenaRankCount
	mask := ((uint64(1) << uint(targetCopies)) - 1) << uint(4*rank)
	target.terminal[suit] |= mask
	previousCount := target.count
	if need.copies > 0 {
		target.needs[target.count] = need
		target.count++
		target.draws += need.copies
	}
	more := visit(target)
	target.draws -= need.copies
	target.count = previousCount
	target.terminal[suit] &^= mask
	return more
}
