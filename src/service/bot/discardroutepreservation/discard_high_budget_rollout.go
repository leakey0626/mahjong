package discardroutepreservation

import (
	"context"
	"math"
	"math/rand/v2"
	"time"

	"mahjong/src/constant"
	"mahjong/src/service/bot"
)

const (
	highBudgetRolloutMinSamples = 64
	highBudgetRolloutMaxSamples = 128
	highBudgetRolloutBatch      = 32
	highBudgetWallOwner         = constant.SeatCount
	highBudgetWorldSwaps        = 96
)

// The same immutable world is played once for each surviving root. Winner
// hands are retained in the deal because those copies are out of circulation.
type highBudgetWorld struct {
	observation *bot.Observation
	position    policyPosition
	hands       [constant.SeatCount]arenaCounts
	wall        []int
}

type highBudgetPairedScore struct {
	count  int
	mean   float64
	sumM2  float64
	active bool
}

func (s *highBudgetPairedScore) add(difference float64) {
	s.count++
	delta := difference - s.mean
	s.mean += delta / float64(s.count)
	s.sumM2 += delta * (difference - s.mean)
}

func (s highBudgetPairedScore) error() float64 {
	if s.count < 2 {
		return math.Inf(1)
	}
	return math.Sqrt(max(0, s.sumM2) / (float64(s.count) * float64(s.count-1)))
}

func highBudgetSearchContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if deadline, limited := ctx.Deadline(); limited {
		// Stop the additional search early enough to return a legal action.
		remaining := max(0, time.Until(deadline))
		return context.WithDeadline(ctx, deadline.Add(-min(10*time.Millisecond, remaining/4)))
	}
	return ctx, func() {}
}

func highBudgetRollout(ctx context.Context, obs bot.Observation, actions []policyAction, finalists []highBudgetDiscard, incumbent int,
	play func(context.Context, *highBudgetWorld, policyAction) (float64, bool)) int {
	if len(finalists) < 2 || ctx.Err() != nil {
		return incumbent
	}
	sampler, ok := newHighBudgetWorldSampler(&obs)
	if !ok {
		return incumbent
	}
	random := rand.New(rand.NewPCG(sampler.seed, 0x8bd441e425f380b3))
	var storage [constant.WallSize]int
	world := highBudgetWorld{
		observation: &obs,
		position:    sampler.position,
		wall:        storage[:obs.WallRemaining],
	}
	var scores [27]highBudgetPairedScore
	for _, finalist := range finalists {
		if finalist.index != incumbent {
			scores[finalist.index].active = true
		}
	}
	best := incumbent
	for sample := 1; sample <= highBudgetRolloutMaxSamples; sample++ {
		if ctx.Err() != nil || !sampler.sample(random, &world) {
			return best
		}
		reference, complete := play(ctx, &world, actions[incumbent])
		if !complete || ctx.Err() != nil {
			return best
		}
		for _, finalist := range finalists {
			index := finalist.index
			if !scores[index].active {
				continue
			}
			points, complete := play(ctx, &world, actions[index])
			if !complete || ctx.Err() != nil {
				return best
			}
			scores[index].add(points - reference)
		}
		if sample >= highBudgetRolloutMinSamples && sample%highBudgetRolloutBatch == 0 {
			finalBatch := sample == highBudgetRolloutMaxSamples
			var finished bool
			best, finished = chooseHighBudgetRollout(finalists, &scores, incumbent, finalBatch)
			if finished {
				return best
			}
		}
	}
	return best
}

