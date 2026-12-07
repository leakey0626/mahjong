package discardroutepreservation

import (
	"context"
	"slices"
	"testing"
)

func TestInitiativeRequiresNetParityAndPricesNearTies(t *testing.T) {
	reference := initiativeValue{settlement: 2, highFan: 0.05, available: true}
	values := []initiativeValue{
		{},
		{settlement: 1.999, highFan: 0.60, available: true, targeted: true},
		{settlement: 2.15, highFan: 0.17, available: true, targeted: true},
		{settlement: 2.18, highFan: 0.10, available: true, targeted: true},
		{settlement: 2.12, highFan: 0.35, available: true, targeted: true},
		{settlement: 2.20, highFan: 0.95, available: true},
		{settlement: 2.30, highFan: 0.02, available: true, targeted: true},
	}
	if got := chooseInitiativeValue(0, reference, values); got != 2 {
		t.Fatalf("selected %d, want 2 (higher fan chance within 0.05 of maximum qualifying settlement)", got)
	}
	if got := chooseInitiativeValue(0, reference, values[:2]); got != 0 {
		t.Fatalf("selected %d below the protected baseline's net floor", got)
	}
	values[1].settlement = reference.settlement
	if got := chooseInitiativeValue(0, reference, values[:2]); got != 1 {
		t.Fatalf("selected %d for an equal-net, higher-fan alternative, want 1", got)
	}
}

func TestDeepInitiativeCanRecoverShallowRunnerUp(t *testing.T) {
	reference := initiativeValue{settlement: 2, highFan: 0.05, available: true}
	shallow := []initiativeValue{
		{},
		{settlement: 2.20, highFan: 0.30, available: true, targeted: true},
		{settlement: 2.18, highFan: 0.20, available: true, targeted: true},
		{settlement: 2.17, highFan: 0.18, available: true, targeted: true},
		{settlement: 2.14, highFan: 0.60, available: true, targeted: true},
	}
	if got := chooseInitiativeValue(0, reference, shallow); got != 1 {
		t.Fatalf("shallow chooser selected %d, want 1", got)
	}
	var reviewed []int
	got := chooseDeepInitiativeValue(context.Background(), 0, reference, 2.1, shallow,
		func(index int, supplied initiativeValue) initiativeValue {
			reviewed = append(reviewed, index)
			switch index {
			case 0:
				if supplied.settlement != reference.settlement {
					t.Fatalf("protected standalone floor leaked into the rollout input: %+v", supplied)
				}
				supplied.settlement = 2.04
			case 1:
				supplied.settlement = 2.08
			case 2:
				supplied.settlement = 2.1
			}
			return supplied
		})
	if !slices.Equal(reviewed, []int{0, 1, 2}) {
		t.Fatalf("reviewed %v, want protected baseline plus exactly the two shallow finalists", reviewed)
	}
	if got != 2 {
		t.Fatalf("deeper chooser selected %d, want surviving runner-up 2", got)
	}
}

func TestDeepInitiativeProtectsTheDeeperBaseline(t *testing.T) {
	reference := initiativeValue{settlement: 2, highFan: 0.05, available: true}
	shallow := []initiativeValue{
		{},
		{settlement: 2.20, highFan: 0.30, available: true, targeted: true},
		{settlement: 2.18, highFan: 0.20, available: true, targeted: true},
	}
	got := chooseDeepInitiativeValue(context.Background(), 0, reference, 2.1, shallow,
		func(index int, supplied initiativeValue) initiativeValue {
			switch index {
			case 0:
				supplied.settlement, supplied.highFan = 2.15, 0.19
			case 1:
				supplied.settlement = 2.12
			case 2:
				supplied.highFan = 0.18
			}
			return supplied
		})
	if got != 0 {
		t.Fatalf("returned %d even though neither candidate meets both deeper baseline gates", got)
	}
}

