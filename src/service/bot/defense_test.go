package bot

import (
	"math"
	"testing"
)

func TestDefenseProgress(t *testing.T) {
	cases := []struct {
		wall int
		want float64
	}{
		{55, 0},
		{0, 1},
		{-5, 1},
		{100, 0},
		{27, 28.0 / 55.0},
	}
	for _, test := range cases {
		ctx := defenseContext{wall: test.wall}
		if got := defenseProgress(&ctx); math.Abs(got-test.want) > 1e-12 {
			t.Fatalf("progress(wall %d) = %v, want %v", test.wall, got, test.want)
		}
	}
}

func TestDefenseReady(t *testing.T) {
	cleared := defenseContext{
		seat: 0, wall: 0, turn: 8,
		opponents: [4]defenseOpponent{
			1: {dingque: 0, discards: []defenseDiscard{{tile: 0, turn: 1}, {tile: 2, turn: 2}, {tile: 4, turn: 3}, {tile: 6, turn: 4}}},
		},
	}
	if got := defenseReady(&cleared, 1); math.Abs(got-0.06) > 1e-12 {
		t.Fatalf("cleared ready = %v, want 0.06", got)
	}
	cases := []struct {
		name   string
		mutate func(*defenseContext)
		seat   int
		want   float64
	}{
		{"self seat", func(*defenseContext) {}, 0, 0},
		{"won opponent", func(ctx *defenseContext) { ctx.opponents[1].won = true }, 1, 0},
		{"unknown dingque", func(ctx *defenseContext) { ctx.opponents[1].dingque = -1 }, 1, 0},
	}
	for _, test := range cases {
		ctx := cleared
		test.mutate(&ctx)
		if got := defenseReady(&ctx, test.seat); got != test.want {
			t.Fatalf("%s ready = %v, want %v", test.name, got, test.want)
		}
	}

	early := defenseContext{
		seat: 0, wall: 55, turn: 8,
		opponents: [4]defenseOpponent{1: {dingque: 0, discards: []defenseDiscard{{tile: 9, turn: 1}}}},
	}
	late := early
	late.wall = 0
	earlyReady := defenseReady(&early, 1)
	lateReady := defenseReady(&late, 1)
	if !(lateReady > earlyReady) {
		t.Fatalf("ready should grow with stage: early %v late %v", earlyReady, lateReady)
	}
	withMelds := late
	withMelds.opponents[1] = defenseOpponent{dingque: 0, discards: late.opponents[1].discards, meldTiles: []int{9}}
	if defenseReady(&withMelds, 1) <= lateReady {
		t.Fatalf("ready should grow with melds: %v vs %v", defenseReady(&withMelds, 1), lateReady)
	}
	busy := defenseContext{
		seat: 0, wall: 0, turn: 8,
		opponents: [4]defenseOpponent{1: {
			dingque:   0,
			discards:  []defenseDiscard{{tile: 9, turn: 1}, {tile: 10, turn: 2}, {tile: 11, turn: 3}},
			meldTiles: []int{12, 13, 14, 15},
		}},
	}
	if got := defenseReady(&busy, 1); got != 0.94 {
		t.Fatalf("saturated ready = %v, want 0.94", got)
	}
}

func defenseTestContext() defenseContext {
	return defenseContext{
		seat: 0, wall: 20, turn: 10,
		opponents: [4]defenseOpponent{
			1: {dingque: 0, discards: []defenseDiscard{{tile: 12, turn: 1}}},
		},
	}
}

func TestDefenseRiskZeroCases(t *testing.T) {
	ctx := defenseTestContext()
	if got := defenseRiskOf(&ctx, 0, 13); got != (defenseRiskValue{}) {
		t.Fatalf("self risk = %+v, want zero", got)
	}
	if got := defenseRiskOf(&ctx, 1, 4); got != (defenseRiskValue{}) {
		t.Fatalf("dingque suit risk = %+v, want zero", got)
	}
	ctx.opponents[1].won = true
	if got := defenseRiskOf(&ctx, 1, 13); got != (defenseRiskValue{}) {
		t.Fatalf("won opponent risk = %+v, want zero", got)
	}
	ctx = defenseTestContext()
	ctx.opponents[1].dingque = -1
	if got := defenseRiskOf(&ctx, 1, 13); got != (defenseRiskValue{}) {
		t.Fatalf("unknown dingque risk = %+v, want zero", got)
	}
	empty := defenseContext{
		seat: 0, wall: 20, turn: 10,
		opponents: [4]defenseOpponent{1: {dingque: 0, discards: []defenseDiscard{{tile: 9, turn: 1}}}},
	}
	for tile := 15; tile <= 17; tile++ {
		empty.visible[tile] = 4
	}
	if got := defenseRiskOf(&empty, 1, 17); got != (defenseRiskValue{}) {
		t.Fatalf("dead tile risk = %+v, want zero", got)
	}
}

