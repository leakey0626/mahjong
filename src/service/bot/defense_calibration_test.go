package bot

import (
	"context"
	"math"
	"testing"
)

func TestDefenseCalibrationAppliesOnlyToUncertainLosses(t *testing.T) {
	var model DefenseCalibration
	model.Scales[1][2] = 2
	for _, test := range []struct {
		wall        int
		probability float64
		points      float64
		want        float64
	}{
		{21, 0.25, 8, 2},
		{20, 0.25, 7, 1.75},
		{20, 0.25, 8, 4},
		{9, 0.25, 8, 4},
		{8, 0.25, 8, 2},
		{20, 0.25, 16, 4},
		{20, 0, 8, 0},
		{20, 1, 8, 8},
	} {
		got := model.ExpectedLoss(test.wall, DiscardDefenseForecast{Probability: test.probability, Points: test.points})
		if got != test.want {
			t.Errorf("wall %d, probability %v, points %v: got %v, want %v", test.wall, test.probability, test.points, got, test.want)
		}
	}
}

func TestCalibratedDiscardSearchUsesSameForecastAsFitting(t *testing.T) {
	observation := discardSearchObservation()
	discard := observation.OwnTiles[0]
	config := DefaultConfig()
	forecasts, err := PredictDiscardDefense(config, observation, discard)
	if err != nil {
		t.Fatal(err)
	}
	model := DefenseCalibration{
		Scales: [4][4]float64{
			{0.8, 0.9, 1.1, 1.2},
			{0.9, 1.1, 1.3, 1.6},
			{1.5, 1.4, 2.3, 1.4},
			{1.2, 1.4, 0.8, 0.9},
		},
	}
	var expectedRaw, expectedCalibrated float64
	for _, forecast := range forecasts {
		expectedRaw += forecast.Probability * forecast.Points
		expectedCalibrated += model.ExpectedLoss(observation.WallRemaining, forecast)
	}
	if expectedRaw <= 0 || expectedRaw == expectedCalibrated {
		t.Fatalf("fixture did not distinguish raw (%v) and calibrated (%v) risk", expectedRaw, expectedCalibrated)
	}

	engine := NewCalibratedDiscardSearchEngine(config, model)
	position, err := policyPositionFrom(observation, policyTaskTurn)
	if err != nil {
		t.Fatal(err)
	}
	p := newPolicy(&position, policyEventsFrom(observation), &engine.weights)
	p.calibratedDanger = &calibratedDiscardDanger{model: engine.defenseCalibration}
	p.initializeNetWorld()
	id, _ := policyTileID(discard)
	search := discardSearch{policy: p}
	if got := search.danger(id); math.Abs(got-config.EVRisk*expectedCalibrated) > 1e-12 {
		t.Errorf("search danger = %v, want %v", got, config.EVRisk*expectedCalibrated)
	}
	if got := p.netDanger[id]; math.Abs(got-expectedRaw) > 1e-12 {
		t.Errorf("legacy danger = %v, want %v", got, expectedRaw)
	}

	claim := policyClaimObservation()
	ctx := context.Background()
	want, err := NewDiscardSearchEngine(config, true).Decide(ctx, claim)
	if err != nil {
		t.Fatal(err)
	}
	got, err := engine.Decide(ctx, claim)
	if err != nil || got != want {
		t.Fatalf("claim: got %+v (%v), want %+v", got, err, want)
	}
}
