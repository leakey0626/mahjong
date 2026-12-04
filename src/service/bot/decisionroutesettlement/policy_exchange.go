package decisionroutesettlement

import (
	"math"
	"math/bits"

	"mahjong/src/constant"
)

func (p *policy) opponentExchange(handSize int) [3]int {
	var other arenaCounts
	for index := 0; index < handSize; index++ {
		choice := index + int(p.random()%uint32(p.deckSize-index))
		p.deck[index], p.deck[choice] = p.deck[choice], p.deck[index]
		other[p.deck[index]]++
	}
	return p.pickExchange(other)
}

func (p *policy) pickExchange(other arenaCounts) [3]int {
	var sizes [3]int
	for tile := 0; tile < 27; tile++ {
		sizes[tile/9] += other[tile]
	}
	bestSuit := 0
	score := policyWorst
	for suit := 0; suit < 3; suit++ {
		if sizes[suit] < 3 {
			continue
		}
		cohesion := 0.0
		for rank := 0; rank < 9; rank++ {
			tile := suit*9 + rank
			if other[tile] > 1 {
				cohesion += 0.43
			}
			if rank < 8 && other[tile] != 0 && other[tile+1] != 0 {
				cohesion += 0.19
			}
		}
		value := -0.68*float64(sizes[suit]) - cohesion + float64(p.random()%1000)*0.00155
		if value > score {
			bestSuit = suit
			score = value
		}
	}
	var result [3]int
	for index := 0; index < 3; index++ {
		best := 9 * bestSuit
		value := policyWorst
		for rank := 0; rank < 9; rank++ {
			tile := 9*bestSuit + rank
			if other[tile] == 0 {
				continue
			}
			neighbors := 0.0
			if rank > 0 && other[tile-1] != 0 {
				neighbors += 0.40
			}
			if rank < 8 && other[tile+1] != 0 {
				neighbors += 0.40
			}
			if rank > 1 && other[tile-2] != 0 {
				neighbors += 0.22
			}
			if rank < 7 && other[tile+2] != 0 {
				neighbors += 0.22
			}
			rankValue := -0.62*float64(arenaIntOf(other[tile] > 1)) - neighbors + float64(p.random()%1000)*0.0013
			if rankValue > value {
				best = tile
				value = rankValue
			}
		}
		result[index] = best
		other[best]--
	}
	return result
}

func (p *policy) exchange(actions []policyAction) int {
	for tile := 0; tile < 27; tile++ {
		p.randomState = p.randomState*1664525 + 1013904223 + uint32(p.hand.tiles[tile])
		for copy := p.hand.tiles[tile]; copy < 4; copy++ {
			p.deck[p.deckSize] = tile
			p.deckSize++
		}
	}
	p.randomState |= 1
	return p.exchangeWithRoutes(actions)
}

func (p *policy) exchangeGift(action policyAction) float64 {
	var gift float64
	switch {
	case action.a == action.c:
		gift = 0.22
	case action.a == action.b || action.b == action.c:
		gift = 0.08
	case action.c-action.a == 2:
		gift = 0.12
	}
	return p.weights[weightExchangeGift] * gift
}

func (p *policy) exchangeWithRoutes(actions []policyAction) int {
	handSize := constant.HandSize
	if offset := p.position.exchangeOffset; offset > 0 {
		sender := (p.position.seat + constant.SeatCount - offset) % constant.SeatCount
		if p.position.players[sender].concealedCount == constant.HandSize+1 {
			handSize++
		}
	}
	// Use common hypothetical incoming tiles so their sampling error is
	// shared by the outgoing combinations. No opposing hand is observed.
	var samples [48][3]int
	for i := range samples {
		samples[i] = p.opponentExchange(handSize)
	}
	dingque := [...]policyAction{{a: 0}, {a: 1}, {a: 2}}
	profiles := make(openingSuitProfiles)
	best, bestValue := 0, policyWorst
	for i, action := range actions {
		keep := p.hand
		var sent arenaCounts
		for _, tile := range [...]int{action.a, action.b, action.c} {
			keep.change(tile, -1)
			sent[tile]++
		}
		var sum float64
		scores := make(map[arenaSuitCodes]float64, len(samples))
		for _, sample := range samples {
			if ctx := p.shapeSearch.ctx; ctx != nil && ctx.Err() != nil {
				return best
			}
			next := keep
			for _, tile := range sample {
				next.change(tile, 1)
			}
			score, seen := scores[next.codes]
			if !seen {
				_, score = p.bestOpeningDingque(next, &sent, dingque[:], profiles)
				scores[next.codes] = score
			}
			sum += score
		}
		value := sum/float64(len(samples)) - p.exchangeGift(action)
		if value > bestValue {
			best, bestValue = i, value
		}
	}
	return best
}

func (p *policy) chooseDingqueRoute(actions []policyAction) int {
	choice, _ := p.bestOpeningDingque(p.hand, &p.threat.exchangeRetained, actions, make(openingSuitProfiles))
	return choice
}