func TestDeepInitiativeCancellationReturnsProtectedChoice(t *testing.T) {
	reference := initiativeValue{settlement: 2, highFan: 0.05, available: true}
	shallow := []initiativeValue{
		{},
		{settlement: 2.20, highFan: 0.30, available: true, targeted: true},
		{settlement: 2.18, highFan: 0.20, available: true, targeted: true},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := chooseDeepInitiativeValue(ctx, 0, reference, 2.1, shallow,
		func(index int, supplied initiativeValue) initiativeValue {
			if index == 2 {
				cancel()
			}
			return supplied
		})
	if got != 0 {
		t.Fatalf("returned %d after rollout was canceled, want protected choice 0", got)
	}
}

func TestDeepInitiativeUnavailableBaselineStopsComparison(t *testing.T) {
	reference := initiativeValue{settlement: 2, highFan: 0.05, available: true}
	shallow := []initiativeValue{{}, {settlement: 2.2, highFan: 0.3, available: true, targeted: true}}
	got := chooseDeepInitiativeValue(context.Background(), 0, reference, 2.1, shallow,
		func(index int, value initiativeValue) initiativeValue {
			if index != 0 {
				t.Fatalf("evaluated challenger %d when the protected choice cannot be rolled out", index)
			}
			return initiativeValue{}
		})
	if got != 0 {
		t.Fatalf("returned %d without a comparable deeper baseline, want protected choice 0", got)
	}
}

func TestInitiativeKeepsEachExistingLiveWait(t *testing.T) {
	position := policyPosition{
		hand:    arenaCounts{1, 1, 1, 1, 1, 1, 1, 1, 1, 3, 0, 0, 0, 1, 1},
		players: [4]policyPlayer{{voidSuit: 2}},
	}
	weights := defaultWeights()
	p := newPolicy(&position, nil, &weights)
	p.available = arenaCounts{13: 2, 14: 2}
	first, second := p.hand, p.hand
	first.change(13, -1)
	second.change(14, -1)
	firstWait := p.acceptance(&first, 0, false, false).mask
	secondWait := p.acceptance(&second, 0, false, false).mask
	if firstWait != 1<<14 || secondWait != 1<<13 {
		t.Fatalf("invalid fixture, waits = %027b and %027b", firstWait, secondWait)
	}
	if !initiativeKeepsWaits(p, &first, firstWait) || initiativeKeepsWaits(p, &second, firstWait) {
		t.Fatal("existing live wait must be preserved even when a replacement wait has equal stock")
	}
}

func TestInitiativeOutsideRootNeedsDrawableFirstAndHighFanFinal(t *testing.T) {
	hand := handState{
		melds: 3, exposed: 3, meldSuitMask: 1, voidSuit: 2,
		meldTiles: arenaCounts{2: 3, 5: 3, 8: 3},
	}
	hand.change(0, 2)
	hand.change(3, 1)
	hand.change(9, 1)
	stock := arenaCounts{3: 2}
	p := &policy{available: stock, shapeSearch: allShapeSearch{
		initialized: true, stock: stock, drawStock: arenaCounts{3: 2},
		draw: [27]float64{3: 0.1}, ron: [27]float64{3: 0.1},
	}}
	search := discardSearch{policy: p}
	ctx := context.Background()
	if !search.hasLiveInitiativeRoute(ctx, &hand) {
		t.Fatal("four-fan pure all-triplets should qualify when two copies can be drawn")
	}
	p.shapeSearch.drawStock[3] = 1
	if search.hasLiveInitiativeRoute(ctx, &hand) {
		t.Fatal("four-fan pure all-triplets cannot qualify through a final discard")
	}
	hand.meldTiles[8] = 4
	if !search.hasLiveInitiativeRoute(ctx, &hand) {
		t.Fatal("five-fan pure all-triplets should qualify on a live final discard")
	}
	p.shapeSearch.drawStock[3] = 0
	if search.hasLiveInitiativeRoute(ctx, &hand) {
		t.Fatal("two known opponent copies cannot provide the first own draw")
	}
}

func TestInitiativeCancellationPreservesProtectedChoice(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	search := discardSearch{}
	if got := search.chooseBigHandInitiative(ctx, nil, nil, nil, nil, discardSettlementClock{circuits: 3}, 2); got != 2 {
		t.Fatalf("canceled chooser returned %d, want the protected choice 2", got)
	}
}
