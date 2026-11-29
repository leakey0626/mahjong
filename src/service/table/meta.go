package table

import (
	"mahjong/src/constant"
	"mahjong/src/domain/value"
)

// Meta 是牌桌列表读取的只读快照。
type Meta struct {
	value.TableSummary
	closing bool
	players [constant.SeatCount]value.TablePlayerSummary
}