func TestDefenseRiskComposite(t *testing.T) {
	ctx := defenseTestContext()
	base := defenseRiskOf(&ctx, 1, 13)
	if base.probability <= 0 || base.probability > 0.27 {
		t.Fatalf("base probability = %v, want in (0, 0.27]", base.probability)
	}
	if base.points <= 0 || base.points > 32 {
		t.Fatalf("base points = %v, want in (0, 32]", base.points)
	}

	passed := ctx
	passed.opponents[2] = defenseOpponent{dingque: 0, discards: []defenseDiscard{{tile: 13, turn: 9}}}
	afterPass := defenseRiskOf(&passed, 1, 13)
	if math.Abs(afterPass.probability-base.probability*0.31) > 1e-12 {
		t.Fatalf("pass evidence probability = %v, want %v", afterPass.probability, base.probability*0.31)
	}

	fresh := ctx
	fresh.opponents[1].discards = []defenseDiscard{{tile: 13, turn: 9}}
	stale := ctx
	stale.opponents[1].discards = []defenseDiscard{{tile: 13, turn: 1}}
	freshRisk := defenseRiskOf(&fresh, 1, 13)
	staleRisk := defenseRiskOf(&stale, 1, 13)
	if !(freshRisk.probability < staleRisk.probability) {
		t.Fatalf("recent discard should dampen risk: fresh %v stale %v", freshRisk.probability, staleRisk.probability)
	}
	if math.Abs(staleRisk.probability*(0.055+0.009)/(0.055+0.009*9)-freshRisk.probability) > 1e-12 {
		t.Fatalf("age dampening ratio unexpected: fresh %v stale %v", freshRisk.probability, staleRisk.probability)
	}

	open := ctx
	open.opponents[1].meldTiles = []int{9}
	moreOpen := ctx
	moreOpen.opponents[1].meldTiles = []int{9, 10}
	closed := ctx
	closed.opponents[1].meldTiles = []int{9}
	closed.opponents[1].concealedKongs = 1
	closed.opponents[1].kongs = 1
	if defenseRiskOf(&moreOpen, 1, 13).points <= defenseRiskOf(&open, 1, 13).points {
		t.Fatalf("more open melds should raise points: %v vs %v",
			defenseRiskOf(&moreOpen, 1, 13).points, defenseRiskOf(&open, 1, 13).points)
	}
	if got := defenseRiskOf(&closed, 1, 13).points; got < 4 {
		t.Fatalf("closed kong points = %v, want at least 4", got)
	}
}

func TestDefenseDangerSumsSeatRisks(t *testing.T) {
	ctx := defenseTestContext()
	ctx.opponents[2] = defenseOpponent{dingque: 1, discards: []defenseDiscard{{tile: 17, turn: 2}}}
	ctx.opponents[3] = defenseOpponent{dingque: 2, discards: []defenseDiscard{{tile: 3, turn: 3}}}
	total := defenseDanger(&ctx, 5)
	want := 0.0
	for seat := 0; seat < 4; seat++ {
		risk := defenseRiskOf(&ctx, seat, 5)
		want += risk.probability * risk.points
	}
	if math.Abs(total-want) > 1e-12 {
		t.Fatalf("danger = %v, want %v", total, want)
	}
}

func TestDefenseKnownSingleton(t *testing.T) {
	ctx := defenseContext{
		seat: 0, wall: 0, turn: 8,
		opponents: [4]defenseOpponent{1: {
			dingque: 0, knownSingleton: 13, knownWaitPoints: 8, knownSingletonSet: true,
		}},
	}
	if got := defenseReady(&ctx, 1); got != 1 {
		t.Fatalf("known wait ready = %v, want 1", got)
	}
	if got := defenseRiskOf(&ctx, 1, 13); got != (defenseRiskValue{probability: 1, points: 8}) {
		t.Fatalf("known wait risk = %+v, want {1 8}", got)
	}
	if got := defenseRiskOf(&ctx, 1, 9); got != (defenseRiskValue{}) {
		t.Fatalf("non-singleton tile risk = %+v, want zero", got)
	}
	noWait := ctx
	noWait.opponents[1].knownWaitPoints = 0
	if got := defenseReady(&noWait, 1); got != 0 {
		t.Fatalf("known non-wait ready = %v, want 0", got)
	}
	if got := defenseRiskOf(&noWait, 1, 13); got != (defenseRiskValue{}) {
		t.Fatalf("known non-wait risk = %+v, want zero", got)
	}
}

func TestDefenseExchangeRetainedSubtractsOnlyOthers(t *testing.T) {
	build := func() defenseContext {
		ctx := defenseTestContext()
		for tile := 11; tile <= 15; tile++ {
			ctx.visible[tile] = 4
		}
		ctx.visible[13] = 3
		return ctx
	}
	plain := build()
	if defenseRiskOf(&plain, 1, 13).probability <= 0 {
		t.Fatal("expected live risk before retained subtraction")
	}
	retained := build()
	retained.exchangeRecipient = 2
	retained.exchangeRetained[13] = 1
	if got := defenseRiskOf(&retained, 1, 13); got != (defenseRiskValue{}) {
		t.Fatalf("retained subtraction risk = %+v, want zero", got)
	}
	recipient := build()
	recipient.exchangeRecipient = 1
	recipient.exchangeRetained[13] = 1
	if got := defenseRiskOf(&recipient, 1, 13).probability; got <= 0 {
		t.Fatal("recipient should not subtract its own retained tiles")
	}
}
