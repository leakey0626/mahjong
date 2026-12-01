package rule

import (
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

func testTiles(spec string) []entity.Tile {
	tiles := make([]entity.Tile, 0)
	ranks := make([]int, 0)
	for _, ch := range spec {
		switch {
		case ch >= '1' && ch <= '9':
			ranks = append(ranks, int(ch-'0'))
		case ch == ' ' || ch == '\t' || ch == '\n':
			if len(ranks) > 0 {
				panic("ranks without suit: " + spec)
			}
		case ch == 'w' || ch == 't' || ch == 'o':
			if len(ranks) == 0 {
				panic("suit without ranks: " + spec)
			}
			var suit constant.Suit
			switch ch {
			case 'w':
				suit = constant.SuitWan
			case 't':
				suit = constant.SuitTiao
			default:
				suit = constant.SuitTong
			}
			for _, rank := range ranks {
				tiles = append(tiles, entity.Tile{Suit: suit, Rank: constant.Rank(rank)})
			}
			ranks = ranks[:0]
		default:
			panic("bad char in tile spec: " + spec)
		}
	}
	if len(ranks) > 0 {
		panic("ranks without suit: " + spec)
	}
	entity.SortTiles(tiles)
	return tiles
}

func testTile(suit constant.Suit, rank int) entity.Tile {
	return entity.Tile{Suit: suit, Rank: constant.Rank(rank)}
}

func testPong(suit constant.Suit, rank int) entity.Meld {
	tile := testTile(suit, rank)
	return entity.Meld{Kind: constant.MeldKindPong, Tiles: []entity.Tile{tile, tile, tile}}
}

func testKong(kind constant.MeldKind, suit constant.Suit, rank int) entity.Meld {
	tile := testTile(suit, rank)
	return entity.Meld{Kind: kind, Tiles: []entity.Tile{tile, tile, tile, tile}}
}

func testTable() *entity.Table {
	var seats [constant.SeatCount]*entity.Seat
	for seat := 0; seat < constant.SeatCount; seat++ {
		seats[seat] = &entity.Seat{
			UserId: int64(100 + seat),
			Status: constant.SeatStatusActive,
		}
	}
	return &entity.Table{
		Id:         "table-1",
		Config:     &entity.TableConfig{},
		Status:     constant.TableStatusRunning,
		HostUserId: 100,
		HostSeat:   0,
		Seats:      seats,
	}
}

func testHand(players map[int]*entity.HandPlayer, wallTiles []entity.Tile) *entity.Hand {
	for seat := 0; seat < constant.SeatCount; seat++ {
		if players[seat] != nil {
			players[seat].UserId = int64(100 + seat)
		}
	}
	return &entity.Hand{
		Id:            "hand-1",
		Phase:         constant.HandPhasePlaying,
		Wall:          &entity.Wall{Tiles: wallTiles},
		AfterKongSeat: -1,
		Players:       players,
	}
}

func testPlayer(spec string, melds ...entity.Meld) *entity.HandPlayer {
	return &entity.HandPlayer{
		Tiles: testTiles(spec),
		Melds: melds,
	}
}

func requireOptionKind(t *testing.T, options []*value.ClaimOption, kind constant.ClaimKind) *value.ClaimOption {
	t.Helper()
	for _, option := range options {
		if option != nil && option.Kind == kind {
			return option
		}
	}
	t.Fatalf("option kind %d not found in %+v", kind, options)
	return nil
}

func requireNoOptionKind(t *testing.T, options []*value.ClaimOption, kind constant.ClaimKind) {
	t.Helper()
	for _, option := range options {
		if option != nil && option.Kind == kind {
			t.Fatalf("unexpected option kind %d in %+v", kind, options)
		}
	}
}

func TestLastWallDiscardAllowsOnlyHu(t *testing.T) {
	engine := NewSichuan()
	tile := testTile(constant.SuitTiao, 2)
	input := value.ClaimInput{FromSeat: 0, Tile: tile}
	hand := testHand(map[int]*entity.HandPlayer{
		0: testPlayer("2t"),
		1: testPlayer("111234678w2299t"),
		2: testPlayer("222t1234567899o"),
	}, []entity.Tile{testTile(constant.SuitWan, 8)})

	requireOptionKind(t, engine.ClaimOptions(testTable(), hand, 1, input), constant.ClaimKindPong)
	requireOptionKind(t, engine.ClaimOptions(testTable(), hand, 2, input), constant.ClaimKindKong)
	if _, ok := hand.Wall.Draw(); !ok {
		t.Fatal("fixture wall has no last tile")
	}
	options := engine.ClaimOptions(testTable(), hand, 1, input)
	requireOptionKind(t, options, constant.ClaimKindHu)
	requireNoOptionKind(t, options, constant.ClaimKindPong)
	options = engine.ClaimOptions(testTable(), hand, 2, input)
	requireNoOptionKind(t, options, constant.ClaimKindPong)
	requireNoOptionKind(t, options, constant.ClaimKindKong)
}

func requireFanName(t *testing.T, fans []value.FanItem, name string) {
	t.Helper()
	for _, fan := range fans {
		if fan.Name == name {
			return
		}
	}
	t.Fatalf("fan %q not found in %+v", name, fans)
}

func requireNoFanName(t *testing.T, fans []value.FanItem, name string) {
	t.Helper()
	for _, fan := range fans {
		if fan.Name == name {
			t.Fatalf("unexpected fan %q in %+v", name, fans)
		}
	}
}

func TestFanMultiplier(t *testing.T) {
	cases := []struct {
		fan  int64
		want int64
	}{
		{fan: 0, want: 1},
		{fan: 1, want: 1},
		{fan: 2, want: 2},
		{fan: 3, want: 4},
		{fan: 10, want: 512},
		{fan: 62, want: int64(1) << 61},
		{fan: 63, want: int64(1) << 61},
		{fan: 100, want: int64(1) << 61},
	}
	for _, tc := range cases {
		if got := FanMultiplier(tc.fan); got != tc.want {
			t.Fatalf("FanMultiplier(%d) = %d, want %d", tc.fan, got, tc.want)
		}
	}
}

func TestValidateDingqueAndDiscard(t *testing.T) {
	engine := NewSichuan()
	table := testTable()

	player := testPlayer("123w456w789w1t2t3t4t9o")
	player.HasDingque = true
	player.DingqueSuit = constant.SuitTong
	hand := testHand(map[int]*entity.HandPlayer{0: player}, nil)

	if err := engine.ValidateDingque(table, hand, 0, constant.SuitNone); err == nil || err.Code() != status_code.ParamInvalid {
		t.Fatalf("invalid dingque should be rejected: %v", err)
	}
	if err := engine.ValidateDingque(table, hand, 0, constant.SuitTong); err != nil {
		t.Fatalf("valid dingque rejected: %v", err)
	}
	if err := engine.ValidateDiscard(table, hand, 0, entity.Tile{Suit: constant.SuitNone, Rank: 1}); err == nil || err.Code() != status_code.ParamInvalid {
		t.Fatalf("invalid tile should be rejected: %v", err)
	}
	if err := engine.ValidateDiscard(table, hand, 0, testTile(constant.SuitWan, 1)); err == nil || err.Code() != status_code.ActionNotAllowed {
		t.Fatalf("non-dingque discard should be rejected: %v", err)
	}
	player.Tiles = append(player.Tiles, testTile(constant.SuitTong, 5))
	if err := engine.ValidateDiscard(table, hand, 0, testTile(constant.SuitTong, 5)); err != nil {
		t.Fatalf("dingque discard rejected: %v", err)
	}
	player.Tiles = testTiles("123w456w789w1t2t3t")
	if err := engine.ValidateDiscard(table, hand, 0, testTile(constant.SuitWan, 1)); err != nil {
		t.Fatalf("discard after clearing dingque rejected: %v", err)
	}
	if err := engine.ValidateDiscard(table, hand, 9, testTile(constant.SuitWan, 1)); err == nil || err.Code() != status_code.SeatNotFound {
		t.Fatalf("missing seat should be rejected: %v", err)
	}
	player.HasDingque = false
	if err := engine.ValidateDiscard(table, hand, 0, testTile(constant.SuitWan, 9)); err != nil {
		t.Fatalf("discard without dingque rejected: %v", err)
	}
}

func TestEvaluateFanPatterns(t *testing.T) {
	cases := []struct {
		name        string
		concealed   string
		melds       []entity.Meld
		input       value.WinInput
		wantTotal   int64
		wantPattern string
	}{
		{
			name:        "ping hu",
			concealed:   "123w456w789w123t55t",
			wantTotal:   2,
			wantPattern: "平胡",
		},
		{
			name:        "peng peng hu",
			concealed:   "111w222w333w444t55t",
			wantTotal:   3,
			wantPattern: "碰碰胡",
		},
		{
			name:        "qing yi se",
			concealed:   "123w456w789w123w55w",
			wantTotal:   4,
			wantPattern: "清一色",
		},
		{
			name:        "qing peng",
			concealed:   "111w222w333w444w55w",
			wantTotal:   5,
			wantPattern: "清碰",
		},
		{
			name:        "qi dui",
			concealed:   "11w22w33w44t55t66t77t",
			wantTotal:   4,
			wantPattern: "七对",
		},
		{
			name:        "long qi dui",
			concealed:   "11w22w33w44t55t7777t",
			wantTotal:   6,
			wantPattern: "龙七对",
		},
		{
			name:        "long qi dui with extra root",
			concealed:   "11w22w33w5555t7777t",
			wantTotal:   6,
			wantPattern: "龙七对",
		},
		{
			name:        "qing qi dui",
			concealed:   "11w22w33w44w55w66w77w",
			wantTotal:   6,
			wantPattern: "清七对",
		},
		{
			name:        "qing long qi dui",
			concealed:   "11w22w33w44w55w7777w",
			wantTotal:   7,
			wantPattern: "清龙七对",
		},
		{
			name:        "qing long qi dui with extra root",
			concealed:   "11w22w33w4444w7777w",
			wantTotal:   7,
			wantPattern: "清龙七对",
		},
		{
			name:        "qing peng jin gou diao",
			concealed:   "55w",
			melds:       []entity.Meld{testPong(constant.SuitWan, 1), testPong(constant.SuitWan, 2), testPong(constant.SuitWan, 3), testPong(constant.SuitWan, 4)},
			wantTotal:   5,
			wantPattern: "清碰",
		},
		{
			name:        "four concealed kongs exclude men qing and jin gou diao",
			concealed:   "55t",
			melds:       []entity.Meld{testKong(constant.MeldKindKongConcealed, constant.SuitWan, 1), testKong(constant.MeldKindKongConcealed, constant.SuitWan, 2), testKong(constant.MeldKindKongConcealed, constant.SuitWan, 3), testKong(constant.MeldKindKongConcealed, constant.SuitWan, 4)},
			wantTotal:   6,
			wantPattern: "碰碰胡",
		},
		{
			name:        "exposed kong excludes men qing",
			concealed:   "123w456w789w55t",
			melds:       []entity.Meld{testKong(constant.MeldKindKongExposed, constant.SuitTiao, 1)},
			wantTotal:   2,
			wantPattern: "平胡",
		},
		{
			name:        "added kong excludes men qing",
			concealed:   "123w456w789w55t",
			melds:       []entity.Meld{testKong(constant.MeldKindKongAdded, constant.SuitTiao, 1)},
			wantTotal:   2,
			wantPattern: "平胡",
		},
		{
			name:        "duan yao jiu",
			concealed:   "234w345w456w678t77t",
			wantTotal:   3,
			wantPattern: "平胡",
		},
		{
			name:        "self draw after kong last tile",
			concealed:   "234w345w456w678t77t",
			input:       value.WinInput{SelfDraw: true, AfterKong: true, LastTile: true},
			wantTotal:   6,
			wantPattern: "平胡",
		},
		{
			name:        "discard after kong and rob kong",
			concealed:   "234w345w456w678t77t",
			input:       value.WinInput{AfterKong: true, RobKong: true},
			wantTotal:   5,
			wantPattern: "平胡",
		},
		{
			name:        "last discard has no hai di",
			concealed:   "234w345w456w678t77t",
			input:       value.WinInput{LastTile: true},
			wantTotal:   3,
			wantPattern: "平胡",
		},
		{
			name:        "standard hand with root",
			concealed:   "1111w23w456w789t55t",
			wantTotal:   3,
			wantPattern: "平胡",
		},
		{
			name:        "all simple qing long seven pairs",
			concealed:   "22w33w44w55w66w8888w",
			wantTotal:   8,
			wantPattern: "清龙七对",
		},
		{
			name:        "no cap big multiplier",
			concealed:   "22w33w44w55w66w8888w",
			input:       value.WinInput{SelfDraw: true, AfterKong: true, LastTile: true},
			wantTotal:   11,
			wantPattern: "清龙七对",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := evaluateFan(testTiles(tc.concealed), tc.melds, tc.input)
			if result == nil {
				t.Fatalf("evaluateFan returned nil")
			}
			if result.total != tc.wantTotal {
				t.Fatalf("fan total = %d, want %d (items %+v)", result.total, tc.wantTotal, result.items)
			}
			if len(result.items) == 0 || result.items[0].Name != tc.wantPattern {
				t.Fatalf("pattern = %+v, want %s", result.items, tc.wantPattern)
			}
		})
	}
}

