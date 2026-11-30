package botprofile

import "testing"

func TestIdentities(t *testing.T) {
	want := []string{"团子", "猫咪", "鹅", "噜噜", "小猪", "犇犇"}
	avatars := []string{"golden-dog", "telescope-cat", "pointing-penguin", "orange-plush", "pig-with-fish", "cow-handshake"}
	identities := Identities()
	store := New()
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
		if profile := store.ByUserId(BotUserId(bot.BotID)); profile == nil || profile.Name != want[index] {
			t.Fatalf("lookup bot %d = %+v", bot.BotID, profile)
		}
	}
	for _, oldName := range []string{"小满", "阿竹", "老井"} {
		for _, bot := range Identities() {
			if bot.Name == oldName {
				t.Fatalf("stale bot name %q", oldName)
			}
		}
	}
}
