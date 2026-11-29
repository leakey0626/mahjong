package value

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

// TableView 是发给单个观察者的完整牌桌视图，私有信息已按观察者过滤。
type TableView struct {
	Seq            int64
	NextCommandSeq int64
	ServerTime     int64
	TableId        string
	Status         constant.TableStatus
	Phase          constant.HandPhase
	HostSeat       int
	HostUserId     int64
	MySeat         int
	SpectatorSeat  *int
	Seats          []SeatView
	Hand           *HandView
	PreHand        *PreHandView
	TableClosing   bool
	TableEnded     bool
	Config         *entity.TableConfig
	MyCoins        *int64
	Events         []Event

	AvatarGiftCooldownMS int64
}

// PreHandView 是发牌前的公开掷骰状态。
type PreHandView struct {
	HandId               string
	Stage                constant.PreHandStage
	DealerSeat           int
	RollingSeat          int
	Rolling              bool
	AnimationRemainingMS int64
	Round                int
	Deadline             int64
	Rolls                []entity.DiceRoll
	ExchangeDirection    *constant.ExchangeDirection
}

// SeatView 是牌桌座位的公开信息。
type SeatView struct {
	SeatIndex    int
	UserId       int64
	Nickname     string
	Avatar       string
	IsBot        bool
	PendingLeave bool
	Ready        bool
	Status       constant.SeatStatus
	DingqueSuit  constant.Suit
	HasDingque   bool
	SessionDelta int64
}

// DiscardView 是一条公开弃牌。
type DiscardView struct {
	SeatIndex int
	Tile      Tile
	TurnSeq   int64
	Forced    bool
}

// MeldView 是一副公开副露。
type MeldView struct {
	Kind     constant.MeldKind
	Tiles    []entity.Tile
	FromSeat int
}

// HandPlayerView 是其他玩家在一手牌中的公开信息，永远不含具体手牌。
type HandPlayerView struct {
	SeatIndex     int
	UserId        int64
	Nickname      string
	Avatar        string
	IsBot         bool
	TileCount     int
	DingqueSuit   constant.Suit
	HasDingque    bool
	HasExchanged  bool
	IsDealer      bool
	IsActing      bool
	IsWon         bool
	Melds         []MeldView
	RevealedTiles []entity.Tile
}

// ClaimWindowView 是碰/杠/胡窗口；Options 只对观察者本人且尚未响应时填充。
type ClaimWindowView struct {
	HandId     string
	WindowId   string
	FromSeat   int
	Tile       Tile
	TurnSeq    int64
	RobKong    bool
	Deadline   int64
	Options    []ClaimOption
	Responded  bool
	MyResponse constant.ClaimKind
}

// ScoreboardEntry 是一名玩家在本手中的实时分数。
type ScoreboardEntry struct {
	SeatIndex int
	Delta     int64
}

// ActionHintView 是当前行动真人的私有打法建议，只附在本人视图上。
type ActionHintView struct {
	Task      constant.HintTask
	Suit      constant.Suit
	Tiles     []Tile
	Tile      *Tile
	ClaimKind constant.ClaimKind
	WindowId  string
	TurnSeq   int64
}

// HandView 是一手牌的视图；MyTiles 与 MyDrawnTile 对本人或当前观战视角填充。
type HandView struct {
	HandId              string
	Phase               constant.HandPhase
	DealerSeat          int
	ActingSeat          int
	Deadline            int64
	DingqueDeadline     int64
	ExchangeDeadline    int64
	WallRemaining       int
	Discards            [constant.SeatCount][]Tile
	LastDiscard         *DiscardView
	MyTiles             []Tile
	MyDrawnTile         *Tile
	MyExchangeTiles     []Tile
	MyReceivedTiles     []Tile
	Players             []HandPlayerView
	Settlement          *Settlement
	ClaimWindow         *ClaimWindowView
	Wins                []Win
	TurnOptions         []ClaimOption
	TurnOptionsDeadline int64
	Scoreboard          []ScoreboardEntry
	ActionHint          *ActionHintView
}
