package bot

import (
	"context"
	"math/rand"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

type hiddenHands struct {
	pool      []entity.Tile
	remaining [constant.SeatCount]int
	known     [constant.SeatCount][]entity.Tile
	missing   [constant.SeatCount]constant.Suit
}

func (s *safetySampler) sampleInformed(ctx context.Context, rng *rand.Rand, pool []entity.Tile) {
	hidden, ok := unseenHands(s.observation, pool)
	if !ok {
		return
	}
	var weights [constant.SeatCount][tileKindCount]float64
	for seat := range weights {
		for kind := range weights[seat] {
			weights[seat][kind] = s.sampleWeight(seat, kindTile(kind))
		}
	}
	for sample := 0; sample < s.config.Budget.SafetySamples && ctx.Err() == nil; sample++ {
		if hands, ok := hidden.sample(rng, weights); ok {
			s.sets = append(s.sets, hands)
			s.valid = append(s.valid, true)
		}
	}
}

func unseenHands(observation Observation, pool []entity.Tile) (hiddenHands, bool) {
	hidden := hiddenHands{pool: pool}
	known := knownHiddenTiles(observation)
	lastDiscards := latestDiscards(observation)
	required := observation.WallRemaining
	if required < 0 {
		return hidden, false
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		if seat == observation.Seat {
			continue
		}
		size := observation.TileCounts[seat] - len(observation.Revealed[seat])
		if size < 0 || size > constant.HandSize+1 {
			return hidden, false
		}
		required += size
		hidden.remaining[seat] = size
		if opponentClearedDingque(observation, seat, lastDiscards[seat]) {
			hidden.missing[seat] = observation.SeatDingqueSuit[seat]
		}
		for kind, count := range known[seat] {
			for copyIndex := 0; copyIndex < count; copyIndex++ {
				tile := kindTile(kind)
				if hidden.remaining[seat] == 0 || tile.Suit == hidden.missing[seat] || !hidden.reserve(seat, tile) {
					return hidden, false
				}
			}
		}
	}
	return hidden, required == len(pool)
}

func (h *hiddenHands) reserve(seat int, target entity.Tile) bool {
	for index, tile := range h.pool {
		if tile.Equal(target) {
			h.known[seat] = append(h.known[seat], tile)
			h.remaining[seat]--
			h.pool[index] = h.pool[len(h.pool)-1]
			h.pool = h.pool[:len(h.pool)-1]
			return true
		}
	}
	return false
}

func latestDiscards(observation Observation) [constant.SeatCount]entity.Tile {
	var latest [constant.SeatCount]entity.Tile
	for seat, river := range observation.Discards {
		if len(river) > 0 {
			latest[seat] = river[len(river)-1]
		}
	}
	for _, discard := range observation.DiscardHistory {
		if discard.Seat >= 0 && discard.Seat < constant.SeatCount {
			latest[discard.Seat] = discard.Tile
		}
	}
	return latest
}

func opponentClearedDingque(observation Observation, seat int, latest entity.Tile) bool {
	dingque := observation.SeatDingqueSuit[seat]
	if !observation.SeatHasDingque[seat] || !dingque.Valid() {
		return false
	}
	if observation.Won[seat] {
		return true
	}
	// A non-missing discard proves clearance at that discard. A seat that
	// subsequently drew can be holding a new missing-suit tile.
	if observation.Phase == constant.HandPhasePlaying && observation.ActingSeat == seat {
		return false
	}
	if window := observation.CurrentClaimWindow; window != nil && window.RobKong && window.FromSeat == seat {
		return false
	}
	return latest.Valid() && latest.Suit != dingque
}

func knownHiddenTiles(observation Observation) [constant.SeatCount][tileKindCount]int {
	var known [constant.SeatCount][tileKindCount]int
	if recipient := observation.ExchangeDirection.Recipient(observation.Seat); recipient >= 0 && len(observation.OwnSentTiles) > 0 {
		known[recipient] = retainedSentTiles(observation, recipient)
	}
	for _, win := range observation.Wins {
		if win.SelfDraw && win.Seat >= 0 && win.Seat < constant.SeatCount && win.Seat != observation.Seat &&
			len(observation.Revealed[win.Seat]) == 0 && win.Tile.Valid() {
			kind := kindIndex(win.Tile)
			known[win.Seat][kind] = max(1, known[win.Seat][kind])
		}
	}
	if window := observation.CurrentClaimWindow; window != nil && window.RobKong && window.Tile.Valid() &&
		window.FromSeat >= 0 && window.FromSeat < constant.SeatCount && window.FromSeat != observation.Seat {
		kind := kindIndex(window.Tile)
		known[window.FromSeat][kind] = max(1, known[window.FromSeat][kind])
	}
	return known
}

func retainedSentTiles(observation Observation, recipient int) [tileKindCount]int {
	retained := countKinds(observation.OwnSentTiles)
	remove := func(tile entity.Tile) {
		if tile.Valid() {
			kind := kindIndex(tile)
			retained[kind] = max(0, retained[kind]-1)
		}
	}
	if len(observation.DiscardHistory) == 0 {
		for _, tile := range observation.Discards[recipient] {
			remove(tile)
		}
	}
	for _, discard := range observation.DiscardHistory {
		if discard.Seat == recipient {
			remove(discard.Tile)
		}
	}
	for _, meld := range observation.Melds[recipient] {
		firstOwnTile := 0
		if len(meld.Tiles) > 0 && meld.Kind != constant.MeldKindKongConcealed && meld.FromSeat >= 0 && meld.FromSeat != recipient {
			firstOwnTile = 1 // The claimed copy came from another player.
		}
		for _, tile := range meld.Tiles[firstOwnTile:] {
			remove(tile)
		}
	}
	var robbed [tileKindCount]bool
	for _, win := range observation.Wins {
		if win.RobKong && win.FromSeat == recipient && win.Tile.Valid() && !robbed[kindIndex(win.Tile)] {
			remove(win.Tile)
			robbed[kindIndex(win.Tile)] = true // Several winners may claim the same physical tile.
		}
	}
	return retained
}

func (h hiddenHands) sample(rng *rand.Rand, weights [constant.SeatCount][tileKindCount]float64) ([constant.SeatCount][]entity.Tile, bool) {
	var hands [constant.SeatCount][]entity.Tile
	pool := append([]entity.Tile(nil), h.pool...)
	var counts, constrained [constant.SuitCount + 1]int
	for _, tile := range pool {
		counts[tile.Suit]++
	}
	for seat, suit := range h.missing {
		if suit.Valid() {
			constrained[suit] += h.remaining[seat]
		}
	}
	for _, seat := range rng.Perm(constant.SeatCount) {
		hands[seat] = append([]entity.Tile(nil), h.known[seat]...)
		missing := h.missing[seat]
		for count := 0; count < h.remaining[seat]; count++ {
			if missing.Valid() {
				constrained[missing]--
			}
			// When seats excluding a suit need every available tile outside that
			// suit, removing another tile must leave that capacity intact.
			forced := constant.Suit(0)
			for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
				if constrained[suit] > len(pool)-counts[suit] {
					return hands, false
				}
				if constrained[suit] == len(pool)-counts[suit] {
					if forced.Valid() && forced != suit {
						return hands, false
					}
					forced = suit
				}
			}
			pick := sampleHiddenTile(rng, pool, missing, forced, weights[seat])
			if pick < 0 {
				return hands, false
			}
			tile := pool[pick]
			hands[seat] = append(hands[seat], tile)
			counts[tile.Suit]--
			pool[pick] = pool[len(pool)-1]
			pool = pool[:len(pool)-1]
		}
	}
	return hands, true
}

func sampleHiddenTile(rng *rand.Rand, pool []entity.Tile, missing, forced constant.Suit, weights [tileKindCount]float64) int {
	total, pick := 0.0, -1
	for index, tile := range pool {
		if tile.Suit == missing || (forced.Valid() && tile.Suit != forced) {
			continue
		}
		weight := weights[kindIndex(tile)]
		total += weight
		if rng.Float64()*total < weight {
			pick = index
		}
	}
	return pick
}
