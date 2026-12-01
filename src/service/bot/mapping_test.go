package bot

import (
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

func mappingHand() []entity.Tile {
	return []entity.Tile{
		tile(constant.SuitWan, 1), tile(constant.SuitWan, 1), tile(constant.SuitWan, 2), tile(constant.SuitWan, 3),
		tile(constant.SuitTiao, 4), tile(constant.SuitTiao, 5), tile(constant.SuitTiao, 6),
		tile(constant.SuitTiao, 7), tile(constant.SuitTiao, 8),
		tile(constant.SuitTong, 1), tile(constant.SuitTong, 2), tile(constant.SuitTong, 3), tile(constant.SuitTong, 4),
	}
}

func mappingObservation() Observation {
	return Observation{
		Seat:              2,
		Phase:             constant.HandPhaseExchange,
		TurnSeq:           0,
		WallRemaining:     55,
		ExchangeDirection: constant.ExchangePrevious,
		OwnTiles:          mappingHand(),
		SeatDingqueSuit:   [constant.SeatCount]constant.Suit{0: constant.SuitTiao, 2: constant.SuitWan},
	}
}

func TestPolicyTileIDRoundTrip(t *testing.T) {
	for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
		for rank := 1; rank <= 9; rank++ {
			source := tile(suit, rank)
			id, ok := policyTileID(source)
			if !ok || id != (int(suit)-1)*9+rank-1 {
				t.Fatalf("tile %v mapped to %d/%v", source, id, ok)
			}
			if got := tileFromPolicyID(id); !got.Equal(source) {
				t.Fatalf("id %d mapped back to %v, want %v", id, got, source)
			}
		}
	}
	invalid := []entity.Tile{
		{Suit: constant.SuitNone, Rank: 1},
		{Suit: constant.SuitWan, Rank: 0},
		{Suit: constant.SuitWan, Rank: 10},
		{Suit: constant.SuitTong + 1, Rank: 1},
	}
	for _, source := range invalid {
		if _, ok := policyTileID(source); ok {
			t.Fatalf("invalid tile %v was accepted", source)
		}
	}
}

func TestPolicyEnumMapping(t *testing.T) {
	melds := []struct {
		kind constant.MeldKind
		want int
	}{
		{constant.MeldKindPong, 5},
		{constant.MeldKindKongExposed, 6},
		{constant.MeldKindKongConcealed, 7},
		{constant.MeldKindKongAdded, 8},
	}
	for _, test := range melds {
		got, ok := policyMeldKind(test.kind)
		if !ok || got != test.want {
			t.Fatalf("meld kind %d mapped to %d/%v, want %d", test.kind, got, ok, test.want)
		}
	}
	if _, ok := policyMeldKind(constant.MeldKind(0)); ok {
		t.Fatal("unknown meld kind was accepted")
	}

	offsets := []struct {
		direction constant.ExchangeDirection
		want      int
	}{
		{constant.ExchangeNext, 1},
		{constant.ExchangeOpposite, 2},
		{constant.ExchangePrevious, 3},
		{constant.ExchangeDirection(99), 0},
	}
	for _, test := range offsets {
		if got := policyExchangeOffset(test.direction); got != test.want {
			t.Fatalf("direction %d mapped to %d, want %d", test.direction, got, test.want)
		}
	}

	suits := []struct {
		suit constant.Suit
		want int
	}{
		{constant.SuitNone, -1},
		{constant.SuitWan, 0},
		{constant.SuitTiao, 1},
		{constant.SuitTong, 2},
		{constant.SuitTong + 1, -1},
	}
	for _, test := range suits {
		if got := policyVoidSuit(test.suit); got != test.want {
			t.Fatalf("void suit %d mapped to %d, want %d", test.suit, got, test.want)
		}
	}
}

