package discardroutepreservation

import "testing"

func TestShapeRankingUsesPairAndTripletWeights(t *testing.T) {
	tuned := defaultWeights()
	baseline := tuned
	baseline[weightPairs] = baselinePairsWeight
	baseline[weightTripletFollow] = baselineTripletFollowWeight
	pairs := baseline
	pairs[weightPairs] = tuned[weightPairs]
	triplets := baseline
	triplets[weightTripletFollow] = tuned[weightTripletFollow]

	cases := []struct {
		name          string
		shape         int
		boostPairs    bool
		boostTriplets bool
	}{
		{name: "standard", shape: shapeStandard},
		{name: "flush", shape: shapeFlush},
		{name: "triplets", shape: shapeTriplets, boostTriplets: true},
		{name: "pure triplets", shape: shapePureTriplets, boostTriplets: true},
		{name: "seven pairs", shape: shapeSevenPairs, boostPairs: true},
		{name: "dragon pairs", shape: shapeDragonPairs, boostPairs: true},
		{name: "pure seven pairs", shape: shapePureSevenPairs, boostPairs: true},
		{name: "pure dragon pairs", shape: shapePureDragonPairs, boostPairs: true},
	}
	basePolicy := policy{weights: &baseline}
	pairsPolicy := policy{weights: &pairs}
	tripletsPolicy := policy{weights: &triplets}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var forecasts [shapeCount]float64
			forecasts[test.shape] = 1
			base := basePolicy.shapeRankingBonus(forecasts, 1, false)
			withPairs := pairsPolicy.shapeRankingBonus(forecasts, 1, false)
			withTriplets := tripletsPolicy.shapeRankingBonus(forecasts, 1, false)
			if withPairs < base || (withPairs > base) != test.boostPairs {
				t.Errorf("pairs bonus = %v, baseline = %v, want boost %t", withPairs, base, test.boostPairs)
			}
			if withTriplets < base || (withTriplets > base) != test.boostTriplets {
				t.Errorf("triplets bonus = %v, baseline = %v, want boost %t", withTriplets, base, test.boostTriplets)
			}
		})
	}
}
