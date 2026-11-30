package table

import (
	"context"
	"math"
	"slices"
	"sort"
	"strconv"
	"sync"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	"mahjong/src/manager/eventbus"
)

const tombstoneTTLSeconds = int64(60)

type seatRef struct {
	TableId string
	Token   string
	Seated  bool
}

type endedRecord struct {
	end       value.TableEndView
	views     map[int64]*value.TableView
	expiresAt int64
	projector *Projector
}

// Manager 是单进程内的多桌注册表，负责路由、一人一桌预留与收桌墓碑。
type Manager struct {
	mu             sync.Mutex
	deps           Deps
	lobbyProjector *Projector
	maxTables      int
	now            func() int64
	ctx            context.Context
	cancel         context.CancelFunc
	wg             sync.WaitGroup
	rooms          map[string]*room
	userIndex      map[int64]*seatRef
	pendingCreates int
	lastTableId    uint64
	ended          map[string]*endedRecord
	stopped        bool
}

// NewManager 构造多桌管理器；maxTables 非正时使用 100。
func NewManager(deps Deps, maxTables int) *Manager {
	deps = deps.withDefaults()
	if maxTables <= 0 {
		maxTables = 100
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{
		deps:           deps,
		lobbyProjector: NewProjector(deps.LoadUsers, deps.BotProfiles),
		maxTables:      maxTables,
		now:            deps.Now,
		lastTableId:    deps.TableIdFloor,
		ctx:            ctx,
		cancel:         cancel,
		rooms:          make(map[string]*room),
		userIndex:      make(map[int64]*seatRef),
		ended:          make(map[string]*endedRecord),
	}
}

// Create 为新用户开一张牌桌并让其入座，可选填充系统机器人。
func (m *Manager) Create(ctx context.Context, userId int64, options value.CreateTableOptions) (*value.TableView, value.Error) {
	if userId <= 0 || userId >= constant.BotUserIDBase {
		return nil, status_code.PermissionDenied.ToError("invalid user")
	}
	if options.BotCount < 0 || options.BotCount >= constant.SeatCount {
		return nil, status_code.ParamInvalid.ToError("invalid bot count")
	}

	token := newId("reserve", m.now())
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return nil, status_code.RequestCanceled.ToError("manager stopped")
	}
	if ref := m.userIndex[userId]; ref != nil {
		if ref.TableId != "" && m.rooms[ref.TableId] == nil {
			delete(m.userIndex, userId)
		}
	}
	if m.userIndex[userId] != nil {
		m.mu.Unlock()
		return nil, status_code.AlreadyExists.ToError("user is already at a table")
	}
	if len(m.rooms)+m.pendingCreates >= m.maxTables {
		m.mu.Unlock()
		return nil, status_code.TooManyRequests.ToError("too many tables")
	}
	m.userIndex[userId] = &seatRef{Token: token}
	m.pendingCreates++
	m.mu.Unlock()

	rollback := func() {
		m.mu.Lock()
		if ref := m.userIndex[userId]; ref != nil && ref.Token == token {
			delete(m.userIndex, userId)
		}
		m.pendingCreates--
		m.mu.Unlock()
	}

	cfg, err := m.deps.LoadConfig()
	if err != nil {
		rollback()
		return nil, status_code.InternalError.WithError(err)
	}
	if cfg == nil {
		rollback()
		return nil, status_code.InternalError.ToError("table config is empty")
	}
	if options.BotCount > 0 && !cfg.EnableBots {
		rollback()
		return nil, status_code.ActionNotAllowed.ToError("bots are disabled")
	}
	tableConfig := *cfg

	now := m.now()
	var tableId string
	if m.deps.NewTableId == nil {
		m.mu.Lock()
		if m.lastTableId < math.MaxUint64 {
			m.lastTableId++
			tableId = strconv.FormatUint(m.lastTableId, 10)
		}
		m.mu.Unlock()
		if tableId == "" {
			rollback()
			return nil, status_code.InternalError.ToError("table numbers exhausted")
		}
	} else {
		tableId = m.deps.NewTableId()
	}
	table := &entity.Table{
		Id:         tableId,
		Config:     &tableConfig,
		Status:     constant.TableStatusWaiting,
		HostUserId: userId,
		HostSeat:   0,
		DealerSeat: 0,
		CreatedAt:  now,
	}
	bus := eventbus.New(tableId, 0)
	currentRoom := &room{}
	actor := NewActor(m.deps, table, bus, Callbacks{
		OnSeatChanged: m.onSeatChanged,
		OnMeta:        m.onMeta,
		OnClosed:      m.onClosed,
	})
	currentRoom.actor = actor
	view, bootErr := actor.Bootstrap(ctx, userId, options.BotCount)
	if bootErr != nil {
		rollback()
		return nil, bootErr
	}

	actorCtx, cancel := context.WithCancel(m.ctx)
	currentRoom.cancel = cancel

	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		cancel()
		actor.Abort(ctx)
		rollback()
		return nil, status_code.RequestCanceled.ToError("manager stopped")
	}
	if m.rooms[tableId] != nil {
		m.mu.Unlock()
		cancel()
		actor.Abort(ctx)
		rollback()
		return nil, status_code.InternalError.ToError("duplicate table id")
	}
	m.wg.Add(1)
	m.rooms[tableId] = currentRoom
	if ref := m.userIndex[userId]; ref != nil && ref.Token == token {
		ref.TableId = tableId
		ref.Seated = true
	}
	m.pendingCreates--
	meta := actor.Meta()
	currentRoom.meta.Store(&meta)
	m.mu.Unlock()

	go func() {
		defer m.wg.Done()
		actor.Run(actorCtx)
	}()
	return actor.projector.withUsers(ctx, view), nil
}

