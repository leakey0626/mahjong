package botprofile

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

// 固定编号用于数据库档案和牌桌命令。
const (
	BotIDTuanzi       int64 = 1
	BotIDCat          int64 = 2
	BotIDGoose        int64 = 3
	BotIDLulu         int64 = 4
	BotIDPig          int64 = 5
	BotIDBenben       int64 = 6
	BotIDLittleGoose  int64 = 7
	BotIDLittleGray   int64 = 8
	BotIDLittleYellow int64 = 9
)

// Store 是只读的系统机器人档案。
type Store struct {
	byBotId  map[int64]*entity.SystemBot
	byUserId map[int64]*entity.SystemBot
}

// Identities 返回系统机器人的固定身份，用于初始化 system_bots 表。
func Identities() []*entity.SystemBot {
	return []*entity.SystemBot{
		{BotID: BotIDTuanzi, Name: "团子", Avatar: "golden-dog", Tier: constant.BotTierS},
		{BotID: BotIDCat, Name: "猫咪", Avatar: "telescope-cat", Tier: constant.BotTierS},
		{BotID: BotIDGoose, Name: "鹅", Avatar: "pointing-penguin", Tier: constant.BotTierS},
		{BotID: BotIDLulu, Name: "噜噜", Avatar: "orange-plush", Tier: constant.BotTierA},
		{BotID: BotIDPig, Name: "小猪", Avatar: "pig-with-fish", Tier: constant.BotTierA},
		{BotID: BotIDBenben, Name: "犇犇", Avatar: "cow-handshake", Tier: constant.BotTierA},
		{BotID: BotIDLittleGoose, Name: "小鹅", Avatar: "scarf-penguin", Tier: constant.BotTierB},
		{BotID: BotIDLittleGray, Name: "小灰", Avatar: "smiling-gray-cat", Tier: constant.BotTierB},
		{BotID: BotIDLittleYellow, Name: "小黄", Avatar: "thinking-face", Tier: constant.BotTierB},
	}
}

// New 返回内置机器人档案表。
func New() *Store {
	identities := Identities()
	store := &Store{
		byBotId:  make(map[int64]*entity.SystemBot, len(identities)),
		byUserId: make(map[int64]*entity.SystemBot, len(identities)),
	}
	for _, bot := range identities {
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
