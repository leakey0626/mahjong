package value

import "mahjong/src/constant"

// ClaimOption 是规则引擎给出的一个可执行鸣牌选项。
type ClaimOption struct {
	Kind     constant.ClaimKind
	Tile     Tile
	FromSeat int
}
