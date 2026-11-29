package entity

import "mahjong/src/constant"

// Hand 是一手牌（一局）的运行时状态。
type Hand struct {
	Id                  string
	Phase               constant.HandPhase
	Wall                *Wall
	DealerSeat          int
	ActingSeat          int
	Deadline            int64
	DingqueDeadline     int64
	ExchangeDeadline    int64
	ExchangeDirection   constant.ExchangeDirection
	Players             map[int]*HandPlayer
	Discards            [constant.SeatCount][]Tile
	LastDiscard         *Discard
	Actions             []Action
	TurnSeq             int64
	StartTime           int64
	EndTime             int64
	EndReason           constant.HandEndReason
	ClaimSeq            int64
	ClaimWindow         *ClaimWindow
	TurnOptions         []ClaimOption
	TurnOptionsDeadline int64
	Wins                []Win
	WinTiles            []Tile
	ScoreLedger         []ScoreTransfer
	AfterKongSeat       int
}

// ClearTurnOptions 结束本次自摸或杠的选择窗口。
func (h *Hand) ClearTurnOptions() {
	h.TurnOptions = nil
	h.TurnOptionsDeadline = 0
}

// HandPlayer 是某个座位在这一手牌中的私有状态。
type HandPlayer struct {
	UserId        int64
	IsBot         bool
	Tiles         []Tile
	DingqueSuit   constant.Suit
	HasDingque    bool
	ExchangeTiles []Tile
	ReceivedTiles []Tile
	LastDrawn     *Tile
	Melds         []Meld
	Won           bool
}

// Discard 是一条弃牌记录。
type Discard struct {
	Seat    int
	Tile    Tile
	TurnSeq int64
	Forced  bool
	At      int64
}

// Action 是一条已发生的动作；定缺只填 Suit，出牌只填 Tile。
type Action struct {
	Seat    int
	Kind    constant.ActionKind
	Suit    constant.Suit
	Tile    Tile
	Forced  bool
	TurnSeq int64
	At      int64
}

// PlayerAt 返回座位在这一手牌中的状态，不存在返回 nil。
func (h *Hand) PlayerAt(seat int) *HandPlayer {
	if h == nil || seat < 0 || seat >= constant.SeatCount {
		return nil
	}
	return h.Players[seat]
}

// DingquePending 报告是否还有座位未定缺。
func (h *Hand) DingquePending() bool {
	for seat := 0; seat < constant.SeatCount; seat++ {
		player := h.Players[seat]
		if player != nil && !player.HasDingque {
			return true
		}
	}
	return false
}

// TileCount 返回所有座位手牌总数。
func (h *Hand) TileCount() int {
	total := 0
	for _, player := range h.Players {
		if player != nil {
			total += len(player.Tiles)
		}
	}
	return total
}

// DiscardCount 返回所有弃牌总数。
func (h *Hand) DiscardCount() int {
	total := 0
	for seat := 0; seat < constant.SeatCount; seat++ {
		total += len(h.Discards[seat])
	}
	return total
}

// MeldTileCount 返回所有副露中的实体牌总数。
func (h *Hand) MeldTileCount() int {
	total := 0
	for _, player := range h.Players {
		if player == nil {
			continue
		}
		for _, meld := range player.Melds {
			total += len(meld.Tiles)
		}
	}
	return total
}

// NextActiveSeat 从 after 开始按座位序找到下一个未胡座位，找不到返回 -1。
func (h *Hand) NextActiveSeat(after int) int {
	for offset := 1; offset <= constant.SeatCount; offset++ {
		seat := (after + offset) % constant.SeatCount
		player := h.PlayerAt(seat)
		if player != nil && !player.Won {
			return seat
		}
	}
	return -1
}

// HasDingqueTiles 报告座位是否仍持有定缺花色的牌（含副露）。
func (h *Hand) HasDingqueTiles(seat int) bool {
	player := h.PlayerAt(seat)
	if player == nil || !player.HasDingque {
		return false
	}
	for _, tile := range player.Tiles {
		if tile.Suit == player.DingqueSuit {
			return true
		}
	}
	for _, meld := range player.Melds {
		for _, tile := range meld.Tiles {
			if tile.Suit == player.DingqueSuit {
				return true
			}
		}
	}
	return false
}

// MeldCount 返回座位的副露总数。
func (h *Hand) MeldCount(seat int) int {
	player := h.PlayerAt(seat)
	if player == nil {
		return 0
	}
	return len(player.Melds)
}

// ExposedMeldCount 返回座位的明副露数，暗杠不计入。
func (h *Hand) ExposedMeldCount(seat int) int {
	player := h.PlayerAt(seat)
	if player == nil {
		return 0
	}
	count := 0
	for _, meld := range player.Melds {
		if meld.Kind != constant.MeldKindKongConcealed {
			count++
		}
	}
	return count
}

// WonCount 返回已胡座位数。
func (h *Hand) WonCount() int {
	count := 0
	for seat := 0; seat < constant.SeatCount; seat++ {
		if player := h.PlayerAt(seat); player != nil && player.Won {
			count++
		}
	}
	return count
}

// FindMeld 返回座位指定牌的第一副副露与下标。
func (h *Hand) FindMeld(seat int, tile Tile, kind constant.MeldKind) (int, *Meld) {
	player := h.PlayerAt(seat)
	if player == nil {
		return -1, nil
	}
	for index := range player.Melds {
		meld := &player.Melds[index]
		if meld.Kind != kind || len(meld.Tiles) == 0 {
			continue
		}
		if meld.Tiles[0].Equal(tile) {
			return index, meld
		}
	}
	return -1, nil
}