func TestPolicyPositionFromTasks(t *testing.T) {
	base := mappingObservation()
	position, err := policyPositionFrom(base, policyTaskExchange)
	if err != nil {
		t.Fatalf("exchange position: %v", err)
	}
	if position.task != policyTaskExchange || position.seat != 2 || position.wall != 55 || position.turn != 0 {
		t.Fatalf("exchange position header = %+v", position)
	}
	if position.claimFrom != -1 || position.drawn != -1 || position.afterKong != 0 || position.specialClaim != 0 {
		t.Fatalf("exchange position defaults = %+v", position)
	}
	if position.exchangeOffset != 3 {
		t.Fatalf("exchange offset = %d, want 3", position.exchangeOffset)
	}
	sum := 0
	for _, count := range position.hand {
		sum += count
	}
	if sum != 13 || position.hand[0] != 2 || position.hand[1] != 1 || position.hand[21] != 1 {
		t.Fatalf("hand counts = %v", position.hand)
	}
	if position.players[0].voidSuit != 1 || position.players[1].voidSuit != -1 ||
		position.players[2].voidSuit != 0 || position.players[3].voidSuit != -1 {
		t.Fatalf("player void suits = %+v", position.players)
	}

	dingque, err := policyPositionFrom(base, policyTaskDingque)
	if err != nil || dingque.task != policyTaskDingque || dingque.seat != 2 {
		t.Fatalf("dingque position = %+v, err %v", dingque, err)
	}

	turn := base
	turn.Phase = constant.HandPhasePlaying
	drawn := tile(constant.SuitTong, 5)
	turn.OwnDrawn = &drawn
	turn.OwnAfterKong = true
	turnPosition, err := policyPositionFrom(turn, policyTaskTurn)
	if err != nil {
		t.Fatalf("turn position: %v", err)
	}
	if turnPosition.task != policyTaskTurn || turnPosition.drawn != 22 || turnPosition.afterKong != 1 {
		t.Fatalf("turn position = %+v", turnPosition)
	}

	claim := base
	claim.Phase = constant.HandPhaseClaiming
	claim.CurrentClaimWindow = &ObservedClaimWindow{FromSeat: 3, Tile: tile(constant.SuitWan, 5), RobKong: true}
	claimPosition, err := policyPositionFrom(claim, policyTaskClaim)
	if err != nil {
		t.Fatalf("claim position: %v", err)
	}
	if claimPosition.claimFrom != 3 || claimPosition.specialClaim != 1 {
		t.Fatalf("claim position = %+v", claimPosition)
	}

	claim.CurrentClaimWindow.RobKong = false
	claim.CurrentClaimWindow.AfterKong = true
	claimPosition, err = policyPositionFrom(claim, policyTaskClaim)
	if err != nil || claimPosition.specialClaim != 1 {
		t.Fatalf("after-kong claim position = %+v, err %v", claimPosition, err)
	}

	claim.CurrentClaimWindow.AfterKong = false
	claimPosition, err = policyPositionFrom(claim, policyTaskClaim)
	if err != nil || claimPosition.specialClaim != 0 {
		t.Fatalf("ordinary claim position = %+v, err %v", claimPosition, err)
	}
}

func TestPolicyPositionFromRejectsInvalid(t *testing.T) {
	claimBase := mappingObservation()
	claimBase.Phase = constant.HandPhaseClaiming
	claimBase.CurrentClaimWindow = &ObservedClaimWindow{FromSeat: 3, Tile: tile(constant.SuitWan, 5)}

	cases := []struct {
		name   string
		task   policyTask
		mutate func(*Observation)
	}{
		{"seat below range", policyTaskTurn, func(o *Observation) { o.Seat = -1 }},
		{"seat above range", policyTaskTurn, func(o *Observation) { o.Seat = 4 }},
		{"invalid own tile", policyTaskTurn, func(o *Observation) { o.OwnTiles[0] = entity.Tile{} }},
		{"five copies", policyTaskTurn, func(o *Observation) {
			o.OwnTiles = append(o.OwnTiles, tile(constant.SuitWan, 1), tile(constant.SuitWan, 1), tile(constant.SuitWan, 1))
		}},
		{"fifteen concealed", policyTaskTurn, func(o *Observation) {
			o.OwnTiles = append(o.OwnTiles, tile(constant.SuitWan, 9), tile(constant.SuitTiao, 9))
		}},
		{"invalid drawn tile", policyTaskTurn, func(o *Observation) {
			invalid := entity.Tile{}
			o.OwnDrawn = &invalid
		}},
		{"five melds", policyTaskTurn, func(o *Observation) {
			o.Melds[1] = make([]entity.Meld, 5)
		}},
		{"invalid meld kind", policyTaskTurn, func(o *Observation) {
			o.Melds[0] = []entity.Meld{{Kind: constant.MeldKind(0), Tiles: []entity.Tile{
				tile(constant.SuitWan, 1), tile(constant.SuitWan, 1), tile(constant.SuitWan, 1),
			}, FromSeat: 0}}
		}},
		{"invalid meld tile", policyTaskTurn, func(o *Observation) {
			o.Melds[0] = []entity.Meld{{Kind: constant.MeldKindPong, Tiles: []entity.Tile{entity.Tile{}}, FromSeat: 0}}
		}},
		{"invalid history tile", policyTaskTurn, func(o *Observation) {
			o.DiscardHistory = []entity.Discard{{Seat: 0, Tile: entity.Tile{}, TurnSeq: 1}}
		}},
		{"invalid river tile", policyTaskTurn, func(o *Observation) {
			o.Discards[0] = []entity.Tile{entity.Tile{}}
		}},
		{"invalid win tile", policyTaskTurn, func(o *Observation) {
			o.Wins = []entity.Win{{Seat: 1, Tile: entity.Tile{}}}
		}},
		{"claim without window", policyTaskClaim, func(o *Observation) { o.CurrentClaimWindow = nil }},
		{"claim source below range", policyTaskClaim, func(o *Observation) { o.CurrentClaimWindow.FromSeat = -1 }},
		{"claim source above range", policyTaskClaim, func(o *Observation) { o.CurrentClaimWindow.FromSeat = 4 }},
		{"invalid claim tile", policyTaskClaim, func(o *Observation) { o.CurrentClaimWindow.RobKong = true; o.CurrentClaimWindow.Tile = entity.Tile{} }},
	}
	for _, test := range cases {
		observation := claimBase
		if test.task != policyTaskClaim {
			observation = mappingObservation()
		}
		test.mutate(&observation)
		if position, err := policyPositionFrom(observation, test.task); err == nil {
			t.Fatalf("%s was accepted: %+v", test.name, position)
		}
	}
}

