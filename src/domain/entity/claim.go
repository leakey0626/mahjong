package entity

import "mahjong/src/constant"

// Meld 是一副已亮出的碰或杠。
type Meld struct {
	Kind     constant.MeldKind
	Tiles    []Tile
	FromSeat int
}

// ClaimOption 是规则引擎给出的一个可执行鸣牌选项。
type ClaimOption struct {
	Kind       constant.ClaimKind
	Tile       Tile
	FromSeat   int
	Fans       []FanItem
	FanTotal   int64
	Multiplier int64
}

// ClaimResponse 是某个座位在鸣牌窗口中的选择。
type ClaimResponse struct {
	Seat int
	Kind constant.ClaimKind
	Tile Tile
}

// ClaimWindow 是一次出牌或补杠后等待所有可鸣牌座位响应的窗口。
type ClaimWindow struct {
	Id        string
	FromSeat  int
	Tile      Tile
	TurnSeq   int64
	AfterKong bool
	RobKong   bool
	Deadline  int64
	Eligible  []int
	Options   map[int][]ClaimOption
	Responses map[int]ClaimResponse
}

// FanItem 是一种番型的名称与番数。
type FanItem struct {
	Name string
	Fan  int64
}

// Win 是一次胡牌的完整记录。
type Win struct {
	Seat       int
	FromSeat   int
	Tile       Tile
	SelfDraw   bool
	RobKong    bool
	AfterKong  bool
	LastTile   bool
	Fans       []FanItem
	FanTotal   int64
	Multiplier int64
	Payers     []int
	At         int64
}

// ScoreTransfer 是一笔从 FromSeat 转给 ToSeat 的分数。
type ScoreTransfer struct {
	FromSeat int
	ToSeat   int
	Amount   int64
	Kind     constant.ScoreKind
}
