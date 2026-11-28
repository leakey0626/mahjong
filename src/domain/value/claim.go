package value

import "mahjong/src/domain/entity"

// ClaimOption 是规则引擎给出的一个可执行鸣牌选项。
type ClaimOption = entity.ClaimOption

// ClaimWindow 是一次出牌或补杠后等待所有可鸣牌座位响应的窗口。
type ClaimWindow = entity.ClaimWindow

// FanItem 是一种番型的名称与番数。
type FanItem = entity.FanItem

// Win 是一次胡牌的完整记录。
type Win = entity.Win

// ScoreTransfer 是一笔分数转账。
type ScoreTransfer = entity.ScoreTransfer

// ClaimInput 是规则引擎计算鸣牌选项时的上下文。
type ClaimInput struct {
	FromSeat  int
	Tile      entity.Tile
	AfterKong bool
	RobKong   bool
}

// WinInput 是规则引擎判定一次胡牌的上下文。
type WinInput struct {
	FromSeat  int
	Tile      entity.Tile
	SelfDraw  bool
	RobKong   bool
	AfterKong bool
	LastTile  bool
}
