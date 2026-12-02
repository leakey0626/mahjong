package bot

import (
	"math"
	"math/bits"
)

type readyRaceSeat struct {
	ready            float64
	ronChance        float64
	ronPoints        float64
	discardLoss      float64
	selfDrawChance   float64
	selfDrawTax      float64
	settlementPoints float64
}

type readyRonOffer struct {
	points     float64
	copyWeight float64
	chance     [4]float64
}

type readyRonPolicy struct {
	aggressiveness float64
	routeActions   float64
	liveCopies     float64
	unseen         float64
	upgradeCopies  [2]float64
	offers         [27]readyRonOffer
	count          int
	allowAfterPass bool
}

type readyRaceContext struct {
	self            int
	next            int
	wall            int
	opponents       uint32
	drawChance      float64
	drawPoints      float64
	settlement      float64
	seats           [4]readyRaceSeat
	wallReady       bool
	ronLocked       bool
	kongReplacement bool
	ronPolicy       *readyRonPolicy
}

func readyTakeRon(policy *readyRonPolicy, receipt float64, wall, active, beforeDraw int,
	readyThreat, continuation, offeredCopy, threatMargin float64) bool {
	if policy.aggressiveness <= 0 || receipt <= 0 || receipt > 4 || wall < 12 ||
		active < 2 || policy.liveCopies-offeredCopy < 2 {
		return true
	}
	aggressiveness := policy.aggressiveness
	if policy.routeActions > 0 {
		threeFan := 0.0
		if receipt > 2 {
			threeFan = 1
		}
		circuits := arenaClamp(float64(wall-beforeDraw)/(1.0+float64(active)), 0.0, 6.0)
		upgrade := -math.Expm1(-circuits * policy.upgradeCopies[int(threeFan)] /
			math.Max(1.0, policy.unseen-offeredCopy))
		required := 0.085 + 0.07*readyThreat/float64(active) + 0.025*threeFan
		shortfall := math.Max(0, required-upgrade) / required
		shortWall := arenaClamp(float64(16-wall)/4.0, 0.0, 1.0)
		upside := arenaClamp(0.25*(upgrade-required), 0.0, 0.08)
		aggressiveness *= math.Max(0, 1+policy.routeActions*(upside-0.45*math.Max(shortfall, shortWall)))
	}
	return aggressiveness*continuation < receipt+0.20+0.05*receipt+threatMargin
}

func readyBit(seat int) uint32 {
	return 1 << uint(seat)
}

func readyNextActive(mask uint32, seat int) int {
	for step := 1; step <= 4; step++ {
		next := (seat + step) & 3
		if mask&readyBit(next) != 0 {
			return next
		}
	}
	return seat
}

func readyProbability(value float64) float64 {
	return arenaClamp(value, 0, 1)
}

type readySeatForecast struct {
	ready            float64
	selfDraw         float64
	selfDrawTax      float64
	receivesOtherRon float64
	ownDiscardLoss   float64
	ownDiscardWin    float64
	settlementPoints float64
}

func readyForecast(input readyRaceSeat, maturity float64) readySeatForecast {
	readyValue := 1 - (1-readyProbability(input.ready))*maturity
	selfDraw := 0.009 + 0.082*readyValue
	if input.selfDrawChance >= 0 {
		selfDraw = readyProbability(input.selfDrawChance)
	}
	tax := 3.4 + 3.3*readyValue
	if input.selfDrawTax >= 0 {
		tax = input.selfDrawTax
	}
	loss := 0.035 + 0.21*readyValue
	if input.discardLoss >= 0 {
		loss = input.discardLoss
	}
	return readySeatForecast{
		ready:            readyValue,
		selfDraw:         selfDraw,
		selfDrawTax:      tax,
		receivesOtherRon: 0.005 + 0.038*readyValue,
		ownDiscardLoss:   loss,
		ownDiscardWin:    math.Min(0.25, loss/(2.5+2*readyValue)),
		settlementPoints: input.settlementPoints,
	}
}

