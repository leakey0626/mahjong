package hand_test

import (
	"fmt"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	svchand "mahjong/src/service/hand"
)

const testNow int64 = 1_700_000_000

type recordedEvent struct {
	kind    constant.EventKind
	payload value.EventPayload
}

type eventRecorder struct {
	events []recordedEvent
}

func (r *eventRecorder) Emit(kind constant.EventKind, payload value.EventPayload) {
	r.events = append(r.events, recordedEvent{kind: kind, payload: payload})
}

func (r *eventRecorder) count(kind constant.EventKind) int {
	total := 0
	for _, event := range r.events {
		if event.kind == kind {
			total++
		}
	}
	return total
}

func (r *eventRecorder) payloads(kind constant.EventKind) []value.EventPayload {
	result := make([]value.EventPayload, 0)
	for _, event := range r.events {
		if event.kind == kind {
			result = append(result, event.payload)
		}
	}
	return result
}

func (r *eventRecorder) lastPayload(kind constant.EventKind) value.EventPayload {
	for index := len(r.events) - 1; index >= 0; index-- {
		if r.events[index].kind == kind {
			return r.events[index].payload
		}
	}
	return nil
}

type fixture struct {
	table   *entity.Table
	start   *svchand.StartService
	actions *svchand.ActionService
	settle  *svchand.SettleService
	rec     *eventRecorder
}

func newFixture(t *testing.T, seed int64) *fixture {
	t.Helper()
	return newFixtureWithWall(t, func() (*entity.Wall, svchand.Error) {
		wall := entity.NewWall()
		wall.ShuffleWith(seed)
		return wall, nil
	})
}

func newFixtureWithWall(t *testing.T, newWall func() (*entity.Wall, svchand.Error)) *fixture {
	t.Helper()
	return newFixtureWithRules(t, rule.NewStub(), newWall)
}

func newFixtureWithRules(t *testing.T, rules rule.Engine, newWall func() (*entity.Wall, svchand.Error)) *fixture {
	t.Helper()
	settle := svchand.NewSettleService(rules)
	return &fixture{
		table:   newTestTable(t),
		start:   svchand.NewStartService(newWall),
		actions: svchand.NewActionService(rules, settle),
		settle:  settle,
		rec:     &eventRecorder{},
	}
}

func newTestTable(t *testing.T) *entity.Table {
	t.Helper()
	seats := [constant.SeatCount]*entity.Seat{}
	for seat := 0; seat < constant.SeatCount; seat++ {
		seats[seat] = &entity.Seat{
			UserId:       int64(100 + seat),
			Status:       constant.SeatStatusActive,
			StintId:      fmt.Sprintf("stint-%d", seat),
			LastActiveAt: testNow,
		}
	}
	return &entity.Table{
		Id:         "table-1",
		Config:     testTableConfig(),
		Status:     constant.TableStatusWaiting,
		HostUserId: 100,
		HostSeat:   0,
		Seats:      seats,
		CreatedAt:  testNow,
	}
}

func testTableConfig() *entity.TableConfig {
	return &entity.TableConfig{
		ActionTimeoutSeconds:           10,
		DingqueTimeoutSeconds:          20,
		AutoStartDelaySeconds:          1,
		DisconnectLeaveSeconds:         120,
		PendingLeaveActionDelaySeconds: 1,
		DisconnectScanIntervalSeconds:  10,
		EnableBots:                     true,
	}
}

func (f *fixture) startHand(t *testing.T, handId string, now int64) {
	t.Helper()
	if err := f.start.Start(f.table, handId, now, f.rec); err != nil {
		t.Fatalf("start hand %s: %v", handId, err)
	}
}

func (f *fixture) dingqueAll(t *testing.T, now int64, suit constant.Suit) {
	t.Helper()
	for seat := 0; seat < constant.SeatCount; seat++ {
		if err := f.actions.Dingque(f.table, seat, suit, false, now, f.rec); err != nil {
			t.Fatalf("dingque seat %d: %v", seat, err)
		}
	}
}

func (f *fixture) playingTable(t *testing.T, suit constant.Suit) {
	t.Helper()
	f.startHand(t, "hand-1", testNow)
	f.dingqueAll(t, testNow, suit)
}

func requireCode(t *testing.T, err svchand.Error, want status_code.Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error code %d, got nil", want)
	}
	if err.Code() != want {
		t.Fatalf("error code = %d (%v), want %d", err.Code(), err, want)
	}
}

func requireNoError(t *testing.T, err svchand.Error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func tile(suit constant.Suit, rank int) entity.Tile {
	return entity.Tile{Suit: suit, Rank: constant.Rank(rank)}
}

func sameTiles(left, right []entity.Tile) bool {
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

func isSorted(tiles []entity.Tile) bool {
	for index := 1; index < len(tiles); index++ {
		if tiles[index].Less(tiles[index-1]) {
			return false
		}
	}
	return true
}

func countTile(tiles []entity.Tile, target entity.Tile) int {
	count := 0
	for _, current := range tiles {
		if current.Equal(target) {
			count++
		}
	}
	return count
}

func missingTile(tiles []entity.Tile) (entity.Tile, bool) {
	for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
		for rank := constant.RankMin; rank <= constant.RankMax; rank++ {
			candidate := tile(suit, rank)
			if countTile(tiles, candidate) == 0 {
				return candidate, true
			}
		}
	}
	return entity.Tile{}, false
}

func assertConservation(t *testing.T, table *entity.Table) {
	t.Helper()
	current := table.Hand
	if current == nil {
		t.Fatal("conservation check without hand")
	}
	total := current.Wall.Remaining() + current.TileCount() + current.DiscardCount() +
		current.MeldTileCount() + len(current.WinTiles)
	if total != constant.WallSize {
		t.Fatalf("tile conservation broken: wall=%d hands=%d discards=%d melds=%d wins=%d total=%d",
			current.Wall.Remaining(), current.TileCount(), current.DiscardCount(),
			current.MeldTileCount(), len(current.WinTiles), total)
	}
}
