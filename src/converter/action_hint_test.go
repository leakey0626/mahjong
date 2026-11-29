package converter

import (
	"encoding/json"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/protocol/httpapi"
)

func TestToActionHintDTO(t *testing.T) {
	view := &value.TableView{Hand: &value.HandView{HandId: "h1"}}
	if hint := ToTableView(view).Hand.ActionHint; hint != nil {
		t.Fatalf("empty hand view carries a hint: %+v", hint)
	}

	tile := entity.Tile{Suit: constant.SuitTiao, Rank: 5}
	claim := &value.ActionHintView{
		Task:      constant.HintTaskClaim,
		Tile:      &tile,
		ClaimKind: constant.ClaimKindPong,
		WindowId:  "w1",
		TurnSeq:   7,
	}
	data, err := json.Marshal(toActionHintDTO(claim))
	if err != nil {
		t.Fatal(err)
	}
	const wantClaim = `{"task":3,"tile":{"suit":2,"rank":5},"claim_kind":1,"window_id":"w1","turn_seq":7}`
	if string(data) != wantClaim {
		t.Fatalf("claim hint = %s, want %s", data, wantClaim)
	}

	view.Hand.ActionHint = claim
	if hint := ToTableView(view).Hand.ActionHint; hint == nil || hint.Task != int64(constant.HintTaskClaim) ||
		hint.Tile == nil || *hint.Tile != (httpapi.TileDTO{Suit: int64(constant.SuitTiao), Rank: 5}) {
		t.Fatalf("hand view did not carry the claim hint: %+v", hint)
	}

	exchange := &value.ActionHintView{
		Task: constant.HintTaskExchange,
		Tiles: []value.Tile{
			{Suit: constant.SuitWan, Rank: 1},
			{Suit: constant.SuitWan, Rank: 2},
			{Suit: constant.SuitWan, Rank: 3},
		},
	}
	data, err = json.Marshal(toActionHintDTO(exchange))
	if err != nil {
		t.Fatal(err)
	}
	const wantExchange = `{"task":4,"tiles":[{"suit":1,"rank":1},{"suit":1,"rank":2},{"suit":1,"rank":3}]}`
	if string(data) != wantExchange {
		t.Fatalf("exchange hint = %s, want %s", data, wantExchange)
	}

	dingque := &value.ActionHintView{Task: constant.HintTaskDingque, Suit: constant.SuitWan}
	data, err = json.Marshal(toActionHintDTO(dingque))
	if err != nil {
		t.Fatal(err)
	}
	const wantDingque = `{"task":1,"suit":1}`
	if string(data) != wantDingque {
		t.Fatalf("dingque hint = %s, want %s", data, wantDingque)
	}
}
