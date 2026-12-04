package constant

const (
	SeatCount     = 4
	WallSize      = 108
	HandSize      = 13
	CopiesPerTile = 4
	SuitCount     = 3
	RankMin       = 1
	RankMax       = 9

	BotUserIDBase int64 = 1_000_000_000_000
)

// BotTier 是系统机器人的评级。
type BotTier string

const (
	BotTierS BotTier = "S"
	BotTierA BotTier = "A"
	BotTierB BotTier = "B"
)

// 对局各阶段的固定时限，单位为秒。
const (
	DiceTimeoutSeconds     = 15
	ExchangeTimeoutSeconds = 60
	DingqueTimeoutSeconds  = 30
	DiscardTimeoutSeconds  = 60
	ClaimTimeoutSeconds    = 30
)

// Suit 是麻将花色：1 万、2 条、3 筒。
type Suit int64

const (
	SuitNone Suit = 0
	SuitWan  Suit = 1
	SuitTiao Suit = 2
	SuitTong Suit = 3
)

// Valid 报告花色是否在万/条/筒范围内。
func (s Suit) Valid() bool {
	return s >= SuitWan && s <= SuitTong
}

// Rank 是点数 1-9。
type Rank int64

// Valid 报告点数是否在 1-9 范围内。
func (r Rank) Valid() bool {
	return r >= RankMin && r <= RankMax
}
