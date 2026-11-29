package value

import "mahjong/src/constant"

// TableSummary 是牌桌列表中的一项，读取时不阻塞牌桌 actor。
type TableSummary struct {
	TableId       string
	Status        constant.TableStatus
	Phase         constant.HandPhase
	SeatCount     int
	HumanCount    int
	BotCount      int
	WallRemaining int
	HostSeat      int
	HostUserId    int64
	CreatedAt     int64
	Joinable      bool
	Players       []TablePlayerSummary
}

// TablePlayerSummary 是房间列表中某个已占座位的公开资料。
type TablePlayerSummary struct {
	SeatIndex int
	UserId    int64
	Nickname  string
	Avatar    string
	IsBot     bool
}

// CreateTableOptions 是开桌参数。
type CreateTableOptions struct {
	BotCount int
}

// ViewQueryParam 是查询牌桌视图的入参。
type ViewQueryParam struct {
	UserId        int64
	TableId       string
	SinceSeq      int64
	Snapshot      bool
	SpectatorSeat *int // -1 selects a random occupied seat.
}

// TableEndView 是牌桌关闭后保留一段时间的墓碑视图。
type TableEndView struct {
	TableId        string
	Seq            int64
	NextCommandSeq int64
	ServerTime     int64
	Status         constant.TableStatus
	Phase          constant.HandPhase
	TableEnded     bool
	Views          map[int64]*TableView
}
