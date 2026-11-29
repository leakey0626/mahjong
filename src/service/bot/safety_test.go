package bot

import (
	"context"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
)

func safetyObservation() Observation {
	observation := Observation{
		HandId:        "safety-test",
		Seat:          0,
		WallRemaining: 40,
	}
	observation.OwnDingqueSuit = constant.SuitTong
	for seat := 1; seat < constant.SeatCount; seat++ {
		observation.SeatDingqueSuit[seat] = constant.SuitWan
		observation.SeatHasDingque[seat] = true
		observation.TileCounts[seat] = constant.HandSize
	}
	for rank := 1; rank <= 6; rank++ {
		observation.Discards[1] = append(observation.Discards[1], tile(constant.SuitTiao, rank))
	}
	return observation
}

func TestConditionedSampleWeightDownweightsDiscardedSuit(t *testing.T) {
	observation := safetyObservation()
	config := DefaultConfig()
	config.Danger.Sampling = "conditioned"
	config.Danger.DiscardSuitPenalty = 0.8
	config.Danger.MinSampleWeight = 0.05
	sampler := newSafetySampler(context.Background(), observation, config, "weights")
	tiao := sampler.sampleWeight(1, tile(constant.SuitTiao, 9))
	tong := sampler.sampleWeight(1, tile(constant.SuitTong, 9))
	if tiao >= tong {
		t.Fatalf("discarded suit weight %.4f >= unseen suit weight %.4f", tiao, tong)
	}
	config.Danger.DiscardSuitPenalty = 0
	sampler = newSafetySampler(context.Background(), observation, config, "weights")
	if sampler.sampleWeight(1, tile(constant.SuitTiao, 9)) != sampler.sampleWeight(1, tile(constant.SuitTong, 9)) {
		t.Fatalf("zero penalty should keep weights equal")
	}
}

func TestConditionedSamplingDownweightsDiscardedSuit(t *testing.T) {
	observation := safetyObservation()
	uniform := DefaultConfig()
	uniform.Budget.SafetySamples = 80
	conditioned := uniform
	conditioned.Danger.Sampling = "conditioned"
	conditioned.Danger.DiscardSuitPenalty = 0.9
	uniformSampler := newSafetySampler(context.Background(), observation, uniform, "sampling")
	conditionedSampler := newSafetySampler(context.Background(), observation, conditioned, "sampling")
	if len(uniformSampler.sets) != len(conditionedSampler.sets) {
		t.Fatalf("sample count mismatch")
	}
	uniformTiao := 0
	conditionedTiao := 0
	for index := range uniformSampler.sets {
		uniformTiao += countSuit(uniformSampler.sets[index][1], constant.SuitTiao)
		conditionedTiao += countSuit(conditionedSampler.sets[index][1], constant.SuitTiao)
	}
	if conditionedTiao >= uniformTiao {
		t.Fatalf("conditioned tiao count %d >= uniform %d", conditionedTiao, uniformTiao)
	}
}

func TestConditionedSamplingHonorsDingqueAndConservation(t *testing.T) {
	observation := safetyObservation()
	config := DefaultConfig()
	config.Danger.Sampling = "conditioned"
	config.Budget.SafetySamples = 40
	sampler := newSafetySampler(context.Background(), observation, config, "conservation")
	if len(sampler.sets) == 0 {
		t.Fatalf("no samples")
	}
	for index, set := range sampler.sets {
		if !sampler.valid[index] {
			t.Fatalf("sample %d unexpectedly invalid", index)
		}
		var total [tileKindCount]int
		for seat := 1; seat < constant.SeatCount; seat++ {
			if len(set[seat]) != constant.HandSize {
				t.Fatalf("sample %d seat %d size = %d", index, seat, len(set[seat]))
			}
			for _, current := range set[seat] {
				if current.Suit == constant.SuitWan {
					t.Fatalf("sample %d seat %d contains dingque tile %v", index, seat, current)
				}
				total[kindIndex(current)]++
			}
		}
		for kind := 0; kind < tileKindCount; kind++ {
			if total[kind] > constant.CopiesPerTile {
				t.Fatalf("sample %d kind %d used %d copies", index, kind, total[kind])
			}
		}
	}
}

