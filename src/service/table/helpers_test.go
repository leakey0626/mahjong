package table

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	"mahjong/src/manager/dal/txn"
	"mahjong/src/manager/eventbus"
)

type testPersistence struct {
	mu       sync.Mutex
	created  []txn.StintCreateParam
	attempts []txn.HandSettleParam
	settled  []txn.HandSettleParam
	closed   []txn.StintCloseParam
	ended    []txn.TableCloseParam
	coins    map[int64]int64
	failNext int
}

func (p *testPersistence) createStint(_ context.Context, param txn.StintCreateParam) value.Error {
	p.mu.Lock()
	defer p.mu.Unlock()
	copied := param
	if param.Stint != nil {
		stint := *param.Stint
		copied.Stint = &stint
	}
	p.created = append(p.created, copied)
	return nil
}

func (p *testPersistence) settleHand(_ context.Context, param txn.HandSettleParam) (map[int64]int64, value.Error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.attempts = append(p.attempts, param)
	if p.failNext > 0 {
		p.failNext--
		return nil, status_code.InternalError.ToError("settle failure")
	}
	p.settled = append(p.settled, param)
	if p.coins == nil {
		p.coins = make(map[int64]int64)
	}
	balances := make(map[int64]int64, len(param.Entries))
	for _, entry := range param.Entries {
		p.coins[entry.UserId] += entry.DeltaCoins
		balances[entry.UserId] = p.coins[entry.UserId]
	}
	return balances, nil
}

func (p *testPersistence) closeStint(_ context.Context, param txn.StintCloseParam) value.Error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = append(p.closed, param)
	return nil
}

func (p *testPersistence) closeTable(_ context.Context, param txn.TableCloseParam) value.Error {
	p.mu.Lock()
	defer p.mu.Unlock()
	copied := txn.TableCloseParam{Now: param.Now, StintIds: append([]string(nil), param.StintIds...)}
	p.ended = append(p.ended, copied)
	return nil
}

func (p *testPersistence) failNextSettles(count int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failNext = count
}

func (p *testPersistence) createdParams() []txn.StintCreateParam {
	p.mu.Lock()
	defer p.mu.Unlock()
	result := make([]txn.StintCreateParam, len(p.created))
	copy(result, p.created)
	return result
}

func (p *testPersistence) attemptParams() []txn.HandSettleParam {
	p.mu.Lock()
	defer p.mu.Unlock()
	result := make([]txn.HandSettleParam, len(p.attempts))
	copy(result, p.attempts)
	return result
}

func (p *testPersistence) settledParams() []txn.HandSettleParam {
	p.mu.Lock()
	defer p.mu.Unlock()
	result := make([]txn.HandSettleParam, len(p.settled))
	copy(result, p.settled)
	return result
}

func (p *testPersistence) closedParams() []txn.StintCloseParam {
	p.mu.Lock()
	defer p.mu.Unlock()
	result := make([]txn.StintCloseParam, len(p.closed))
	copy(result, p.closed)
	return result
}

func (p *testPersistence) endedParams() []txn.TableCloseParam {
	p.mu.Lock()
	defer p.mu.Unlock()
	result := make([]txn.TableCloseParam, len(p.ended))
	copy(result, p.ended)
	return result
}

type testEnv struct {
	t       *testing.T
	clock   *atomic.Int64
	cfg     *entity.TableConfig
	deps    Deps
	persist *testPersistence
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	clock := &atomic.Int64{}
	clock.Store(1000)
	cfg := &entity.TableConfig{
		DisconnectLeaveSeconds:         120,
		PendingLeaveActionDelaySeconds: 1,
		DisconnectScanIntervalSeconds:  10,
		EnableBots:                     true,
	}
	persist := &testPersistence{}
	var tableSeq, handSeq, stintSeq, wallSeq atomic.Int64
	deps := Deps{
		Now:          clock.Load,
		BotDelay:     func() time.Duration { return 0 },
		DiceHold:     func() time.Duration { return 0 },
		TickInterval: 2 * time.Millisecond,
		LoadConfig: func() (*entity.TableConfig, error) {
			return cfg, nil
		},
		NewWall: func() (*entity.Wall, value.Error) {
			wall := entity.NewWall()
			wall.ShuffleWith(wallSeq.Add(1))
			return wall, nil
		},
		NewTableId: func() string { return fmt.Sprintf("table-%d", tableSeq.Add(1)) },
		NewHandId:  func() string { return fmt.Sprintf("hand-%d", handSeq.Add(1)) },
		NewStintId: func() string { return fmt.Sprintf("stint-%d", stintSeq.Add(1)) },
		LoadUsers: func(_ context.Context, userIds []int64) (map[int64]*entity.User, value.Error) {
			users := make(map[int64]*entity.User, len(userIds))
			for _, userId := range userIds {
				users[userId] = &entity.User{
					Id:       userId,
					Nickname: fmt.Sprintf("user-%d", userId),
					Avatar:   fmt.Sprintf("avatar-%d", userId),
				}
			}
			return users, nil
		},
		CreateStint: persist.createStint,
		SettleHand:  persist.settleHand,
		CloseStint:  persist.closeStint,
		CloseTable:  persist.closeTable,
	}
	return &testEnv{t: t, clock: clock, cfg: cfg, deps: deps, persist: persist}
}

