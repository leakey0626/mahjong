package bot

import (
	"math/rand"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
)

func tile(suit constant.Suit, rank int) entity.Tile {
	return entity.Tile{Suit: suit, Rank: constant.Rank(rank)}
}

func tilesOf(suit constant.Suit, ranks ...int) []entity.Tile {
	result := make([]entity.Tile, 0, len(ranks))
	for _, rank := range ranks {
		result = append(result, tile(suit, rank))
	}
	return result
}

func concatTiles(groups ...[]entity.Tile) []entity.Tile {
	result := make([]entity.Tile, 0, constant.HandSize)
	for _, group := range groups {
		result = append(result, group...)
	}
	return result
}

func sortedTiles(tiles []entity.Tile) []entity.Tile {
	copied := append([]entity.Tile{}, tiles...)
	entity.SortTiles(copied)
	return copied
}

func sameTileSet(left []entity.Tile, right []entity.Tile) bool {
	left = sortedTiles(left)
	right = sortedTiles(right)
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if !left[index].Equal(right[index]) {
			return false
		}
	}
	return true
}

func TestWaitsMatchesRule(t *testing.T) {
	rules := rule.NewSichuan()
	rng := rand.New(rand.NewSource(20260101))
	checked := 0
	for meldCount := 0; meldCount <= 4; meldCount++ {
		for sample := 0; sample < 120; sample++ {
			dingque := constant.Suit(sample%constant.SuitCount + 1)
			concealed, melds := randomConcealedHand(rng, dingque, meldCount)
			observation := Observation{
				Seat: 0, OwnTiles: concealed, OwnMelds: melds,
				OwnDingqueSuit: dingque, OwnHasDingque: true,
			}
			observation.Melds[0] = melds
			hand := &entity.Hand{Players: map[int]*entity.HandPlayer{
				0: {
					UserId: 1, Tiles: concealed, DingqueSuit: dingque, HasDingque: true,
					Melds: melds,
				},
			}}
			local := waitsFor(observation, concealed, melds)
			official := rules.Waits(nil, hand, 0)
			if !sameTileSet(local, official) {
				t.Fatalf("meldCount=%d sample=%d dingque=%d concealed=%v melds=%v: local=%v rule=%v",
					meldCount, sample, dingque, concealed, melds, local, official)
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatalf("no hands checked")
	}
}

func randomConcealedHand(rng *rand.Rand, dingque constant.Suit, wantedMelds int) ([]entity.Tile, []entity.Meld) {
	pool := make([][]entity.Tile, tileKindCount)
	for kind := 0; kind < tileKindCount; kind++ {
		candidate := kindTile(kind)
		if candidate.Suit == dingque {
			continue
		}
		for copyIndex := 0; copyIndex < constant.CopiesPerTile; copyIndex++ {
			pool[kind] = append(pool[kind], candidate)
		}
	}
	kinds := rng.Perm(tileKindCount)
	melds := make([]entity.Meld, 0, wantedMelds)
	for _, kind := range kinds {
		if len(melds) >= wantedMelds {
			break
		}
		available := len(pool[kind])
		if available < 3 {
			continue
		}
		copies := 3
		kindOfMeld := constant.MeldKindPong
		if available == 4 && rng.Intn(2) == 0 {
			copies = 4
			kindOfMeld = constant.MeldKindKongExposed
		}
		melds = append(melds, entity.Meld{
			Kind:  kindOfMeld,
			Tiles: append([]entity.Tile{}, pool[kind][:copies]...),
		})
		pool[kind] = pool[kind][copies:]
	}
	remaining := make([]entity.Tile, 0, constant.WallSize)
	for kind := 0; kind < tileKindCount; kind++ {
		remaining = append(remaining, pool[kind]...)
	}
	rng.Shuffle(len(remaining), func(i, j int) {
		remaining[i], remaining[j] = remaining[j], remaining[i]
	})
	size := constant.HandSize - 3*len(melds)
	return append([]entity.Tile{}, remaining[:size]...), melds
}

func TestShantenKnownHands(t *testing.T) {
	complete := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 1),
		tilesOf(constant.SuitTiao, 2, 3, 4),
	)
	if got := shantenOf(complete, 0); got != -1 {
		t.Fatalf("complete shanten = %d, want -1", got)
	}
	tenpai := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 1, 2, 3),
	)
	if got := shantenOf(tenpai, 0); got != 0 {
		t.Fatalf("tenpai shanten = %d, want 0", got)
	}
	oneShanten := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 1, 2, 5),
	)
	if got := shantenOf(oneShanten, 0); got != 1 {
		t.Fatalf("one shanten = %d, want 1", got)
	}
	sevenPairs := concatTiles(
		tilesOf(constant.SuitWan, 1, 1, 2, 2, 3, 3),
		tilesOf(constant.SuitTiao, 2, 2, 3, 3, 4, 4),
		tilesOf(constant.SuitTong, 7),
	)
	if got := shantenOf(sevenPairs, 0); got != 0 {
		t.Fatalf("seven pairs shanten = %d, want 0", got)
	}
	meld := entity.Meld{Kind: constant.MeldKindPong, Tiles: tilesOf(constant.SuitTong, 9, 9, 9)}
	meldHand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitWan, 1),
	)
	if got := shantenOf(meldHand, 1); got != 0 {
		t.Fatalf("meld hand shanten = %d, want 0", got)
	}
	observation := Observation{
		Seat: 0, OwnTiles: meldHand, OwnMelds: []entity.Meld{meld},
		OwnDingqueSuit: constant.SuitTiao, OwnHasDingque: true,
	}
	assessment := (&Engine{}).assess13(observation, meldHand, []entity.Meld{meld})
	if !assessment.Ting || !containsTile(assessment.Waits, tile(constant.SuitWan, 1)) {
		t.Fatalf("meld waits = %v", assessment.Waits)
	}
}