func TestEvaluateFanRejectsInvalidShape(t *testing.T) {
	if result := evaluateFan(testTiles("123w456w789w123t56t"), nil, value.WinInput{}); result != nil {
		t.Fatalf("invalid shape accepted: %+v", result)
	}
	if result := evaluateFan(nil, nil, value.WinInput{}); result != nil {
		t.Fatalf("empty hand accepted: %+v", result)
	}
	if result := evaluateFan(testTiles("11w22w33w44t55t66t77t"), nil, value.WinInput{SelfDraw: false}); result == nil {
		t.Fatal("seven pairs rejected")
	}
}

func TestEvaluateWin(t *testing.T) {
	engine := NewSichuan()
	table := testTable()

	newStandardHand := func() (*entity.Hand, *entity.HandPlayer) {
		players := map[int]*entity.HandPlayer{
			0: testPlayer("123w456w789w1t2t3t4t9o"),
			1: testPlayer("123w456w789w123t5t"),
			2: testPlayer("123w456w789w1t2t3t4t9o"),
			3: testPlayer("123w456w789w1t2t3t4t9o"),
		}
		winner := players[1]
		winner.HasDingque = true
		winner.DingqueSuit = constant.SuitTong
		return testHand(players, testTiles("1w2w3w")), winner
	}

	t.Run("discard win", func(t *testing.T) {
		hand, _ := newStandardHand()
		win := engine.EvaluateWin(table, hand, 1, value.WinInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5)})
		if win == nil {
			t.Fatal("discard win rejected")
		}
		if win.Seat != 1 || win.FromSeat != 0 || win.SelfDraw {
			t.Fatalf("unexpected win identity: %+v", win)
		}
		if len(win.Payers) != 1 || win.Payers[0] != 0 {
			t.Fatalf("payers = %v, want [0]", win.Payers)
		}
		if win.FanTotal != 2 || win.Multiplier != 2 {
			t.Fatalf("fan = %d multiplier = %d, want 2/2", win.FanTotal, win.Multiplier)
		}
		requireFanName(t, win.Fans, "平胡")
	})

	t.Run("self draw skips won players", func(t *testing.T) {
		hand, winner := newStandardHand()
		winner.Tiles = testTiles("123w456w789w123t55t")
		lastDrawn := testTile(constant.SuitTiao, 5)
		winner.LastDrawn = &lastDrawn
		hand.Players[2].Won = true
		win := engine.EvaluateWin(table, hand, 1, value.WinInput{Tile: lastDrawn, SelfDraw: true})
		if win == nil {
			t.Fatal("self draw rejected")
		}
		if len(win.Payers) != 2 || win.Payers[0] != 0 || win.Payers[1] != 3 {
			t.Fatalf("payers = %v, want [0 3]", win.Payers)
		}
		if win.FanTotal != 3 || win.Multiplier != 4 {
			t.Fatalf("fan = %d multiplier = %d, want 3/4", win.FanTotal, win.Multiplier)
		}
		requireFanName(t, win.Fans, "自摸")
	})

	t.Run("concealed dingque suite rejects", func(t *testing.T) {
		hand, winner := newStandardHand()
		winner.DingqueSuit = constant.SuitTiao
		if win := engine.EvaluateWin(table, hand, 1, value.WinInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5)}); win != nil {
			t.Fatalf("dingque concealed win accepted: %+v", win)
		}
	})

	t.Run("meld dingque suite rejects", func(t *testing.T) {
		hand, winner := newStandardHand()
		winner.Tiles = testTiles("123w456w789w5t")
		winner.Melds = []entity.Meld{testPong(constant.SuitTong, 5)}
		winner.DingqueSuit = constant.SuitTong
		if win := engine.EvaluateWin(table, hand, 1, value.WinInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5)}); win != nil {
			t.Fatalf("dingque meld win accepted: %+v", win)
		}
	})

	t.Run("wrong concealed count rejects", func(t *testing.T) {
		hand, winner := newStandardHand()
		winner.Tiles = testTiles("123w456w789w123t")
		if win := engine.EvaluateWin(table, hand, 1, value.WinInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5)}); win != nil {
			t.Fatalf("wrong count win accepted: %+v", win)
		}
	})

	t.Run("won player rejects", func(t *testing.T) {
		hand, winner := newStandardHand()
		winner.Won = true
		if win := engine.EvaluateWin(table, hand, 1, value.WinInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5)}); win != nil {
			t.Fatalf("won player accepted: %+v", win)
		}
	})

	t.Run("won source rejects", func(t *testing.T) {
		hand, _ := newStandardHand()
		hand.Players[0].Won = true
		if win := engine.EvaluateWin(table, hand, 1, value.WinInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5)}); win != nil {
			t.Fatalf("won source accepted: %+v", win)
		}
	})

	t.Run("self draw without tile rejects", func(t *testing.T) {
		hand, winner := newStandardHand()
		winner.Tiles = testTiles("123w456w789w123t55t")
		if win := engine.EvaluateWin(table, hand, 1, value.WinInput{Tile: testTile(constant.SuitTiao, 6), SelfDraw: true}); win != nil {
			t.Fatalf("self draw without tile accepted: %+v", win)
		}
	})

	t.Run("own discard rejects", func(t *testing.T) {
		hand, _ := newStandardHand()
		if win := engine.EvaluateWin(table, hand, 1, value.WinInput{FromSeat: 1, Tile: testTile(constant.SuitTiao, 5)}); win != nil {
			t.Fatalf("own discard accepted: %+v", win)
		}
	})

	t.Run("invalid seat and hand", func(t *testing.T) {
		hand, _ := newStandardHand()
		if win := engine.EvaluateWin(table, hand, 9, value.WinInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5)}); win != nil {
			t.Fatalf("invalid seat accepted: %+v", win)
		}
		if win := engine.EvaluateWin(table, nil, 1, value.WinInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5)}); win != nil {
			t.Fatalf("nil hand accepted: %+v", win)
		}
	})

	t.Run("hand with meld", func(t *testing.T) {
		players := map[int]*entity.HandPlayer{
			0: testPlayer("123w456w789w1t2t3t4t9o"),
			1: testPlayer("234w567w234t5t", testPong(constant.SuitWan, 1)),
			2: testPlayer("123w456w789w1t2t3t4t9o"),
			3: testPlayer("123w456w789w1t2t3t4t9o"),
		}
		winner := players[1]
		winner.HasDingque = true
		winner.DingqueSuit = constant.SuitTong
		hand := testHand(players, testTiles("1w2w3w"))
		win := engine.EvaluateWin(table, hand, 1, value.WinInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5)})
		if win == nil {
			t.Fatal("hand with meld rejected")
		}
		if win.FanTotal != 1 || win.Multiplier != 1 {
			t.Fatalf("fan = %d multiplier = %d, want 1/1", win.FanTotal, win.Multiplier)
		}
		requireNoFanName(t, win.Fans, "门清")
	})

	t.Run("seven pairs with concealed kong rejects", func(t *testing.T) {
		players := map[int]*entity.HandPlayer{
			0: testPlayer("123w456w789w1t2t3t4t9o"),
			1: testPlayer("22w33w44w55t66t7t", testKong(constant.MeldKindKongConcealed, constant.SuitWan, 1)),
			2: testPlayer("123w456w789w1t2t3t4t9o"),
			3: testPlayer("123w456w789w1t2t3t4t9o"),
		}
		hand := testHand(players, testTiles("1w2w3w"))
		if win := engine.EvaluateWin(table, hand, 1, value.WinInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 7)}); win != nil {
			t.Fatalf("seven pairs with concealed kong accepted: %+v", win)
		}
	})
}

