package discardroutepreservation

import (
	"context"
	"math"

	"mahjong/src/constant"
	"mahjong/src/service/bot"
)

type dingqueSettlementPlan struct {
	hand       handState
	opening    float64
	clearDraws float64
}

type dingqueSettlementValue struct {
	rank, receipts float64
	samplePoints   []float64
}

const dingqueShortDrawWeight = 0.60

func (p *policy) chooseSettlementDingque(ctx context.Context, actions []policyAction, observation bot.Observation) int {
	incumbent := p.decide(actions)
	stock, ok := p.receivedDingqueStock(ctx, observation)
	if !ok || p.active == 0 || ctx.Err() != nil {
		return incumbent
	}
	firstDiscard := observation.DealerSeat == observation.Seat && len(observation.OwnTiles) == constant.HandSize+1
	reference := p.makeDingqueSettlementPlan(actions[incumbent].a, &stock, firstDiscard)
	type contender struct {
		index int
		plan  dingqueSettlementPlan
	}
	var shortlist [constant.SuitCount - 1]contender
	count := 0
	for index, action := range actions {
		if index == incumbent {
			continue
		}
		plan := p.makeDingqueSettlementPlan(action.a, &stock, firstDiscard)
		if p.voidTiles(&plan.hand) > p.voidTiles(&reference.hand) ||
			plan.hand.distance() > reference.hand.distance()+1 ||
			plan.opening < reference.opening-0.65 {
			continue
		}
		shortlist[count] = contender{index: index, plan: plan}
		count++
	}
	if count == 0 {
		return incumbent
	}

	const (
		maxOwnDraws = 9
		samples     = 32
		switchGain  = 0.06
	)
	ownDraws := min(maxOwnDraws, (observation.WallRemaining+p.active)/(p.active+1))
	draws := newDingqueDrawSamples(&stock, ownDraws, samples)
	if len(draws) == 0 {
		return incumbent
	}
	referenceValue := p.priceDingqueSettlementPlan(ctx, &reference, &stock, firstDiscard, draws)
	best, bestRank := incumbent, referenceValue.rank+switchGain
	for _, option := range shortlist[:count] {
		if ctx.Err() != nil {
			return incumbent
		}
		value := p.priceDingqueSettlementPlan(ctx, &option.plan, &stock, firstDiscard, draws)
		if value.rank <= bestRank {
			continue
		}
		receiptGain := value.receipts - referenceValue.receipts
		if receiptGain < 0 ||
			receiptGain < dingqueShortDrawWeight*dingqueDrawStandardError(value.samplePoints, referenceValue.samplePoints) {
			continue
		}
		best, bestRank = option.index, value.rank
	}
	if ctx.Err() != nil {
		return incumbent
	}
	return best
}

func (p *policy) makeDingqueSettlementPlan(suit int, stock *receivedDingqueStock, firstDiscard bool) dingqueSettlementPlan {
	hand := p.hand
	hand.setVoid(suit)
	missing := max(0, p.voidTiles(&hand)-arenaIntOf(firstDiscard))
	return dingqueSettlementPlan{
		hand:       hand,
		opening:    p.receivedDingqueValue(&hand, stock, firstDiscard),
		clearDraws: expectedDingqueClearanceDraws(missing, stock.total, stock.total-stock.suitMass[suit]),
	}
}

func (p *policy) priceDingqueSettlementPlan(ctx context.Context, plan *dingqueSettlementPlan,
	stock *receivedDingqueStock, firstDiscard bool, draws [][]int) dingqueSettlementValue {
	routes := p.forecastDingqueRoutes(&plan.hand, stock, plan.clearDraws)
	arrival := p.forecastDingqueOwnDraw(ctx, &plan.hand, stock, firstDiscard, draws)

	// The two forecasts overlap, since a sampled self-draw can follow one of
	// the same routes. Blend their receipts instead of paying for both.
	receipts := dingqueShortDrawWeight*arrival.points + (1-dingqueShortDrawWeight)*routes.points
	priorRoute := p.openingRouteBonus(&plan.hand, plan.hand.distance(), &stock.drawable)
	return dingqueSettlementValue{
		rank:         plan.opening - 0.45*priorRoute + 0.45*math.Log1p(receipts) + 0.15*arrival.readyRate,
		receipts:     receipts,
		samplePoints: arrival.samplePoints,
	}
}

// The route estimate is fixed for the two hands. Sampling uncertainty comes
// from comparing their actual payouts on the same hypothetical draw sequence.
func dingqueDrawStandardError(candidate, reference []float64) float64 {
	if len(candidate) < 2 || len(candidate) != len(reference) {
		return math.Inf(1)
	}
	var sum, squares float64
	for index, points := range candidate {
		difference := points - reference[index]
		sum += difference
		squares += difference * difference
	}
	count := float64(len(candidate))
	return math.Sqrt(max(0, squares-sum*sum/count) / (count * (count - 1)))
}
