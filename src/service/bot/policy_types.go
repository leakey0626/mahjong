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
}

type policyAcceptance struct {
	mask       uint32
	copies     float64
	fan        float64
	payout     float64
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

type policyExchangeSample struct {
	received     [3]int
	sourceHand   arenaCounts
	futureStock  arenaCounts
	future       [22]int
	receiverKeep handState
}

const policyWorst = -1000.0