func TestClaimOptions(t *testing.T) {
	engine := NewSichuan()
	table := testTable()

	basePlayers := func(player *entity.HandPlayer) map[int]*entity.HandPlayer {
		return map[int]*entity.HandPlayer{
			0: testPlayer("123w456w789w1t2t3t4t9o"),
			1: player,
			2: testPlayer("123w456w789w1t2t3t4t9o"),
			3: testPlayer("123w456w789w1t2t3t4t9o"),
		}
	}

	t.Run("pong only", func(t *testing.T) {
		player := testPlayer("123w678w234t55w12t")
		player.HasDingque = true
		player.DingqueSuit = constant.SuitTong
		hand := testHand(basePlayers(player), testTiles("1w2w3w"))
		options := engine.ClaimOptions(table, hand, 1, value.ClaimInput{FromSeat: 0, Tile: testTile(constant.SuitWan, 5)})
		if len(options) != 1 {
			t.Fatalf("options = %+v, want only pong", options)
		}
		requireOptionKind(t, options, constant.ClaimKindPong)
		requireNoOptionKind(t, options, constant.ClaimKindKong)
		requireNoOptionKind(t, options, constant.ClaimKindHu)
	})

	t.Run("kong and pong", func(t *testing.T) {
		player := testPlayer("123w678w555w123t4t")
		hand := testHand(basePlayers(player), testTiles("1w2w3w"))
		options := engine.ClaimOptions(table, hand, 1, value.ClaimInput{FromSeat: 0, Tile: testTile(constant.SuitWan, 5)})
		if len(options) != 2 {
			t.Fatalf("options = %+v, want kong and pong", options)
		}
		requireOptionKind(t, options, constant.ClaimKindKong)
		requireOptionKind(t, options, constant.ClaimKindPong)
	})

	t.Run("wall empty disables pong and kong", func(t *testing.T) {
		player := testPlayer("123w678w555w123t4t")
		hand := testHand(basePlayers(player), nil)
		options := engine.ClaimOptions(table, hand, 1, value.ClaimInput{FromSeat: 0, Tile: testTile(constant.SuitWan, 5)})
		requireNoOptionKind(t, options, constant.ClaimKindPong)
		requireNoOptionKind(t, options, constant.ClaimKindKong)
	})

	t.Run("hu only", func(t *testing.T) {
		player := testPlayer("123w456w789w123t5t")
		hand := testHand(basePlayers(player), testTiles("1w2w3w"))
		options := engine.ClaimOptions(table, hand, 1, value.ClaimInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5)})
		if len(options) != 1 {
			t.Fatalf("options = %+v, want hu only", options)
		}
		hu := requireOptionKind(t, options, constant.ClaimKindHu)
		requireFanName(t, hu.Fans, "平胡")
		requireNoOptionKind(t, options, constant.ClaimKindPong)
	})

	t.Run("after kong preview", func(t *testing.T) {
		player := testPlayer("123w456w789w123t5t")
		hand := testHand(basePlayers(player), testTiles("1w2w3w"))
		options := engine.ClaimOptions(table, hand, 1, value.ClaimInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5), AfterKong: true})
		hu := requireOptionKind(t, options, constant.ClaimKindHu)
		requireFanName(t, hu.Fans, "杠上炮")
		if hu.FanTotal != 3 {
			t.Fatalf("hu fan total = %d, want 3", hu.FanTotal)
		}
	})

	t.Run("rob kong hu only", func(t *testing.T) {
		player := testPlayer("55w123w456t789t55t")
		hand := testHand(basePlayers(player), testTiles("1w2w3w"))
		options := engine.ClaimOptions(table, hand, 1, value.ClaimInput{FromSeat: 0, Tile: testTile(constant.SuitWan, 5), RobKong: true})
		if len(options) != 1 {
			t.Fatalf("options = %+v, want rob hu only", options)
		}
		hu := requireOptionKind(t, options, constant.ClaimKindHu)
		requireFanName(t, hu.Fans, "抢杠胡")
		requireNoOptionKind(t, options, constant.ClaimKindPong)
	})

	t.Run("multi hu", func(t *testing.T) {
		players := basePlayers(testPlayer("123w456w789w123t5t"))
		players[2] = testPlayer("234w567w789w123t5t")
		hand := testHand(players, testTiles("1w2w3w"))
		input := value.ClaimInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5)}
		first := engine.ClaimOptions(table, hand, 1, input)
		second := engine.ClaimOptions(table, hand, 2, input)
		requireOptionKind(t, first, constant.ClaimKindHu)
		requireOptionKind(t, second, constant.ClaimKindHu)
	})

	t.Run("four melds hu only", func(t *testing.T) {
		player := testPlayer("5t",
			testPong(constant.SuitWan, 1),
			testPong(constant.SuitWan, 2),
			testPong(constant.SuitWan, 3),
			testPong(constant.SuitWan, 4),
		)
		hand := testHand(basePlayers(player), testTiles("1w2w3w"))
		options := engine.ClaimOptions(table, hand, 1, value.ClaimInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5)})
		if len(options) != 1 {
			t.Fatalf("options = %+v, want hu only", options)
		}
		requireOptionKind(t, options, constant.ClaimKindHu)
		requireNoOptionKind(t, options, constant.ClaimKindPong)
		requireNoOptionKind(t, options, constant.ClaimKindKong)
	})

	t.Run("dingque tile has no options", func(t *testing.T) {
		player := testPlayer("55o123w456w789w1t")
		player.HasDingque = true
		player.DingqueSuit = constant.SuitTong
		hand := testHand(basePlayers(player), testTiles("1w2w3w"))
		if options := engine.ClaimOptions(table, hand, 1, value.ClaimInput{FromSeat: 0, Tile: testTile(constant.SuitTong, 5)}); len(options) != 0 {
			t.Fatalf("options = %+v, want none", options)
		}
	})

	t.Run("won seat and won source", func(t *testing.T) {
		hand := testHand(basePlayers(testPlayer("123w456w789w123t5t")), testTiles("1w2w3w"))
		hand.Players[1].Won = true
		if options := engine.ClaimOptions(table, hand, 1, value.ClaimInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5)}); len(options) != 0 {
			t.Fatalf("won seat options = %+v, want none", options)
		}
		hand.Players[1].Won = false
		hand.Players[0].Won = true
		if options := engine.ClaimOptions(table, hand, 1, value.ClaimInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5)}); len(options) != 0 {
			t.Fatalf("won source options = %+v, want none", options)
		}
	})

	t.Run("invalid inputs", func(t *testing.T) {
		hand := testHand(basePlayers(testPlayer("123w456w789w123t5t")), testTiles("1w2w3w"))
		if options := engine.ClaimOptions(table, hand, 9, value.ClaimInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5)}); len(options) != 0 {
			t.Fatalf("invalid seat options = %+v, want none", options)
		}
		if options := engine.ClaimOptions(table, hand, 1, value.ClaimInput{FromSeat: 1, Tile: testTile(constant.SuitTiao, 5)}); len(options) != 0 {
			t.Fatalf("own discard options = %+v, want none", options)
		}
		if options := engine.ClaimOptions(table, hand, 1, value.ClaimInput{FromSeat: 0}); len(options) != 0 {
			t.Fatalf("invalid tile options = %+v, want none", options)
		}
		if options := engine.ClaimOptions(table, nil, 1, value.ClaimInput{FromSeat: 0, Tile: testTile(constant.SuitTiao, 5)}); len(options) != 0 {
			t.Fatalf("nil hand options = %+v, want none", options)
		}
	})
}