func kongTiles(suit constant.Suit, rank int) []entity.Tile {
	return []entity.Tile{tile(suit, rank), tile(suit, rank), tile(suit, rank), tile(suit, rank)}
}

func pongTiles(suit constant.Suit, rank int) []entity.Tile {
	return []entity.Tile{tile(suit, rank), tile(suit, rank), tile(suit, rank)}
}

func TestPolicyPositionVisibleTiles(t *testing.T) {
	observation := Observation{
		Seat:          0,
		Phase:         constant.HandPhaseClaiming,
		WallRemaining: 30,
		TurnSeq:       12,
		OwnTiles:      mappingHand(),
		DiscardHistory: []entity.Discard{
			{Seat: 0, Tile: tile(constant.SuitWan, 1), TurnSeq: 1},
			{Seat: 1, Tile: tile(constant.SuitWan, 2), TurnSeq: 2},
		},
		Melds: [constant.SeatCount][]entity.Meld{
			0: {{Kind: constant.MeldKindPong, Tiles: pongTiles(constant.SuitWan, 2), FromSeat: 1}},
			1: {{Kind: constant.MeldKindKongConcealed, Tiles: kongTiles(constant.SuitWan, 3), FromSeat: -1}},
			2: {{Kind: constant.MeldKindKongAdded, Tiles: kongTiles(constant.SuitWan, 4), FromSeat: 3}},
			3: {{Kind: constant.MeldKindKongExposed, Tiles: kongTiles(constant.SuitWan, 5), FromSeat: 0}},
		},
		Wins: []entity.Win{
			{Seat: 1, FromSeat: 0, Tile: tile(constant.SuitTiao, 1), SelfDraw: true},
			{Seat: 2, FromSeat: 1, Tile: tile(constant.SuitTiao, 2), RobKong: true},
			{Seat: 3, FromSeat: 1, Tile: tile(constant.SuitTiao, 2), RobKong: true},
			{Seat: 2, FromSeat: 0, Tile: tile(constant.SuitTiao, 3)},
		},
		CurrentClaimWindow: &ObservedClaimWindow{
			FromSeat: 3, Tile: tile(constant.SuitTiao, 4), RobKong: true,
		},
	}
	position, err := policyPositionFrom(observation, policyTaskClaim)
	if err != nil {
		t.Fatalf("visible tiles position: %v", err)
	}
	if position.claimFrom != 3 || position.specialClaim != 1 {
		t.Fatalf("claim position = %+v", position)
	}
	want := map[int]int{
		0: 1, 1: 3, 2: 4, 3: 3, 4: 3,
		9: 1, 10: 1, 12: 1,
	}
	for id := 0; id < 27; id++ {
		if position.publicTiles[id] != want[id] {
			t.Fatalf("visible tile %d = %d, want %d (all %v)", id, position.publicTiles[id], want[id], position.publicTiles)
		}
	}
	if position.hand[0] != 2 {
		t.Fatalf("own hand leaked into public tiles: %v", position.hand)
	}
}

