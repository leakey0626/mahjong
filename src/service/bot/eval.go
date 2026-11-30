package bot

import (
	"math"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
)

const (
	tileKindCount         = 27
	meldLimit             = 4
	kongExposedPayment    = 2
	kongAddedPayment      = 1
	kongConcealedPayment  = 2
	flowerPigPayment      = 16
	sevenPairsTileCount   = 14
	sevenPairsNeededPairs = 7
)

type handAssessment struct {
	Shanten      int
	Waits        []entity.Tile
	Ukeire       int
	SupplyUkeire float64
	Ting         bool
	Pig          bool
}

func kindIndex(tile entity.Tile) int {
	return (int(tile.Suit)-1)*9 + int(tile.Rank) - 1
}

func kindTile(kind int) entity.Tile {
	return entity.Tile{
		Suit: constant.Suit(kind/9 + 1),
		Rank: constant.Rank(kind%9 + 1),
	}
}

func countKinds(tiles []entity.Tile) [tileKindCount]int {
	var counts [tileKindCount]int
	for _, tile := range tiles {
		if !tile.Valid() {
			continue
		}
		counts[kindIndex(tile)]++
	}
	return counts
}

func meldCounts(melds []entity.Meld) [tileKindCount]int {
	var counts [tileKindCount]int
	for _, meld := range melds {
		for _, tile := range meld.Tiles {
			if tile.Valid() {
				counts[kindIndex(tile)]++
			}
		}
	}
	return counts
}

func visibleCounts(observation Observation) [tileKindCount]int {
	var counts [tileKindCount]int
	add := func(tiles []entity.Tile) {
		for _, tile := range tiles {
			if tile.Valid() {
				counts[kindIndex(tile)]++
			}
		}
	}
	add(observation.OwnTiles)
	for seat := 0; seat < constant.SeatCount; seat++ {
		for _, meld := range observation.Melds[seat] {
			add(meld.Tiles)
		}
		add(observation.Discards[seat])
		add(observation.Revealed[seat])
	}
	add(observation.WinTiles)
	return counts
}

func remainingCounts(observation Observation) [tileKindCount]int {
	visible := visibleCounts(observation)
	var remaining [tileKindCount]int
	for kind := 0; kind < tileKindCount; kind++ {
		remaining[kind] = constant.CopiesPerTile - visible[kind]
		if remaining[kind] < 0 {
			remaining[kind] = 0
		}
	}
	return remaining
}

func (e *Engine) assessLight(observation Observation, tiles []entity.Tile, melds []entity.Meld) handAssessment {
	assessment := handAssessment{
		Shanten: e.shanten(tiles, len(melds)),
		Pig:     observation.OwnHasDingque && hasDingqueTiles(observation.OwnDingqueSuit, tiles, melds),
	}
	assessment.Waits = waitsFor(observation, tiles, melds)
	assessment.Ting = len(assessment.Waits) > 0
	return assessment
}

func (e *Engine) assess13(observation Observation, tiles []entity.Tile, melds []entity.Meld) handAssessment {
	assessment := e.assessLight(observation, tiles, melds)
	e.assignUkeire(observation, tiles, melds, &assessment)
	return assessment
}

func (e *Engine) assignUkeire(observation Observation, tiles []entity.Tile, melds []entity.Meld, assessment *handAssessment) {
	if assessment == nil {
		return
	}
	total, bySuit := e.ukeireBreakdownOf(tiles, melds, *assessment, observation)
	assessment.Ukeire = total
	assessment.SupplyUkeire = 0
	if assessment.Ting || total == 0 {
		return
	}
	factors := e.suitSupplyFactors(observation)
	var supply float64
	for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
		if relation := factors[suit]; relation > 1 {
			supply += float64(bySuit[suit]) * (relation - 1)
		}
	}
	assessment.SupplyUkeire = supply
}

func shantenOf(tiles []entity.Tile, meldCount int) int {
	return shantenWithSevenPairs(countKinds(tiles), meldCount, false)
}

func (e *Engine) shanten(tiles []entity.Tile, meldCount int) int {
	return shantenWithSevenPairs(countKinds(tiles), meldCount, e.config.EnableCorrectSevenPairs)
}