func chooseHighBudgetRollout(finalists []highBudgetDiscard, scores *[27]highBudgetPairedScore, incumbent int, finalBatch bool) (int, bool) {
	// Earlier looks use a wider interval. Score challengers against the same
	// S action and retain the strongest supported gain as a soft-cutoff fallback.
	width := 3.0
	if finalBatch {
		width = 2.0
	}
	best, bestLower := incumbent, discardSearchReplaceGap
	maxUpper, nextUpper := math.Inf(-1), math.Inf(-1)
	leadingUpper := incumbent
	for _, finalist := range finalists {
		index := finalist.index
		paired := &scores[index]
		if !paired.active {
			continue
		}
		margin := width * paired.error()
		lower, upper := paired.mean-margin, paired.mean+margin
		if upper <= discardSearchReplaceGap {
			paired.active = false
			continue
		}
		if upper > maxUpper {
			maxUpper, nextUpper, leadingUpper = upper, maxUpper, index
		} else {
			nextUpper = max(nextUpper, upper)
		}
		// Finalists arrive in deterministic search order, which breaks ties.
		if lower > bestLower {
			best, bestLower = index, lower
		}
	}
	challengerUpper := maxUpper
	if leadingUpper == best {
		challengerUpper = nextUpper
	}
	finished := finalBatch || (best == incumbent && maxUpper <= discardSearchReplaceGap) ||
		(best != incumbent && bestLower > challengerUpper)
	return best, finished
}

type highBudgetWorldSampler struct {
	position    policyPosition
	pinned      [constant.SeatCount]arenaCounts
	freeBySuit  [constant.SuitCount][constant.RankMax * constant.CopiesPerTile]uint8
	freeSuit    [constant.SuitCount]int
	ends        [constant.SeatCount + 1]int
	owner       [constant.WallSize]uint8
	forbidden   [constant.SeatCount]int
	suitMass    [constant.SeatCount][constant.SuitCount]float64
	suitLogMass [constant.SeatCount][constant.SuitCount]float64
	shapeWeight [constant.SeatCount]float64
	fitWinTile  [constant.SeatCount]int
	seed        uint64
}