func TestPolicyPositionRiversWithoutHistory(t *testing.T) {
	observation := mappingObservation()
	observation.Discards[0] = []entity.Tile{tile(constant.SuitWan, 1)}
	observation.Discards[1] = []entity.Tile{tile(constant.SuitWan, 2), tile(constant.SuitWan, 2)}
	observation.Melds[1] = []entity.Meld{
		{Kind: constant.MeldKindPong, Tiles: pongTiles(constant.SuitWan, 2), FromSeat: 0},
	}
	observation.Wins = []entity.Win{{Seat: 0, Tile: tile(constant.SuitWan, 3), SelfDraw: true}}
	position, err := policyPositionFrom(observation, policyTaskExchange)
	if err != nil {
		t.Fatalf("rivers position: %v", err)
	}
	if position.publicTiles[0] != 1 || position.publicTiles[1] != 5 || position.publicTiles[2] != 1 {
		t.Fatalf("river visible tiles = %v", position.publicTiles)
	}
}

func TestPolicyEventsFrom(t *testing.T) {
	observation := mappingObservation()
	observation.DiscardHistory = []entity.Discard{
		{Seat: 1, Tile: tile(constant.SuitWan, 3), TurnSeq: 5},
		{Seat: 2, Tile: tile(constant.SuitTong, 9), TurnSeq: 6},
		{Seat: 3, Tile: entity.Tile{}, TurnSeq: 7},
	}
	events := policyEventsFrom(observation)
	if len(events) != 2 {
		t.Fatalf("events = %+v, want 2 entries", events)
	}
	if events[0] != (policyEvent{seat: 1, tile: 2, turn: 5}) {
		t.Fatalf("first event = %+v", events[0])
	}
	if events[1] != (policyEvent{seat: 2, tile: 26, turn: 6}) {
		t.Fatalf("second event = %+v", events[1])
	}
}

func TestRetainedExchangeTiles(t *testing.T) {
	base := mappingObservation()
	base.Phase = constant.HandPhasePlaying
	base.Seat = 0
	base.ExchangeDirection = constant.ExchangeNext
	base.TileCounts = [constant.SeatCount]int{1: 1}
	base.OwnSentTiles = []entity.Tile{
		tile(constant.SuitWan, 1), tile(constant.SuitWan, 1), tile(constant.SuitWan, 2),
	}
	base.DiscardHistory = []entity.Discard{
		{Seat: 1, Tile: tile(constant.SuitWan, 1), TurnSeq: 1},
		{Seat: 0, Tile: tile(constant.SuitTiao, 4), TurnSeq: 2},
	}
	base.Melds[1] = []entity.Meld{{
		Kind:     constant.MeldKindPong,
		Tiles:    []entity.Tile{tile(constant.SuitWan, 2), tile(constant.SuitWan, 2), tile(constant.SuitWan, 2)},
		FromSeat: 0,
	}}
	position, err := policyPositionFrom(base, policyTaskTurn)
	if err != nil {
		t.Fatalf("turn position: %v", err)
	}
	if got := position.exchangeRetained[0]; got != 1 {
		t.Fatalf("retained 1w = %d, want 1", got)
	}
	if got := position.exchangeRetained[1]; got != 0 {
		t.Fatalf("retained 2w = %d, want 0", got)
	}

	cases := []struct {
		name   string
		mutate func(*Observation)
		task   policyTask
	}{
		{"unknown direction", func(o *Observation) { o.ExchangeDirection = constant.ExchangeDirection(0) }, policyTaskTurn},
		{"recipient won", func(o *Observation) { o.Won[1] = true }, policyTaskTurn},
		{"mixed sent suits", func(o *Observation) { o.OwnSentTiles[2] = tile(constant.SuitTiao, 2) }, policyTaskTurn},
		{"concealed count guard", func(o *Observation) { o.TileCounts[1] = 0 }, policyTaskTurn},
		{"exchange phase", func(*Observation) {}, policyTaskExchange},
	}
	for _, test := range cases {
		observation := base
		test.mutate(&observation)
		position, err := policyPositionFrom(observation, test.task)
		if err != nil {
			t.Fatalf("%s position: %v", test.name, err)
		}
		if position.exchangeRetained != (arenaCounts{}) {
			t.Fatalf("%s retained = %v, want empty", test.name, position.exchangeRetained)
		}
	}
}
