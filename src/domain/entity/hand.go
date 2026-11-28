package entity

import "mahjong/src/constant"

// Hand 是一手牌（一局）的运行时状态。
type Hand struct {
	Id              string
	Phase           constant.HandPhase
	Wall            *Wall
	DealerSeat      int
	ActingSeat      int
	Deadline        int64
	DingqueDeadline int64
	Players         map[int]*HandPlayer
	Discards        [constant.SeatCount][]Tile
	LastDiscard     *Discard
	Actions         []Action
	TurnSeq         int64
	StartTime       int64
	EndTime         int64
	EndReason       constant.HandEndReason
}

// HandPlayer 是某个座位在这一手牌中的私有状态。
type HandPlayer struct {
	UserId      int64
	IsBot       bool
	Tiles       []Tile
	DingqueSuit constant.Suit
	HasDingque  bool
	LastDrawn   *Tile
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
