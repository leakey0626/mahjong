package discardroutepreservation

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
	weightPairs
	weightWinEV
	weightExchangeGift
	weightExchangeRoute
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
	weightEVExposureEdge
	weightTerminalPoints
	weightEarlyPongTempo
	weightEarlyPongKong
	weightEarlyPongFanGate
	weightEarlyPongClosedGuard
	weightFan3Wait
	weightReadWall
	weightOpeningRoutes
	weightRouteLookahead
	weightRouteActions
	weightPongFollowup
	weightKongReceipts
	weightWaitReceipts
	weightReadStock
	weightSelfDrawMaxMultiplier
	weightSelfDrawMinWall
	weightSelfDrawMargin
	weightSelfDrawRead
	weightSettlementScale
	weightSettlementDiscount
	weightKongEdge
	weightKongReplacement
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
	score        float64
	distance     int
	copies       float64
	discard      int
	shapeBonus   float64
	tripletValue float64
	bigHandValue float64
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

const policyWorst = -1000.0
