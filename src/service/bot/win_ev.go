package bot

import "math"

type arenaWinWait struct {
	copies        float64
	ronMultiplier float64
	releaseWeight float64
	ronOffer      float64
}

type arenaWinChoice struct {
	wall                int
	activeOpponents     int
	offer               float64
	readyThreat         float64
	discardRisk         float64
	aggressiveness      float64
	unseenTiles         int
	opponentsBeforeDraw int
	settlementPayout    float64
	allowRonAfterPass   bool
}

func takeOfferedRon(choice arenaWinChoice, waits []arenaWinWait) bool {
	waitCount := len(waits)
	if choice.aggressiveness <= 0 || choice.offer <= 0 || choice.offer > 4 || choice.wall < 12 ||
		choice.activeOpponents < 2 || choice.activeOpponents > 3 || waitCount <= 0 || waitCount > 27 {
		return true
	}

	horizon := min(choice.wall, 64)
	active := choice.activeOpponents
	unseen := float64(choice.wall + 12*active)
	if choice.unseenTiles > 0 {
		unseen = float64(choice.unseenTiles)
	}
	initialReady := arenaClamp(choice.readyThreat/float64(active), 0.02, 0.93)
	copies := 0.0
	drawPoints := 0.0
	var discardOffer [27]float64
	offerMass := 0.0
	for index := 0; index < waitCount; index++ {
		wait := waits[index]
		copies += wait.copies
		drawPoints += wait.copies * wait.ronMultiplier
		if wait.ronOffer >= 0 {
			discardOffer[index] = wait.ronOffer
		} else {
			discardOffer[index] = 0.58 * wait.copies * arenaClamp(wait.releaseWeight, 0.4, 1.9) / unseen
		}
		offerMass += discardOffer[index]
	}
	if copies < 2 {
		return true
	}

	drawChance := math.Min(0.4, 0.95*copies/unseen)
	drawPayout := 2 * drawPoints / copies
	releaseScale := 1.0
	if offerMass > 0.38 {
		releaseScale = 0.38 / offerMass
	}
	var previous [4][4][2]float64
	readyAtSettlement := math.Min(0.92, initialReady+0.025*float64(horizon))
	for opponents := 1; opponents <= active; opponents++ {
		drawSettlement := 0.64 * float64(opponents) * (1 - readyAtSettlement) * choice.settlementPayout
		for actor := 0; actor <= opponents; actor++ {
			previous[opponents][actor][0] = drawSettlement
			previous[opponents][actor][1] = drawSettlement
		}
	}

	passLock := 1
	if choice.allowRonAfterPass {
		passLock = 0
	}
	for draws := 1; draws <= horizon; draws++ {
		var current [4][4][2]float64
		ready := math.Min(0.92, initialReady+0.025*float64(horizon-draws))
		selfDrawChance := 0.009 + 0.082*ready
		selfDrawTax := 3.4 + 3.3*ready
		for opponents := 1; opponents <= active; opponents++ {
			otherDiscardWin := float64(opponents-1) * (0.005 + 0.038*ready)
			discardRisk := choice.discardRisk
			if discardRisk <= 0 {
				discardRisk = 0.04 + 0.22*ready
			}
			discardLoss := discardRisk * float64(opponents) / float64(active)
			loseOpponent := math.Min(0.25, discardLoss/4.7)
			onMiss := (1-loseOpponent)*previous[opponents][1][0] +
				loseOpponent*previous[opponents-1][1][0] - discardLoss
			selfDraw := drawChance*drawPayout*float64(opponents) + (1-drawChance)*onMiss
			current[opponents][0][0] = selfDraw
			current[opponents][0][1] = selfDraw
			for actor := 1; actor <= opponents; actor++ {
				next := actor + 1
				nextAfterWin := actor
				if actor == opponents {
					next = 0
					nextAfterWin = 0
				}
				for locked := 0; locked <= passLock; locked++ {
					afterRetirement := previous[opponents-1][nextAfterWin][locked]
					afterDiscard := previous[opponents][next][locked]
					continuation := afterDiscard
					if locked == 0 {
						afterPass := previous[opponents][next][passLock]
						for index := 0; index < waitCount; index++ {
							take := math.Max(waits[index].ronMultiplier, afterPass)
							continuation += releaseScale * discardOffer[index] * (take - afterDiscard)
						}
					}
					current[opponents][actor][locked] = (1-selfDrawChance-otherDiscardWin)*continuation +
						(selfDrawChance+otherDiscardWin)*afterRetirement -
						selfDrawChance*selfDrawTax - 0.025
				}
			}
		}
		previous = current
	}

	beforeDraw := arenaClampInt(choice.opponentsBeforeDraw, 0, active)
	nextActor := active + 1 - beforeDraw
	if beforeDraw == 0 {
		nextActor = 0
	}
	continuation := previous[active][nextActor][passLock]
	return choice.aggressiveness*continuation < choice.offer+0.20+0.05*choice.offer
}
