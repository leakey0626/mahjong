package discardroutepreservation

func (p *policy) opponentExchange() [3]int {
	var other arenaCounts
	for index := 0; index < 13; index++ {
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

func (p *policy) initializeExchangeDeck() {
	for tile := 0; tile < 27; tile++ {
		p.randomState = p.randomState*1664525 + 1013904223 + uint32(p.hand.tiles[tile])
		for copy := p.hand.tiles[tile]; copy < 4; copy++ {
			p.deck[p.deckSize] = tile
			p.deckSize++
		}
	}
	p.randomState |= 1
}

func exchangeActionKey(action policyAction) int {
	return (action.a*27+action.b)*27 + action.c
}

func (p *policy) exchangeGiftCost(action policyAction) float64 {
	a, b, c := action.a, action.b, action.c
	gift := 0.0
	if a == c {
		gift = 0.22
	} else if a == b || b == c {
		gift = 0.08
	} else if c-a == 2 {
		gift = 0.12
	}
	return p.weights[weightExchangeGift] * gift
}

func (p *policy) exchangeSampleValue(keep handState, sample [3]int) float64 {
	next := keep
	for _, tile := range sample {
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
	for suit := 0; suit < 3; suit++ {
		next.setVoid(suit)
		var stockArg *arenaCounts
		if scoreOpeningRoutes {
			stockArg = &openingStock
		}
		quality := p.opening(&next, stockArg)
		if quality > afterExchange {
			afterExchange = quality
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
	return afterExchange + p.weights[weightExchangeRoute]*routes + p.weights[weightTripletOpen]*triplets
}

func (p *policy) exchange(actions []policyAction) int {
	p.initializeExchangeDeck()
	var samples [48][3]int
	for index := range samples {
		samples[index] = p.opponentExchange()
	}

	var seen [27 * 27 * 27]bool
	best := 0
	score := policyWorst
	for index := 0; index < len(actions); index++ {
		action := actions[index]
		key := exchangeActionKey(action)
		if seen[key] {
			continue
		}
		seen[key] = true
		keep := p.hand
		keep.change(action.a, -1)
		keep.change(action.b, -1)
		keep.change(action.c, -1)
		sum := 0.0
		for _, sample := range samples {
			sum += p.exchangeSampleValue(keep, sample)
		}
		value := sum/float64(len(samples)) - p.exchangeGiftCost(action)
		if value > score {
			best = index
			score = value
		}
	}
	return best
}