func TestTurnOptions(t *testing.T) {
	engine := NewSichuan()
	table := testTable()

	basePlayers := func(player *entity.HandPlayer) map[int]*entity.HandPlayer {
		return map[int]*entity.HandPlayer{
			0: player,
			1: testPlayer("123w456w789w1t2t3t4t9o"),
			2: testPlayer("123w456w789w1t2t3t4t9o"),
			3: testPlayer("123w456w789w1t2t3t4t9o"),
		}
	}

	t.Run("self draw hu", func(t *testing.T) {
		player := testPlayer("123w456w789w123t55t")
		player.HasDingque = true
		player.DingqueSuit = constant.SuitTong
		lastDrawn := testTile(constant.SuitTiao, 5)
		player.LastDrawn = &lastDrawn
		hand := testHand(basePlayers(player), testTiles("1w2w3w"))
		hand.ActingSeat = 0
		options := engine.TurnOptions(table, hand, 0)
		if len(options) != 1 {
			t.Fatalf("options = %+v, want hu only", options)
		}
		hu := requireOptionKind(t, options, constant.ClaimKindHu)
		requireFanName(t, hu.Fans, "自摸")
		requireNoOptionKind(t, options, constant.ClaimKindConcealedKong)
	})

	t.Run("no draw no options", func(t *testing.T) {
		player := testPlayer("123w456w789w123t55t")
		hand := testHand(basePlayers(player), testTiles("1w2w3w"))
		hand.ActingSeat = 0
		if options := engine.TurnOptions(table, hand, 0); len(options) != 0 {
			t.Fatalf("options = %+v, want none", options)
		}
	})

	t.Run("not acting seat", func(t *testing.T) {
		player := testPlayer("123w456w789w123t55t")
		lastDrawn := testTile(constant.SuitTiao, 5)
		player.LastDrawn = &lastDrawn
		hand := testHand(basePlayers(player), testTiles("1w2w3w"))
		hand.ActingSeat = 1
		if options := engine.TurnOptions(table, hand, 0); len(options) != 0 {
			t.Fatalf("options = %+v, want none", options)
		}
	})

	t.Run("concealed kong", func(t *testing.T) {
		player := testPlayer("1111w222w333w444t5t")
		lastDrawn := testTile(constant.SuitWan, 1)
		player.LastDrawn = &lastDrawn
		hand := testHand(basePlayers(player), testTiles("1w2w3w"))
		hand.ActingSeat = 0
		options := engine.TurnOptions(table, hand, 0)
		if len(options) != 1 {
			t.Fatalf("options = %+v, want concealed kong only", options)
		}
		kong := requireOptionKind(t, options, constant.ClaimKindConcealedKong)
		if !kong.Tile.Equal(testTile(constant.SuitWan, 1)) {
			t.Fatalf("kong tile = %+v, want 1w", kong.Tile)
		}
		requireNoOptionKind(t, options, constant.ClaimKindHu)
	})

	t.Run("wall empty disables kong", func(t *testing.T) {
		player := testPlayer("1111w222w333w444t5t")
		lastDrawn := testTile(constant.SuitWan, 1)
		player.LastDrawn = &lastDrawn
		hand := testHand(basePlayers(player), nil)
		hand.ActingSeat = 0
		if options := engine.TurnOptions(table, hand, 0); len(options) != 0 {
			t.Fatalf("options = %+v, want none", options)
		}
	})

	t.Run("dingque kong excluded", func(t *testing.T) {
		player := testPlayer("1111w222w333w444t5t")
		player.HasDingque = true
		player.DingqueSuit = constant.SuitWan
		lastDrawn := testTile(constant.SuitWan, 1)
		player.LastDrawn = &lastDrawn
		hand := testHand(basePlayers(player), testTiles("1w2w3w"))
		hand.ActingSeat = 0
		options := engine.TurnOptions(table, hand, 0)
		requireNoOptionKind(t, options, constant.ClaimKindConcealedKong)
	})

	t.Run("added kong", func(t *testing.T) {
		player := testPlayer("11w2w345w678w9t9t", testPong(constant.SuitWan, 2))
		lastDrawn := testTile(constant.SuitWan, 2)
		player.LastDrawn = &lastDrawn
		hand := testHand(basePlayers(player), testTiles("1w2w3w"))
		hand.ActingSeat = 0
		options := engine.TurnOptions(table, hand, 0)
		if len(options) != 1 {
			t.Fatalf("options = %+v, want added kong only", options)
		}
		kong := requireOptionKind(t, options, constant.ClaimKindAddedKong)
		if !kong.Tile.Equal(testTile(constant.SuitWan, 2)) {
			t.Fatalf("kong tile = %+v, want 2w", kong.Tile)
		}
	})

	t.Run("self draw after kong last tile", func(t *testing.T) {
		player := testPlayer("234w345w456w678t77t")
		lastDrawn := testTile(constant.SuitTiao, 7)
		player.LastDrawn = &lastDrawn
		hand := testHand(basePlayers(player), nil)
		hand.ActingSeat = 0
		hand.AfterKongSeat = 0
		options := engine.TurnOptions(table, hand, 0)
		if len(options) != 1 {
			t.Fatalf("options = %+v, want hu only", options)
		}
		hu := requireOptionKind(t, options, constant.ClaimKindHu)
		requireFanName(t, hu.Fans, "杠上花")
		requireFanName(t, hu.Fans, "海底捞月")
		if hu.FanTotal != 6 {
			t.Fatalf("hu fan total = %d, want 6", hu.FanTotal)
		}
	})

	t.Run("invalid inputs", func(t *testing.T) {
		player := testPlayer("123w456w789w123t55t")
		lastDrawn := testTile(constant.SuitTiao, 5)
		player.LastDrawn = &lastDrawn
		hand := testHand(basePlayers(player), testTiles("1w2w3w"))
		hand.ActingSeat = 0
		if options := engine.TurnOptions(table, hand, 9); len(options) != 0 {
			t.Fatalf("invalid seat options = %+v, want none", options)
		}
		if options := engine.TurnOptions(table, nil, 0); len(options) != 0 {
			t.Fatalf("nil hand options = %+v, want none", options)
		}
		hand.Players[0].Won = true
		if options := engine.TurnOptions(table, hand, 0); len(options) != 0 {
			t.Fatalf("won seat options = %+v, want none", options)
		}
	})
}

