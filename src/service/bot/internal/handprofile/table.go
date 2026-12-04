// Package handprofile provides the suit-shape lookup shared by the bot engines.
package handprofile

import "sync"

const (
	rankCount    = 9
	meldsPerHand = 4

	// SuitStates counts the nine-rank states with zero through four copies per rank.
	SuitStates = 1953125
	tableLanes = 50
)

var powersOfFive = [rankCount]int{1, 5, 25, 125, 625, 3125, 15625, 78125, 390625}

const (
	laneOnes   = (uint64(1)<<tableLanes - 1) / 31
	laneGuards = laneOnes * 16
	laneValues = laneOnes * 15
)

func laneMinimum(first, second uint64) uint64 {
	comparison := ((first | laneGuards) - second) & laneGuards
	takeSecond := comparison - (comparison >> 4)
	return (first &^ takeSecond) | (second & takeSecond)
}

var (
	tableOnce   sync.Once
	tableValues []uint64
)

// Table returns the shared read-only lookup table of suited hand shapes.
func Table() []uint64 {
	tableOnce.Do(func() { tableValues = buildTable() })
	return tableValues
}

func buildTable() []uint64 {
	values := make([]uint64, SuitStates)
	for index := range values {
		values[index] = laneValues
	}
	VisitTargets(func(_ *[rankCount]int, code, melds, pair int, _ uint32) {
		values[code] &^= uint64(15) << uint(10*melds+5*pair)
	})
	for rank := 0; rank < rankCount; rank++ {
		stride := powersOfFive[rank]
		for block := 0; block < SuitStates; block += 5 * stride {
			for rankCount := 1; rankCount <= 4; rankCount++ {
				current := block + rankCount*stride
				previous := current - stride
				for offset := 0; offset < stride; offset++ {
					values[current+offset] = laneMinimum(values[current+offset], values[previous+offset])
				}
			}
			for rankCount := 3; rankCount >= 0; rankCount-- {
				current := block + rankCount*stride
				next := current + stride
				for offset := 0; offset < stride; offset++ {
					values[current+offset] = laneMinimum(values[current+offset], values[next+offset]+laneOnes)
				}
			}
		}
	}
	return values
}

type targetVisitor func(counts *[rankCount]int, code, melds, pair int, triplets uint32)

// VisitTargets enumerates tile counts for up to four melds and an optional pair
// within a single suit. The counts are reused after each callback.
func VisitTargets(visit targetVisitor) {
	var counts [rankCount]int
	visitMeldTargets(visit, &counts, 0, 0, 0, 0, 0)
	for rank := range counts {
		counts[rank] = 2
		visitMeldTargets(visit, &counts, 2*powersOfFive[rank], 0, 0, 1, 0)
		counts[rank] = 0
	}
}

func visitMeldTargets(visit targetVisitor, counts *[rankCount]int, code, startMeld, melds, pair int, triplets uint32) {
	visit(counts, code, melds, pair, triplets)
	if melds == meldsPerHand {
		return
	}
	for next := startMeld; next < 2*rankCount-2; next++ {
		if next < rankCount {
			if counts[next] > 1 {
				continue
			}
			counts[next] += 3
			visitMeldTargets(visit, counts, code+3*powersOfFive[next], next, melds+1, pair, triplets|1<<uint(next))
			counts[next] -= 3
			continue
		}
		rank := next - rankCount
		if counts[rank] == 4 || counts[rank+1] == 4 || counts[rank+2] == 4 {
			continue
		}
		counts[rank]++
		counts[rank+1]++
		counts[rank+2]++
		meldCode := powersOfFive[rank] + powersOfFive[rank+1] + powersOfFive[rank+2]
		visitMeldTargets(visit, counts, code+meldCode, next, melds+1, pair, triplets)
		counts[rank]--
		counts[rank+1]--
		counts[rank+2]--
	}
}
