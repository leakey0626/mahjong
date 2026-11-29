package botprofile

import (
	"testing"

	"mahjong/src/constant"
)

func TestIdentities(t *testing.T) {
	want := []string{"团子", "猫咪", "鹅"}
	avatars := []string{"golden-dog", "telescope-cat", "pointing-penguin"}
	identities := Identities()
	if len(identities) != len(want) {
		t.Fatalf("identities = %d, want %d", len(identities), len(want))
	}
	for index, bot := range identities {
		if bot.Name != want[index] {
			t.Fatalf("bot %d name = %q, want %q", bot.BotID, bot.Name, want[index])
		}
		if bot.Avatar != avatars[index] {
			t.Fatalf("bot %d avatar = %q, want %q", bot.BotID, bot.Avatar, avatars[index])
		}
		if bot.BotID != int64(index+1) {
			t.Fatalf("bot %d has id %d", index, bot.BotID)
		}
		store := New()
		if profile := store.ByUserId(BotUserId(bot.BotID)); profile == nil || profile.Name != want[index] {
			t.Fatalf("lookup bot %d = %+v", bot.BotID, profile)
		}
	}
	if len(Identities()) != constant.MaxSystemBots {
		t.Fatalf("expected %d bots", constant.MaxSystemBots)
	}
	for _, oldName := range []string{"小满", "阿竹", "老井"} {
		for _, bot := range Identities() {
			if bot.Name == oldName {
				t.Fatalf("stale bot name %q", oldName)
			}
		}
	}
}
