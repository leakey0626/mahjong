package bot

import (
	"math"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

// DiscardDefenseForecast is the unweighted risk of a discard for one seat.
// Points estimates the payout if that seat wins on the discard.
type DiscardDefenseForecast struct {
	Probability float64
	Points      float64
}

// DefenseCalibration scales expected payments by wall stage and estimated
// payout. A missing scale leaves the corresponding forecast unchanged.
type DefenseCalibration struct {
	Scales [4][4]float64 `json:"scales"`
}

// DefaultDiscardDefenseCalibration is fitted to actual discard payments on 600
// tables with seed 745839210682402937. The balanced engine uses it to correct
// the search's explicit discard losses.
var DefaultDiscardDefenseCalibration = DefenseCalibration{
	Scales: [4][4]float64{
		{2.681767194117767, 3.124286148872996, 1.452244167465998, 1.019578272546512},
		{1.914257804070916, 2.1962915972785746, 1.5046401264069766, 1.2768597160259894},
		{1.2258764871187693, 1.4594995393267376, 1.1276100080399052, 2.286995773906427},
		{0.7315215758223109, 0.6454288229276978, 1.201327765111422, 0.9983623189468379},
	},
}

// DiscardDefenseBucket returns the wall-stage and payout indices shared by
// model fitting and online inference.
func DiscardDefenseBucket(wallRemaining int, estimatedPoints float64) (stage, severity int) {
	switch {
	case wallRemaining <= 8:
		stage = 0
	case wallRemaining <= 20:
		stage = 1
	case wallRemaining <= 35:
		stage = 2
	default:
		stage = 3
	}
	switch {
	case estimatedPoints < 4:
		severity = 0
	case estimatedPoints < 8:
		severity = 1
	case estimatedPoints < 16:
		severity = 2
	default:
		severity = 3
	}
	return stage, severity
}

// ExpectedLoss adjusts uncertain expected payments. Hard exclusions and known
// waits retain their original values.
func (c DefenseCalibration) ExpectedLoss(wallRemaining int, forecast DiscardDefenseForecast) float64 {
	loss := forecast.Probability * forecast.Points
	if loss <= 0 || forecast.Probability >= 1 {
		return loss
	}
	stage, severity := DiscardDefenseBucket(wallRemaining, forecast.Points)
	scale := c.Scales[stage][severity]
	if validDefenseScale(scale) {
		loss *= scale
	}
	return loss
}

func validDefenseScale(scale float64) bool {
	return scale > 0 && !math.IsInf(scale, 0)
}

func (c DefenseCalibration) hasAdjustments() bool {
	for _, stage := range c.Scales {
		for _, scale := range stage {
			if scale != 1 && validDefenseScale(scale) {
				return true
			}
		}
	}
	return false
}

type calibratedDiscardDanger struct {
	model  *DefenseCalibration
	points [27]float64
}

// PredictDiscardDefense returns the pre-action forecasts used by search for a
// legal ordinary discard. It uses only the observation available to the bot.
func PredictDiscardDefense(config Config, observation Observation, tile entity.Tile) ([constant.SeatCount]DiscardDefenseForecast, error) {
	var result [constant.SeatCount]DiscardDefenseForecast
	id, ok := policyTileID(tile)
	if !ok || !IsOrdinaryDiscardObservation(observation) {
		return result, ErrNoDecision
	}
	position, err := policyPositionFrom(observation, policyTaskTurn)
	if err != nil {
		return result, err
	}
	if position.hand[id] == 0 {
		return result, ErrNoDecision
	}
	if err := config.Validate(); err != nil {
		config = DefaultConfig()
	}
	weights := config.weights()
	p := newPolicy(&position, policyEventsFrom(observation), &weights)
	for seat := range result {
		risk := defenseRiskOf(&p.threat, seat, id)
		result[seat] = DiscardDefenseForecast{Probability: risk.probability, Points: risk.points}
	}
	return result, nil
}