func TestWaits(t *testing.T) {
	engine := NewSichuan()
	table := testTable()

	basePlayers := func(player *entity.HandPlayer) map[int]*entity.HandPlayer {
		return map[int]*entity.HandPlayer{
			0: player,
			1: testPlayer("123w456w789w1t2t3t4t9o"),
			2: testPlayer("123w456w789w1t2t3t4t9o"),
			3: testPlayer("123w456w789w1t2t3t4t9o"),
		}
	}
	handWith := func(player *entity.HandPlayer) *entity.Hand {
		hand := testHand(basePlayers(player), testTiles("1w2w3w"))
		hand.ActingSeat = 0
		return hand
	}

	t.Run("single wait", func(t *testing.T) {
		waits := engine.Waits(table, handWith(testPlayer("123w456w789w123t5t")), 0)
		if len(waits) != 1 || !waits[0].Equal(testTile(constant.SuitTiao, 5)) {
			t.Fatalf("waits = %+v, want [5t]", waits)
		}
	})

	t.Run("no wait", func(t *testing.T) {
		hand := handWith(testPlayer("1w4w7w2t5t8t3o6o9o1t4t7t2o"))
		if waits := engine.Waits(table, hand, 0); len(waits) != 0 {
			t.Fatalf("waits = %+v, want none", waits)
		}
	})

	t.Run("own four copies skipped", func(t *testing.T) {
		hand := handWith(testPlayer("5555w123w456t789t"))
		if waits := engine.Waits(table, hand, 0); len(waits) != 0 {
			t.Fatalf("waits = %+v, want none", waits)
		}
	})

	t.Run("flower pig has no waits", func(t *testing.T) {
		player := testPlayer("123w456w789w1t2t3t5o")
		player.HasDingque = true
		player.DingqueSuit = constant.SuitTong
		if waits := engine.Waits(table, handWith(player), 0); len(waits) != 0 {
			t.Fatalf("waits = %+v, want none", waits)
		}
	})

	t.Run("dingque candidates skipped", func(t *testing.T) {
		player := testPlayer("123w456w789w123w5w")
		player.HasDingque = true
		player.DingqueSuit = constant.SuitTong
		waits := engine.Waits(table, handWith(player), 0)
		if len(waits) == 0 {
			t.Fatal("expected at least one wait")
		}
		requireTile := false
		for _, wait := range waits {
			if wait.Suit == constant.SuitTong {
				t.Fatalf("dingque wait %+v in %+v", wait, waits)
			}
			if wait.Equal(testTile(constant.SuitWan, 5)) {
				requireTile = true
			}
		}
		if !requireTile {
			t.Fatalf("waits = %+v, want 5w included", waits)
		}
	})

	t.Run("dead tile still counts", func(t *testing.T) {
		hand := handWith(testPlayer("123w456w789w123t5t"))
		hand.Discards[1] = testTiles("555t")
		waits := engine.Waits(table, hand, 0)
		if len(waits) != 1 || !waits[0].Equal(testTile(constant.SuitTiao, 5)) {
			t.Fatalf("waits = %+v, want [5t]", waits)
		}
	})

	t.Run("hand with meld", func(t *testing.T) {
		hand := handWith(testPlayer("234w567w234t5t", testPong(constant.SuitWan, 1)))
		waits := engine.Waits(table, hand, 0)
		found := false
		for _, wait := range waits {
			if wait.Equal(testTile(constant.SuitTiao, 5)) {
				found = true
			}
		}
		if !found {
			t.Fatalf("waits = %+v, want 5t included", waits)
		}
	})

	t.Run("won seat and invalid inputs", func(t *testing.T) {
		player := testPlayer("123w456w789w123t5t")
		player.Won = true
		if waits := engine.Waits(table, handWith(player), 0); len(waits) != 0 {
			t.Fatalf("won seat waits = %+v, want none", waits)
		}
		hand := handWith(testPlayer("123w456w789w123t5t"))
		if waits := engine.Waits(table, hand, 9); len(waits) != 0 {
			t.Fatalf("invalid seat waits = %+v, want none", waits)
		}
		if waits := engine.Waits(table, nil, 0); len(waits) != 0 {
			t.Fatalf("nil hand waits = %+v, want none", waits)
		}
	})
}

