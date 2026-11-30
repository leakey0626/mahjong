package bot

import "mahjong/src/constant"

func (e *Engine) suitSupplyFactors(observation Observation) [constant.SuitCount + 1]float64 {
	var factors [constant.SuitCount + 1]float64
	for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
		factors[suit] = 1
	}
	if !e.config.EnableSuitSupply || observation.WallRemaining <= 0 {
		return factors
	}
	wall := observation.WallRemaining
	limit := e.config.SuitSupplyCap
	if limit < 1 {
		limit = 1
	}
	for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
		lacking, other := 0, 0
		for seat := 0; seat < constant.SeatCount; seat++ {
			if seat == observation.Seat || observation.Won[seat] {
				continue
			}
			size := observation.TileCounts[seat]
			if size <= 0 {
				size = constant.HandSize - 3*len(observation.Melds[seat])
			}
			if observation.SeatHasDingque[seat] && observation.SeatDingqueSuit[seat] == suit {
				lacking += size
			} else {
				other += size
			}
		}
		if lacking == 0 {
			continue
		}
		raw := 1 + float64(lacking)/float64(wall+other)
		relation := 1 + e.config.SuitSupplyScale*(raw-1)
		if relation < 1 {
			relation = 1
		}
		if relation > limit {
			relation = limit
		}
		factors[suit] = relation
	}
	return factors
}