func readyForecasts(context *readyRaceContext, elapsed int) [4]readySeatForecast {
	maturity := math.Exp(-0.022 * float64(elapsed))
	var result [4]readySeatForecast
	for seat := 0; seat < 4; seat++ {
		result[seat] = readyForecast(context.seats[seat], maturity)
	}
	return result
}

func readySettlementFor(context *readyRaceContext, opponents uint32, forecasts *[4]readySeatForecast) float64 {
	points := 0.0
	for ; opponents != 0; opponents &= opponents - 1 {
		competitor := forecasts[bits.TrailingZeros32(opponents)]
		if context.wallReady {
			points += (1 - competitor.ready) * max(0, context.settlement)
		} else {
			charge := 1.8 + 2.4*competitor.ready
			if competitor.settlementPoints > 0 {
				charge = competitor.settlementPoints
			}
			points -= competitor.ready * charge
		}
	}
	return points
}

func readyActiveOpponents(context *readyRaceContext, self int) uint32 {
	return context.opponents & 15 &^ readyBit(self)
}

func readyBeforeOwnDraw(actors uint32, next, self int) int {
	count := 0
	for ; next != self; next = readyNextActive(actors, next) {
		count++
	}
	return count
}

func readyOfferedCopyDrawCost(policy *readyRonPolicy, offer *readyRonOffer, drawReceiptPerPayer float64, active int) float64 {
	unseen := math.Max(1.0, policy.unseen-offer.copyWeight)
	reduced := math.Max(0, drawReceiptPerPayer*policy.unseen-2*offer.points*offer.copyWeight) / unseen
	return math.Max(0, drawReceiptPerPayer-reduced) * float64(active)
}

type readyStep struct {
	score    float64
	survives float64
}

func (step *readyStep) append(next readyStep) {
	step.score += step.survives * next.score
	step.survives *= next.survives
}

