package bot

import (
	"context"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
)

func TestInformedSamplerUsesLatestDiscardAndConservesHiddenHands(t *testing.T) {
	observation := Observation{
		HandId: "informed", Seat: 0, Phase: constant.HandPhasePlaying,
		ExchangeDirection: constant.ExchangeNext,
		OwnTiles:          tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9, 1, 2, 3, 4, 5),
		OwnSentTiles:      tilesOf(constant.SuitTiao, 7, 8, 9),
		SeatHasDingque:    [constant.SeatCount]bool{false, true, true, true},
		SeatDingqueSuit:   [constant.SeatCount]constant.Suit{0, constant.SuitTong, constant.SuitWan, constant.SuitWan},
		TileCounts:        [constant.SeatCount]int{14, 13, 13, 11},
		Won:               [constant.SeatCount]bool{3: true},
		Wins:              []entity.Win{{Seat: 3, Tile: tile(constant.SuitTong, 8), SelfDraw: true}},
		Melds: [constant.SeatCount][]entity.Meld{3: {{
			Kind: constant.MeldKindPong, FromSeat: 1, Tiles: tilesOf(constant.SuitTiao, 9, 9, 9),
		}}},
		Discards: [constant.SeatCount][]entity.Tile{2: {
			tile(constant.SuitTong, 4), tile(constant.SuitWan, 5),
		}},
		DiscardHistory: []entity.Discard{
			{Seat: 1, Tile: tile(constant.SuitTiao, 9), TurnSeq: 8},
			{Seat: 2, Tile: tile(constant.SuitTong, 4), TurnSeq: 9},
			{Seat: 2, Tile: tile(constant.SuitWan, 5), TurnSeq: 13},
		},
	}
	observation.WallRemaining = len(physicalUnseen(observation)) - 13 - 13 - 11
	config := DefaultConfig()
	config.Danger.Sampling = "informed"
	sampler := newSafetySampler(context.Background(), observation, config, "informed-conservation")
	if len(sampler.sets) != config.Budget.SafetySamples {
		t.Fatalf("generated %d qualified samples, want %d", len(sampler.sets), config.Budget.SafetySamples)
	}
	var unclearWithMissing bool
	for sample, set := range sampler.sets {
		counts := visibleCounts(observation)
		for seat := 1; seat < constant.SeatCount; seat++ {
			if len(set[seat]) != observation.TileCounts[seat] {
				t.Fatalf("sample %d seat %d has %d tiles, want %d", sample, seat, len(set[seat]), observation.TileCounts[seat])
			}
			for _, tile := range set[seat] {
				counts[kindIndex(tile)]++
			}
		}
		for kind, count := range counts {
			if count > constant.CopiesPerTile {
				t.Fatalf("sample %d kind %d uses %d copies", sample, kind, count)
			}
		}
		if countSuit(set[1], constant.SuitTong) != 0 || countSuit(set[3], constant.SuitWan) != 0 {
			t.Fatalf("sample %d assigned missing suit to cleared hands: %v", sample, set)
		}
		if tileCount(set[1], tile(constant.SuitTiao, 7)) == 0 || tileCount(set[1], tile(constant.SuitTiao, 8)) == 0 ||
			tileCount(set[3], tile(constant.SuitTong, 8)) == 0 {
			t.Fatalf("sample %d lost publicly known holdings: %v", sample, set)
		}
		if countSuit(set[2], constant.SuitWan) > 0 {
			unclearWithMissing = true
		}
	}
	if !unclearWithMissing {
		t.Fatal("a seat whose latest discard was its missing suit must be allowed to still hold that suit")
	}
}

func TestRetainedSentTilesOnlySubtractsOwnMeldContributions(t *testing.T) {
	observation := Observation{
		OwnSentTiles: tilesOf(constant.SuitWan, 2, 2, 2),
		Melds: [constant.SeatCount][]entity.Meld{1: {{
			Kind: constant.MeldKindPong, FromSeat: 2, Tiles: tilesOf(constant.SuitWan, 2, 2, 2),
		}}},
	}
	if count := retainedSentTiles(observation, 1)[kindIndex(tile(constant.SuitWan, 2))]; count != 1 {
		t.Fatalf("%d tiles known to be left in recipient's hand, want 1", count)
	}
}

func TestInformedPreemptionExcludesTheDiscarder(t *testing.T) {
	sampler, wait := readDangerFixture()
	sampler.config.Danger.Sampling = "informed"
	sampler.observation.SeatDingqueSuit[1] = constant.SuitTong
	sampler.observation.CurrentClaimWindow = &ObservedClaimWindow{FromSeat: 1}
	if probability := sampler.preemptProbability(wait); probability != 0 {
		t.Fatalf("discarder preemption probability: %v", probability)
	}
	sampler.observation.CurrentClaimWindow.FromSeat = 2
	if probability := sampler.preemptProbability(wait); probability != 1 {
		t.Fatalf("eligible opponent preemption probability: %v", probability)
	}
}