func TestKongTransfers(t *testing.T) {
	engine := NewSichuan()
	table := testTable()

	players := func() map[int]*entity.HandPlayer {
		return map[int]*entity.HandPlayer{
			0: testPlayer("123w"),
			1: testPlayer("456w"),
			2: testPlayer("789w"),
			3: testPlayer("123t"),
		}
	}

	t.Run("exposed kong", func(t *testing.T) {
		hand := testHand(players(), nil)
		transfers := engine.KongTransfers(table, hand, 2, constant.MeldKindKongExposed, 0)
		if len(transfers) != 1 {
			t.Fatalf("transfers = %+v, want 1", transfers)
		}
		transfer := transfers[0]
		if transfer.FromSeat != 0 || transfer.ToSeat != 2 || transfer.Amount != 2 || transfer.Kind != constant.ScoreKindKongExposed {
			t.Fatalf("transfer = %+v", transfer)
		}
	})

	t.Run("exposed kong source won", func(t *testing.T) {
		hand := testHand(players(), nil)
		hand.Players[0].Won = true
		if transfers := engine.KongTransfers(table, hand, 2, constant.MeldKindKongExposed, 0); len(transfers) != 0 {
			t.Fatalf("transfers = %+v, want none", transfers)
		}
	})

	t.Run("exposed kong invalid source", func(t *testing.T) {
		hand := testHand(players(), nil)
		if transfers := engine.KongTransfers(table, hand, 2, constant.MeldKindKongExposed, 2); len(transfers) != 0 {
			t.Fatalf("self source transfers = %+v, want none", transfers)
		}
		if transfers := engine.KongTransfers(table, hand, 2, constant.MeldKindKongExposed, 9); len(transfers) != 0 {
			t.Fatalf("invalid source transfers = %+v, want none", transfers)
		}
	})

	t.Run("added kong", func(t *testing.T) {
		hand := testHand(players(), nil)
		transfers := engine.KongTransfers(table, hand, 2, constant.MeldKindKongAdded, -1)
		if len(transfers) != 3 {
			t.Fatalf("transfers = %+v, want 3", transfers)
		}
		for _, transfer := range transfers {
			if transfer.ToSeat != 2 || transfer.Amount != 1 || transfer.Kind != constant.ScoreKindKongAdded {
				t.Fatalf("transfer = %+v", transfer)
			}
			if transfer.FromSeat == 2 {
				t.Fatalf("konger pays itself: %+v", transfer)
			}
		}
	})

	t.Run("added kong skips won", func(t *testing.T) {
		hand := testHand(players(), nil)
		hand.Players[3].Won = true
		transfers := engine.KongTransfers(table, hand, 2, constant.MeldKindKongAdded, -1)
		if len(transfers) != 2 {
			t.Fatalf("transfers = %+v, want 2", transfers)
		}
		for _, transfer := range transfers {
			if transfer.FromSeat == 3 {
				t.Fatalf("won player pays: %+v", transfer)
			}
		}
	})

	t.Run("concealed kong", func(t *testing.T) {
		hand := testHand(players(), nil)
		transfers := engine.KongTransfers(table, hand, 2, constant.MeldKindKongConcealed, -1)
		if len(transfers) != 3 {
			t.Fatalf("transfers = %+v, want 3", transfers)
		}
		for _, transfer := range transfers {
			if transfer.Amount != 2 || transfer.Kind != constant.ScoreKindKongConcealed {
				t.Fatalf("transfer = %+v", transfer)
			}
		}
	})

	t.Run("konger won", func(t *testing.T) {
		hand := testHand(players(), nil)
		hand.Players[2].Won = true
		if transfers := engine.KongTransfers(table, hand, 2, constant.MeldKindKongConcealed, -1); len(transfers) != 0 {
			t.Fatalf("transfers = %+v, want none", transfers)
		}
	})

	t.Run("pong and invalid inputs", func(t *testing.T) {
		hand := testHand(players(), nil)
		if transfers := engine.KongTransfers(table, hand, 2, constant.MeldKindPong, -1); len(transfers) != 0 {
			t.Fatalf("pong transfers = %+v, want none", transfers)
		}
		if transfers := engine.KongTransfers(table, hand, 9, constant.MeldKindKongConcealed, -1); len(transfers) != 0 {
			t.Fatalf("invalid seat transfers = %+v, want none", transfers)
		}
		if transfers := engine.KongTransfers(table, nil, 2, constant.MeldKindKongConcealed, -1); len(transfers) != 0 {
			t.Fatalf("nil hand transfers = %+v, want none", transfers)
		}
	})
}