func arenaReadyRace(context *readyRaceContext) float64 {
	self := context.self & 3
	opponents := readyActiveOpponents(context, self)
	if opponents == 0 {
		return 0
	}
	full := opponents | readyBit(self)
	first := context.next & 3
	if full&readyBit(first) == 0 {
		first = readyNextActive(full, first)
	}
	wall := arenaClampInt(context.wall, 0, 64)
	drawHit := readyProbability(context.drawChance)
	drawPoints := max(0, context.drawPoints)

	var previous [16][4][2]float64
	end := readyForecasts(context, wall)
	for mask := opponents; mask != 0; mask = (mask - 1) & opponents {
		settlement := readySettlementFor(context, mask, &end)
		for actor := 0; actor < 4; actor++ {
			previous[mask][actor][0] = settlement
			previous[mask][actor][1] = settlement
		}
	}

	initialLock := 0
	if context.ronLocked {
		initialLock = 1
	}
	ronPolicy := context.ronPolicy
	lockAfterPass := ronPolicy != nil && !ronPolicy.allowAfterPass
	lastLock := initialLock
	if lockAfterPass {
		lastLock = 1
	}
	for remaining := 1; remaining <= wall; remaining++ {
		var current [16][4][2]float64
		rates := readyForecasts(context, wall-remaining)
		lastTile := 1.0
		if remaining == 1 {
			lastTile = 2
		}
		for mask := opponents; mask != 0; mask = (mask - 1) & opponents {
			actors := mask | readyBit(self)
			count := bits.OnesCount32(mask)
			optionalRon := ronPolicy != nil && count >= 2 && remaining > 12 && ronPolicy.liveCopies >= 2
			readyThreat := 0.0
			if optionalRon {
				for seats := mask; seats != 0; seats &= seats - 1 {
					readyThreat += rates[bits.TrailingZeros32(seats)].ready
				}
			}
			playOn := previous[mask][readyNextActive(actors, self)][0]
			afterMiss := playOn
			directLoss := 0.0
			for payers := mask; payers != 0; payers &= payers - 1 {
				seat := bits.TrailingZeros32(payers)
				remainingOpponents := mask &^ readyBit(seat)
				next := readyNextActive(remainingOpponents|readyBit(self), self)
				afterMiss += rates[seat].ownDiscardWin * (previous[remainingOpponents][next][0] - playOn)
				directLoss += rates[seat].ownDiscardLoss
			}
			onDraw := drawHit*drawPoints*float64(count)*lastTile + (1-drawHit)*(afterMiss-directLoss)
			current[mask][self][0] = onDraw
			current[mask][self][1] = onDraw

			for rivals := mask; rivals != 0; rivals &= rivals - 1 {
				actor := bits.TrailingZeros32(rivals)
				afterWinner := mask &^ readyBit(actor)
				next := readyNextActive(actors, actor)
				nextAfterDrawWin := readyNextActive(afterWinner|readyBit(self), actor)
				rate := rates[actor]
				discardWhenLocked := 0.0
				for locked := lastLock; locked >= 0; locked-- {
					sameTable := previous[mask][next][locked]
					onOpponentDiscard := sameTable
					for claimers := afterWinner; claimers != 0; claimers &= claimers - 1 {
						winner := bits.TrailingZeros32(claimers)
						afterClaim := mask &^ readyBit(winner)
						nextAfterClaim := readyNextActive(afterClaim|readyBit(self), actor)
						onOpponentDiscard += rates[winner].receivesOtherRon *
							(previous[afterClaim][nextAfterClaim][locked] - sameTable)
					}
					if locked != 0 {
						discardWhenLocked = onOpponentDiscard
					}
					ron := 0.0
					if locked == 0 {
						ron = readyProbability(context.seats[actor].ronChance)
					}
					ronPoints := ron * max(0, context.seats[actor].ronPoints)
					if optionalRon && ron > 0 {
						beforeDraw := readyBeforeOwnDraw(actors, next, self)
						scale := ron / context.seats[actor].ronChance
						ronPoints = 0
						for index := 0; index < ronPolicy.count; index++ {
							offer := &ronPolicy.offers[index]
							chance := offer.chance[actor]
							if chance <= 0 {
								continue
							}
							afterPass := onOpponentDiscard
							if lockAfterPass {
								afterPass = discardWhenLocked
							}
							if offer.points <= 4 && beforeDraw < remaining-1 {
								afterPass -= readyOfferedCopyDrawCost(ronPolicy, offer, drawHit*drawPoints, count)
							}
							if readyTakeRon(ronPolicy, offer.points, remaining-1, count, beforeDraw, readyThreat, afterPass, offer.copyWeight, 0) {
								ronPoints += chance * offer.points
							} else {
								ronPoints += chance * afterPass
							}
						}
						ronPoints *= scale
					}
					current[mask][actor][locked] = rate.selfDraw*(previous[afterWinner][nextAfterDrawWin][locked]-
						rate.selfDrawTax*lastTile) + (1-rate.selfDraw)*(ronPoints+
						(1-ron)*onOpponentDiscard)
				}
			}
		}
		previous = current
	}

	score := previous[opponents][first][initialLock]
	if wall > 0 && first == self && context.kongReplacement {
		factor := 1.0
		if wall == 1 {
			factor = 2
		}
		score += drawHit * drawPoints * float64(bits.OnesCount32(opponents)) * factor
	}
	return score
}

