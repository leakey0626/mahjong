package bot

import "sync"

type arenaCounts [27]int

type arenaSuitCodes [3]int

const (
	arenaUnreachable  = 15
	arenaRankCount    = 9
	arenaSuitStates   = 1953125
	arenaTableLanes   = 50
	arenaMeldsPerHand = 4
)

var arenaPowersOfFive = [arenaRankCount]int{1, 5, 25, 125, 625, 3125, 15625, 78125, 390625}

const (
	arenaLaneOnes   = (uint64(1)<<arenaTableLanes - 1) / 31
	arenaLaneGuards = arenaLaneOnes * 16
	arenaLaneValues = arenaLaneOnes * 15
)

func arenaLaneMinimum(first, second uint64) uint64 {
	comparison := ((first | arenaLaneGuards) - second) & arenaLaneGuards
	takeSecond := comparison - (comparison >> 4)
	return (first &^ takeSecond) | (second & takeSecond)
}

func arenaLaneDistance(profile uint64, melds, pair int) int {
	return int((profile >> uint(10*melds+5*pair)) & 15)
}

var (
	arenaTableOnce   sync.Once
	arenaTableValues []uint64
)

func arenaSuitTable() []uint64 {
	arenaTableOnce.Do(func() { arenaTableValues = buildArenaSuitTable() })
	return arenaTableValues
}

func buildArenaSuitTable() []uint64 {
	values := make([]uint64, arenaSuitStates)
	for index := range values {
		values[index] = arenaLaneValues
	}
	var counts [arenaRankCount]int
	arenaAddTargets(values, &counts, 0, 0, 0, 0)
	for rank := 0; rank < arenaRankCount; rank++ {
		counts[rank] = 2
		arenaAddTargets(values, &counts, 2*arenaPowersOfFive[rank], 0, 0, 1)
		counts[rank] = 0
	}
	for rank := 0; rank < arenaRankCount; rank++ {
		stride := arenaPowersOfFive[rank]
		for block := 0; block < arenaSuitStates; block += 5 * stride {
			for rankCount := 1; rankCount <= 4; rankCount++ {
				current := block + rankCount*stride
				previous := current - stride
				for offset := 0; offset < stride; offset++ {
					values[current+offset] = arenaLaneMinimum(values[current+offset], values[previous+offset])
				}
			}
			for rankCount := 3; rankCount >= 0; rankCount-- {
				current := block + rankCount*stride
				next := current + stride
				for offset := 0; offset < stride; offset++ {
					values[current+offset] = arenaLaneMinimum(values[current+offset], values[next+offset]+arenaLaneOnes)
				}
			}
		}
	}
	return values
}

func arenaAddTargets(values []uint64, counts *[arenaRankCount]int, code, startMeld, melds, pair int) {
	values[code] &^= uint64(15) << uint(10*melds+5*pair)
	if melds == arenaMeldsPerHand {
		return
	}
	for next := startMeld; next < 2*arenaRankCount-2; next++ {
		if next < arenaRankCount {
			if counts[next] > 1 {
				continue
			}
			counts[next] += 3
			arenaAddTargets(values, counts, code+3*arenaPowersOfFive[next], next, melds+1, pair)
			counts[next] -= 3
			continue
		}
		rank := next - arenaRankCount
		if counts[rank] == 4 || counts[rank+1] == 4 || counts[rank+2] == 4 {
			continue
		}
		counts[rank]++
		counts[rank+1]++
		counts[rank+2]++
		meldCode := arenaPowersOfFive[rank] + arenaPowersOfFive[rank+1] + arenaPowersOfFive[rank+2]
		arenaAddTargets(values, counts, code+meldCode, next, melds+1, pair)
		counts[rank]--
		counts[rank+1]--
		counts[rank+2]--
	}
}

func arenaEncode(counts arenaCounts) arenaSuitCodes {
	var codes arenaSuitCodes
	for suit := 0; suit < 3; suit++ {
		for rank := 0; rank < arenaRankCount; rank++ {
			codes[suit] += counts[suit*9+rank] * arenaPowersOfFive[rank]
		}
	}
	return codes
}

func arenaCodeDelta(tile int) int {
	return arenaPowersOfFive[tile%9]
}

func arenaSevenPairsShanten(pairs, singles int) int {
	missingPairs := max(0, 7-pairs)
	return 2*missingPairs - min(singles, missingPairs) - 1
}