func requireZeroSum(t *testing.T, settlement *value.Settlement) {
	t.Helper()
	var sum int64
	for _, entry := range settlement.Entries {
		sum += entry.DeltaCoins
	}
	if sum != 0 {
		t.Fatalf("settlement is not zero sum: %d (%+v)", sum, settlement.Entries)
	}
}

func requireEntry(t *testing.T, settlement *value.Settlement, seat int) *value.SettlementEntry {
	t.Helper()
	for index := range settlement.Entries {
		if settlement.Entries[index].SeatIndex == seat {
			return &settlement.Entries[index]
		}
	}
	t.Fatalf("seat %d not found in %+v", seat, settlement.Entries)
	return nil
}

func requireItem(t *testing.T, entry *value.SettlementEntry, kind constant.ScoreKind, amount int64) {
	t.Helper()
	for _, item := range entry.Items {
		if item.Kind == kind && item.Amount == amount {
			return
		}
	}
	t.Fatalf("item kind %d amount %d not found in %+v", kind, amount, entry.Items)
}

func TestSettleLedgerAndWins(t *testing.T) {
	engine := NewSichuan()
	table := testTable()

	players := map[int]*entity.HandPlayer{
		0: testPlayer("123w456w789w1t2t3t4t9o5o"),
		1: testPlayer("234w345w456w678t77t"),
		2: testPlayer("123w456w789w1t2t3t4t9o"),
		3: testPlayer("123w456w789w1t2t3t4t9o"),
	}
	players[0].HasDingque = true
	players[0].DingqueSuit = constant.SuitTong
	players[1].Won = true
	hand := testHand(players, nil)
	hand.ScoreLedger = []entity.ScoreTransfer{
		{FromSeat: 0, ToSeat: 1, Amount: 2, Kind: constant.ScoreKindKongExposed},
		{FromSeat: 2, ToSeat: 1, Amount: 1, Kind: constant.ScoreKindKongAdded},
		{FromSeat: 3, ToSeat: 1, Amount: 2, Kind: constant.ScoreKindKongConcealed},
		{FromSeat: 0, ToSeat: 1, Amount: 4, Kind: constant.ScoreKindHu},
	}
	hand.Wins = []entity.Win{{
		Seat: 1, FromSeat: 0, Tile: testTile(constant.SuitTiao, 7),
		Fans:     []value.FanItem{{Name: "平胡", Fan: 1}, {Name: "门清", Fan: 1}, {Name: "断幺九", Fan: 1}},
		FanTotal: 3, Multiplier: 4, Payers: []int{0},
	}}

	settlement := engine.Settle(table, hand, constant.HandEndReasonAllWon, 0)
	if len(settlement.Entries) != constant.SeatCount {
		t.Fatalf("entries = %d, want %d", len(settlement.Entries), constant.SeatCount)
	}
	requireZeroSum(t, settlement)

	winner := requireEntry(t, settlement, 1)
	if !winner.Won || winner.DeltaCoins != 9 {
		t.Fatalf("winner = %+v, want delta 9", winner)
	}
	if winner.FanTotal != 3 || winner.Multiplier != 4 || len(winner.Fans) != 3 {
		t.Fatalf("winner fan = %+v", winner)
	}
	requireItem(t, winner, constant.ScoreKindKongExposed, 2)
	requireItem(t, winner, constant.ScoreKindKongAdded, 1)
	requireItem(t, winner, constant.ScoreKindKongConcealed, 2)
	requireItem(t, winner, constant.ScoreKindHu, 4)

	payer := requireEntry(t, settlement, 0)
	if payer.DeltaCoins != -6 || payer.Won || payer.HuaZhu {
		t.Fatalf("payer = %+v, want delta -6 without check", payer)
	}
	requireItem(t, payer, constant.ScoreKindKongExposed, -2)
	requireItem(t, payer, constant.ScoreKindHu, -4)

	if entry := requireEntry(t, settlement, 2); entry.DeltaCoins != -1 {
		t.Fatalf("seat 2 = %+v, want delta -1", entry)
	}
	if entry := requireEntry(t, settlement, 3); entry.DeltaCoins != -2 {
		t.Fatalf("seat 3 = %+v, want delta -2", entry)
	}
}