func arenaReadyQuick(context *readyRaceContext) float64 {
	self := context.self & 3
	opponents := readyActiveOpponents(context, self)
	if opponents == 0 {
		return 0
	}
	wall := arenaClampInt(context.wall, 0, 64)
	if wall < 4 {
		return arenaReadyRace(context)
	}
	full := opponents | readyBit(self)
	count := bits.OnesCount32(opponents)
	cycle := count + 1
	first := context.next & 3
	if full&readyBit(first) == 0 {
		first = readyNextActive(full, first)
	}
	initial := readyForecasts(context, 0)
	midpoint := readyForecasts(context, wall/3)
	rounds := wall / cycle
	extra := wall % cycle
	ourDraw := readyProbability(context.drawChance)
	myPoints := max(0, context.drawPoints)
	var present [4]float64
	payers := 0.0
	canSettle := 1.0
	for seats := opponents; seats != 0; seats &= seats - 1 {
		seat := bits.TrailingZeros32(seats)
		threat := midpoint[seat]
		exits := threat.selfDraw + float64(count-1)*threat.receivesOtherRon + threat.ownDiscardWin
		present[seat] = math.Exp(-0.29 * float64(rounds) * exits)
		payers += present[seat]
		canSettle *= 1 - math.Exp(-0.72*float64(rounds)*exits)
	}

	ownMissLoss := 0.0
	ownInitialLoss := 0.0
	for seats := opponents; seats != 0; seats &= seats - 1 {
		seat := bits.TrailingZeros32(seats)
		ownMissLoss += present[seat] * midpoint[seat].ownDiscardLoss
		ownInitialLoss += initial[seat].ownDiscardLoss
	}
	action := func(actor int, locked bool, fan float64, immediate bool) readyStep {
		if actor == self {
			countValue := payers
			loss := ownMissLoss
			if immediate {
				countValue = float64(count)
				loss = ownInitialLoss
			}
			return readyStep{score: ourDraw*countValue*myPoints*fan - (1-ourDraw)*loss, survives: 1 - ourDraw}
		}
		rate := midpoint[actor]
		isPresent := present[actor]
		if immediate {
			rate = initial[actor]
			isPresent = 1
		}
		ron := 0.0
		if !locked {
			ron = isPresent * (1 - rate.selfDraw) * readyProbability(context.seats[actor].ronChance)
		}
		return readyStep{
			score:    ron*max(0, context.seats[actor].ronPoints) - isPresent*rate.selfDraw*rate.selfDrawTax*fan,
			survives: 1 - ron,
		}
	}

	total := readyStep{survives: 1}
	normalCycle := readyStep{survives: 1}
	actor := first
	lockedNow := context.ronLocked
	for move := 0; move < cycle; move++ {
		last := move+1 == wall
		replacement := move == 0 && actor == self && context.kongReplacement
		fan := 1.0
		if last {
			fan *= 2
		}
		if replacement {
			fan *= 2
		}
		total.append(action(actor, lockedNow, fan, move == 0))
		normalCycle.append(action(actor, false, 1, false))
		if actor == self {
			lockedNow = false
		}
		actor = readyNextActive(full, actor)
	}

	repeat := rounds - 1 - arenaIntOf(extra == 0 && rounds > 1)
	if repeat > 0 {
		retained := math.Pow(normalCycle.survives, float64(repeat))
		sum := float64(repeat)
		if normalCycle.survives != 1 {
			sum = (1 - retained) / (1 - normalCycle.survives)
		}
		total.append(readyStep{score: normalCycle.score * sum, survives: retained})
	}
	tail := 0
	if extra > 0 {
		tail = extra
	} else if rounds > 1 {
		tail = cycle
	}
	for move := 0; move < tail; move++ {
		fan := 1.0
		if move+1 == tail {
			fan = 2
		}
		total.append(action(actor, false, fan, false))
		actor = readyNextActive(full, actor)
	}

	end := readyForecasts(context, wall)
	endValue := 0.0
	for seats := opponents; seats != 0; seats &= seats - 1 {
		seat := bits.TrailingZeros32(seats)
		endValue += present[seat] * readySettlementFor(context, readyBit(seat), &end)
	}
	total.score += total.survives * (1 - canSettle) * endValue
	return total.score
}