func arenaCombinedShanten(codes arenaSuitCodes, openMelds, voidSuit int) int {
	table := arenaSuitTable()
	melds := arenaMeldsPerHand - openMelds
	best := arenaUnreachable
	if voidSuit >= 0 {
		first := table[codes[(voidSuit+1)%3]]
		second := table[codes[(voidSuit+2)%3]]
		for a := 0; a <= melds; a++ {
			b := melds - a
			best = min(best, arenaLaneDistance(first, a, 0)+arenaLaneDistance(second, b, 1))
			best = min(best, arenaLaneDistance(first, a, 1)+arenaLaneDistance(second, b, 0))
		}
		return best - 1
	}
	first := table[codes[0]]
	second := table[codes[1]]
	third := table[codes[2]]
	for a := 0; a <= melds; a++ {
		firstMelds := arenaLaneDistance(first, a, 0)
		firstMeldsAndPair := arenaLaneDistance(first, a, 1)
		for b := 0; b <= melds-a; b++ {
			c := melds - a - b
			remainingMelds := arenaLaneDistance(second, b, 0) + arenaLaneDistance(third, c, 0)
			remainingMeldsAndPair := min(arenaLaneDistance(second, b, 0)+arenaLaneDistance(third, c, 1),
				arenaLaneDistance(second, b, 1)+arenaLaneDistance(third, c, 0))
			best = min(best, min(firstMeldsAndPair+remainingMelds, firstMelds+remainingMeldsAndPair))
		}
	}
	return best - 1
}

func arenaStandardShanten(codes arenaSuitCodes, openMelds, voidSuit int) int {
	return arenaCombinedShanten(codes, openMelds, voidSuit)
}

func arenaPureSuitShanten(counts arenaCounts, suit, openMelds int) int {
	code := 0
	pairs := 0
	singles := 0
	for rank := 0; rank < arenaRankCount; rank++ {
		count := counts[suit*9+rank]
		code += count * arenaPowersOfFive[rank]
		pairs += count / 2
		singles += count % 2
	}
	standard := arenaLaneDistance(arenaSuitTable()[code], arenaMeldsPerHand-openMelds, 1) - 1
	if openMelds == 0 {
		return min(standard, arenaSevenPairsShanten(pairs, singles))
	}
	return standard
}

func arenaWarmup() {
	arenaSuitTable()
}

type handState struct {
	tiles        arenaCounts
	meldTiles    arenaCounts
	codes        arenaSuitCodes
	voidSuit     int
	melds        int
	meldSuitMask int
	pairs        int
	singles      int
	exposed      int
}

func (hand *handState) setVoid(suit int) {
	hand.voidSuit = suit
	hand.pairs = 0
	hand.singles = 0
	for tile := 0; tile < 27; tile++ {
		if tile/9 != suit {
			hand.pairs += hand.tiles[tile] / 2
			hand.singles += hand.tiles[tile] % 2
		}
	}
}

func (hand *handState) change(tile, delta int) {
	if tile/9 != hand.voidSuit {
		next := hand.tiles[tile] + delta
		hand.pairs += next/2 - hand.tiles[tile]/2
		hand.singles += next%2 - hand.tiles[tile]%2
	}
	hand.tiles[tile] += delta
	hand.codes[tile/9] += delta * arenaCodeDelta(tile)
}

func (hand *handState) declare(tile int, kind policyKind) {
	if kind == policyKindAddedKong {
		hand.change(tile, -1)
	} else {
		removed := 4
		switch kind {
		case policyKindPong:
			removed = 2
		case policyKindExposedKong:
			removed = 3
		}
		hand.change(tile, -removed)
		hand.melds++
	}
	if kind == policyKindPong {
		hand.meldTiles[tile] = 3
	} else {
		hand.meldTiles[tile] = 4
	}
	hand.meldSuitMask |= 1 << uint(tile/9)
	if kind != policyKindConcealedKong && kind != policyKindAddedKong {
		hand.exposed++
	}
}

func (hand *handState) distance() int {
	standard := arenaStandardShanten(hand.codes, hand.melds, hand.voidSuit)
	if hand.melds > 0 {
		return standard
	}
	return min(standard, arenaSevenPairsShanten(hand.pairs, hand.singles))
}

func arenaClamp(value, lower, upper float64) float64 {
	if value < lower {
		return lower
	}
	if value > upper {
		return upper
	}
	return value
}

func arenaClampInt(value, lower, upper int) int {
	if value < lower {
		return lower
	}
	if value > upper {
		return upper
	}
	return value
}

func arenaIntOf(condition bool) int {
	if condition {
		return 1
	}
	return 0
}