// Submit 按命令的 table_id 或用户当前所在桌路由命令。
func (m *Manager) Submit(ctx context.Context, command value.Command) (value.CommandResult, value.Error) {
	empty := value.CommandResult{}
	if command.UserId <= 0 || command.UserId >= constant.BotUserIDBase {
		return empty, status_code.PermissionDenied.ToError("invalid user")
	}
	join := isJoinSeat(command.Payload)
	reserve := isReserveBotSeat(command.Payload)
	if (join || reserve) && command.TableId == "" {
		return empty, status_code.ParamInvalid.ToError("join seat requires table id")
	}

	now := m.now()
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return empty, status_code.RequestCanceled.ToError("manager stopped")
	}
	m.sweepEndedLocked(now)
	m.cleanupStaleRefLocked(command.UserId)
	tableId := command.TableId
	if tableId == "" {
		if ref := m.userIndex[command.UserId]; ref != nil {
			tableId = ref.TableId
		}
	}
	if tableId == "" {
		m.mu.Unlock()
		return empty, status_code.ParamInvalid.ToError("table id is required")
	}
	currentRoom := m.rooms[tableId]
	if currentRoom == nil {
		if ref := m.userIndex[command.UserId]; ref != nil && ref.TableId == tableId {
			delete(m.userIndex, command.UserId)
		}
		m.mu.Unlock()
		return empty, status_code.TableNotFound.ToError("table not found")
	}

	ref := m.userIndex[command.UserId]
	if join {
		if ref != nil {
			alreadySeatedHere := ref.TableId == tableId && ref.Seated
			reservedHere := ref.TableId == tableId
			m.mu.Unlock()
			if alreadySeatedHere {
				command.TableId = tableId
				return currentRoom.actor.Submit(ctx, command)
			}
			if reservedHere {
				return empty, status_code.AlreadyExists.ToError("already at this table")
			}
			return empty, status_code.AlreadyExists.ToError("already at another table")
		}
		reserveToken := newId("reserve", now)
		m.userIndex[command.UserId] = &seatRef{TableId: tableId, Token: reserveToken}
		m.mu.Unlock()
		command.TableId = tableId
		return currentRoom.actor.submit(ctx, command, func(reply actorReply) {
			m.mu.Lock()
			defer m.mu.Unlock()
			current := m.userIndex[command.UserId]
			if current == nil || current.Token != reserveToken {
				return
			}
			if reply.err == nil && reply.result.Accepted {
				current.Seated = true
			} else if !current.Seated {
				delete(m.userIndex, command.UserId)
			}
		})
	}
	if reserve {
		if ref != nil {
			if ref.Seated {
				m.mu.Unlock()
				return empty, status_code.AlreadyExists.ToError("already seated at table")
			}
			if ref.TableId != tableId {
				m.mu.Unlock()
				return empty, status_code.AlreadyExists.ToError("already at another table")
			}
			m.mu.Unlock()
			command.TableId = tableId
			return currentRoom.actor.Submit(ctx, command)
		}
		reserveToken := newId("reserve", now)
		m.userIndex[command.UserId] = &seatRef{TableId: tableId, Token: reserveToken}
		m.mu.Unlock()
		command.TableId = tableId
		return currentRoom.actor.submit(ctx, command, func(reply actorReply) {
			if reply.err == nil && reply.result.Accepted {
				return
			}
			m.mu.Lock()
			defer m.mu.Unlock()
			current := m.userIndex[command.UserId]
			if current != nil && current.Token == reserveToken && !current.Seated {
				delete(m.userIndex, command.UserId)
			}
		})
	}
	if ref == nil || ref.TableId != tableId || !ref.Seated {
		m.mu.Unlock()
		return empty, status_code.SeatNotFound.ToError("not seated at table")
	}
	m.mu.Unlock()
	command.TableId = tableId
	return currentRoom.actor.Submit(ctx, command)
}

