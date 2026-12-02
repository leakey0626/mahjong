package bot

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

type parityTile struct {
	Suit string `json:"suit"`
	Rank int    `json:"rank"`
}

func (tile parityTile) id() (int, bool) {
	suit := 0
	switch tile.Suit {
	case "wan":
		suit = 0
	case "tiao":
		suit = 1
	case "tong":
		suit = 2
	default:
		return 0, false
	}
	if tile.Rank < 1 || tile.Rank > 9 {
		return 0, false
	}
	return suit*9 + tile.Rank - 1, true
}

func (tile parityTile) entity() (entity.Tile, bool) {
	id, ok := tile.id()
	if !ok {
		return entity.Tile{}, false
	}
	return entity.Tile{Suit: constant.Suit(id/9 + 1), Rank: constant.Rank(id%9 + 1)}, true
}

type parityMeld struct {
	Kind     string       `json:"kind"`
	Tiles    []parityTile `json:"tiles"`
	FromSeat *int         `json:"from_seat"`
}

type paritySeat struct {
	Won         bool         `json:"won"`
	DingqueSuit *string      `json:"dingque_suit"`
	TileCount   *int         `json:"tile_count"`
	Melds       []parityMeld `json:"melds"`
}

type parityDiscard struct {
	Seat    int        `json:"seat"`
	Tile    parityTile `json:"tile"`
	TurnSeq int        `json:"turn_seq"`
}

type parityClaim struct {
	FromSeat  int        `json:"from_seat"`
	Tile      parityTile `json:"tile"`
	RobKong   bool       `json:"rob_kong"`
	AfterKong bool       `json:"after_kong"`
}

type parityWin struct {
	Tile     parityTile `json:"tile"`
	SelfDraw bool       `json:"self_draw"`
	RobKong  bool       `json:"rob_kong"`
	FromSeat int        `json:"from_seat"`
}

type parityAction struct {
	Kind       string       `json:"kind"`
	Tiles      []parityTile `json:"tiles"`
	Suit       *string      `json:"suit"`
	Tile       *parityTile  `json:"tile"`
	Multiplier int          `json:"multiplier"`
}

type parityObservation struct {
	Seat              int             `json:"seat"`
	WallRemaining     int             `json:"wall_remaining"`
	TurnSeq           int             `json:"turn_seq"`
	OwnTiles          []parityTile    `json:"own_tiles"`
	OwnDrawn          *parityTile     `json:"own_drawn"`
	OwnAfterKong      bool            `json:"own_after_kong"`
	DiscardHistory    []parityDiscard `json:"discard_history"`
	Discards          [][]parityTile  `json:"discards"`
	Seats             []paritySeat    `json:"seats"`
	Claim             *parityClaim    `json:"claim"`
	Wins              []parityWin     `json:"wins"`
	ExchangeDirection string          `json:"exchange_direction"`
	OwnSentTiles      []parityTile    `json:"own_sent_tiles"`
}

type parityRequest struct {
	Version     string            `json:"version"`
	Task        string            `json:"task"`
	Actions     []parityAction    `json:"actions"`
	Observation parityObservation `json:"observation"`
}

type parityEntry struct {
	Request     parityRequest `json:"request"`
	ActionIndex int           `json:"action_index"`
}

var parityKindNames = map[string]policyKind{
	"exchange":       policyKindExchange,
	"dingque":        policyKindDingque,
	"discard":        policyKindDiscard,
	"hu":             policyKindHu,
	"pass":           policyKindPass,
	"pong":           policyKindPong,
	"exposed_kong":   policyKindExposedKong,
	"concealed_kong": policyKindConcealedKong,
	"added_kong":     policyKindAddedKong,
}

var parityMeldKinds = map[string]constant.MeldKind{
	"pong":           constant.MeldKindPong,
	"exposed_kong":   constant.MeldKindKongExposed,
	"concealed_kong": constant.MeldKindKongConcealed,
	"added_kong":     constant.MeldKindKongAdded,
}

func paritySuitID(suit string) (int, bool) {
	switch suit {
	case "wan":
		return 0, true
	case "tiao":
		return 1, true
	case "tong":
		return 2, true
	}
	return 0, false
}

