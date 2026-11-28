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
	Seats          []SeatView
	Hand           *HandView
	TableEnded     bool
	Config         *entity.TableConfig
	Events         []Event
}

// SeatView 是牌桌座位的公开信息。
type SeatView struct {
	SeatIndex    int
	UserId       int64
	Nickname     string
	Avatar       string
	IsBot        bool
	PendingLeave bool
	Status       constant.SeatStatus
	DingqueSuit  constant.Suit
	HasDingque   bool
}

// DiscardView 是一条公开弃牌。
type DiscardView struct {
	SeatIndex int
	Tile      Tile
	TurnSeq   int64
	Forced    bool
}

// HandPlayerView 是其他玩家在一手牌中的公开信息，永远不含具体手牌。
type HandPlayerView struct {
	SeatIndex   int
	UserId      int64
	Nickname    string
	Avatar      string
	IsBot       bool
	TileCount   int
	DingqueSuit constant.Suit
	HasDingque  bool
	IsDealer    bool
	IsActing    bool
}

// ClaimWindowView 是碰/杠/胡窗口，本期预留。
type ClaimWindowView struct {
	HandId   string
	FromSeat int
	Tile     Tile
	Options  []ClaimOption
	Deadline int64
}

// HandView 是一手牌的视图；MyTiles 与 MyDrawnTile 只对本人填充。
type HandView struct {
	HandId          string
	Phase           constant.HandPhase
	DealerSeat      int
	ActingSeat      int
	Deadline        int64
	DingqueDeadline int64
	WallRemaining   int
	Discards        [constant.SeatCount][]Tile
	LastDiscard     *DiscardView
	MyTiles         []Tile
	MyDrawnTile     *Tile
	Players         []HandPlayerView
	Settlement      *Settlement
	ClaimWindow     *ClaimWindowView
}