func newHighBudgetWorldSampler(obs *bot.Observation) (highBudgetWorldSampler, bool) {
	task := policyTaskTurn
	if obs.Phase == constant.HandPhaseClaiming {
		task = policyTaskClaim
	}
	position, err := policyPositionFrom(*obs, task)
	if err != nil || obs.WallRemaining < 0 || obs.WallRemaining > constant.WallSize ||
		obs.TileCounts[obs.Seat] != len(obs.OwnTiles) {
		return highBudgetWorldSampler{}, false
	}
	sampler := highBudgetWorldSampler{position: position, seed: uint64(position.turn)*5 + uint64(position.seat+1)}
	sampler.pinned[position.seat] = position.hand
	// A shown self-draw tile is counted as public by the policy's defensive
	// inventory and as concealed by the table's hand sizes. Reserve its slot
	// before filling the winner's remaining hand from the unseen pool.
	for seat := range sampler.fitWinTile {
		sampler.fitWinTile[seat] = -1
	}
	for _, win := range obs.Wins {
		tile, valid := policyTileID(win.Tile)
		if !valid || win.Seat < 0 || win.Seat >= constant.SeatCount || win.Seat == position.seat {
			return highBudgetWorldSampler{}, false
		}
		if win.SelfDraw {
			sampler.pinned[win.Seat][tile]++
		} else {
			sampler.fitWinTile[win.Seat] = tile
		}
	}
	pendingKongSource := -1
	if window := obs.CurrentClaimWindow; task == policyTaskClaim && window != nil && window.RobKong {
		// The pending fourth tile is publicly known but still physically held by
		// the source until this window resolves. The public inventory already
		// excludes this copy from the unseen pool.
		tile, valid := policyTileID(window.Tile)
		if !valid || window.FromSeat == position.seat || obs.Won[window.FromSeat] {
			return highBudgetWorldSampler{}, false
		}
		pendingKongSource = window.FromSeat
		sampler.pinned[pendingKongSource][tile]++
	}
	free := arenaCounts{}
	for tile := range free {
		free[tile] = constant.CopiesPerTile - position.hand[tile] - position.publicTiles[tile]
	}
	if position.exchangeOffset > 0 {
		recipient := (position.seat + position.exchangeOffset) % constant.SeatCount
		for tile, count := range position.exchangeRetained {
			sampler.pinned[recipient][tile] += count
			free[tile] -= count
		}
	}

	weights := defaultWeights()
	model := newPolicy(&position, policyEventsFrom(*obs), &weights)
	freeCount := 0
	for tile, count := range free {
		if count < 0 || count > constant.CopiesPerTile {
			return highBudgetWorldSampler{}, false
		}
		suit := tile / arenaRankCount
		for range count {
			sampler.freeBySuit[suit][sampler.freeSuit[suit]] = uint8(tile)
			sampler.freeSuit[suit]++
		}
		freeCount += count
		sampler.seed = sampler.seed*131 + uint64(1+count+position.hand[tile]*5+position.publicTiles[tile]*25)
	}

	var forbiddenSlots [constant.SuitCount]int
	for seat, player := range position.players {
		void := player.voidSuit
		sampler.forbidden[seat] = -1
		if seat != position.seat && void >= 0 {
			opponent := model.threat.opponents[seat]
			cleared := player.won != 0
			// A non-void discard proves clearance. A later void draw has
			// to be thrown on that same turn before another seat can act.
			for _, discard := range opponent.discards {
				cleared = cleared || discard.tile/arenaRankCount != void
				sampler.seed = sampler.seed*131 + uint64(discard.tile+1) + uint64(discard.turn+1)*29
			}
			// An added kong can open a window before its source has discarded
			// their latest draw, which may belong to the cleared suit.
			if cleared && seat != pendingKongSource {
				sampler.forbidden[seat] = void
			}
		}
		pinned := 0
		for tile, count := range sampler.pinned[seat] {
			if count > 0 && tile/arenaRankCount == sampler.forbidden[seat] {
				return highBudgetWorldSampler{}, false
			}
			pinned += count
		}
		need := player.concealedCount - pinned
		if need < 0 || player.concealedCount > constant.HandSize+1 || sampler.ends[seat]+need > freeCount {
			return highBudgetWorldSampler{}, false
		}
		sampler.ends[seat+1] = sampler.ends[seat] + need
		for slot := sampler.ends[seat]; slot < sampler.ends[seat+1]; slot++ {
			sampler.owner[slot] = uint8(seat)
		}
		if sampler.forbidden[seat] >= 0 {
			forbiddenSlots[sampler.forbidden[seat]] += need
		}
		for suit := range sampler.suitMass[seat] {
			mass := 1 + 0.75*model.threat.suits[seat][suit].retention
			if suit == void {
				mass = 0.42
			}
			sampler.suitMass[seat][suit] = mass
			sampler.suitLogMass[seat][suit] = math.Log(mass)
		}
		sampler.shapeWeight[seat] = 0.7 + 3.0*defenseReady(&model.threat, seat)
		if player.won != 0 {
			sampler.shapeWeight[seat] = 3.5
		}
	}
	wallStart := sampler.ends[constant.SeatCount]
	if wallStart+obs.WallRemaining != freeCount {
		return highBudgetWorldSampler{}, false
	}
	for suit, slots := range forbiddenSlots {
		if slots > freeCount-sampler.freeSuit[suit] {
			return highBudgetWorldSampler{}, false
		}
	}
	for slot := wallStart; slot < freeCount; slot++ {
		sampler.owner[slot] = highBudgetWallOwner
	}
	return sampler, true
}

func (s *highBudgetWorldSampler) sample(random *rand.Rand, world *highBudgetWorld) bool {
	world.hands = s.pinned
	var tiles [constant.WallSize]uint8
	pool, left := s.freeBySuit, s.freeSuit
	wallStart := s.ends[constant.SeatCount]
	total := wallStart + len(world.wall)
	var forbiddenSlots [constant.SuitCount]int
	for seat, suit := range s.forbidden {
		if suit >= 0 {
			forbiddenSlots[suit] += s.ends[seat+1] - s.ends[seat]
		}
	}
	remaining := total
	seatOrder := [constant.SeatCount]int{0, 1, 2, 3}
	random.Shuffle(len(seatOrder), func(a, b int) { seatOrder[a], seatOrder[b] = seatOrder[b], seatOrder[a] })
	for _, seat := range seatOrder {
		for slot := s.ends[seat]; slot < s.ends[seat+1]; slot++ {
			if suit := s.forbidden[seat]; suit >= 0 {
				forbiddenSlots[suit]--
			}
			// Each constrained hand excludes one suit. Taking a tile from
			// a different suit must leave enough eligible copies for it.
			requiredSuit := -1
			for suit, forbidden := range forbiddenSlots {
				if forbidden == remaining-left[suit] {
					requiredSuit = suit
					break
				}
			}
			var mass [constant.SuitCount]float64
			var totalMass float64
			for suit, count := range left {
				if suit != s.forbidden[seat] && (requiredSuit < 0 || suit == requiredSuit) {
					mass[suit] = float64(count) * s.suitMass[seat][suit]
					totalMass += mass[suit]
				}
			}
			if totalMass <= 0 {
				return false
			}
			pick := random.Float64() * totalMass
			suit := 0
			for ; suit < len(mass)-1; suit++ {
				if pick < mass[suit] {
					break
				}
				pick -= mass[suit]
			}
			index := random.IntN(left[suit])
			tile := pool[suit][index]
			left[suit]--
			pool[suit][index] = pool[suit][left[suit]]
			tiles[slot] = tile
			world.hands[seat][tile]++
			remaining--
		}
	}
	remainder := tiles[wallStart:wallStart]
	for suit, count := range left {
		remainder = append(remainder, pool[suit][:count]...)
	}
	s.fitHands(random, &world.hands, tiles[:total])
	for index, tile := range tiles[wallStart:total] {
		world.wall[index] = int(tile)
	}
	random.Shuffle(len(world.wall), func(a, b int) { world.wall[a], world.wall[b] = world.wall[b], world.wall[a] })
	return true
}