func parityObservationFrom(source parityObservation) (Observation, error) {
	observation := Observation{Seat: source.Seat, WallRemaining: source.WallRemaining, TurnSeq: int64(source.TurnSeq)}
	for index := 0; index < constant.SeatCount; index++ {
		observation.SeatDingqueSuit[index] = constant.Suit(-1)
	}
	for _, tile := range source.OwnTiles {
		converted, ok := tile.entity()
		if !ok {
			return Observation{}, fmt.Errorf("invalid own tile %+v", tile)
		}
		observation.OwnTiles = append(observation.OwnTiles, converted)
	}
	if source.OwnDrawn != nil {
		converted, ok := source.OwnDrawn.entity()
		if !ok {
			return Observation{}, fmt.Errorf("invalid drawn tile %+v", source.OwnDrawn)
		}
		observation.OwnDrawn = &converted
	}
	observation.OwnAfterKong = source.OwnAfterKong
	for _, discard := range source.DiscardHistory {
		converted, ok := discard.Tile.entity()
		if !ok {
			return Observation{}, fmt.Errorf("invalid history tile %+v", discard.Tile)
		}
		observation.DiscardHistory = append(observation.DiscardHistory, entity.Discard{
			Seat: discard.Seat, Tile: converted, TurnSeq: int64(discard.TurnSeq),
		})
	}
	for seat := 0; seat < len(source.Discards) && seat < constant.SeatCount; seat++ {
		for _, tile := range source.Discards[seat] {
			converted, ok := tile.entity()
			if !ok {
				return Observation{}, fmt.Errorf("invalid river tile %+v", tile)
			}
			observation.Discards[seat] = append(observation.Discards[seat], converted)
		}
	}
	if len(source.Seats) != constant.SeatCount {
		return Observation{}, fmt.Errorf("expected four seats, got %d", len(source.Seats))
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		player := source.Seats[seat]
		observation.Won[seat] = player.Won
		if player.TileCount != nil {
			observation.TileCounts[seat] = *player.TileCount
		} else {
			observation.TileCounts[seat] = -1
		}
		if player.DingqueSuit != nil {
			suit, ok := paritySuitID(*player.DingqueSuit)
			if !ok {
				return Observation{}, fmt.Errorf("invalid dingque suit %q", *player.DingqueSuit)
			}
			observation.SeatDingqueSuit[seat] = constant.Suit(suit + 1)
		}
		for _, meld := range player.Melds {
			kind, ok := parityMeldKinds[meld.Kind]
			if !ok {
				return Observation{}, fmt.Errorf("invalid meld kind %q", meld.Kind)
			}
			converted := entity.Meld{Kind: kind, FromSeat: -1}
			if meld.FromSeat != nil {
				converted.FromSeat = *meld.FromSeat
			}
			for _, tile := range meld.Tiles {
				entityTile, ok := tile.entity()
				if !ok {
					return Observation{}, fmt.Errorf("invalid meld tile %+v", tile)
				}
				converted.Tiles = append(converted.Tiles, entityTile)
			}
			observation.Melds[seat] = append(observation.Melds[seat], converted)
		}
	}
	observation.OwnMelds = observation.Melds[source.Seat]
	for _, win := range source.Wins {
		converted, ok := win.Tile.entity()
		if !ok {
			return Observation{}, fmt.Errorf("invalid win tile %+v", win.Tile)
		}
		observation.Wins = append(observation.Wins, entity.Win{
			FromSeat: win.FromSeat, Tile: converted, SelfDraw: win.SelfDraw, RobKong: win.RobKong,
		})
	}
	if source.Claim != nil {
		tile, ok := source.Claim.Tile.entity()
		if !ok {
			return Observation{}, fmt.Errorf("invalid claim tile %+v", source.Claim.Tile)
		}
		observation.CurrentClaimWindow = &ObservedClaimWindow{
			FromSeat: source.Claim.FromSeat, Tile: tile,
			AfterKong: source.Claim.AfterKong, RobKong: source.Claim.RobKong,
		}
	}
	switch source.ExchangeDirection {
	case "next":
		observation.ExchangeDirection = constant.ExchangeNext
	case "opposite":
		observation.ExchangeDirection = constant.ExchangeOpposite
	case "previous":
		observation.ExchangeDirection = constant.ExchangePrevious
	}
	for _, tile := range source.OwnSentTiles {
		converted, ok := tile.entity()
		if !ok {
			return Observation{}, fmt.Errorf("invalid sent tile %+v", tile)
		}
		observation.OwnSentTiles = append(observation.OwnSentTiles, converted)
	}
	return observation, nil
}

func parityActionsFrom(source []parityAction) ([]policyAction, error) {
	actions := make([]policyAction, len(source))
	for index, action := range source {
		kind, ok := parityKindNames[action.Kind]
		if !ok {
			return nil, fmt.Errorf("invalid action kind %q", action.Kind)
		}
		converted := policyAction{kind: kind, a: -1, b: -1, c: -1, multiplier: action.Multiplier}
		switch kind {
		case policyKindExchange:
			ids := make([]int, 0, len(action.Tiles))
			for _, tile := range action.Tiles {
				id, ok := tile.id()
				if !ok {
					return nil, fmt.Errorf("invalid exchange tile %+v", tile)
				}
				ids = append(ids, id)
			}
			if len(ids) != 3 {
				return nil, fmt.Errorf("invalid exchange action with %d tiles", len(ids))
			}
			sort.Ints(ids)
			converted.a, converted.b, converted.c = ids[0], ids[1], ids[2]
		case policyKindDingque:
			if action.Suit == nil {
				return nil, fmt.Errorf("dingque action without suit")
			}
			suit, ok := paritySuitID(*action.Suit)
			if !ok {
				return nil, fmt.Errorf("invalid dingque suit %q", *action.Suit)
			}
			converted.a = suit
		default:
			if action.Tile != nil {
				id, ok := action.Tile.id()
				if !ok {
					return nil, fmt.Errorf("invalid action tile %+v", action.Tile)
				}
				converted.a = id
			}
		}
		actions[index] = converted
	}
	return actions, nil
}