func TestDragonSevenPairsCountsOnlyWinningCopies(t *testing.T) {
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 1, 1, 1, 4, 4, 7, 7),
		tilesOf(constant.SuitTiao, 2, 2, 5, 5, 8),
	)
	wait := tile(constant.SuitTiao, 8)
	observation := Observation{OwnTiles: hand, OwnDingqueSuit: constant.SuitTong, OwnHasDingque: true}
	observation.Discards[1] = []entity.Tile{wait}
	config := DefaultConfig()
	config.EnableCorrectSevenPairs = true
	engine := NewEngine(rule.NewSichuan(), config)
	assessment := engine.assess13(observation, hand, nil)
	if assessment.Shanten != 0 || len(assessment.Waits) != 1 || !assessment.Waits[0].Equal(wait) || assessment.Ukeire != 2 {
		t.Fatalf("dragon seven pairs assessment = %+v, want tenpai on two 8 tiao", assessment)
	}
	if shanten := engine.shanten(addTile(hand, wait), 0); shanten != -1 {
		t.Fatalf("complete dragon seven pairs shanten = %d, want -1", shanten)
	}
	observation.Discards[1] = []entity.Tile{wait, wait, wait}
	assessment = engine.assess13(observation, hand, nil)
	if !assessment.Ting || assessment.Ukeire != 0 {
		t.Fatalf("exhausted dragon seven pairs assessment = %+v, want formal tenpai with zero copies", assessment)
	}
}