func shantenWithSevenPairs(counts [tileKindCount]int, meldCount int, correctSevenPairs bool) int {
	if meldCount < 0 || meldCount > meldLimit {
		return 8
	}
	standard := standardShanten(counts, meldCount)
	if meldCount == 0 {
		if pairs := sevenPairsShanten(counts, correctSevenPairs); pairs < standard {
			standard = pairs
		}
	}
	return standard
}

func standardShantenRecursive(counts [tileKindCount]int, meldCount int) int {
	maxGroups := meldLimit - meldCount
	if maxGroups < 0 {
		maxGroups = 0
	}
	best := 8 - 2*meldCount
	var walk func(start, sets, partials int, pair bool)
	walk = func(start, sets, partials int, pair bool) {
		if sets+partials > maxGroups {
			return
		}
		pairValue := 0
		if pair {
			pairValue = 1
		}
		if value := 8 - 2*meldCount - 2*sets - partials - pairValue; value < best {
			best = value
		}
		kind := -1
		for index := start; index < tileKindCount; index++ {
			if counts[index] > 0 {
				kind = index
				break
			}
		}
		if kind < 0 {
			return
		}
		if counts[kind] >= 3 {
			counts[kind] -= 3
			walk(kind, sets+1, partials, pair)
			counts[kind] += 3
		}
		rank := kind % 9
		if rank <= 6 && counts[kind+1] > 0 && counts[kind+2] > 0 {
			counts[kind]--
			counts[kind+1]--
			counts[kind+2]--
			walk(kind, sets+1, partials, pair)
			counts[kind]++
			counts[kind+1]++
			counts[kind+2]++
		}
		if counts[kind] >= 2 {
			if !pair {
				counts[kind] -= 2
				walk(kind, sets, partials, true)
				counts[kind] += 2
			}
			if sets+partials < maxGroups {
				counts[kind] -= 2
				walk(kind, sets, partials+1, pair)
				counts[kind] += 2
			}
		}
		if sets+partials < maxGroups {
			if rank <= 7 && counts[kind+1] > 0 {
				counts[kind]--
				counts[kind+1]--
				walk(kind, sets, partials+1, pair)
				counts[kind]++
				counts[kind+1]++
			}
			if rank <= 6 && counts[kind+2] > 0 {
				counts[kind]--
				counts[kind+2]--
				walk(kind, sets, partials+1, pair)
				counts[kind]++
				counts[kind+2]++
			}
		}
		counts[kind]--
		walk(kind, sets, partials, pair)
		counts[kind]++
	}
	walk(0, 0, 0, false)
	return best
}

func sevenPairsShanten(counts [tileKindCount]int, correct bool) int {
	pairs, unique, total := sevenPairsProgress(&counts)
	if correct {
		// 四川七对允许四张同牌组成两对。
		return sevenPairsNeededPairs - 1 - pairs
	}
	if total == 0 {
		return 8
	}
	shanten := 6 - pairs
	if missing := sevenPairsNeededPairs - unique; missing > 0 {
		shanten += missing
	}
	return shanten
}

func sevenPairsProgress(counts *[tileKindCount]int) (pairs, unique, total int) {
	for _, copies := range counts {
		if copies == 0 {
			continue
		}
		unique++
		total += copies
		pairs += copies / 2
	}
	return pairs, unique, total
}

func waitsFor(observation Observation, tiles []entity.Tile, melds []entity.Meld) []entity.Tile {
	if observation.Won[observation.Seat] {
		return nil
	}
	if observation.OwnHasDingque && hasDingqueTiles(observation.OwnDingqueSuit, tiles, melds) {
		return nil
	}
	meldsUsed := len(melds)
	if len(tiles) != constant.HandSize-3*meldsUsed {
		return nil
	}
	counts := countKinds(tiles)
	meldUsed := meldCounts(melds)
	waits := make([]entity.Tile, 0, 9)
	for kind := 0; kind < tileKindCount; kind++ {
		if counts[kind]+meldUsed[kind] >= constant.CopiesPerTile {
			continue
		}
		candidate := kindTile(kind)
		if observation.OwnHasDingque && candidate.Suit == observation.OwnDingqueSuit {
			continue
		}
		counts[kind]++
		if canWinCounts(&counts, len(tiles)+1, meldsUsed) {
			waits = append(waits, candidate)
		}
		counts[kind]--
	}
	return waits
}