// View 返回指定桌或用户当前桌的视图；牌桌关闭后 60 秒内返回墓碑视图。
func (m *Manager) View(ctx context.Context, param value.ViewQueryParam) (*value.TableView, value.Error) {
	if param.UserId <= 0 || param.UserId >= constant.BotUserIDBase {
		return nil, status_code.PermissionDenied.ToError("invalid user")
	}
	now := m.now()
	explicit := param.TableId != ""
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return nil, status_code.RequestCanceled.ToError("manager stopped")
	}
	m.sweepEndedLocked(now)
	m.cleanupStaleRefLocked(param.UserId)
	tableId := param.TableId
	if tableId == "" {
		if ref := m.userIndex[param.UserId]; ref != nil {
			tableId = ref.TableId
		}
	}
	if tableId == "" {
		m.mu.Unlock()
		return emptyLobbyView(now), nil
	}
	currentRoom := m.rooms[tableId]
	if currentRoom == nil {
		ended := m.ended[tableId]
		if ref := m.userIndex[param.UserId]; ref != nil && ref.TableId == tableId && ended == nil {
			delete(m.userIndex, param.UserId)
		}
		m.mu.Unlock()
		if !explicit {
			return emptyLobbyView(now), nil
		}
		if ended != nil {
			if final := finalView(ended, param.UserId, param.SinceSeq, param.Snapshot, now); final != nil {
				return ended.projector.withUsers(ctx, final), nil
			}
			return tombstoneView(ended, now), nil
		}
		return nil, status_code.TableNotFound.ToError("table not found")
	}
	m.mu.Unlock()

	view, err := currentRoom.actor.View(ctx, param.UserId, param.SinceSeq, param.Snapshot, param.SpectatorSeat)
	if err != nil && err.Code() == status_code.TableNotFound {
		m.mu.Lock()
		ended := m.ended[tableId]
		m.mu.Unlock()
		if !explicit {
			return emptyLobbyView(m.now()), nil
		}
		if ended != nil {
			if final := finalView(ended, param.UserId, param.SinceSeq, param.Snapshot, m.now()); final != nil {
				return ended.projector.withUsers(ctx, final), nil
			}
			return tombstoneView(ended, m.now()), nil
		}
	}
	return view, err
}

func finalView(record *endedRecord, userId int64, sinceSeq int64, snapshot bool, now int64) *value.TableView {
	view := record.views[userId]
	if view == nil {
		return nil
	}
	copied := *view
	copied.ServerTime = now
	if snapshot || sinceSeq >= view.Seq {
		copied.Events = []value.Event{}
	}
	return &copied
}

// List 返回所有牌桌的只读摘要，按创建时间排序。
func (m *Manager) List(ctx context.Context, userId int64) ([]value.TableSummary, value.Error) {
	if userId <= 0 || userId >= constant.BotUserIDBase {
		return nil, status_code.PermissionDenied.ToError("invalid user")
	}
	now := m.now()
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return nil, status_code.RequestCanceled.ToError("manager stopped")
	}
	m.sweepEndedLocked(now)
	rooms := make([]*Meta, 0, len(m.rooms))
	for _, currentRoom := range m.rooms {
		if meta := currentRoom.meta.Load(); meta != nil && !meta.closing {
			rooms = append(rooms, meta)
		}
	}
	m.mu.Unlock()

	result := make([]value.TableSummary, 0, len(rooms))
	ids := make([]int64, 0, len(rooms))
	seen := make(map[int64]bool)
	for _, meta := range rooms {
		summary := meta.TableSummary
		summary.Players = slices.Clone(meta.players[:meta.SeatCount])
		result = append(result, summary)
		for _, player := range summary.Players {
			if !player.IsBot && !seen[player.UserId] {
				seen[player.UserId] = true
				ids = append(ids, player.UserId)
			}
		}
	}
	users := m.lobbyProjector.humanProfiles(ctx, ids)
	for _, summary := range result {
		for i := range summary.Players {
			player := &summary.Players[i]
			player.Nickname, player.Avatar = m.lobbyProjector.identity(player.UserId, player.IsBot, users)
		}
	}
	sort.Slice(result, func(i int, j int) bool {
		if result[i].CreatedAt != result[j].CreatedAt {
			return result[i].CreatedAt < result[j].CreatedAt
		}
		if m.deps.NewTableId == nil && len(result[i].TableId) != len(result[j].TableId) {
			return len(result[i].TableId) < len(result[j].TableId)
		}
		return result[i].TableId < result[j].TableId
	})
	return result, nil
}

