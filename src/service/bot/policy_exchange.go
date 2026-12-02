package bot

import (
	"math"
	"sort"
)

func (p *policy) opponentExchange(sender *arenaCounts) [3]int {
	var incoming [13]int
	for index := 0; index < 13; index++ {
		choice := index + int(p.random()%uint32(p.deckSize-index))
		p.deck[index], p.deck[choice] = p.deck[choice], p.deck[index]
		incoming[index] = p.deck[index]
	}
	sort.Ints(incoming[:])
	var other arenaCounts
	for _, tile := range incoming {
		other[tile]++
	}
	if sender != nil {
		*sender = other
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

func (p *policy) exchangeRoutes(hand *handState) float64 {
	distance := hand.distance()
	dragon := arenaUnreachable
	var groups [4]int
	twoSided := 0
	for tile := 0; tile < 27; tile++ {
		if tile/9 == hand.voidSuit {
			continue
		}
		count := hand.tiles[tile]
		groups[min(3, count)]++
		if count >= 2 {
			missingPairs := max(0, 5-(hand.pairs-count/2))
			singles := hand.singles - count%2
			dragonShanten := 4 - count + 2*missingPairs - min(singles, missingPairs) - 1
			dragon = min(dragon, dragonShanten)
		}
		rank := tile % 9
		if count > 0 && rank >= 1 && rank <= 6 && hand.tiles[tile+1] > 0 {
			twoSided++
		}
	}
	triplets := arenaUnreachable
	for pair := 0; pair <= 3; pair++ {
		if groups[pair] == 0 {
			continue
		}
		melds := 4
		used := min(2, pair)
		for shape := 3; shape >= 1; shape-- {
			remainingGroups := groups[shape]
			if shape == pair {
				remainingGroups--
			}
			count := min(melds, remainingGroups)
			used += shape * count
			melds -= count
		}
		triplets = min(triplets, 13-used)
	}
	near := func(target int) float64 {
		value := [4]float64{1.0, 0.60, 0.30, 0.10}
		gap := max(0, target-distance)
		if gap < 4 {
			return value[gap]
		}
		return 0
	}
	route := max(0.75*near(arenaSevenPairsShanten(hand.pairs, hand.singles)), 1.24*near(dragon), 0.48*near(triplets))
	return route + 0.30*p.purity(hand, distance) + 0.035*float64(twoSided)
}

func (p *policy) makeReceiver(sample *policyExchangeSample) {
	var counts arenaCounts
	var sends [3]int
	if p.position.exchangeOffset == 2 {
		counts = sample.sourceHand
		sends = sample.received
	} else {
		var pool [108]int
		count := 0
		for tile := 0; tile < 27; tile++ {
			copies := 4 - p.hand.tiles[tile] - sample.sourceHand[tile]
			for copy := 0; copy < copies; copy++ {
				pool[count] = tile
				count++
			}
		}
		for index := 0; index < 13; index++ {
			picked := index + int(p.random()%uint32(count-index))
			pool[index], pool[picked] = pool[picked], pool[index]
			counts[pool[index]]++
		}
		sends = p.pickExchange(counts)
	}
	for _, tile := range sends {
		counts[tile]--
	}
	sample.receiverKeep.tiles = counts
	sample.receiverKeep.codes = arenaEncode(counts)
	sample.receiverKeep.setVoid(-1)
}

func (p *policy) receiverValue(hand handState, action policyAction) float64 {
	hand.change(action.a, 1)
	hand.change(action.b, 1)
	hand.change(action.c, 1)
	best := policyWorst
	for suit := 0; suit < 3; suit++ {
		hand.setVoid(suit)
		best = max(best, p.opening(&hand, nil)+0.42*p.exchangeRoutes(&hand))
	}
	return best
}

func (p *policy) makeFuture(sample *policyExchangeSample) {
	var pool [108]int
	count := 0
	for tile := 0; tile < 27; tile++ {
		copies := 4 - p.hand.tiles[tile] - sample.sourceHand[tile]
		sample.futureStock[tile] = copies
		for copy := 0; copy < copies; copy++ {
			pool[count] = tile
			count++
		}
	}
	for index := 0; index < len(sample.future); index++ {
		picked := index + int(p.random()%uint32(count-index))
		pool[index], pool[picked] = pool[picked], pool[index]
		sample.future[index] = pool[index]
	}
}

func (p *policy) openingCopies(hand *handState, stock *arenaCounts, meanPayout *float64) int {
	distance := hand.distance()
	outs := 0
	points := 0.0
	for tile := 0; tile < 27; tile++ {
		if tile/9 == hand.voidSuit || stock[tile] <= 0 || hand.tiles[tile] >= 4 {
			continue
		}
		hand.change(tile, 1)
		if hand.distance() < distance {
			outs += stock[tile]
			if meanPayout != nil && distance == 0 {
				fan := arenaBaseFan(hand.tiles, hand.meldTiles, 0, 0)
				points += float64(stock[tile]) * arenaEstimatedMultiplier(fan)
			}
		}
		hand.change(tile, -1)
	}
	if meanPayout != nil {
		if outs == 0 {
			*meanPayout = 0
		} else {
			*meanPayout = points / float64(outs)
		}
	}
	return outs
}

func (p *policy) rolloutDiscard(hand *handState, stock *arenaCounts) {
	selected := -1
	best := policyWorst
	forced := -1
	if p.voidTiles(hand) > 0 {
		forced = hand.voidSuit
	}
	if forced >= 0 {
		for rank := 0; rank < 9; rank++ {
			if hand.tiles[9*forced+rank] > 0 {
				hand.change(9*forced+rank, -1)
				return
			}
		}
	}
	minimum := hand.distance()
	for tile := 0; tile < 27; tile++ {
		if hand.tiles[tile] == 0 {
			continue
		}
		hand.change(tile, -1)
		distance := hand.distance()
		if distance <= minimum+arenaIntOf(minimum >= 1) {
			payout := 0.0
			copies := p.openingCopies(hand, stock, &payout)
			width := 0.15
			if distance == 0 {
				width = 0.56
			}
			route := 0.40 * p.exchangeRoutes(hand)
			if distance == 0 {
				route = 0.68 * math.Log1p(payout)
			}
			value := -1.32*float64(distance) + 0.52*math.Log1p(float64(copies)*width) + route
			if value > best {
				best = value
				selected = tile
			}
		}
		hand.change(tile, 1)
	}
	if selected >= 0 {
		hand.change(selected, -1)
	}
}

func (p *policy) exchangePlayout(hand handState, sample *policyExchangeSample) float64 {
	for _, tile := range sample.received {
		hand.change(tile, 1)
	}
	var apparent arenaCounts
	tileCount := 0
	for tile := 0; tile < 27; tile++ {
		apparent[tile] = 4 - hand.tiles[tile]
		tileCount += hand.tiles[tile]
	}
	voidSuit := 0
	best := policyWorst
	for suit := 0; suit < 3; suit++ {
		hand.setVoid(suit)
		value := p.opening(&hand, &apparent) + 0.09*math.Log1p(float64(p.openingCopies(&hand, &apparent, nil)))
		if value > best {
			best = value
			voidSuit = suit
		}
	}
	hand.setVoid(voidSuit)
	stock := sample.futureStock
	if tileCount == 14 {
		if hand.distance() < 0 && p.voidTiles(&hand) == 0 {
			return 6 * arenaEstimatedMultiplier(arenaBaseFan(hand.tiles, hand.meldTiles, 0, 0))
		}
		p.rolloutDiscard(&hand, &stock)
	}
	turns := len(sample.future) / 2
	for turn := 0; turn < turns; turn++ {
		offer := sample.future[2*turn]
		stock[offer]--
		if offer/9 != voidSuit && hand.distance() == 0 && p.voidTiles(&hand) == 0 {
			hand.change(offer, 1)
			payout := 0.0
			if hand.distance() < 0 {
				payout = arenaEstimatedMultiplier(arenaBaseFan(hand.tiles, hand.meldTiles, 0, 0))
			}
			hand.change(offer, -1)
			if payout >= 4 || (payout > 0 && turn >= 5) {
				return payout*math.Exp(-0.027*float64(turn)) - 0.22*float64(turn)
			}
		}

		draw := sample.future[2*turn+1]
		stock[draw]--
		hand.change(draw, 1)
		if hand.distance() < 0 && p.voidTiles(&hand) == 0 {
			fan := arenaBaseFan(hand.tiles, hand.meldTiles, 0, 0)
			return math.Max(1.0, 3-0.16*float64(turn))*2*arenaEstimatedMultiplier(fan)*
				math.Exp(-0.027*float64(turn)) - 0.22*float64(turn)
		}
		p.rolloutDiscard(&hand, &stock)
	}
	settlement := 0.0
	if hand.distance() == 0 {
		settlement = 0.28 * p.settlementPayout(&hand)
	}
	return settlement - 2.42
}

func (p *policy) exchangeKeep(action policyAction) handState {
	keep := p.hand
	keep.change(action.a, -1)
	keep.change(action.b, -1)
	keep.change(action.c, -1)
	return keep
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
	var samples [48]policyExchangeSample
	rollout := p.weights[weightExchangeRollout] > 0
	forecastReceiver := p.weights[weightExchangeReceiver] > 0 && p.position.exchangeOffset > 0
	for index := range samples {
		var sender *arenaCounts
		if rollout || forecastReceiver {
			sender = &samples[index].sourceHand
		}
		samples[index].received = p.opponentExchange(sender)
	}
	if forecastReceiver {
		for index := range samples {
			p.makeReceiver(&samples[index])
		}
	}
	if rollout {
		for index := range samples {
			p.makeFuture(&samples[index])
		}
	}

	type rankedExchange struct {
		value float64
		index int
	}
	var seen [27 * 27 * 27]bool
	var ranked []rankedExchange
	best := 0
	score := policyWorst
	for index := 0; index < len(actions); index++ {
		action := actions[index]
		a, b, c := action.a, action.b, action.c
		key := (a*27+b)*27 + c
		if seen[key] {
			continue
		}
		seen[key] = true
		keep := p.exchangeKeep(action)
		var keptPairs [3]float64
		if p.weights[weightExchangePairs] > 0 {
			flexibility := [5]float64{0, 0, 1.0, 0.65, 1.15}
			for tile := 0; tile < 27; tile++ {
				keptPairs[tile/9] += flexibility[keep.tiles[tile]]
			}
		}
		sum := 0.0
		for sampleIndex := range samples {
			sample := &samples[sampleIndex]
			next := keep
			for _, tile := range sample.received {
				next.change(tile, 1)
			}
			var openingStock arenaCounts
			scoreOpeningRoutes := p.weights[weightOpeningRoutes] > 0
			if scoreOpeningRoutes {
				for tile := 0; tile < 27; tile++ {
					openingStock[tile] = 4 - next.tiles[tile]
				}
			}
			afterExchange := policyWorst
			routes := 0.0
			triplets := 0.0
			pairValue := 0.0
			for suit := 0; suit < 3; suit++ {
				next.setVoid(suit)
				var stockArg *arenaCounts
				if scoreOpeningRoutes {
					stockArg = &openingStock
				}
				quality := p.opening(&next, stockArg)
				if quality > afterExchange {
					afterExchange = quality
					pairValue = keptPairs[(suit+1)%3] + keptPairs[(suit+2)%3]
					if p.weights[weightExchangeRoute] != 0 {
						routes = p.exchangeRoutes(&next)
					}
					if p.weights[weightTripletOpen] > 0 {
						distance := next.distance()
						if distance > 0 && distance <= 4 {
							var stock arenaCounts
							for tile := 0; tile < 27; tile++ {
								stock[tile] = 4 - next.tiles[tile]
							}
							route := arenaLiveTripletRoutes(next.tiles, stock, 0, suit, 0)
							triplets = arenaTripletsPotentialRoutes(route, stock, distance, p.position.wall, 3)
						} else {
							triplets = 0
						}
					}
				}
			}
			reward := afterExchange + p.weights[weightExchangeRoute]*routes + p.weights[weightTripletOpen]*triplets +
				p.weights[weightExchangePairs]*pairValue
			if forecastReceiver {
				sum += reward - p.weights[weightExchangeReceiver]*p.receiverValue(sample.receiverKeep, action)
			} else {
				sum += reward
			}
		}
		gift := 0.0
		if a == c {
			gift = 0.22
		} else if a == b || b == c {
			gift = 0.08
		} else if c-a == 2 {
			gift = 0.12
		}
		value := sum/float64(len(samples)) - p.weights[weightExchangeGift]*gift
		if rollout {
			ranked = append(ranked, rankedExchange{value: value, index: index})
		}
		if value > score {
			best = index
			score = value
		}
	}
	if rollout && len(ranked) > 1 {
		limit := min(5, len(ranked))
		sort.Slice(ranked, func(left, right int) bool {
			if ranked[left].value == ranked[right].value {
				return ranked[left].index < ranked[right].index
			}
			return ranked[left].value > ranked[right].value
		})
		const trials = 36
		var reference [trials]float64
		base := p.exchangeKeep(actions[best])
		for sample := 0; sample < trials; sample++ {
			reference[sample] = p.exchangePlayout(base, &samples[sample])
		}
		bestChange := 0.0
		for rank := 1; rank < limit; rank++ {
			shape := ranked[rank].value
			alternative := ranked[rank].index
			cost := ranked[0].value - shape
			if cost > 1.25 {
				break
			}
			keep := p.exchangeKeep(actions[alternative])
			delta := 0.0
			squares := 0.0
			for sample := 0; sample < trials; sample++ {
				swing := p.exchangePlayout(keep, &samples[sample]) - reference[sample]
				delta += swing
				squares += swing * swing
			}
			mean := delta / float64(trials)
			spread := max(0.0, squares/float64(trials)-mean*mean)
			errorValue := math.Sqrt(spread / float64(trials-1))
			improvement := p.weights[weightExchangeRollout]*(mean-0.32*errorValue) - cost - 0.12
			if improvement > bestChange {
				bestChange = improvement
				best = alternative
			}
		}
	}
	return best
}