func canWinShape(concealed []entity.Tile, meldCount int) bool {
	if len(concealed) != sevenPairsTileCount-3*meldCount {
		return false
	}
	counts := countKinds(concealed)
	return canWinCounts(&counts, len(concealed), meldCount)
}

func canWinCounts(counts *[tileKindCount]int, tileCount, meldCount int) bool {
	if canStandardShape(counts, 0, 0, meldLimit-meldCount) {
		return true
	}
	if meldCount > 0 {
		return false
	}
	_, sevenPairs := sevenPairsShape(*counts, tileCount)
	return sevenPairs
}

func canStandardShape(counts *[tileKindCount]int, sets int, pair int, targetSets int) bool {
	kind := -1
	for index := 0; index < tileKindCount; index++ {
		if counts[index] > 0 {
			kind = index
			break
		}
	}
	if kind < 0 {
		return sets == targetSets && pair == 1
	}
	if counts[kind] >= 3 && sets < targetSets {
		counts[kind] -= 3
		ok := canStandardShape(counts, sets+1, pair, targetSets)
		counts[kind] += 3
		if ok {
			return true
		}
	}
	rank := kind % 9
	if rank <= 6 && sets < targetSets && counts[kind+1] > 0 && counts[kind+2] > 0 {
		counts[kind]--
		counts[kind+1]--
		counts[kind+2]--
		ok := canStandardShape(counts, sets+1, pair, targetSets)
		counts[kind]++
		counts[kind+1]++
		counts[kind+2]++
		if ok {
			return true
		}
	}
	if pair == 0 && counts[kind] >= 2 {
		counts[kind] -= 2
		ok := canStandardShape(counts, sets, pair+1, targetSets)
		counts[kind] += 2
		if ok {
			return true
		}
	}
	return false
}

func sevenPairsShape(counts [tileKindCount]int, tileCount int) (int, bool) {
	if tileCount != sevenPairsTileCount {
		return 0, false
	}
	roots := 0
	for kind := 0; kind < tileKindCount; kind++ {
		if counts[kind]%2 != 0 {
			return 0, false
		}
		if counts[kind] == constant.CopiesPerTile {
			roots++
		}
	}
	return roots, true
}

func (e *Engine) ukeireOf(tiles []entity.Tile, melds []entity.Meld, assessment handAssessment, observation Observation) int {
	total, _ := e.ukeireBreakdownOf(tiles, melds, assessment, observation)
	return total
}

func (e *Engine) ukeireBreakdownOf(
	tiles []entity.Tile,
	melds []entity.Meld,
	assessment handAssessment,
	observation Observation,
) (total int, bySuit [constant.SuitCount + 1]int) {
	if len(tiles) != constant.HandSize-3*len(melds) {
		return 0, bySuit
	}
	remaining := remainingCounts(observation)
	if assessment.Shanten <= 0 || (e.config.EnableCorrectSevenPairs && assessment.Ting) {
		for _, tile := range assessment.Waits {
			copies := remaining[kindIndex(tile)]
			total += copies
			bySuit[tile.Suit] += copies
		}
		return total, bySuit
	}
	base := assessment.Shanten
	counts := countKinds(tiles)
	codes, validCodes := shantenSuitCodes(&counts)
	profiles := shantenSuitProfiles(codes)
	meldCount := len(melds)
	maxGroups := meldLimit - meldCount
	var pairDistance, missingKinds int
	if meldCount == 0 {
		pairs, unique, _ := sevenPairsProgress(&counts)
		if !e.config.EnableCorrectSevenPairs {
			missingKinds = max(0, sevenPairsNeededPairs-unique)
		}
		pairDistance = sevenPairsNeededPairs - 1 - pairs + missingKinds
	}
	for kind := 0; kind < tileKindCount; kind++ {
		copiesLeft := remaining[kind]
		if copiesLeft == 0 {
			continue
		}
		candidate := kindTile(kind)
		if observation.OwnHasDingque && candidate.Suit == observation.OwnDingqueSuit {
			continue
		}
		copies := counts[kind]
		if meldCount == 0 {
			afterDraw := pairDistance - copies%2
			if copies == 0 && missingKinds > 0 {
				afterDraw--
			}
			if afterDraw < base {
				total += copiesLeft
				bySuit[candidate.Suit] += copiesLeft
				continue
			}
		}

		var standard int
		if validCodes && copies < constant.CopiesPerTile {
			// A draw changes only the profile of the suit it belongs to.
			suit, rank := kind/suitRankCount, kind%suitRankCount
			updated := profiles
			updated[suit] = cachedSuitShanten(codes[suit] + suitRankPlaces[rank])
			standard = shantenFromProfiles(updated, maxGroups)
		} else {
			counts[kind]++
			standard = standardShantenRecursive(counts, meldCount)
			counts[kind]--
		}
		if standard < base {
			total += copiesLeft
			bySuit[candidate.Suit] += copiesLeft
		}
	}
	return total, bySuit
}

