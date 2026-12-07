package discardroutepreservation

import "testing"

func TestDingqueRouteCompletionPricedAfterClearance(t *testing.T) {
	if chance, _ := dingqueRouteCompletion(2, 1, 2, 1); chance != 0.5 {
		t.Fatalf("one setup draw before clearance must remain useful, got %g", chance)
	}
	if chance, _ := dingqueRouteCompletion(1, 1, 2, 2); chance != 0 {
		t.Fatalf("the last clearance draw cannot also win, got %g", chance)
	}
	if chance, payerMass := dingqueRouteCompletion(1, 0.5, 2, 1); chance != 0.5 || payerMass != 0.25 {
		t.Fatalf("only the final draw is eligible, got win chance %g and payer mass %g", chance, payerMass)
	}
}

func TestDingqueRouteForecastUsesLiveStockAndDoesNotAddPatterns(t *testing.T) {
	position := policyPosition{wall: 4}
	p := policy{position: &position, active: 3}
	hand := handState{tiles: arenaCounts{0: 2, 1: 2, 3: 2, 4: 2, 6: 2, 7: 2, 8: 1}}
	hand.codes = arenaEncode(hand.tiles)
	hand.setVoid(2)
	stock := receivedDingqueStock{drawable: arenaCounts{8: 1, 9: 1}, mass: [27]float64{8: 1}, total: 1}
	forecast := p.forecastDingqueRoutes(&hand, &stock, 0)
	if forecast.probability != 1 || forecast.points != 96 {
		t.Fatalf("expected one pure seven-pairs self-draw, got %+v", forecast)
	}
	stock.mass[8], stock.mass[9] = 0, 1
	if forecast := p.forecastDingqueRoutes(&hand, &stock, 0); forecast.points != 0 || forecast.probability != 0 {
		t.Fatalf("zero-weight winning tile must not pay, got %+v", forecast)
	}
}
