package botprofile

import (
	"testing"

	"mahjong/src/constant"
)

func TestIdentities(t *testing.T) {
	want := []struct {
		name   string
		avatar string
		tier   constant.BotTier
	}{
		{"团子", "golden-dog", constant.BotTierS},
		{"猫咪", "telescope-cat", constant.BotTierS},
		{"鹅", "pointing-penguin", constant.BotTierS},
		{"噜噜", "orange-plush", constant.BotTierA},
		{"小猪", "pig-with-fish", constant.BotTierA},
		{"犇犇", "cow-handshake", constant.BotTierA},
		{"小鹅", "scarf-penguin", constant.BotTierB},
		{"小灰", "smiling-gray-cat", constant.BotTierB},
		{"小黄", "thinking-face", constant.BotTierB},
	}
	store := New()
	list := store.List()
	if len(list) != len(want) {
		t.Fatalf("identities = %d, want %d", len(list), len(want))
	}
	for index, bot := range list {
		expected := want[index]
		if bot.BotID != int64(index+1) || bot.Name != expected.name || bot.Avatar != expected.avatar || bot.Tier != expected.tier {
			t.Fatalf("bot %d = %+v, want %+v", index+1, bot, expected)
		}
		if profile := store.ByUserId(BotUserId(bot.BotID)); profile != bot {
			t.Fatalf("lookup bot %d = %+v", bot.BotID, profile)
		}
	}
}