func hasDingqueTiles(suit constant.Suit, tiles []entity.Tile, melds []entity.Meld) bool {
	if !suit.Valid() {
		return false
	}
	for _, tile := range tiles {
		if tile.Suit == suit {
			return true
		}
	}
	for _, meld := range melds {
		for _, tile := range meld.Tiles {
			if tile.Suit == suit {
				return true
			}
		}
	}
	return false
}

func (e *Engine) bestWaitFan(rules rule.Engine, observation Observation, tiles []entity.Tile, melds []entity.Meld, waits []entity.Tile) (int64, int64, entity.Tile) {
	if len(waits) == 0 {
		return 0, 0, entity.Tile{}
	}
	if rules == nil {
		fan := heuristicFan(tiles, melds)
		return fan, rule.FanMultiplier(fan), waits[0]
	}
	bestFan := int64(0)
	bestTile := waits[0]
	for _, tile := range waits {
		win := evaluateSyntheticWin(rules, observation, tiles, melds, tile, false)
		if win == nil || win.FanTotal <= bestFan {
			continue
		}
		bestFan = win.FanTotal
		bestTile = tile
	}
	return bestFan, rule.FanMultiplier(bestFan), bestTile
}

func (e *Engine) waitValue(
	observation Observation,
	tiles []entity.Tile,
	melds []entity.Meld,
	waits []entity.Tile,
) (float64, float64, int64, int64) {
	if len(waits) == 0 {
		return 0, 0, 0, 0
	}
	heuristic := heuristicFan(tiles, melds)
	remaining := remainingCounts(observation)
	var fanSum, multiplierSum, weightSum float64
	bestFan := int64(-1)
	bestMultiplier := int64(0)
	for _, wait := range waits {
		copies := remaining[kindIndex(wait)]
		if copies <= 0 {
			continue
		}
		fan, multiplier := heuristic, rule.FanMultiplier(heuristic)
		if e.rules != nil {
			win := evaluateSyntheticWin(e.rules, observation, tiles, melds, wait, false)
			if win != nil {
				fan, multiplier = win.FanTotal, win.Multiplier
			}
		}
		if fan > bestFan {
			bestFan = fan
			bestMultiplier = multiplier
		}
		weight := float64(copies)
		fanSum += float64(fan) * weight
		multiplierSum += float64(multiplier) * weight
		weightSum += weight
	}
	if weightSum == 0 {
		return float64(heuristic), float64(rule.FanMultiplier(heuristic)), heuristic, rule.FanMultiplier(heuristic)
	}
	if bestFan < 0 {
		bestFan = heuristic
		bestMultiplier = rule.FanMultiplier(heuristic)
	}
	return fanSum / weightSum, multiplierSum / weightSum, bestFan, bestMultiplier
}

