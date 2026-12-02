package bot

type policyKind int

const (
	policyKindExchange policyKind = iota
	policyKindDingque
	policyKindDiscard
	policyKindHu
	policyKindPass
	policyKindPong
	policyKindExposedKong
	policyKindConcealedKong
	policyKindAddedKong
)

type policyTask int

const (
	policyTaskExchange policyTask = iota
	policyTaskDingque
	policyTaskTurn
	policyTaskClaim
)

type policyWeight int

const (
	weightDistance policyWeight = iota
	weightAcceptance
	weightWaits
	weightLookahead
	weightFan
	weightPure
	weightDefense
	weightPongValue
	weightKongValue
	weightVoid
	weightDepth
	weightExpected
	weightEndgame
	weightProjectWait
	weightSettlementPoints
	weightPairs
	weightWinEV
	weightExchangeGift
	weightExchangeRoute
	weightExchangeRollout
	weightExchangeReceiver
	weightTripletOpen
	weightTripletFollow
	weightEVOwn
	weightEVClaims
	weightEVAdvance
	weightEVEdge
	weightEVRisk
	weightEVShape
	weightEVMinWall
	weightEVMaxWall
	weightEVModel
	weightEVExposureEdge
	weightTerminalPoints
	weightEarlyPongTempo
	weightEarlyPongKong
	weightEarlyPongFanGate
	weightEarlyPongClosedGuard
	weightFan3Wait
	weightExchangePairs
	weightKongTempo
	weightReadThreat
	weightReadWall
	weightReadRelease
	weightOpeningRoutes
	weightRouteLookahead
	weightRouteActions
	weightPongFollowup
	weightKongReceipts
	weightWaitReceipts
	weightReadStock
	weightValueCandidates
	weightReadAvoidance
	weightValueCandidateGuard
	weightAllowRonAfterPass
	weightSelfDrawMaxMultiplier
	weightSelfDrawMinWall
	weightSelfDrawMargin
	weightSelfDrawRead
	weightSettlementModel
	weightSettlementScale
	weightSettlementDiscount
	weightPassThreatMargin
	weightKongEdge
	weightKongLinear
	weightKongReplacement
	weightKongRob
	weightDefenseFuture
	weightDefenseHighFan
	weightThreatPosture
	weightCount
)

type weightSet [weightCount]float64

type policyAction struct {
	kind       policyKind
	a          int
	b          int
	c          int
	multiplier int
}

type policyEvent struct {
	seat int
	tile int
	turn int
}

type policyPlayer struct {
	won            int
	voidSuit       int
	meldCount      int
	concealedCount int
	meldTiles      [4]int
	meldKinds      [4]int
}

type policyPosition struct {
	hand             arenaCounts
	publicTiles      arenaCounts
	players          [4]policyPlayer
	task             policyTask
	seat             int
	wall             int
	turn             int
	claimFrom        int
	drawn            int
	afterKong        int
	specialClaim     int
	exchangeOffset   int
	exchangeRetained arenaCounts
	afterPong        int
}

type policyAcceptance struct {
	mask       uint32
	copies     float64
	fan        float64
	payout     float64
	fan3Copies float64
	winRate    float64
	pointsRate float64
}

type policyValue struct {
	score    float64
	distance int
	copies   float64
	discard  int
}

type policyNetPlan struct {
	index    int
	next     int
	riskTile int
	ordinary policyValue
	hand     handState
}

type policyRouteValue struct {
	points   float64
	majorWin float64
}

type policyUpgradePattern int

const (
	upgradePatternReady policyUpgradePattern = iota
	upgradePatternFlush
	upgradePatternTriplets
	upgradePatternSevenPairs
)

type policyUpgradeRoute struct {
	pattern policyUpgradePattern
	suit    int
}

func (route policyUpgradeRoute) accepts(tile int) bool {
	return route.suit < 0 || tile/9 == route.suit
}

func (route policyUpgradeRoute) complete(hand *handState) bool {
	switch route.pattern {
	case upgradePatternReady:
		return true
	case upgradePatternFlush:
		return hand.codes[(route.suit+1)%3] == 0 && hand.codes[(route.suit+2)%3] == 0
	case upgradePatternSevenPairs:
		return hand.melds == 0 && hand.pairs == 7
	default:
		pairs := 0
		for tile := 0; tile < 27; tile++ {
			count := hand.tiles[tile]
			if count == 2 {
				pairs++
			}
			if count != 0 && count != 2 && count != 3 {
				return false
			}
		}
		return pairs == 1
	}
}

type policyOpportunityChoices struct {
	indices    [2]int
	priorities [2]float64
}

func newPolicyOpportunityChoices() policyOpportunityChoices {
	return policyOpportunityChoices{
		indices:    [2]int{-1, -1},
		priorities: [2]float64{policyWorst, policyWorst},
	}
}

func (choices *policyOpportunityChoices) consider(index int, ranks [2]float64) {
	for rank := 0; rank < 2; rank++ {
		if ranks[rank] > choices.priorities[rank] {
			choices.indices[rank] = index
			choices.priorities[rank] = ranks[rank]
		}
	}
}

type policyExchangeSample struct {
	received     [3]int
	sourceHand   arenaCounts
	futureStock  arenaCounts
	future       [22]int
	receiverKeep handState
}

const policyWorst = -1000.0
