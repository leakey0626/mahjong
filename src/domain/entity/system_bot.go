package entity

import "mahjong/src/constant"

// SystemBot 是平台内置的机器人身份。
type SystemBot struct {
	BotID  int64
	Name   string
	Avatar string
	Tier   constant.BotTier
	Base
}
