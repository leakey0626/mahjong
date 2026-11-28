package botprofile_test

import (
	"testing"

	"mahjong/src/constant"
	"mahjong/src/manager/dal/botprofile"
)

func TestStoreIdentities(t *testing.T) {
	store := botprofile.New()
	list := store.List()
	if len(list) != constant.MaxSystemBots {
		t.Fatalf("bot count = %d, want %d", len(list), constant.MaxSystemBots)
	}
	for botId := int64(1); botId <= constant.MaxSystemBots; botId++ {
		bot := store.ByBotId(botId)
		if bot == nil || bot.BotID != botId {
			t.Fatalf("bot %d = %+v", botId, bot)
		}
		if bot.Name == "" || bot.Avatar == "" {
			t.Fatalf("bot %d missing name/avatar: %+v", botId, bot)
		}
		userId := botprofile.BotUserId(botId)
		if userId != constant.BotUserIDBase+botId {
			t.Fatalf("bot %d user id = %d", botId, userId)
		}
		if store.ByUserId(userId) != bot {
			t.Fatalf("user id %d does not map back to bot %d", userId, botId)
		}
	}

	if store.ByBotId(0) != nil || store.ByBotId(constant.MaxSystemBots+1) != nil {
		t.Fatal("unknown bot id should return nil")
	}
	if store.ByUserId(100) != nil {
		t.Fatal("human user id should not map to a bot")
	}
	if store.ByUserId(constant.BotUserIDBase+100) != nil {
		t.Fatal("unknown bot user id should return nil")
	}

	var nilStore *botprofile.Store
	if nilStore.ByBotId(1) != nil || nilStore.ByUserId(constant.BotUserIDBase+1) != nil || nilStore.List() != nil {
		t.Fatal("nil store should return nil profiles")
	}
}
