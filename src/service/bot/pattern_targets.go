package bot

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
)

const (
	patternDrawCost = 8
	patternBlocked  = 10000
)

type patternStock [tileKindCount][constant.CopiesPerTile + 1]int

func (e *Engine) patternPotential(observation Observation, tiles []entity.Tile, melds []entity.Meld, assessment handAssessment) float64 {
	maxShanten := e.config.FanPotentialMaxShanten
	groups := meldLimit - len(melds)
	if assessment.Pig || assessment.Ting || assessment.Shanten > maxShanten ||
		observation.WallRemaining <= 0 || groups < 0 || len(tiles) != constant.HandSize-3*len(melds) {
		return 0
	}

	stock := newPatternStock(observation, tiles, melds)
	draws := float64(observation.WallRemaining) / float64(constant.SeatCount-countWonOpponents(observation))
	baseDraws := float64(assessment.Shanten + 1)
	evaluate := func(cost int, fan int) float64 {
		if cost >= patternBlocked {
			return 0
		}
		needed := float64(cost) / patternDrawCost
		time := min(1, draws/(needed+1))
		delay := 1 + 0.45*max(0, needed-2) + 0.85*max(0, needed-baseDraws)
		return float64(fan) * time / delay
	}

	var suited [constant.SuitCount + 1]int
	for _, tile := range tiles {
		suited[tile.Suit]++
	}

	background := heuristicFan(tiles, melds) - 1
	for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
		if suited[suit] == len(tiles) && meldsMatchPatternSuit(melds, suit) {
			// The previous heuristic already credits a flush in hand.
			background -= 2
			break
		}
	}
	rootBonus := 0
	if len(melds) == 0 {
		for _, copies := range countKinds(tiles) {
			if copies == constant.CopiesPerTile {
				rootBonus = 1
				break
			}
		}
	}
	target := evaluate(stock.tripletCost(groups, 0), 1)
	if len(melds) == 0 {
		pairs, root := stock.pairCosts(0)
		target = max(target, evaluate(pairs, 2), evaluate(root, 4-rootBonus))
	}
	for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
		if observation.OwnHasDingque && observation.OwnDingqueSuit == suit ||
			len(tiles)-suited[suit] > assessment.Shanten+1 || !meldsMatchPatternSuit(melds, suit) {
			continue
		}
		target = max(target, evaluate(stock.flushCost(groups, suit), 2), evaluate(stock.tripletCost(groups, suit), 3))
		if len(melds) == 0 {
			pairs, root := stock.pairCosts(suit)
			target = max(target, evaluate(pairs, 4), evaluate(root, 5-rootBonus))
		}
	}
	discount := 1 - float64(assessment.Shanten)/float64(maxShanten+1)
	return float64(max(0, background))*discount + target
}

type patternRouteKind int

const (
	patternRouteNone patternRouteKind = iota
	patternRouteTriplet
	patternRouteSevenPairs
	patternRouteFlush
)

type patternPayoutResult struct {
	value float64
	route patternRouteKind
}

func (e *Engine) patternPayoutPotential(
	observation Observation,
	tiles []entity.Tile,
	melds []entity.Meld,
	assessment handAssessment,
) float64 {
	return e.patternPayoutInfo(observation, tiles, melds, assessment).value
}

