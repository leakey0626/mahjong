package discardroutepreservation

const (
	baselinePairsWeight         = 0.75
	baselineTripletFollowWeight = 1.15
)

// defaultWeights builds on arena-v7-route-preservation with a stronger hand-building preference.
func defaultWeights() weightSet {
	return weightSet{
		weightDistance:              1.13,
		weightAcceptance:            0.51,
		weightWaits:                 0.61,
		weightLookahead:             0.36,
		weightFan:                   1.25,
		weightPure:                  2.55,
		weightDefense:               0.26,
		weightPongValue:             -0.19,
		weightKongValue:             0.6,
		weightVoid:                  0.24,
		weightDepth:                 2.0,
		weightExpected:              1.0,
		weightEndgame:               1.02,
		weightProjectWait:           0.33,
		weightPairs:                 0.95,
		weightWinEV:                 1.25,
		weightExchangeGift:          1.0,
		weightExchangeRoute:         0.11,
		weightTripletOpen:           1.02,
		weightTripletFollow:         1.95,
		weightEVOwn:                 1,
		weightEVClaims:              1,
		weightEVAdvance:             1,
		weightEVEdge:                0.82,
		weightEVRisk:                1.06,
		weightEVShape:               0.83,
		weightEVMinWall:             8,
		weightEVMaxWall:             35.0,
		weightEVExposureEdge:        0.52,
		weightTerminalPoints:        1,
		weightEarlyPongTempo:        0.42,
		weightEarlyPongKong:         1.65,
		weightEarlyPongFanGate:      0.65,
		weightEarlyPongClosedGuard:  1,
		weightFan3Wait:              1.25,
		weightReadWall:              0.25,
		weightOpeningRoutes:         0.8,
		weightRouteLookahead:        2.0,
		weightRouteActions:          0.55,
		weightPongFollowup:          0.65,
		weightKongReceipts:          1.0,
		weightWaitReceipts:          1.0,
		weightReadStock:             1,
		weightSelfDrawMaxMultiplier: 4,
		weightSelfDrawMinWall:       40,
		weightSelfDrawMargin:        1.0,
		weightSelfDrawRead:          0.55,
		weightSettlementScale:       0.7,
		weightSettlementDiscount:    1.25,
		weightKongEdge:              0.85,
		weightKongReplacement:       1.2,
	}
}