func TestUkeireMatchesFullShantenRecalculation(t *testing.T) {
	rng := rand.New(rand.NewSource(54331))
	for meldCount := 0; meldCount <= meldLimit; meldCount++ {
		for sample := 0; sample < 100; sample++ {
			dingque := constant.Suit(sample % (constant.SuitCount + 1))
			concealed, melds := randomConcealedHand(rng, dingque, meldCount)
			observation := Observation{
				OwnTiles: concealed, OwnMelds: melds,
				OwnDingqueSuit: dingque, OwnHasDingque: dingque.Valid(),
			}
			observation.Melds[0] = melds
			for range 8 {
				observation.Discards[1] = append(observation.Discards[1], kindTile(rng.Intn(tileKindCount)))
			}
			remaining := remainingCounts(observation)
			for _, correct := range []bool{false, true} {
				engine := Engine{config: Config{EnableCorrectSevenPairs: correct}}
				assessment := engine.assessLight(observation, concealed, melds)
				if assessment.Shanten <= 0 || correct && assessment.Ting {
					continue
				}
				want := 0
				for kind, copies := range remaining {
					drawn := kindTile(kind)
					if copies > 0 && drawn.Suit != dingque && engine.shanten(addTile(concealed, drawn), meldCount) < assessment.Shanten {
						want += copies
					}
				}
				if got := engine.ukeireOf(concealed, melds, assessment, observation); got != want {
					t.Fatalf("concealed %v, %d melds, dingque %d, correct seven pairs %t: ukeire %d, want %d", concealed, meldCount, dingque, correct, got, want)
				}
			}
		}
	}
}

func TestAssessWaitsAndUkeire(t *testing.T) {
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 1, 2, 3),
	)
	observation := Observation{
		Seat: 0, OwnTiles: hand, OwnDingqueSuit: constant.SuitTong, OwnHasDingque: true,
	}
	assessment := (&Engine{}).assess13(observation, hand, nil)
	if assessment.Shanten != 0 || !assessment.Ting || assessment.Pig {
		t.Fatalf("assessment = %+v", assessment)
	}
	want := []entity.Tile{tile(constant.SuitTiao, 1), tile(constant.SuitTiao, 4)}
	if !sameTileSet(assessment.Waits, want) {
		t.Fatalf("waits = %v, want %v", assessment.Waits, want)
	}
	if assessment.Ukeire != 6 {
		t.Fatalf("ukeire = %d, want 6", assessment.Ukeire)
	}

	sevenPairs := concatTiles(
		tilesOf(constant.SuitWan, 1, 1, 2, 2, 3, 3, 4),
		tilesOf(constant.SuitTiao, 1, 1, 2, 2, 3, 3),
	)
	observation = Observation{
		Seat: 0, OwnTiles: sevenPairs, OwnDingqueSuit: constant.SuitTong, OwnHasDingque: true,
	}
	assessment = (&Engine{}).assess13(observation, sevenPairs, nil)
	if assessment.Shanten != 0 || !assessment.Ting || !containsTile(assessment.Waits, tile(constant.SuitWan, 4)) {
		t.Fatalf("seven pairs assessment = %+v", assessment)
	}
	if assessment.Ukeire <= 0 {
		t.Fatalf("seven pairs ukeire = %d, want positive", assessment.Ukeire)
	}

	dingqueHand := concatTiles(
		tilesOf(constant.SuitWan, 1, 1, 2, 2, 3, 3),
		tilesOf(constant.SuitTiao, 1, 1, 2, 2),
		tilesOf(constant.SuitTong, 4, 4),
	)
	observation = Observation{
		Seat: 0, OwnTiles: dingqueHand, OwnDingqueSuit: constant.SuitTong, OwnHasDingque: true,
	}
	assessment = (&Engine{}).assess13(observation, dingqueHand, nil)
	if len(assessment.Waits) != 0 || !assessment.Pig {
		t.Fatalf("pig assessment = %+v", assessment)
	}
}

func containsTile(tiles []entity.Tile, target entity.Tile) bool {
	for _, current := range tiles {
		if current.Equal(target) {
			return true
		}
	}
	return false
}

func TestWaitsIgnoreOpponentVisibleTiles(t *testing.T) {
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 1, 1, 2, 3),
	)
	observation := Observation{
		Seat: 0, OwnTiles: hand, OwnDingqueSuit: constant.SuitTong, OwnHasDingque: true,
	}
	observation.Discards[1] = tilesOf(constant.SuitTiao, 1, 1, 1, 1)
	waits := waitsFor(observation, hand, nil)
	if !sameTileSet(waits, []entity.Tile{tile(constant.SuitTiao, 1), tile(constant.SuitTiao, 4)}) {
		t.Fatalf("waits should ignore opponent rivers: %v", waits)
	}
	remaining := remainingCounts(observation)
	if remaining[kindIndex(tile(constant.SuitTiao, 1))] != 0 {
		t.Fatalf("visible tiao-1 should be exhausted")
	}
}