func TestSettleWallEmptyCheck(t *testing.T) {
	engine := NewSichuan()
	table := testTable()

	pig := testPlayer("123w456w789w1t2t3t5o")
	pig.HasDingque = true
	pig.DingqueSuit = constant.SuitTong
	listener := testPlayer("123w456w789w123t5t")
	listener.HasDingque = true
	listener.DingqueSuit = constant.SuitTong
	nonListener := testPlayer("1w2w3w4w5w7w8w1t2t4t5t7t8t")
	nonListener.HasDingque = true
	nonListener.DingqueSuit = constant.SuitTong
	winner := testPlayer("234w345w456w678t77t")
	winner.HasDingque = true
	winner.DingqueSuit = constant.SuitTong
	winner.Won = true

	hand := testHand(map[int]*entity.HandPlayer{0: pig, 1: listener, 2: nonListener, 3: winner}, nil)
	hand.ScoreLedger = []entity.ScoreTransfer{{FromSeat: 2, ToSeat: 3, Amount: 4, Kind: constant.ScoreKindHu}}

	settlement := engine.Settle(table, hand, constant.HandEndReasonWallEmpty, 0)
	requireZeroSum(t, settlement)

	pigEntry := requireEntry(t, settlement, 0)
	if pigEntry.DeltaCoins != -32 || !pigEntry.HuaZhu || pigEntry.Won {
		t.Fatalf("pig = %+v, want delta -32", pigEntry)
	}
	if len(pigEntry.Items) != 2 {
		t.Fatalf("pig items = %+v, want 2 huazhu payments", pigEntry.Items)
	}
	requireItem(t, pigEntry, constant.ScoreKindCheckHuazhu, -16)
	if len(pigEntry.Tings) != 0 || pigEntry.TingMultiplier != 0 {
		t.Fatalf("pig should not be checked for dajiao: %+v", pigEntry)
	}

	listenerEntry := requireEntry(t, settlement, 1)
	if listenerEntry.DeltaCoins != 18 || listenerEntry.HuaZhu {
		t.Fatalf("listener = %+v, want delta 18", listenerEntry)
	}
	if len(listenerEntry.Tings) != 1 || !listenerEntry.Tings[0].Equal(testTile(constant.SuitTiao, 5)) {
		t.Fatalf("listener tings = %+v, want [5t]", listenerEntry.Tings)
	}
	if listenerEntry.TingFanTotal != 2 || listenerEntry.TingMultiplier != 2 {
		t.Fatalf("listener ting fan = %d multiplier = %d, want 2/2", listenerEntry.TingFanTotal, listenerEntry.TingMultiplier)
	}
	requireItem(t, listenerEntry, constant.ScoreKindCheckHuazhu, 16)
	requireItem(t, listenerEntry, constant.ScoreKindCheckDajiao, 2)

	nonListenerEntry := requireEntry(t, settlement, 2)
	if nonListenerEntry.DeltaCoins != 10 || nonListenerEntry.HuaZhu {
		t.Fatalf("non listener = %+v, want delta 10", nonListenerEntry)
	}
	if len(nonListenerEntry.Tings) != 0 {
		t.Fatalf("non listener tings = %+v, want none", nonListenerEntry.Tings)
	}
	requireItem(t, nonListenerEntry, constant.ScoreKindHu, -4)
	requireItem(t, nonListenerEntry, constant.ScoreKindCheckHuazhu, 16)
	requireItem(t, nonListenerEntry, constant.ScoreKindCheckDajiao, -2)

	winnerEntry := requireEntry(t, settlement, 3)
	if winnerEntry.DeltaCoins != 4 || !winnerEntry.Won {
		t.Fatalf("winner = %+v, want delta 4", winnerEntry)
	}
	if len(winnerEntry.Items) != 1 {
		t.Fatalf("winner items = %+v, want only hu transfer", winnerEntry.Items)
	}
	requireItem(t, winnerEntry, constant.ScoreKindHu, 4)
}

func TestSettleClosedAndMultiWin(t *testing.T) {
	engine := NewSichuan()
	table := testTable()

	t.Run("table closed skips check", func(t *testing.T) {
		pig := testPlayer("123w456w789w1t2t3t5o")
		pig.HasDingque = true
		pig.DingqueSuit = constant.SuitTong
		hand := testHand(map[int]*entity.HandPlayer{
			0: pig,
			1: testPlayer("123w456w789w1t2t3t4t9o"),
			2: testPlayer("123w456w789w1t2t3t4t9o"),
			3: testPlayer("123w456w789w1t2t3t4t9o"),
		}, nil)
		hand.ScoreLedger = []entity.ScoreTransfer{{FromSeat: 2, ToSeat: 1, Amount: 1, Kind: constant.ScoreKindKongAdded}}
		settlement := engine.Settle(table, hand, constant.HandEndReasonTableClosed, 0)
		requireZeroSum(t, settlement)
		pigEntry := requireEntry(t, settlement, 0)
		if pigEntry.DeltaCoins != 0 || pigEntry.HuaZhu || len(pigEntry.Items) != 0 {
			t.Fatalf("pig = %+v, want untouched", pigEntry)
		}
		if entry := requireEntry(t, settlement, 1); entry.DeltaCoins != 1 {
			t.Fatalf("seat 1 = %+v, want delta 1", entry)
		}
		if entry := requireEntry(t, settlement, 2); entry.DeltaCoins != -1 {
			t.Fatalf("seat 2 = %+v, want delta -1", entry)
		}
	})

	t.Run("multi win", func(t *testing.T) {
		players := map[int]*entity.HandPlayer{
			0: testPlayer("123w456w789w1t2t3t4t9o"),
			1: testPlayer("123w456w789w123t55t"),
			2: testPlayer("234w567w789w123t55t"),
			3: testPlayer("123w456w789w1t2t3t4t9o"),
		}
		players[1].Won = true
		players[2].Won = true
		hand := testHand(players, nil)
		hand.ScoreLedger = []entity.ScoreTransfer{
			{FromSeat: 0, ToSeat: 1, Amount: 2, Kind: constant.ScoreKindHu},
			{FromSeat: 0, ToSeat: 2, Amount: 8, Kind: constant.ScoreKindHu},
		}
		hand.Wins = []entity.Win{
			{Seat: 1, FromSeat: 0, Tile: testTile(constant.SuitTiao, 5), Fans: []value.FanItem{{Name: "平胡", Fan: 1}, {Name: "门清", Fan: 1}}, FanTotal: 2, Multiplier: 2, Payers: []int{0}},
			{Seat: 2, FromSeat: 0, Tile: testTile(constant.SuitTiao, 5), Fans: []value.FanItem{{Name: "清一色", Fan: 3}, {Name: "门清", Fan: 1}, {Name: "自摸", Fan: 1}}, FanTotal: 5, Multiplier: 8, Payers: []int{0}},
		}
		settlement := engine.Settle(table, hand, constant.HandEndReasonAllWon, 0)
		requireZeroSum(t, settlement)
		if entry := requireEntry(t, settlement, 0); entry.DeltaCoins != -10 {
			t.Fatalf("seat 0 = %+v, want delta -10", entry)
		}
		first := requireEntry(t, settlement, 1)
		if first.DeltaCoins != 2 || first.FanTotal != 2 || first.Multiplier != 2 {
			t.Fatalf("seat 1 = %+v", first)
		}
		second := requireEntry(t, settlement, 2)
		if second.DeltaCoins != 8 || second.FanTotal != 5 || second.Multiplier != 8 {
			t.Fatalf("seat 2 = %+v", second)
		}
		if entry := requireEntry(t, settlement, 3); entry.DeltaCoins != 0 {
			t.Fatalf("seat 3 = %+v, want delta 0", entry)
		}
	})
}