func TestExactDiscardLossSumsWinners(t *testing.T) {
	rules := rule.NewSichuan()
	observation := safetyObservation()
	observation.OwnTiles = tilesOf(constant.SuitTong, 1, 2, 3, 4, 5, 6, 7, 8, 9, 1, 2, 3, 4)
	for seat := 1; seat < constant.SeatCount; seat++ {
		observation.SeatDingqueSuit[seat] = constant.Suit(-1)
		observation.SeatHasDingque[seat] = false
	}
	handOne := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 5, 5, 3, 4),
	)
	handTwo := concatTiles(
		tilesOf(constant.SuitTiao, 1, 2, 3, 4, 5, 6, 7, 8, 9, 9, 9, 3, 4),
	)
	if len(handOne) != constant.HandSize || len(handTwo) != constant.HandSize {
		t.Fatalf("bad fixture sizes: %d %d", len(handOne), len(handTwo))
	}
	sampler := manualSampler(observation, rules, handOne, handTwo)
	winTile := tile(constant.SuitTiao, 5)
	expectedOne := evaluateSyntheticWinInput(rules, sampler.opponentObservation(1, handOne), handOne, nil,
		value.WinInput{Tile: winTile, FromSeat: 0})
	expectedTwo := evaluateSyntheticWinInput(rules, sampler.opponentObservation(2, handTwo), handTwo, nil,
		value.WinInput{Tile: winTile, FromSeat: 0})
	if expectedOne == nil || expectedTwo == nil {
		t.Fatalf("fixture does not win: %v %v", expectedOne, expectedTwo)
	}
	expected := float64(expectedOne.Multiplier + expectedTwo.Multiplier)
	loss := sampler.exactDiscardLoss(winTile, false)
	if loss.mean != expected || loss.max != expected || loss.hitRate != 1 {
		t.Fatalf("loss = %+v, want mean/max %v hit 1", loss, expected)
	}
	if loss.seatMean[1] != float64(expectedOne.Multiplier) || loss.seatMean[2] != float64(expectedTwo.Multiplier) {
		t.Fatalf("seat mean not split by winner: %+v", loss.seatMean)
	}

	single := manualSampler(observation, rules, handOne, nil)
	singleLoss := single.exactDiscardLoss(winTile, false)
	if singleLoss.mean != float64(expectedOne.Multiplier) {
		t.Fatalf("single winner loss = %v, want %v (not multiplied by payers)",
			singleLoss.mean, expectedOne.Multiplier)
	}

	if loss := sampler.exactDiscardLoss(tile(constant.SuitTong, 9), false); loss.mean != 0 || loss.hitRate != 0 {
		t.Fatalf("non-winning tile loss = %+v, want zero", loss)
	}
}

func TestExactDiscardLossAfterKongAddsFan(t *testing.T) {
	rules := rule.NewSichuan()
	observation := safetyObservation()
	observation.OwnTiles = tilesOf(constant.SuitTong, 1, 2, 3, 4, 5, 6, 7, 8, 9, 1, 2, 3, 4)
	for seat := 1; seat < constant.SeatCount; seat++ {
		observation.SeatDingqueSuit[seat] = constant.Suit(-1)
		observation.SeatHasDingque[seat] = false
	}
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 5, 5, 3, 4),
	)
	sampler := manualSampler(observation, rules, hand, nil)
	winTile := tile(constant.SuitTiao, 5)
	base := sampler.exactDiscardLoss(winTile, false)
	afterKong := sampler.exactDiscardLoss(winTile, true)
	if base.mean <= 0 || afterKong.mean != 2*base.mean {
		t.Fatalf("after-kong mean = %v, want double of %v", afterKong.mean, base.mean)
	}
}

func TestExactDangerUsesSummedLoss(t *testing.T) {
	rules := rule.NewSichuan()
	observation := safetyObservation()
	observation.OwnTiles = tilesOf(constant.SuitTong, 1, 2, 3, 4, 5, 6, 7, 8, 9, 1, 2, 3, 4)
	for seat := 1; seat < constant.SeatCount; seat++ {
		observation.SeatDingqueSuit[seat] = constant.Suit(-1)
		observation.SeatHasDingque[seat] = false
	}
	handOne := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 5, 5, 3, 4),
	)
	handTwo := concatTiles(tilesOf(constant.SuitTiao, 1, 2, 3, 4, 5, 6, 7, 8, 9, 9, 9, 3, 4))
	config := DefaultConfig()
	config.Danger.Model = "exact"
	config.Danger.PongRiskWeight = 0
	config.Danger.KongRiskWeight = 0
	sampler := manualSampler(observation, rules, handOne, handTwo)
	sampler.config = config
	winTile := tile(constant.SuitTiao, 5)
	loss := sampler.exactDiscardLoss(winTile, false)
	if danger := sampler.dangerAfterKong(winTile, false); danger != loss.mean {
		t.Fatalf("exact danger = %v, want summed loss %v", danger, loss.mean)
	}
	if danger := sampler.dangerAfterKong(tile(constant.SuitTong, 9), false); danger != 0 {
		t.Fatalf("non-winning exact danger = %v, want 0", danger)
	}
}

func TestMaxDangerIgnoresAfterKong(t *testing.T) {
	observation := safetyObservation()
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 5, 5, 3, 4),
	)
	sampler := manualSampler(observation, nil, hand, nil)
	winTile := tile(constant.SuitTiao, 5)
	if sampler.dangerAfterKong(winTile, true) != sampler.dangerAfterKong(winTile, false) {
		t.Fatalf("max danger must ignore after-kong flag")
	}
}

