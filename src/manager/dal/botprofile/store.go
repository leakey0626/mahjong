package botprofile

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

// Store 是只读的系统机器人档案。
type Store struct {
	byBotId  map[int64]*entity.SystemBot
	byUserId map[int64]*entity.SystemBot
}

// Identities 返回 3 只系统机器人的固定身份，用于初始化 system_bots 表。
func Identities() []*entity.SystemBot {
	return []*entity.SystemBot{
		{BotID: 1, Name: "团子", Avatar: "golden-dog"},
		{BotID: 2, Name: "猫咪", Avatar: "telescope-cat"},
		{BotID: 3, Name: "鹅", Avatar: "pointing-penguin"},
	}
}

// New 返回内置机器人档案表。
func New() *Store {
	store := &Store{
		byBotId:  make(map[int64]*entity.SystemBot, constant.MaxSystemBots),
		byUserId: make(map[int64]*entity.SystemBot, constant.MaxSystemBots),
	}
	for _, bot := range Identities() {
		store.byBotId[bot.BotID] = bot
		store.byUserId[BotUserId(bot.BotID)] = bot
	}
	return store
}

// BotUserId 返回机器人身份的登录 ID。
func BotUserId(botId int64) int64 {
	return constant.BotUserIDBase + botId
}

// ByBotId 按机器人编号查询，未知编号返回 nil。
func (s *Store) ByBotId(botId int64) *entity.SystemBot {
	if s == nil {
		return nil
	}
	return s.byBotId[botId]
}

// ByUserId 按机器人用户 ID 查询，真人 ID 返回 nil。
func (s *Store) ByUserId(userId int64) *entity.SystemBot {
	if s == nil || userId < constant.BotUserIDBase {
		return nil
	}
	return s.byUserId[userId]
}

// List 返回全部系统机器人身份。
func (s *Store) List() []*entity.SystemBot {
	if s == nil {
		return nil
	}
	result := make([]*entity.SystemBot, 0, len(s.byBotId))
	for _, bot := range Identities() {
		if current := s.byBotId[bot.BotID]; current != nil {
			result = append(result, current)
		}
	}
	return result
}