// liveWaitValue estimates near-term wins and the separate settlement value of staying tenpai.
func (e *Engine) liveWaitValue(
	observation Observation,
	tiles []entity.Tile,
	melds []entity.Meld,
	waits []entity.Tile,
) (float64, int64, int64) {
	if len(waits) == 0 {
		return 0, 0, 0
	}
	active := constant.SeatCount - 1 - countWonOpponents(observation)
	if active <= 0 {
		return 0, 0, 0
	}
	remaining := remainingCounts(observation)
	unseen := 0
	for _, copies := range remaining {
		unseen += copies
	}
	draws := float64(min(observation.WallRemaining, 16))
	ownDraws := draws / float64(active+1)
	otherDraws := draws - ownDraws
	var arrivalRate, winValue float64
	var bestFan, bestMultiplier int64
	for _, wait := range waits {
		fan := heuristicFan(tiles, melds)
		multiplier := rule.FanMultiplier(fan)
		if win := evaluateSyntheticWin(e.rules, observation, tiles, melds, wait, false); win != nil {
			fan, multiplier = win.FanTotal, win.Multiplier
		}
		if fan > bestFan {
			bestFan, bestMultiplier = fan, multiplier
		}
		copies := remaining[kindIndex(wait)]
		if copies == 0 {
			continue
		}
		// A tile drawn into a rival's dingque suit is more likely to get discarded.
		release := 0.25
		for seat := range observation.SeatDingqueSuit {
			if seat != observation.Seat && !observation.Won[seat] &&
				observation.SeatHasDingque[seat] && observation.SeatDingqueSuit[seat] == wait.Suit {
				release += 0.5 / float64(active)
			}
		}
		rate := float64(copies) / float64(unseen)
		selfDrawRate := ownDraws * rate
		discardRate := otherDraws * release * rate
		arrivalRate += selfDrawRate + discardRate
		winValue += selfDrawRate*float64(rule.FanMultiplier(fan+1))*float64(active) +
			discardRate*float64(multiplier)
	}
	if arrivalRate > 0 {
		winValue *= -math.Expm1(-arrivalRate) / arrivalRate
	}
	// Only a wall exhaust can pay for a wait that never reaches the hand.
	exhaustion := max(0, 1-float64(observation.WallRemaining)/18)
	checkValue := 0.5 * exhaustion * math.Exp(-arrivalRate) * float64(bestMultiplier)
	score := e.config.FanWeight * math.Log2(1+winValue+checkValue)
	return score, bestFan, bestMultiplier
}

func (e *Engine) fanPotential(
	observation Observation,
	tiles []entity.Tile,
	melds []entity.Meld,
	assessment handAssessment,
	maxShanten int,
) float64 {
	if maxShanten < 0 || assessment.Pig || assessment.Ting || assessment.Shanten > maxShanten {
		return 0
	}
	filtered := make([]entity.Tile, 0, len(tiles))
	for _, current := range tiles {
		if observation.OwnHasDingque && current.Suit == observation.OwnDingqueSuit {
			continue
		}
		filtered = append(filtered, current)
	}
	potential := heuristicFan(filtered, melds) - 1
	if potential < 0 {
		potential = 0
	}
	if len(melds) == 0 {
		counts := countKinds(filtered)
		if sevenPairsShanten(counts, e.config.EnableCorrectSevenPairs) <= standardShanten(counts, 0) {
			potential += 2
		}
	}
	discount := 1 - float64(assessment.Shanten)/float64(maxShanten+1)
	if discount < 0 {
		discount = 0
	}
	return float64(potential) * discount
}

func evaluateSyntheticWin(
	rules rule.Engine,
	observation Observation,
	concealed []entity.Tile,
	melds []entity.Meld,
	winTile entity.Tile,
	selfDraw bool,
) *entity.Win {
	input := value.WinInput{Tile: winTile, SelfDraw: selfDraw}
	if !selfDraw {
		input.FromSeat = (observation.Seat + 1) % constant.SeatCount
	}
	return evaluateSyntheticWinInput(rules, observation, concealed, melds, input)
}