func (e *testEnv) newActor(hostUserId int64, botCount int) (*Actor, *value.TableView) {
	e.t.Helper()
	table := &entity.Table{
		Id:         "table-actor",
		Config:     e.cfg,
		Status:     constant.TableStatusWaiting,
		HostUserId: hostUserId,
		HostSeat:   0,
		DealerSeat: 0,
		CreatedAt:  e.clock.Load(),
	}
	bus := eventbus.New(table.Id, 0)
	actor := NewActor(e.deps, table, bus, Callbacks{})
	view, err := actor.Bootstrap(context.Background(), hostUserId, botCount)
	if err != nil {
		e.t.Fatalf("bootstrap: %v", err)
	}
	return actor, view
}

// startLegacyActorHand arranges preconditions for tests focused on actions after the deal.
func startLegacyActorHand(t *testing.T, actor *Actor) {
	t.Helper()
	now := actor.deps.Now()
	requireNoError(t, actor.start.Start(actor.table, actor.deps.NewHandId(), now, actor))
}

func exchangeTilesForTest(t *testing.T, tiles []entity.Tile) []entity.Tile {
	t.Helper()
	for suit := constant.SuitWan; suit <= constant.SuitTong; suit++ {
		if entity.CountSuit(tiles, suit) < constant.ExchangeTileCount {
			continue
		}
		selected := make([]entity.Tile, 0, constant.ExchangeTileCount)
		for _, tile := range tiles {
			if tile.Suit == suit {
				selected = append(selected, tile)
				if len(selected) == constant.ExchangeTileCount {
					return selected
				}
			}
		}
	}
	t.Fatalf("no exchange selection in %v", tiles)
	return nil
}

func startActor(t *testing.T, actor *Actor) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	go actor.Run(ctx)
	t.Cleanup(func() {
		cancel()
		select {
		case <-actor.done:
		case <-time.After(3 * time.Second):
			t.Errorf("actor did not stop")
		}
	})
}

func submitActor(t *testing.T, actor *Actor, userId int64, seq int64, payload value.CommandPayload) (value.CommandResult, value.Error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return actor.Submit(ctx, value.Command{
		UserId:  userId,
		TableId: actor.table.Id,
		Seq:     seq,
		Payload: payload,
	})
}

func viewActor(t *testing.T, actor *Actor, viewerId int64) *value.TableView {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	view, err := actor.View(ctx, viewerId, 0, false)
	if err != nil {
		t.Fatalf("actor view: %v", err)
	}
	return view
}

func startManager(t *testing.T, env *testEnv, maxTables int) *Manager {
	t.Helper()
	manager := NewManager(env.deps, maxTables)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		manager.Stop(ctx)
	})
	return manager
}

func submitManager(
	t *testing.T,
	manager *Manager,
	userId int64,
	tableId string,
	seq int64,
	payload value.CommandPayload,
) (value.CommandResult, value.Error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return manager.Submit(ctx, value.Command{
		UserId:  userId,
		TableId: tableId,
		Seq:     seq,
		Payload: payload,
	})
}

func viewManager(t *testing.T, manager *Manager, userId int64, tableId string) *value.TableView {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	view, err := manager.View(ctx, value.ViewQueryParam{UserId: userId, TableId: tableId})
	if err != nil {
		t.Fatalf("manager view: %v", err)
	}
	return view
}

func createTable(t *testing.T, manager *Manager, userId int64, botCount int) *value.TableView {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	view, err := manager.Create(ctx, userId, value.CreateTableOptions{BotCount: botCount})
	if err != nil {
		t.Fatalf("create table: %v", err)
	}
	return view
}

func requireNoError(t *testing.T, err value.Error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v (code %d)", err, err.Code())
	}
}

func requireCode(t *testing.T, err value.Error, code status_code.Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error code %d, got success", code)
	}
	if err.Code() != code {
		t.Fatalf("expected error code %d, got %d (%v)", code, err.Code(), err)
	}
}

func waitUntil(t *testing.T, timeout time.Duration, description string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", description)
}
