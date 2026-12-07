package discardroutepreservation

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"mahjong/src/domain/entity"
	"mahjong/src/service/bot"
)

func TestProtectedBigHandsKeepsProgressOnPairedReplay(t *testing.T) {
	// Observations come from identical-wall single-discard replays. Both
	// modes see the same public and own-hand state at each changed decision.
	data, err := os.ReadFile("testdata/big-hand-discard-replays.json")
	if err != nil {
		t.Fatal(err)
	}
	var replays []struct {
		Name        string
		Observation bot.Observation
		Finish      entity.Tile
		Protected   entity.Tile
	}
	if err := json.Unmarshal(data, &replays); err != nil {
		t.Fatal(err)
	}
	if len(replays) != 5 {
		t.Fatalf("got %d replay observations, want five", len(replays))
	}
	finish := newEngine(searchOptions{})
	protected := newEngine(searchOptions{expandBigHands: true})
	for _, replay := range replays {
		t.Run(replay.Name, func(t *testing.T) {
			for _, test := range []struct {
				name   string
				engine *Engine
				want   entity.Tile
			}{
				{"finish", finish, replay.Finish},
				{"protected", protected, replay.Protected},
			} {
				got, err := test.engine.Decide(context.Background(), replay.Observation)
				if err != nil || got.Kind != bot.TaskKindTurn || got.ClaimKind != 0 || got.Tile != test.want {
					t.Errorf("%s decision = %+v, %v; want discard %+v", test.name, got, err, test.want)
				}
			}
		})
	}
}