func evaluateSyntheticWinInput(
	rules rule.Engine,
	observation Observation,
	concealed []entity.Tile,
	melds []entity.Meld,
	input value.WinInput,
) *entity.Win {
	if rules == nil || !input.Tile.Valid() {
		return nil
	}
	players := make(map[int]*entity.HandPlayer, constant.SeatCount)
	for seat := 0; seat < constant.SeatCount; seat++ {
		players[seat] = &entity.HandPlayer{UserId: int64(10_000 + seat)}
	}
	players[observation.Seat] = &entity.HandPlayer{
		UserId:      observation.UserId,
		Tiles:       append([]entity.Tile{}, concealed...),
		DingqueSuit: observation.OwnDingqueSuit,
		HasDingque:  observation.OwnHasDingque,
		Melds:       melds,
	}
	synthetic := &entity.Hand{Id: observation.HandId, Players: players}
	return rules.EvaluateWin(nil, synthetic, observation.Seat, input)
}

func heuristicFan(tiles []entity.Tile, melds []entity.Meld) int64 {
	if len(tiles) == 0 {
		return 0
	}
	full := append([]entity.Tile{}, tiles...)
	for _, meld := range melds {
		full = append(full, meld.Tiles...)
	}
	fan := int64(1)
	if len(melds) == 0 {
		fan++
	}
	sameSuit := true
	simple := true
	firstSuit := full[0].Suit
	for _, tile := range full {
		if tile.Suit != firstSuit {
			sameSuit = false
		}
		if tile.Rank < 2 || tile.Rank > 8 {
			simple = false
		}
	}
	if sameSuit {
		fan += 2
	}
	if simple {
		fan++
	}
	counts := countKinds(full)
	for kind := 0; kind < tileKindCount; kind++ {
		if counts[kind] == constant.CopiesPerTile {
			fan++
		}
	}
	return fan
}

func (e *Engine) kongPayment(observation Observation, kind constant.MeldKind, fromSeat int) int64 {
	if observation.Won[observation.Seat] {
		return 0
	}
	active := 0
	for seat := 0; seat < constant.SeatCount; seat++ {
		if seat != observation.Seat && !observation.Won[seat] {
			active++
		}
	}
	switch kind {
	case constant.MeldKindKongExposed:
		if fromSeat < 0 || fromSeat >= constant.SeatCount || fromSeat == observation.Seat || observation.Won[fromSeat] {
			return 0
		}
		return kongExposedPayment
	case constant.MeldKindKongAdded:
		return int64(active * kongAddedPayment)
	case constant.MeldKindKongConcealed:
		return int64(active * kongConcealedPayment)
	default:
		return 0
	}
}

func claimPayout(observation Observation, option entity.ClaimOption) int64 {
	if option.Kind != constant.ClaimKindHu {
		return 0
	}
	if option.FromSeat < 0 {
		active := 0
		for seat := 0; seat < constant.SeatCount; seat++ {
			if seat != observation.Seat && !observation.Won[seat] {
				active++
			}
		}
		return option.Multiplier * int64(active)
	}
	return option.Multiplier
}

func activeOpponents(observation Observation) []int {
	result := make([]int, 0, constant.SeatCount-1)
	for seat := 0; seat < constant.SeatCount; seat++ {
		if seat != observation.Seat && !observation.Won[seat] {
			result = append(result, seat)
		}
	}
	return result
}

func tileCount(tiles []entity.Tile, target entity.Tile) int {
	count := 0
	for _, tile := range tiles {
		if tile.Equal(target) {
			count++
		}
	}
	return count
}

func removeOneTile(tiles []entity.Tile, target entity.Tile) ([]entity.Tile, bool) {
	for index, tile := range tiles {
		if !tile.Equal(target) {
			continue
		}
		remaining := make([]entity.Tile, 0, len(tiles)-1)
		remaining = append(remaining, tiles[:index]...)
		remaining = append(remaining, tiles[index+1:]...)
		return remaining, true
	}
	return tiles, false
}

func addTile(tiles []entity.Tile, tile entity.Tile) []entity.Tile {
	next := append([]entity.Tile{}, tiles...)
	next = append(next, tile)
	entity.SortTiles(next)
	return next
}

func uniqueTiles(tiles []entity.Tile) []entity.Tile {
	seen := make(map[entity.Tile]bool, len(tiles))
	result := make([]entity.Tile, 0, len(tiles))
	for _, tile := range tiles {
		if seen[tile] {
			continue
		}
		seen[tile] = true
		result = append(result, tile)
	}
	return result
}