func (e *Engine) patternPayoutInfo(
	observation Observation,
	tiles []entity.Tile,
	melds []entity.Meld,
	assessment handAssessment,
) patternPayoutResult {
	var result patternPayoutResult
	config := e.config
	maxShanten := config.PatternPayoutMaxShanten
	if maxShanten <= 0 {
		maxShanten = config.FanPotentialMaxShanten
	}
	groups := meldLimit - len(melds)
	if !config.EnablePatternPayout || !config.EnablePatternTargets || assessment.Pig || assessment.Ting ||
		assessment.Shanten > maxShanten || observation.WallRemaining < config.PatternPayoutMinWall ||
		observation.WallRemaining <= 0 || groups < 0 ||
		len(tiles) != constant.HandSize-3*len(melds) {
		return result
	}
	active := constant.SeatCount - 1 - countWonOpponents(observation)
	if active <= 0 {
		return result
	}
	stock := newPatternStock(observation, tiles, melds)
	draws := float64(observation.WallRemaining) / float64(active+1)
	baseDraws := float64(assessment.Shanten + 1)
	base := max(int64(1), heuristicFan(tiles, melds))
	cap := config.PatternPayoutCap
	rootBonus := 0
	if len(melds) == 0 {
		for _, copies := range countKinds(tiles) {
			if copies == constant.CopiesPerTile {
				rootBonus = 1
				break
			}
		}
	}
	flushSuit := patternFlushSuit(tiles, melds)
	flushHeld := flushSuit.Valid()
	supply := e.suitSupplyFactors(observation)
	evaluate := func(cost int, gain, routeWeight, relation float64) float64 {
		if cost >= patternBlocked || gain <= 0 || routeWeight <= 0 {
			return 0
		}
		if relation <= 0 {
			relation = 1
		}
		if cap > 0 && gain > cap {
			gain = cap
		}
		needed := float64(cost) / patternDrawCost / relation
		time := min(1, draws/(needed+1))
		delay := 1 + 0.45*max(0, needed-2) + 0.85*max(0, needed-baseDraws)
		return gain * routeWeight * time / delay
	}
	update := func(value float64, route patternRouteKind) {
		if value > result.value+1e-9 {
			result.value = value
			result.route = route
		}
	}
	tripletDelta := int64(1)
	pairDelta := int64(2)
	rootDelta := int64(5 - rootBonus)
	if flushHeld {
		rootDelta = int64(4 - rootBonus)
	}
	tripletCost := stock.tripletCost(groups, 0)
	tripletValue := evaluate(tripletCost, patternPayoutGain(base, tripletDelta), config.PatternTripletWeight, 1)
	if len(melds) > 0 && tripletCost < patternBlocked {
		jingou := evaluate(
			tripletCost,
			patternPayoutGain(base+tripletDelta, 1),
			config.PatternJingouWeight*float64(len(melds))/3,
			1,
		)
		tripletValue += jingou
	}
	update(tripletValue, patternRouteTriplet)
	if len(melds) == 0 {
		pairs, root := stock.pairCosts(0)
		update(evaluate(pairs, patternPayoutGain(base, pairDelta), config.PatternSevenPairsWeight, 1), patternRouteSevenPairs)
		update(evaluate(root, patternPayoutGain(base, rootDelta), config.PatternSevenPairsWeight, 1), patternRouteSevenPairs)
	}
	if !flushHeld {
		var suited [constant.SuitCount + 1]int
		for _, tile := range tiles {
			suited[tile.Suit]++
		}
		for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
			if observation.OwnHasDingque && observation.OwnDingqueSuit == suit ||
				len(tiles)-suited[suit] > assessment.Shanten+1 || !meldsMatchPatternSuit(melds, suit) {
				continue
			}
			relation := supply[suit]
			update(evaluate(stock.flushCost(groups, suit), patternPayoutGain(base, 2), config.PatternFlushWeight, relation), patternRouteFlush)
			update(evaluate(stock.tripletCost(groups, suit), patternPayoutGain(base, 3), config.PatternFlushWeight, relation), patternRouteFlush)
			if len(melds) == 0 {
				pairs, root := stock.pairCosts(suit)
				update(evaluate(pairs, patternPayoutGain(base, 4), config.PatternFlushWeight, relation), patternRouteFlush)
				update(evaluate(root, patternPayoutGain(base, int64(6-rootBonus)), config.PatternFlushWeight, relation), patternRouteFlush)
			}
		}
	}
	discount := 1 - float64(assessment.Shanten)/float64(maxShanten+1)
	if discount < 0 {
		discount = 0
	}
	background := float64(max(int64(0), rule.FanMultiplier(base)-1)) * discount
	result.value += background
	return result
}

func patternPayoutGain(base, delta int64) float64 {
	if base < 1 {
		base = 1
	}
	if delta < 0 {
		delta = 0
	}
	return float64(rule.FanMultiplier(base+delta) - rule.FanMultiplier(base))
}

func patternFlushSuit(tiles []entity.Tile, melds []entity.Meld) constant.Suit {
	suit := constant.Suit(0)
	for _, tile := range tiles {
		if !tile.Valid() {
			continue
		}
		if suit == 0 {
			suit = tile.Suit
			continue
		}
		if tile.Suit != suit {
			return 0
		}
	}
	for _, meld := range melds {
		for _, tile := range meld.Tiles {
			if !tile.Valid() {
				continue
			}
			if suit == 0 {
				suit = tile.Suit
				continue
			}
			if tile.Suit != suit {
				return 0
			}
		}
	}
	return suit
}

