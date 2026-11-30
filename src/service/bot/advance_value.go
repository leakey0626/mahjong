package bot

import "math"

type arenaAdvanceRaceInput struct {
	cycles                float64
	firstDrawDelay        float64
	drawProbability       float64
	drawTenpaiValue       float64
	pongProbability       float64
	pongTenpaiValue       float64
	missDiscardCost       float64
	opponentTaxPerCircuit float64
	checkoutProbability   float64
	checkoutValue         float64
	unresolvedValue       float64
}

type arenaAdvanceRaceResult struct {
	netValue              float64
	drawTenpaiProbability float64
	pongTenpaiProbability float64
	checkoutProbability   float64
	unresolvedProbability float64
	missDiscardCost       float64
	opponentTax           float64
	meanTenpaiDelay       float64
}

type arenaAdvanceInterval struct {
	survival   float64
	pong       float64
	checkout   float64
	exposure   float64
	eventDelay float64
}

func arenaOpponentInterval(duration, pong, checkout float64) arenaAdvanceInterval {
	if duration <= 0 {
		return arenaAdvanceInterval{survival: 1}
	}
	if pong == 1 || checkout == 1 {
		pongShare := 0.0
		if pong == 1 {
			if checkout == 1 {
				pongShare = 0.5
			} else {
				pongShare = 1
			}
		}
		return arenaAdvanceInterval{survival: 0, pong: pongShare, checkout: 1 - pongShare}
	}
	pongRate := -math.Log1p(-pong)
	checkoutRate := -math.Log1p(-checkout)
	rate := pongRate + checkoutRate
	if rate == 0 {
		return arenaAdvanceInterval{survival: 1, exposure: duration}
	}
	mass := rate * duration
	exit := -math.Expm1(-mass)
	exposure := exit / rate
	delay := duration * (0.5 - mass/12)
	if mass >= 1e-4 {
		delay = 1/rate - duration/math.Expm1(mass)
	}
	return arenaAdvanceInterval{
		survival:   math.Exp(-mass),
		pong:       pongRate * exposure,
		checkout:   checkoutRate * exposure,
		exposure:   exposure,
		eventDelay: delay,
	}
}

func arenaAdvanceToTenpai(input arenaAdvanceRaceInput) arenaAdvanceRaceResult {
	var result arenaAdvanceRaceResult
	cycles := 0.0
	if !math.IsNaN(input.cycles) && !math.IsInf(input.cycles, 0) {
		cycles = max(0, input.cycles)
	}
	drawProbability := arenaClamp(input.drawProbability, 0, 1)
	pongProbability := arenaClamp(input.pongProbability, 0, 1)
	checkoutProbability := arenaClamp(input.checkoutProbability, 0, 1)
	firstDraw := arenaClamp(input.firstDrawDelay, 0, 1)
	missDiscardCost := max(0, input.missDiscardCost)
	opponentTax := max(0, input.opponentTaxPerCircuit)
	fullCircuit := arenaOpponentInterval(1, pongProbability, checkoutProbability)

	unresolved := 1.0
	tenpaiDelayMass := 0.0
	advanceOpponents := func(from, duration float64) {
		interval := fullCircuit
		if duration != 1 {
			interval = arenaOpponentInterval(duration, pongProbability, checkoutProbability)
		}
		pong := unresolved * interval.pong
		result.pongTenpaiProbability += pong
		result.checkoutProbability += unresolved * interval.checkout
		result.opponentTax += unresolved * interval.exposure * opponentTax
		tenpaiDelayMass += pong * (from + interval.eventDelay)
		unresolved *= interval.survival
	}
	advanceOpponents(0, min(firstDraw, cycles))
	for time := firstDraw; time < cycles && unresolved > 0; time += 1 {
		improved := unresolved * drawProbability
		result.drawTenpaiProbability += improved
		tenpaiDelayMass += improved * time
		unresolved *= 1 - drawProbability
		result.missDiscardCost += unresolved * missDiscardCost
		advanceOpponents(time, min(1, cycles-time))
	}

	result.unresolvedProbability = unresolved
	tenpai := result.drawTenpaiProbability + result.pongTenpaiProbability
	result.meanTenpaiDelay = 0
	if tenpai > 0 {
		result.meanTenpaiDelay = tenpaiDelayMass / tenpai
	}
	result.netValue = result.drawTenpaiProbability*input.drawTenpaiValue +
		result.pongTenpaiProbability*input.pongTenpaiValue +
		result.checkoutProbability*input.checkoutValue +
		unresolved*input.unresolvedValue - result.missDiscardCost - result.opponentTax
	return result
}
