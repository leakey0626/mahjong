package bot

import (
	"context"
	"reflect"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

func TestShapeDingquePreservesConnectedSuit(t *testing.T) {
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4),
		tilesOf(constant.SuitTiao, 1, 4, 7, 9),
		tilesOf(constant.SuitTong, 1, 2, 3, 4, 4),
	)
	config := DefaultConfig()
	legacy := config
	legacy.EnableShapeDingque = false
	engine := NewEngine(nil, legacy)
	observed := Observation{Phase: constant.HandPhaseDingque, OwnTiles: hand}
	decision, err := engine.Decide(context.Background(), observed)
	if err != nil || decision.Suit != constant.SuitWan {
		t.Fatalf("legacy dingque = %+v, %v", decision, err)
	}
	engine = NewEngine(nil, config)
	for _, tiles := range [][]entity.Tile{hand, append(append([]entity.Tile(nil), hand...), tile(constant.SuitTong, 6))} {
		observed.OwnTiles = tiles
		decision, err = engine.Decide(context.Background(), observed)
		if err != nil || decision.Kind != TaskKindDingque || decision.Suit != constant.SuitTiao {
			t.Fatalf("shape dingque with %d tiles = %+v, %v", len(tiles), decision, err)
		}
	}
}

func TestSmartExchangeEnumeratesLegalChoices(t *testing.T) {
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 9),
		tilesOf(constant.SuitTiao, 1, 1, 1, 5),
		tilesOf(constant.SuitTong, 1, 4, 7, 8, 9),
	)
	observed := Observation{
		HandId:            "opening",
		Phase:             constant.HandPhaseExchange,
		Seat:              1,
		DealerSeat:        0,
		ExchangeDirection: constant.ExchangeNext,
		OwnTiles:          hand,
	}
	config := DefaultConfig()
	config.Budget.Deterministic = true
	mechanical := config
	mechanical.EnableSmartExchange = false
	fallback, err := NewEngine(nil, mechanical).Decide(context.Background(), observed)
	if err != nil || fallback.Kind != TaskKindExchange || fallback.ExchangeTiles != [constant.ExchangeTileCount]entity.Tile(entity.SmallestSuitExchange(hand)) {
		t.Fatalf("mechanical exchange = %+v, %v", fallback, err)
	}
	engine := NewEngine(nil, config)
	decision, err := engine.Decide(context.Background(), observed)
	if err != nil || decision.Kind != TaskKindExchange || decision == fallback {
		t.Fatalf("smart exchange = %+v, %v (mechanical %+v)", decision, err, fallback)
	}
	remaining := hand
	for _, tile := range decision.ExchangeTiles {
		if tile.Suit != decision.ExchangeTiles[0].Suit {
			t.Fatalf("mixed exchange: %v", decision.ExchangeTiles)
		}
		var found bool
		remaining, found = removeOneTile(remaining, tile)
		if !found {
			t.Fatalf("exchange exceeded available copies of %v", tile)
		}
	}
	repeated, err := engine.Decide(context.Background(), observed)
	if err != nil || repeated != decision {
		t.Fatalf("repeated exchange = %+v, %v, want %+v", repeated, err, decision)
	}
}

func TestIncomingExchangeSampleBudget(t *testing.T) {
	observation := Observation{
		HandId:            "exchange-budget",
		Phase:             constant.HandPhaseExchange,
		Seat:              1,
		DealerSeat:        0,
		ExchangeDirection: constant.ExchangeNext,
	}
	config := DefaultConfig()
	config.Budget.Deterministic = true
	config.Budget.ExchangeSamples = 0
	session := decisionSession{engine: NewEngine(nil, config), observation: observation, ctx: context.Background()}
	baseline := session.sampleIncomingExchange()
	if len(baseline) != 8 {
		t.Fatalf("legacy exchange samples = %d, want 8", len(baseline))
	}
	config.Budget.ExchangeSamples = 24
	session.engine = NewEngine(nil, config)
	configured := session.sampleIncomingExchange()
	if len(configured) != 24 || !reflect.DeepEqual(configured[:len(baseline)], baseline) {
		t.Fatalf("configured exchange samples = %v, want 24 samples starting with %v", configured, baseline)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	session.ctx = ctx
	if got := session.sampleIncomingExchange(); len(got) != 0 {
		t.Fatalf("canceled exchange samples = %v, want none", got)
	}
	config.Budget.ExchangeSamples = -1
	if err := config.Validate(); err == nil {
		t.Fatal("negative exchange sample budget should fail validation")
	}
}
