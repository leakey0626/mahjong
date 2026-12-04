package discardroutepreservation

import (
	"math/bits"
	"sync"

	"mahjong/src/service/bot/internal/handprofile"
)

type liveShapeRoute struct {
	draws          int
	improvingTiles uint32
	pongTiles      uint32
}

// The lower bits encode the target counts. The upper bits identify ranks
// that form a triplet in at least one decomposition of that target.
const (
	liveSuitTargetBits = 4 * arenaRankCount
	liveSuitTargetMask = (uint64(1) << liveSuitTargetBits) - 1
)

type liveSuitTargets [arenaMeldsPerHand + 1][2][]uint64

var liveStandardTargets = sync.OnceValue(buildLiveSuitTargets)

func buildLiveSuitTargets() liveSuitTargets {
	var targets [arenaMeldsPerHand + 1][2]map[uint64]uint64
	for melds := range targets {
		for pair := range targets[melds] {
			targets[melds][pair] = make(map[uint64]uint64)
		}
	}
	handprofile.VisitTargets(func(counts *[arenaRankCount]int, _, melds, pair int, triplets uint32) {
		mask := liveSuitMask(*counts)
		targets[melds][pair][mask] |= uint64(triplets) << liveSuitTargetBits
	})
	var result liveSuitTargets
	for melds := range targets {
		for pair, lane := range targets[melds] {
			result[melds][pair] = make([]uint64, 0, len(lane))
			for mask, triplets := range lane {
				result[melds][pair] = append(result[melds][pair], mask|triplets)
			}
		}
	}
	return result
}

// liveSuitMask stores the count of each rank as up to four adjacent one bits.
func liveSuitMask(counts [arenaRankCount]int) uint64 {
	var mask uint64
	for rank, count := range counts {
		mask |= ((uint64(1) << uint(count)) - 1) << uint(4*rank)
	}
	return mask
}

type liveSuitProfile [arenaMeldsPerHand + 1][2]liveShapeRoute

func arenaLiveSuitProfile(hand *handState, stock *arenaCounts, suit, needed int, targets *liveSuitTargets) liveSuitProfile {
	var held, possible [arenaRankCount]int
	var heldPairs uint32
	totalPossible := 0
	for rank := range held {
		tile := suit*arenaRankCount + rank
		held[rank] = hand.tiles[tile]
		possible[rank] = min(4-hand.meldTiles[tile], held[rank]+max(0, stock[tile]))
		totalPossible += possible[rank]
		if held[rank] == 2 {
			heldPairs |= 1 << uint(rank)
		}
	}
	heldMask, possibleMask := liveSuitMask(held), liveSuitMask(possible)
	var result liveSuitProfile
	for melds := 0; melds <= needed; melds++ {
		for pair := range result[melds] {
			best := arenaUnreachable
			var improving uint64
			var pongs uint32
			if 3*melds+2*pair <= totalPossible {
				for _, target := range targets[melds][pair] {
					mask := target & liveSuitTargetMask
					if mask&^possibleMask != 0 {
						continue
					}
					missing := mask &^ heldMask
					draws := bits.OnesCount64(missing)
					if draws < best {
						best, improving, pongs = draws, 0, 0
						if draws == 0 {
							break
						}
					}
					if draws == best {
						improving |= missing
						pongs |= uint32(target>>liveSuitTargetBits) & heldPairs
					}
				}
			}
			route := liveShapeRoute{draws: best, pongTiles: pongs << uint(suit*arenaRankCount)}
			for improving != 0 {
				rank := bits.TrailingZeros64(improving) / 4
				route.improvingTiles |= 1 << uint(suit*arenaRankCount+rank)
				improving &^= uint64(15) << uint(4*rank)
			}
			result[melds][pair] = route
		}
	}
	return result
}

func mergeLiveShapeRoute(best *liveShapeRoute, candidate liveShapeRoute) {
	if candidate.draws < best.draws {
		*best = candidate
	} else if candidate.draws == best.draws {
		best.improvingTiles |= candidate.improvingTiles
		best.pongTiles |= candidate.pongTiles
	}
}

func unreachableLiveSuitProfile() liveSuitProfile {
	var profile liveSuitProfile
	for melds := range profile {
		profile[melds] = [2]liveShapeRoute{{draws: arenaUnreachable}, {draws: arenaUnreachable}}
	}
	return profile
}

// arenaLiveStandardRoutes finds the minimum additional copies for the standard
// four-meld shape and for the same shape restricted to each possible flush suit.
func arenaLiveStandardRoutes(hand *handState, stock *arenaCounts) (liveShapeRoute, [3]liveShapeRoute) {
	var flush [3]liveShapeRoute
	unreachable := liveShapeRoute{draws: arenaUnreachable}
	for suit := range flush {
		flush[suit] = unreachable
	}
	needed := arenaMeldsPerHand - hand.melds
	if needed < 0 || needed > arenaMeldsPerHand ||
		(hand.voidSuit >= 0 && hand.meldSuitMask&(1<<uint(hand.voidSuit)) != 0) {
		return unreachable, flush
	}
	targets := liveStandardTargets()
	mixed := unreachableLiveSuitProfile()
	mixed[0][0].draws = 0
	for suit := range flush {
		if suit == hand.voidSuit {
			continue
		}
		profile := arenaLiveSuitProfile(hand, stock, suit, needed, &targets)
		if hand.melds == 0 || hand.meldSuitMask == 1<<uint(suit) {
			flush[suit] = profile[needed][1]
		}
		next := unreachableLiveSuitProfile()
		for first := 0; first <= needed; first++ {
			for pair := 0; pair <= 1; pair++ {
				base := mixed[first][pair]
				if base.draws >= arenaUnreachable {
					continue
				}
				for extra := 0; extra <= needed-first; extra++ {
					for extraPair := 0; extraPair <= 1-pair; extraPair++ {
						added := profile[extra][extraPair]
						if base.draws+added.draws < arenaUnreachable {
							mergeLiveShapeRoute(&next[first+extra][pair+extraPair], liveShapeRoute{
								draws:          base.draws + added.draws,
								improvingTiles: base.improvingTiles | added.improvingTiles,
								pongTiles:      base.pongTiles | added.pongTiles,
							})
						}
					}
				}
			}
		}
		mixed = next
	}
	return mixed[needed][1], flush
}