func parityEventsFrom(source parityRequest, observation Observation, task policyTask, weights *weightSet) []policyEvent {
	if len(observation.DiscardHistory) > 0 {
		return policyEventsFrom(observation)
	}
	readRivers := weights[weightReadThreat] > 0 || weights[weightReadWall] > 0 ||
		weights[weightReadRelease] > 0 || weights[weightReadAvoidance] > 0
	readSelfDraw := weights[weightSelfDrawMaxMultiplier] > 0 && weights[weightSelfDrawRead] > 0
	hasHu := false
	for _, action := range source.Actions {
		if action.Kind == "hu" {
			hasHu = true
			break
		}
	}
	if !readRivers && !(readSelfDraw && task == policyTaskTurn && hasHu) {
		return nil
	}
	var events []policyEvent
	for seat := 0; seat < len(observation.Discards) && seat < constant.SeatCount; seat++ {
		for _, tile := range observation.Discards[seat] {
			id, ok := policyTileID(tile)
			if ok {
				events = append(events, policyEvent{seat: seat, tile: id, turn: -1})
			}
		}
	}
	return events
}

func TestArenaParityCorpus(t *testing.T) {
	path := os.Getenv("MAHJONG_PARITY_CORPUS")
	if path == "" {
		t.Skip("set MAHJONG_PARITY_CORPUS to a captured arena request corpus")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open corpus: %v", err)
	}
	defer file.Close()

	config := DefaultConfig()
	if profile := os.Getenv("MAHJONG_PARITY_PROFILE"); profile != "" {
		data, err := os.ReadFile(profile)
		if err != nil {
			t.Fatalf("read profile: %v", err)
		}
		if err := json.Unmarshal(data, &config); err != nil {
			t.Fatalf("parse profile: %v", err)
		}
	}
	if err := config.Validate(); err != nil {
		t.Fatalf("invalid profile: %v", err)
	}
	weights := config.weights()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 1<<20), 1<<26)
	total := 0
	mismatches := 0
	byTask := map[string]int{}
	mismatchByTask := map[string]int{}
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var entry parityEntry
		if err := json.Unmarshal(line, &entry); err != nil {
			t.Fatalf("parse corpus line %d: %v", total+1, err)
		}
		request := entry.Request
		task, ok := map[string]policyTask{
			"exchange": policyTaskExchange, "dingque": policyTaskDingque,
			"turn": policyTaskTurn, "claim": policyTaskClaim,
		}[request.Task]
		if !ok {
			t.Fatalf("invalid task %q", request.Task)
		}
		observation, err := parityObservationFrom(request.Observation)
		if err != nil {
			t.Fatalf("line %d: %v", total+1, err)
		}
		actions, err := parityActionsFrom(request.Actions)
		if err != nil {
			t.Fatalf("line %d: %v", total+1, err)
		}
		chosen := 0
		if len(actions) > 1 {
			position, err := policyPositionFrom(observation, task)
			if err != nil {
				t.Fatalf("line %d: %v", total+1, err)
			}
			events := parityEventsFrom(request, observation, task, &weights)
			chosen = newPolicy(&position, events, &weights).decide(actions)
		}
		total++
		byTask[request.Task]++
		if chosen != entry.ActionIndex {
			mismatches++
			mismatchByTask[request.Task]++
			if mismatchByTask[request.Task] <= 5 {
				t.Errorf("line %d task=%s seat=%d wall=%d turn=%d: got %d (%s) want %d (%s), actions=%d",
					total, request.Task, request.Observation.Seat, request.Observation.WallRemaining,
					request.Observation.TurnSeq, chosen, request.Actions[chosen].Kind,
					entry.ActionIndex, request.Actions[entry.ActionIndex].Kind, len(actions))
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read corpus: %v", err)
	}
	t.Logf("decisions=%d mismatches=%d byTask=%v mismatchByTask=%v", total, mismatches, byTask, mismatchByTask)
	if mismatches > 0 {
		t.Fatalf("%d/%d decisions differ from the arena reference", mismatches, total)
	}
}
