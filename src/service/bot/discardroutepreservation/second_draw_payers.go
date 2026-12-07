package discardroutepreservation

import "math/bits"

type payerMaskWeights [16]float64

// afterSecondDraw changes only an immediate self-draw receipt. The first
// terminal draw, future leaves, and existing round survival stay as priced.
func (search *discardSearch) afterSecondDraw(hand *handState, second, secondWall, first, discard int, payers *float64) discardSearchBranch {
	branch := search.afterDraw(hand, second, secondWall, first)
	p := search.policy
	if p.options.adjustSecondDrawPayers && p.active > 1 && branch.count == 0 && branch.value > 0 {
		if *payers < 0 {
			*payers = search.secondDrawPayerCount(hand, first, discard, secondWall+search.circuit)
		}
		branch.value *= *payers / float64(p.active)
	}
	return branch
}

func (search *discardSearch) secondDrawPayerCount(postReply *handState, first, discard, firstWall int) float64 {
	p := search.policy
	initial := *postReply
	initial.change(discard, 1)
	initial.change(first, -1)
	var weights payerMaskWeights
	weights[p.opponents] = 1
	weights = search.secondDrawPayerRound(&initial, p.position.wall, -1, weights)
	weights = search.secondDrawPayerRound(postReply, firstWall, first, weights)
	return weights.expectedPayers()
}

func (search *discardSearch) secondDrawPayerRound(hand *handState, wall, observed int, weights payerMaskWeights) payerMaskWeights {
	p := search.policy
	position := readyRaceContext{self: p.position.seat, opponents: p.opponents, seats: p.netSeats}
	if hand.distance() == 0 {
		position = p.readyContext(hand, search.next, wall, observed, -1, nil, nil, nil, nil)
	}
	return weights.afterOpponentRound(&position, readyForecasts(&position, p.position.wall-wall))
}

func (weights payerMaskWeights) afterOpponentRound(position *readyRaceContext, rates [4]readySeatForecast) payerMaskWeights {
	opponents := readyActiveOpponents(position, position.self)
	actors := opponents | readyBit(position.self)
	for actor := readyNextActive(actors, position.self); actor != position.self; actor = readyNextActive(actors, actor) {
		var next payerMaskWeights
		actorBit := readyBit(actor)
		for mask := opponents; mask != 0; mask = (mask - 1) & opponents {
			weight := weights[mask]
			if weight == 0 || mask&actorBit == 0 {
				next[mask] += weight
				continue
			}
			selfDraw := rates[actor].selfDraw
			next[mask&^actorBit] += weight * selfDraw
			// A winning claim by us ends this line. The other claims use the
			// same single-winner transitions as the ready race.
			discard := weight * (1 - selfDraw) * (1 - readyProbability(position.seats[actor].ronChance))
			noExit := discard
			for others := mask &^ actorBit; others != 0; others &= others - 1 {
				winner := bits.TrailingZeros32(others)
				claim := discard * rates[winner].receivesOtherRon
				next[mask&^readyBit(winner)] += claim
				noExit -= claim
			}
			next[mask] += noExit
		}
		weights = next
	}
	return weights
}

func (weights payerMaskWeights) expectedPayers() float64 {
	var reaching, total float64
	// With nobody left to pay, the hand ended before the next own draw.
	for mask := 1; mask < len(weights); mask++ {
		weight := weights[mask]
		reaching += weight
		total += weight * float64(bits.OnesCount(uint(mask)))
	}
	if reaching == 0 {
		return 0
	}
	return total / reaching
}