func (p *policy) bestOpeningDingque(hand handState, sent *arenaCounts, actions []policyAction, profiles openingSuitProfiles) (int, float64) {
	var stock, drawStock arenaCounts
	var total int
	for tile := range stock {
		stock[tile] = max(0, constant.CopiesPerTile-hand.tiles[tile]-p.position.publicTiles[tile])
		// Another player holds the sent copies. They can still be released,
		// but they are unavailable to the wall draw.
		drawStock[tile] = max(0, stock[tile]-sent[tile])
		total += drawStock[tile]
	}
	circuits := float64(max(0, p.position.wall)) / float64(p.active+1)
	best, bestValue := 0, policyWorst
	for i, action := range actions {
		hand.setVoid(action.a)
		bonus, copies := p.openingShapeBonus(&hand, &stock, &drawStock, total, circuits, profiles)
		value := p.opening(&hand, nil) + 0.09*math.Log1p(copies) + bonus
		if value > bestValue {
			best, bestValue = i, value
		}
	}
	return best, bestValue
}

// Within one opening decision, public tiles and melds are fixed. A suit's
// structural routes can therefore be shared across outgoing and incoming hands
// that give us the same counts in that suit.
type openingSuitProfiles map[[2]int]liveSuitProfile

func (profiles openingSuitProfiles) standardRoutes(hand *handState, stock *arenaCounts) (liveShapeRoute, [3]liveShapeRoute) {
	var flush [3]liveShapeRoute
	unreachable := liveShapeRoute{draws: arenaUnreachable}
	for suit := range flush {
		flush[suit] = unreachable
	}
	needed, allowed := concreteRouteMelds(hand, -1)
	if !allowed {
		return unreachable, flush
	}
	var active [2]liveSuitProfile
	for index := range active {
		suit := (hand.voidSuit + index + 1) % 3
		key := [2]int{suit, hand.codes[suit]}
		profile, cached := profiles[key]
		if !cached {
			targets := liveStandardTargets()
			profile = arenaLiveSuitProfile(hand, stock, suit, needed, &targets)
			profiles[key] = profile
		}
		active[index] = profile
		if hand.melds == 0 || hand.meldSuitMask == 1<<uint(suit) {
			flush[suit] = profile[needed][1]
		}
	}
	standard := unreachable
	for firstMelds := 0; firstMelds <= needed; firstMelds++ {
		for pair := 0; pair <= 1; pair++ {
			first := active[0][firstMelds][pair]
			second := active[1][needed-firstMelds][1-pair]
			if first.draws+second.draws >= arenaUnreachable {
				continue
			}
			mergeLiveShapeRoute(&standard, liveShapeRoute{
				draws:          first.draws + second.draws,
				improvingTiles: first.improvingTiles | second.improvingTiles,
				pongTiles:      first.pongTiles | second.pongTiles,
			})
		}
	}
	return standard, flush
}

func (p *policy) openingShapeBonus(hand *handState, stock, drawStock *arenaCounts, total int, circuits float64, profiles openingSuitProfiles) (float64, float64) {
	standard, flush := profiles.standardRoutes(hand, stock)
	triplets := arenaLiveTripletRoutes(hand.tiles, *stock, hand.melds, hand.voidSuit, hand.meldSuitMask)
	seven, dragon, pureSeven, pureDragon := arenaLiveShapePairRoutes(hand, stock)

	var search allShapeSearch
	var missingDraws int
	for tile, copies := range drawStock {
		search.draw[tile] = float64(copies) / float64(max(1, total))
		if tile/arenaRankCount == hand.voidSuit {
			missingDraws += copies
		}
	}
	// A non-void draw can improve the hand while it clears its void suit.
	// Hu needs a cleared hand. Discount pongs during clearance because we
	// will still owe the compulsory void discard after a legal pong.
	nonVoidDrawRate := math.Max(0.25, 1-float64(missingDraws)/float64(max(1, total)))
	clearTurns := float64(p.voidTiles(hand)) / nonVoidDrawRate
	claimFraction := arenaClamp(1-clearTurns/math.Max(1, circuits), 0, 1)
	for tile, copies := range stock {
		// Opponents' void suits are still unknown. Use a conservative release
		// prior and allow only the routes' legal pong opportunities.
		release := 0.25 * claimFraction * float64(copies) / float64(max(1, total))
		search.pong[tile], search.ron[tile] = release, release
	}
	value := func(route liveShapeRoute, fan int) float64 {
		if route.draws == 0 {
			return math.Log1p(claimFraction * arenaEstimatedMultiplier(fan))
		}
		return search.routeValue(route, fan, circuits, true)
	}
	var values [shapeCount]float64
	values[shapeStandard] = value(standard, 1)
	values[shapeTriplets] = value(liveShapeRoute(triplets.all), 2)
	values[shapePureTriplets] = value(liveShapeRoute(triplets.pure), 4)
	values[shapeSevenPairs] = value(seven, 3)
	values[shapeDragonPairs] = value(dragon, 4)
	for suit := range flush {
		values[shapeFlush] = max(values[shapeFlush], value(flush[suit], 3))
		values[shapePureSevenPairs] = max(values[shapePureSevenPairs], value(pureSeven[suit], 5))
		values[shapePureDragonPairs] = max(values[shapePureDragonPairs], value(pureDragon[suit], 6))
	}

	ordinary := standard
	mergeLiveShapeRoute(&ordinary, seven)
	mergeLiveShapeRoute(&ordinary, dragon)
	var copies int
	for mask := ordinary.improvingTiles; mask != 0; mask &= mask - 1 {
		copies += drawStock[bits.TrailingZeros32(mask)]
	}
	return shapeRankingBonus(values, hand.distance(), false), float64(copies)
}