func (s *highBudgetWorldSampler) fitHands(random *rand.Rand, hands *[constant.SeatCount]arenaCounts, tiles []uint8) {
	if len(tiles) < 2 {
		return
	}
	var shapes [constant.SeatCount]handState
	var distances [constant.SeatCount]int
	for seat, player := range s.position.players {
		if seat == s.position.seat {
			continue
		}
		hand := &shapes[seat]
		hand.tiles = hands[seat]
		hand.codes = arenaEncode(hand.tiles)
		hand.melds = player.meldCount
		hand.setVoid(player.voidSuit)
		if tile := s.fitWinTile[seat]; tile >= 0 {
			hand.change(tile, 1)
		}
		distances[seat] = hand.distance()
	}
	// Swap only unpinned physical copies. Ranking observed late-game hands
	// by shape lets the rollout retain threats that a uniform hidden deal
	// almost never produces. Void-suit clearance remains a hard constraint.
	for range highBudgetWorldSwaps {
		a, b := random.IntN(len(tiles)), random.IntN(len(tiles))
		from, to := s.owner[a], s.owner[b]
		oldTile, newTile := int(tiles[a]), int(tiles[b])
		if from == to || oldTile == newTile ||
			(from != highBudgetWallOwner && s.forbidden[from] == newTile/arenaRankCount) ||
			(to != highBudgetWallOwner && s.forbidden[to] == oldTile/arenaRankCount) {
			continue
		}
		var fromDistance, toDistance int
		var gain float64
		if from != highBudgetWallOwner {
			fromDistance, gain = s.fitSwap(&shapes[from], from, oldTile, newTile, distances[from])
		}
		if to != highBudgetWallOwner {
			var toGain float64
			toDistance, toGain = s.fitSwap(&shapes[to], to, newTile, oldTile, distances[to])
			gain += toGain
		}
		if gain < 0 && random.Float64() >= math.Exp(gain) {
			if from != highBudgetWallOwner {
				shapes[from].change(newTile, -1)
				shapes[from].change(oldTile, 1)
			}
			if to != highBudgetWallOwner {
				shapes[to].change(oldTile, -1)
				shapes[to].change(newTile, 1)
			}
			continue
		}
		tiles[a], tiles[b] = tiles[b], tiles[a]
		if from != highBudgetWallOwner {
			distances[from] = fromDistance
			hands[from][oldTile]--
			hands[from][newTile]++
		}
		if to != highBudgetWallOwner {
			distances[to] = toDistance
			hands[to][newTile]--
			hands[to][oldTile]++
		}
	}
}

func (s *highBudgetWorldSampler) fitSwap(hand *handState, seat uint8, oldTile, newTile, distance int) (int, float64) {
	hand.change(oldTile, -1)
	hand.change(newTile, 1)
	nextDistance := hand.distance()
	logMass := s.suitLogMass[seat]
	return nextDistance, s.shapeWeight[seat]*float64(distance-nextDistance) +
		logMass[newTile/arenaRankCount] - logMass[oldTile/arenaRankCount]
}
