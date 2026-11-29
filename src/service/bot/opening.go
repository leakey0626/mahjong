package bot

import (
	"math"
	"math/rand"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

const defaultExchangeSamples = 8

func (s *decisionSession) decideExchange() (Decision, error) {
	hand := s.observation.OwnTiles
	mechanical := entity.SmallestSuitExchange(hand)
	if len(mechanical) == 0 {
		return Decision{}, ErrNoDecision
	}
	fallback := [constant.ExchangeTileCount]entity.Tile(mechanical)
	if !s.engine.config.EnableSmartExchange {
		return Decision{Kind: TaskKindExchange, ExchangeTiles: fallback}, nil
	}
	incoming := s.sampleIncomingExchange()
	if len(incoming) == 0 {
		return Decision{Kind: TaskKindExchange, ExchangeTiles: fallback}, nil
	}

	best := fallback
	bestScore := s.exchangeScore(hand, fallback[:], incoming)
	tiles := append([]entity.Tile(nil), hand...)
	entity.SortTiles(tiles)
	for first, left := range tiles {
		if first > 0 && left.Equal(tiles[first-1]) {
			continue
		}
		for second := first + 1; second < len(tiles) && tiles[second].Suit == left.Suit; second++ {
			if second > first+1 && tiles[second].Equal(tiles[second-1]) {
				continue
			}
			for third := second + 1; third < len(tiles) && tiles[third].Suit == left.Suit; third++ {
				if s.expired() {
					return Decision{Kind: TaskKindExchange, ExchangeTiles: best}, nil
				}
				if third > second+1 && tiles[third].Equal(tiles[third-1]) {
					continue
				}
				outgoing := [constant.ExchangeTileCount]entity.Tile{left, tiles[second], tiles[third]}
				score := s.exchangeScore(hand, outgoing[:], incoming)
				if score > bestScore+1e-9 {
					best, bestScore = outgoing, score
				}
			}
		}
	}
	return Decision{Kind: TaskKindExchange, ExchangeTiles: best}, nil
}

func (s *decisionSession) sampleIncomingExchange() [][]entity.Tile {
	observation := s.observation
	pool := physicalUnseen(observation)
	sourceSize := constant.HandSize
	if observation.ExchangeDirection.Recipient(observation.DealerSeat) == observation.Seat {
		sourceSize++
	}
	if len(pool) < sourceSize {
		return nil
	}

	limit := s.engine.config.Budget.ExchangeSamples
	if limit == 0 {
		limit = defaultExchangeSamples
	}
	rng := rand.New(rand.NewSource(decisionSeed(observation, "exchange")))
	samples := make([][]entity.Tile, 0, min(limit, defaultExchangeSamples))
	for range limit {
		if s.expired() {
			break
		}
		for index := 0; index < sourceSize; index++ {
			pick := index + rng.Intn(len(pool)-index)
			pool[index], pool[pick] = pool[pick], pool[index]
		}
		source := append([]entity.Tile(nil), pool[:sourceSize]...)
		entity.SortTiles(source)
		if incoming := entity.SmallestSuitExchange(source); len(incoming) > 0 {
			samples = append(samples, incoming)
		}
	}
	return samples
}

func (s *decisionSession) exchangeScore(hand, outgoing []entity.Tile, incoming [][]entity.Tile) float64 {
	remaining := hand
	for _, tile := range outgoing {
		remaining, _ = removeOneTile(remaining, tile)
	}
	post := make([]entity.Tile, len(hand))
	copy(post, remaining)
	total := 0.0
	for _, received := range incoming {
		copy(post[len(remaining):], received)
		_, score := s.bestOpeningSuit(post, false)
		total += score
	}
	// A sequence or triplet is a stronger gift to the receiving seat than isolated tiles.
	giftStrength := 8 - standardShanten(countKinds(outgoing), 0)
	return total/float64(len(incoming)) - 0.15*float64(giftStrength)
}

func (s *decisionSession) bestOpeningSuit(tiles []entity.Tile, withUkeire bool) (constant.Suit, float64) {
	counts := [constant.SuitCount + 1]int{}
	for _, tile := range tiles {
		if tile.Valid() {
			counts[tile.Suit]++
		}
	}
	left := [tileKindCount]int{}
	if withUkeire {
		left = remainingCounts(s.observation)
	}
	bestSuit, bestScore := constant.SuitWan, math.Inf(-1)
	for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
		kept := make([]entity.Tile, 0, len(tiles))
		largest := 0
		for _, tile := range tiles {
			if tile.Valid() && tile.Suit != suit {
				kept = append(kept, tile)
				largest = max(largest, counts[tile.Suit])
			}
		}
		distance := s.engine.shanten(kept, 0)
		score := -6*float64(distance) - 3*float64(counts[suit])
		if len(kept) > 0 {
			score += 2 * float64(largest) / float64(len(kept))
		}
		if withUkeire && distance >= 0 {
			score += 0.08 * float64(s.openingUkeire(kept, suit, distance, left))
		}
		if score > bestScore {
			bestSuit, bestScore = suit, score
		}
	}
	return bestSuit, bestScore
}

func (s *decisionSession) openingUkeire(kept []entity.Tile, suit constant.Suit, distance int, left [tileKindCount]int) int {
	if len(kept) == constant.HandSize+1 {
		// The dealer can discard immediately when there is no missing-suit tile.
		best := 0
		for _, tile := range uniqueTiles(kept) {
			remaining, _ := removeOneTile(kept, tile)
			if s.engine.shanten(remaining, 0) == distance {
				best = max(best, s.openingUkeire(remaining, suit, distance, left))
			}
		}
		return best
	}
	drawn := make([]entity.Tile, len(kept)+1)
	copy(drawn, kept)
	total := 0
	for kind, copies := range left {
		tile := kindTile(kind)
		if copies == 0 || tile.Suit == suit {
			continue
		}
		drawn[len(kept)] = tile
		if s.engine.shanten(drawn, 0) < distance {
			total += copies
		}
	}
	return total
}