func meldsMatchPatternSuit(melds []entity.Meld, suit constant.Suit) bool {
	for _, meld := range melds {
		for _, tile := range meld.Tiles {
			if tile.Suit != suit {
				return false
			}
		}
	}
	return true
}

func newPatternStock(observation Observation, tiles []entity.Tile, melds []entity.Meld) patternStock {
	held, melded, unknown := countKinds(tiles), meldCounts(melds), remainingCounts(observation)
	var stock patternStock
	for kind := range stock {
		copies := min(unknown[kind], constant.CopiesPerTile-held[kind]-melded[kind])
		if observation.OwnHasDingque && kindTile(kind).Suit == observation.OwnDingqueSuit {
			copies = 0
		}
		for taken := 1; taken < len(stock[kind]); taken++ {
			deficit := max(0, taken-held[kind])
			if deficit > copies {
				stock[kind][taken] = patternBlocked
			} else {
				stock[kind][taken] = deficit * (patternDrawCost + constant.CopiesPerTile - copies)
			}
		}
	}
	return stock
}

func (stock *patternStock) tripletCost(groups int, suit constant.Suit) int {
	var costs [meldLimit + 1][2]int
	for sets := range costs {
		costs[sets] = [2]int{patternBlocked, patternBlocked}
	}
	costs[0][0] = 0
	for kind, tileCosts := range stock {
		if suit.Valid() && kindTile(kind).Suit != suit {
			continue
		}
		for sets := groups; sets >= 0; sets-- {
			for pair := 1; pair >= 0; pair-- {
				cost := costs[sets][pair]
				if cost >= patternBlocked {
					continue
				}
				if sets < groups {
					costs[sets+1][pair] = min(costs[sets+1][pair], cost+tileCosts[3])
				}
				if pair == 0 {
					costs[sets][1] = min(costs[sets][1], cost+tileCosts[2])
				}
			}
		}
	}
	return costs[groups][1]
}

func (stock *patternStock) pairCosts(suit constant.Suit) (int, int) {
	var costs [sevenPairsNeededPairs + 1][2]int
	for pairs := range costs {
		costs[pairs] = [2]int{patternBlocked, patternBlocked}
	}
	costs[0][0] = 0
	for kind, tileCosts := range stock {
		if suit.Valid() && kindTile(kind).Suit != suit {
			continue
		}
		for pairs := sevenPairsNeededPairs - 1; pairs >= 0; pairs-- {
			for root := range costs[pairs] {
				cost := costs[pairs][root]
				if cost >= patternBlocked {
					continue
				}
				costs[pairs+1][root] = min(costs[pairs+1][root], cost+tileCosts[2])
				if pairs+2 <= sevenPairsNeededPairs {
					costs[pairs+2][1] = min(costs[pairs+2][1], cost+tileCosts[4])
				}
			}
		}
	}
	return min(costs[sevenPairsNeededPairs][0], costs[sevenPairsNeededPairs][1]), costs[sevenPairsNeededPairs][1]
}

// flushCost places the pair, triplets and sequence starts from rank 1 through 9.
// The previous two starts still require a tile at this rank.
func (stock *patternStock) flushCost(groups int, suit constant.Suit) int {
	suitStart := (int(suit) - 1) * 9
	var memo [9][meldLimit + 1][2][meldLimit + 1][meldLimit + 1]uint16
	var walk func(rank, sets, pair, previous, earlier int) int
	walk = func(rank, sets, pair, previous, earlier int) int {
		if rank == 9 {
			if sets == 0 && pair == 0 {
				return 0
			}
			return patternBlocked
		}
		cached := &memo[rank][sets][pair][previous][earlier]
		if *cached != 0 {
			return int(*cached) - 1
		}
		best := patternBlocked
		newStarts := sets
		if rank > 6 {
			newStarts = 0
		}
		for start := 0; start <= newStarts; start++ {
			for triplet := 0; triplet <= min(sets-start, 1); triplet++ {
				for usePair := 0; usePair <= pair; usePair++ {
					used := previous + earlier + start + 3*triplet + 2*usePair
					if used > constant.CopiesPerTile {
						continue
					}
					cost := stock[suitStart+rank][used]
					if cost >= best {
						continue
					}
					rest := walk(rank+1, sets-start-triplet, pair-usePair, start, previous)
					best = min(best, cost+rest)
				}
			}
		}
		*cached = uint16(best + 1)
		return best
	}
	return walk(0, groups, 1, 0, 0)
}