func TestExactFanAndKongPayments(t *testing.T) {
	rules := rule.NewSichuan()
	hand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitTiao, 2, 3),
		tilesOf(constant.SuitTiao, 4, 4),
	)
	observation := Observation{
		Seat: 0, UserId: 7, OwnTiles: hand, OwnDingqueSuit: constant.SuitTong, OwnHasDingque: true,
	}
	assessment := (&Engine{}).assess13(observation, hand, nil)
	if !assessment.Ting {
		t.Fatalf("expected tenpai: %+v", assessment)
	}
	fan, multiplier, _ := (&Engine{}).bestWaitFan(rules, observation, hand, nil, assessment.Waits)
	if fan != 2 || multiplier != 2 {
		t.Fatalf("fan = %d multiplier = %d, want 2/2", fan, multiplier)
	}

	pureHand := concatTiles(
		tilesOf(constant.SuitWan, 1, 2, 3, 4, 5, 6, 7, 8, 9),
		tilesOf(constant.SuitWan, 1, 1, 2, 2),
	)
	observation = Observation{
		Seat: 2, UserId: 7, OwnTiles: pureHand, OwnDingqueSuit: constant.SuitTong, OwnHasDingque: true,
	}
	assessment = (&Engine{}).assess13(observation, pureHand, nil)
	if !assessment.Ting {
		t.Fatalf("expected pure tenpai: %+v", assessment)
	}
	fan, multiplier, _ = (&Engine{}).bestWaitFan(rules, observation, pureHand, nil, assessment.Waits)
	if fan != 5 || multiplier != 16 {
		t.Fatalf("pure fan = %d multiplier = %d, want 5/16", fan, multiplier)
	}

	observation.Won[3] = true
	if got := (&Engine{}).kongPayment(observation, constant.MeldKindKongConcealed, -1); got != 4 {
		t.Fatalf("concealed kong payment = %d, want 4", got)
	}
	if got := (&Engine{}).kongPayment(observation, constant.MeldKindKongAdded, -1); got != 2 {
		t.Fatalf("added kong payment = %d, want 2", got)
	}
	if got := (&Engine{}).kongPayment(observation, constant.MeldKindKongExposed, 1); got != 2 {
		t.Fatalf("exposed kong payment = %d, want 2", got)
	}
	if got := (&Engine{}).kongPayment(observation, constant.MeldKindKongExposed, 3); got != 0 {
		t.Fatalf("won source should not pay, got %d", got)
	}
}

func TestRemainingCountsIncludeWinTiles(t *testing.T) {
	observation := Observation{
		Seat: 0,
		OwnTiles: []entity.Tile{
			tile(constant.SuitWan, 1), tile(constant.SuitWan, 1),
			tile(constant.SuitWan, 2), tile(constant.SuitWan, 2),
			tile(constant.SuitWan, 2), tile(constant.SuitWan, 3),
		},
		WinTiles: []entity.Tile{tile(constant.SuitWan, 1), tile(constant.SuitWan, 3), tile(constant.SuitWan, 3)},
		Discards: [constant.SeatCount][]entity.Tile{1: {tile(constant.SuitWan, 1)}},
	}
	remaining := remainingCounts(observation)
	if remaining[kindIndex(tile(constant.SuitWan, 1))] != 0 {
		t.Fatalf("wan-1 remaining = %d, want 0", remaining[kindIndex(tile(constant.SuitWan, 1))])
	}
	if remaining[kindIndex(tile(constant.SuitWan, 2))] != 1 {
		t.Fatalf("wan-2 remaining = %d, want 1", remaining[kindIndex(tile(constant.SuitWan, 2))])
	}
	if remaining[kindIndex(tile(constant.SuitTong, 9))] != 4 {
		t.Fatalf("unseen tile remaining = %d, want 4", remaining[kindIndex(tile(constant.SuitTong, 9))])
	}
}