func TestMaxDangerCountsPartialHandsAndRespectsInformedDingque(t *testing.T) {
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 5, 5, 3, 4),
	)
	winTile := tile(constant.SuitTiao, 5)
	for _, test := range []struct {
		name     string
		hand     []entity.Tile
		sampling string
		wall     int
		want     float64
	}{
		{name: "win and pong", hand: hand, sampling: "uniform", wall: 4, want: 4.4},
		{name: "partial can still pong", hand: hand[1:], sampling: "conditioned", wall: 4, want: 0.4},
		{name: "dingque blocks only the win", hand: hand, sampling: "informed", wall: 4, want: 0.4},
		{name: "empty wall blocks pong", hand: hand, sampling: "informed", wall: 0, want: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			observation := Observation{WallRemaining: test.wall}
			observation.SeatDingqueSuit[1] = constant.SuitWan
			observation.SeatHasDingque[1] = true
			sampler := manualSampler(observation, nil, test.hand, nil)
			sampler.config.Danger.Sampling = test.sampling
			sampler.threat[1] = 0.4
			sampler.valid[0] = false // The max model still considers partial samples.
			for _, current := range []entity.Tile{winTile, tile(constant.SuitWan, 3), winTile} {
				want := 0.0
				if current == winTile {
					want = test.want
				}
				if got := sampler.maxDanger(current); got != want {
					t.Fatalf("danger(%v) = %v, want %v", current, got, want)
				}
			}
		})
	}
}

func readDangerFixture() (*safetySampler, entity.Tile) {
	observation := safetyObservation()
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 5, 5, 3, 4),
	)
	return manualSampler(observation, nil, hand), tile(constant.SuitTiao, 5)
}

func TestDangerReadSujiPenalty(t *testing.T) {
	sampler, winTile := readDangerFixture()
	base := sampler.danger(winTile)
	if base <= 0 {
		t.Fatalf("fixture danger = %v, want positive", base)
	}
	sampler.config.Danger.SujiPenalty = 0.5
	if reduced := sampler.danger(winTile); reduced != base*0.5 {
		t.Fatalf("suji danger = %v, want %v", reduced, base*0.5)
	}

	otherObservation := safetyObservation()
	otherObservation.Discards[1] = tilesOf(constant.SuitTong, 1, 2, 3, 4, 5, 6)
	otherHand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 5, 5, 3, 4),
	)
	otherSampler := manualSampler(otherObservation, nil, otherHand)
	baseOther := otherSampler.danger(winTile)
	if baseOther <= 0 {
		t.Fatalf("no-suji fixture danger = %v, want positive", baseOther)
	}
	otherSampler.config.Danger.SujiPenalty = 0.5
	if otherSampler.danger(winTile) != baseOther {
		t.Fatalf("suji penalty applied without suji evidence")
	}
}

func TestDangerReadVisibleWallPenalty(t *testing.T) {
	sampler, winTile := readDangerFixture()
	base := sampler.danger(winTile)
	sampler.observation.OwnTiles = tilesOf(constant.SuitTiao, 5, 5)
	sampler.config.Danger.VisibleWallPenalty = 0.5
	if reduced := sampler.danger(winTile); reduced != base*0.5 {
		t.Fatalf("visible-wall danger = %v, want %v", reduced, base*0.5)
	}
	sampler.observation.OwnTiles = nil
	if unchanged := sampler.danger(winTile); unchanged != base {
		t.Fatalf("visible-wall danger without wall = %v, want %v", unchanged, base)
	}
}

func TestDangerReadProgressWeight(t *testing.T) {
	sampler, winTile := readDangerFixture()
	base := sampler.danger(winTile)
	if base <= 0 {
		t.Fatalf("fixture danger = %v, want positive", base)
	}
	sampler.observation.WallRemaining = 100
	sampler.config.Danger.ProgressWeight = 1
	early := sampler.danger(winTile)
	sampler.observation.WallRemaining = 4
	late := sampler.danger(winTile)
	if late <= early {
		t.Fatalf("late danger %v <= early %v", late, early)
	}
	earlyFactor := 1 + float64(1-float64(100)/float64(constant.WallSize))
	lateFactor := 1 + float64(1-float64(4)/float64(constant.WallSize))
	if late != base*lateFactor || early != base*earlyFactor {
		t.Fatalf("progress scaling late=%v early=%v base=%v", late, early, base)
	}
}

func manualSampler(observation Observation, rules rule.Engine, hands ...[]entity.Tile) *safetySampler {
	sampler := &safetySampler{
		observation: observation,
		config:      DefaultConfig(),
		rules:       rules,
	}
	active := make([]int, 0, len(hands))
	set := [constant.SeatCount][]entity.Tile{}
	for index, hand := range hands {
		seat := index + 1
		if seat >= constant.SeatCount {
			break
		}
		active = append(active, seat)
		set[seat] = hand
	}
	sampler.active = active
	sampler.sets = [][constant.SeatCount][]entity.Tile{set}
	sampler.valid = []bool{true}
	return sampler
}

func countSuit(tiles []entity.Tile, suit constant.Suit) int {
	count := 0
	for _, current := range tiles {
		if current.Suit == suit {
			count++
		}
	}
	return count
}