// Stop 停止所有牌桌 actor 并中性关闭仍打开的 stint。
func (m *Manager) Stop(ctx context.Context) {
	m.mu.Lock()
	if m.stopped {
		m.mu.Unlock()
		return
	}
	m.stopped = true
	rooms := make([]*room, 0, len(m.rooms))
	for _, currentRoom := range m.rooms {
		rooms = append(rooms, currentRoom)
	}
	m.rooms = make(map[string]*room)
	m.userIndex = make(map[int64]*seatRef)
	m.ended = make(map[string]*endedRecord)
	m.mu.Unlock()

	m.cancel()
	for _, currentRoom := range rooms {
		if currentRoom.cancel != nil {
			currentRoom.cancel()
		}
	}
	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		for _, currentRoom := range rooms {
			currentRoom.actor.Abort(context.Background())
		}
	case <-ctx.Done():
	}
}

func (m *Manager) onSeatChanged(userId int64, tableId string, seated bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped {
		return
	}
	if !seated {
		if ref := m.userIndex[userId]; ref != nil && ref.TableId == tableId {
			delete(m.userIndex, userId)
		}
		return
	}
	if ref := m.userIndex[userId]; ref != nil && ref.TableId == tableId {
		ref.Seated = true
	}
}

func (m *Manager) onMeta(tableId string, meta Meta) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped {
		return
	}
	if currentRoom := m.rooms[tableId]; currentRoom != nil {
		snapshot := meta
		currentRoom.meta.Store(&snapshot)
	}
}

func (m *Manager) onClosed(tableId string, end value.TableEndView) {
	m.mu.Lock()
	currentRoom := m.rooms[tableId]
	if !m.stopped && currentRoom != nil {
		delete(m.rooms, tableId)
		for userId, ref := range m.userIndex {
			if ref.TableId == tableId {
				delete(m.userIndex, userId)
			}
		}
		now := m.now()
		m.sweepEndedLocked(now)
		m.ended[tableId] = &endedRecord{
			end: end, views: end.Views, expiresAt: now + tombstoneTTLSeconds, projector: currentRoom.actor.projector,
		}
	}
	m.mu.Unlock()
	if currentRoom != nil && currentRoom.cancel != nil {
		currentRoom.cancel()
	}
}

func (m *Manager) cleanupStaleRefLocked(userId int64) {
	ref := m.userIndex[userId]
	if ref == nil || ref.TableId == "" {
		return
	}
	if m.rooms[ref.TableId] != nil || m.ended[ref.TableId] != nil {
		return
	}
	delete(m.userIndex, userId)
}

func (m *Manager) sweepEndedLocked(now int64) {
	for tableId, record := range m.ended {
		if now >= record.expiresAt {
			delete(m.ended, tableId)
		}
	}
}

func isJoinSeat(payload value.CommandPayload) bool {
	switch payload.(type) {
	case *value.JoinSeatCommand:
		return true
	}
	return false
}

func isReserveBotSeat(payload value.CommandPayload) bool {
	switch payload.(type) {
	case *value.ReserveBotCommand:
		return true
	}
	return false
}

func emptySeatViews() []value.SeatView {
	seats := make([]value.SeatView, 0, constant.SeatCount)
	for seat := 0; seat < constant.SeatCount; seat++ {
		seats = append(seats, value.SeatView{
			SeatIndex:   seat,
			Status:      constant.SeatStatusEmpty,
			DingqueSuit: constant.Suit(-1),
		})
	}
	return seats
}

func emptyLobbyView(now int64) *value.TableView {
	return &value.TableView{
		Seq:            0,
		NextCommandSeq: 1,
		ServerTime:     now,
		Status:         constant.TableStatusWaiting,
		HostSeat:       -1,
		MySeat:         -1,
		Seats:          emptySeatViews(),
		Events:         []value.Event{},
	}
}

func tombstoneView(record *endedRecord, now int64) *value.TableView {
	return &value.TableView{
		Seq:            record.end.Seq,
		NextCommandSeq: record.end.NextCommandSeq,
		ServerTime:     now,
		TableId:        record.end.TableId,
		Status:         record.end.Status,
		Phase:          record.end.Phase,
		HostSeat:       -1,
		MySeat:         -1,
		Seats:          emptySeatViews(),
		TableEnded:     true,
		Events:         []value.Event{},
	}
}
