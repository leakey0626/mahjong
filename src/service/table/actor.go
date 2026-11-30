package table

import (
	"context"
	"reflect"
	"sync"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/log"
	"mahjong/src/kit/status_code"
	"mahjong/src/manager/dal/botprofile"
	"mahjong/src/manager/dal/txn"
	"mahjong/src/manager/eventbus"
	"mahjong/src/service/hand"
)

type actorRequestKind int

const (
	actorRequestSubmit actorRequestKind = 1
	actorRequestView   actorRequestKind = 2
)

type actorReply struct {
	result value.CommandResult
	view   *value.TableView
	err    value.Error
}

type actorRequest struct {
	kind          actorRequestKind
	ctx           context.Context
	command       value.Command
	viewerId      int64
	sinceSeq      int64
	snapshot      bool
	spectatorSeat []*int
	complete      func(actorReply)
	reply         chan actorReply
}

// Actor 串行处理一张牌桌的命令、视图与内部事件，独占牌桌运行时状态。
type Actor struct {
	deps      Deps
	table     *entity.Table
	bus       eventbus.Bus
	callbacks Callbacks
	projector *Projector
	start     *hand.StartService
	actions   *hand.ActionService
	settle    *hand.SettleService

	sequences map[int64]int64
	results   map[int64]commandRecord
	stateSeq  int64

	commands  chan actorRequest
	internals chan internalEvent
	done      chan struct{}
	stopOnce  sync.Once
	runCtx    context.Context

	closed             bool
	exchangeViewSeq    int64
	lastDisconnectScan int64
	botPending         map[string]struct{}
	actionHints        [constant.SeatCount]*actionHintTurn
	pendingSince       map[int]int64
	releaseRetryAt     int64
	closeRetryAt       int64
	diceAnimationUntil time.Time

	endedSettlement    *value.Settlement
	capturedHandId     string
	balances           map[int64]int64
	pendingSettlements map[string]*pendingSettlement
	lastSeenSeq        map[int64]int64
	finalViews         map[int64]*value.TableView
	avatarGiftReadyAt  map[int64]time.Time
	seatReservations   map[int]*seatReservation
}

// NewActor 构造单张牌桌的 actor；调用 Bootstrap 后才可通过 Run 开始处理请求。
func NewActor(deps Deps, table *entity.Table, bus eventbus.Bus, callbacks Callbacks) *Actor {
	deps = deps.withDefaults()
	settle := hand.NewSettleService(deps.Rules)
	return &Actor{
		deps:               deps,
		table:              table,
		bus:                bus,
		callbacks:          callbacks,
		projector:          NewProjector(deps.LoadUsers, deps.BotProfiles),
		start:              hand.NewStartService(deps.NewWall),
		actions:            hand.NewActionService(deps.Rules, settle),
		settle:             settle,
		sequences:          make(map[int64]int64),
		results:            make(map[int64]commandRecord),
		commands:           make(chan actorRequest, 32),
		internals:          make(chan internalEvent, 32),
		done:               make(chan struct{}),
		botPending:         make(map[string]struct{}),
		pendingSince:       make(map[int]int64),
		lastDisconnectScan: deps.Now(),
		balances:           make(map[int64]int64),
		pendingSettlements: make(map[string]*pendingSettlement),
		lastSeenSeq:        make(map[int64]int64),
		finalViews:         make(map[int64]*value.TableView),
		seatReservations:   make(map[int]*seatReservation),
	}
}

// Bootstrap 在 actor 启动前创建 host 与机器人座位，发布初始事件并返回起始视图。
func (a *Actor) Bootstrap(ctx context.Context, hostUserId int64, botCount int) (*value.TableView, value.Error) {
	if hostUserId <= 0 || hostUserId >= constant.BotUserIDBase {
		return nil, status_code.PermissionDenied.ToError("invalid host user")
	}
	if botCount < 0 || botCount >= constant.SeatCount {
		return nil, status_code.ParamInvalid.ToError("invalid bot count")
	}
	if botCount > 0 && !a.table.Config.EnableBots {
		return nil, status_code.ActionNotAllowed.ToError("bots are disabled")
	}

	now := a.deps.Now()
	stintId := a.deps.NewStintId()
	stint := &entity.Stint{
		Id:        stintId,
		TableId:   a.table.Id,
		UserId:    hostUserId,
		SeatIndex: 0,
		StartTime: now,
		Base:      entity.Base{CreateTime: now, ModifyTime: now},
	}
	if err := a.deps.CreateStint(ctx, txn.StintCreateParam{Stint: stint}); err != nil {
		return nil, err
	}
	a.table.Seats[0] = &entity.Seat{
		UserId:       hostUserId,
		Status:       constant.SeatStatusActive,
		StintId:      stintId,
		LastActiveAt: now,
	}
	a.Emit(constant.EventKindTableCreated, &value.TableCreatedEvent{
		HostSeat:   0,
		HostUserId: hostUserId,
	})
	a.Emit(constant.EventKindPlayerSeated, &value.PlayerSeatedEvent{
		SeatIndex: 0,
		UserId:    hostUserId,
	})

	for botId := int64(1); botId <= int64(botCount); botId++ {
		profile := a.deps.BotProfiles.ByBotId(botId)
		if profile == nil {
			a.Abort(ctx)
			return nil, status_code.InternalError.ToError("bot profile missing")
		}
		seat := int(botId)
		botUserId := botprofile.BotUserId(botId)
		stintId := a.deps.NewStintId()
		botStint := &entity.Stint{
			Id:        stintId,
			TableId:   a.table.Id,
			UserId:    botUserId,
			SeatIndex: seat,
			StartTime: now,
			Base:      entity.Base{CreateTime: now, ModifyTime: now},
		}
		if err := a.deps.CreateStint(ctx, txn.StintCreateParam{Stint: botStint}); err != nil {
			a.Abort(ctx)
			return nil, err
		}
		a.table.Seats[seat] = &entity.Seat{
			UserId:       botUserId,
			IsBot:        true,
			Status:       constant.SeatStatusActive,
			StintId:      stintId,
			LastActiveAt: now,
		}
		a.Emit(constant.EventKindPlayerSeated, &value.PlayerSeatedEvent{
			SeatIndex: seat,
			UserId:    botUserId,
			IsBot:     true,
		})
	}
	return a.project(ctx, hostUserId, 0, now), nil
}

// Abort 在 actor 从未启动或已经停止时中性关闭仍打开的 stint，不发布事件。
func (a *Actor) Abort(ctx context.Context) {
	if a.closed {
		return
	}
	now := a.deps.Now()
	closeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	a.captureSettlement(ctx, now)
	a.retryPendingSettlements(ctx, now, true)
	if err := a.closeOpenStints(closeCtx, now); err != nil {
		log.CtxErrorFmt(ctx, "abort table %s stints: %v", a.table.Id, err)
	}
	a.seatReservations = make(map[int]*seatReservation)
	a.closed = true
}

// Submit 将命令投递给 actor 并等待结果。
func (a *Actor) Submit(ctx context.Context, command value.Command) (value.CommandResult, value.Error) {
	return a.submit(ctx, command, nil)
}

func (a *Actor) submit(ctx context.Context, command value.Command, complete func(actorReply)) (value.CommandResult, value.Error) {
	reply := make(chan actorReply, 1)
	request := actorRequest{kind: actorRequestSubmit, ctx: ctx, command: command, reply: reply, complete: complete}
	canceled := status_code.RequestCanceled.ToError("command canceled")
	closed := status_code.TableNotFound.ToError("table closed")
	select {
	case a.commands <- request:
	case <-ctx.Done():
		if complete != nil {
			complete(actorReply{err: canceled})
		}
		return value.CommandResult{}, canceled
	case <-a.done:
		if complete != nil {
			complete(actorReply{err: closed})
		}
		return value.CommandResult{}, closed
	}
	var result actorReply
	select {
	case result = <-reply:
	case <-ctx.Done():
		return value.CommandResult{}, canceled
	case <-a.done:
		select {
		case result = <-reply:
		default:
			return value.CommandResult{}, closed
		}
	}
	result.result.View = a.projector.withUsers(ctx, result.result.View)
	return result.result, result.err
}

// View 返回指定观察者的增量视图。
func (a *Actor) View(ctx context.Context, viewerId int64, sinceSeq int64, snapshot bool, spectatorSeat ...*int) (*value.TableView, value.Error) {
	if viewerId <= 0 || viewerId >= constant.BotUserIDBase {
		return nil, status_code.PermissionDenied.ToError("invalid viewer")
	}
	reply := make(chan actorReply, 1)
	request := actorRequest{
		kind: actorRequestView, ctx: ctx, viewerId: viewerId, sinceSeq: sinceSeq, snapshot: snapshot, spectatorSeat: spectatorSeat, reply: reply,
	}
	select {
	case a.commands <- request:
	case <-ctx.Done():
		return nil, status_code.RequestCanceled.ToError("view canceled")
	case <-a.done:
		return nil, status_code.TableNotFound.ToError("table closed")
	}
	select {
	case result := <-reply:
		return a.projector.withUsers(ctx, result.view), result.err
	case <-ctx.Done():
		return nil, status_code.RequestCanceled.ToError("view canceled")
	case <-a.done:
		select {
		case result := <-reply:
			return a.projector.withUsers(ctx, result.view), result.err
		default:
			return nil, status_code.TableNotFound.ToError("table closed")
		}
	}
}

// Run 在给定上下文中串行处理请求与定时检查，收到取消或收桌后退出。
func (a *Actor) Run(ctx context.Context) {
	a.runCtx = ctx
	defer a.clearActionHints()
	stop := func() { a.stopOnce.Do(func() { close(a.done) }) }
	defer stop()
	ticker := time.NewTicker(a.deps.TickInterval)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case request := <-a.commands:
			if ctx.Err() != nil {
				return
			}
			a.handleRequest(ctx, request)
			if a.closed {
				return
			}
		case event := <-a.internals:
			if ctx.Err() != nil {
				return
			}
			a.handleInternal(ctx, event)
			if a.closed {
				return
			}
		case <-ticker.C:
			if ctx.Err() != nil {
				return
			}
			a.handleTick(ctx)
			if a.closed {
				return
			}
		}
	}
}

// Meta 返回牌桌摘要，仅用于管理器在 actor 内同步。
func (a *Actor) Meta() Meta {
	meta := Meta{
		TableSummary: value.TableSummary{
			TableId:    a.table.Id,
			Status:     a.table.Status,
			HostSeat:   a.table.HostSeat,
			HostUserId: a.table.HostUserId,
			CreatedAt:  a.table.CreatedAt,
		},
		closing: a.table.Closing,
	}
	for seat, current := range a.table.Seats {
		if !current.Occupied() {
			continue
		}
		meta.players[meta.SeatCount] = value.TablePlayerSummary{
			SeatIndex: seat,
			UserId:    current.UserId,
			IsBot:     current.IsBot,
		}
		meta.SeatCount++
		if current.IsBot {
			meta.BotCount++
		} else {
			meta.HumanCount++
		}
	}
	meta.Joinable = !meta.closing && !a.handActive() && meta.SeatCount < constant.SeatCount
	if current := a.table.Hand; current != nil {
		meta.Phase = current.Phase
		meta.WallRemaining = current.Wall.Remaining()
	}
	return meta
}

// Emit 将手牌服务产生的事件发布到本桌总线。
func (a *Actor) Emit(kind constant.EventKind, payload value.EventPayload) {
	if ended, ok := payload.(*value.HandEndedEvent); ok && ended.Settlement != nil {
		a.endedSettlement = ended.Settlement
	}
	event := a.bus.Publish(kind, payload, a.deps.Now())
	if pending, ok := payload.(*value.PlayerPendingLeaveEvent); ok {
		if seat := a.table.SeatAt(pending.SeatIndex); seat != nil && seat.IsBot {
			// A bot keeps its current hand actions until settlement.
			return
		}
	}
	a.stateSeq = event.Seq
}

func (a *Actor) handleRequest(ctx context.Context, request actorRequest) {
	if request.ctx.Err() != nil {
		request.respond(actorReply{err: status_code.RequestCanceled.ToError("request canceled")})
		return
	}
	if request.kind == actorRequestView {
		if a.closed {
			request.reply <- actorReply{err: status_code.TableNotFound.ToError("table closed")}
			return
		}
		now := a.deps.Now()
		if seat := a.table.SeatOf(request.viewerId); seat >= 0 {
			a.table.Seats[seat].LastActiveAt = now
		}
		sinceSeq := request.sinceSeq
		if request.snapshot {
			sinceSeq = a.bus.Seq()
		}
		request.respond(actorReply{view: a.project(ctx, request.viewerId, sinceSeq, now, request.spectatorSeat...)})
		return
	}
	result, err := a.handleCommand(ctx, request.command)
	request.respond(actorReply{result: result, err: err})
}

func (request actorRequest) respond(reply actorReply) {
	if request.complete != nil {
		request.complete(reply)
	}
	request.reply <- reply
}

func (a *Actor) handleCommand(ctx context.Context, command value.Command) (value.CommandResult, value.Error) {
	empty := value.CommandResult{}
	if command.UserId <= 0 || command.UserId >= constant.BotUserIDBase {
		return empty, status_code.PermissionDenied.ToError("invalid command user")
	}
	if a.closed {
		if view := a.finalViews[command.UserId]; view != nil {
			return value.CommandResult{Seq: command.Seq, TableId: view.TableId, View: view}, nil
		}
		return empty, status_code.TableNotFound.ToError("table closed")
	}
	if command.Seq <= 0 {
		return empty, status_code.ParamInvalid.ToError("command seq must be positive")
	}
	now := a.deps.Now()
	if seat := a.table.SeatOf(command.UserId); seat >= 0 {
		a.table.Seats[seat].LastActiveAt = now
	}
	if watermark, ok := a.sequences[command.UserId]; ok {
		if command.Seq == watermark {
			if record, found := a.results[command.UserId]; found && reflect.DeepEqual(record.payload, command.Payload) {
				return record.result, record.err
			}
			return empty, status_code.StaleSequence.ToError("sequence already used by another command")
		}
		if command.Seq < watermark {
			return empty, status_code.StaleSequence.ToError("stale command sequence")
		}
	}

	if a.table.Closing {
		return empty, status_code.ActionNotAllowed.ToError("table is closing")
	}
	beforeSeq := a.bus.Seq()
	a.sequences[command.UserId] = command.Seq

	err := a.dispatch(ctx, command, now)
	a.afterMutation(ctx, now)

	result := value.CommandResult{
		Seq:      command.Seq,
		Accepted: err == nil,
		TableId:  a.table.Id,
	}
	if a.table.PreHandActive() {
		result.HandId = a.table.PreHand.HandId
	} else if current := a.table.Hand; current != nil {
		result.HandId = current.Id
	}
	result.View = a.project(ctx, command.UserId, beforeSeq, now)
	if watermark, ok := a.sequences[command.UserId]; ok && watermark == command.Seq {
		a.results[command.UserId] = commandRecord{payload: command.Payload, result: result, err: err}
	}
	return result, err
}

func (a *Actor) dispatch(ctx context.Context, command value.Command, now int64) value.Error {
	if command.Payload == nil {
		return status_code.ParamInvalid.ToError("missing command payload")
	}
	switch payload := command.Payload.(type) {
	case *value.JoinSeatCommand:
		return a.handleJoinSeat(ctx, command.UserId, payload, now)
	case *value.LeaveSeatCommand:
		return a.handleLeaveSeat(ctx, command.UserId, now)
	case *value.StartHandCommand:
		return a.handleStartHand(command.UserId, now)
	case *value.RollDiceCommand:
		return a.handleRollDice(command.UserId, payload, now)
	case *value.ExchangeCommand:
		return a.handleExchange(command.UserId, payload, now)
	case *value.DingqueCommand:
		return a.handleDingque(command.UserId, payload, now)
	case *value.DiscardCommand:
		return a.handleDiscard(command.UserId, payload, now)
	case *value.EndTableCommand:
		return a.handleEndTable(ctx, command.UserId, now)
	case *value.AddBotCommand:
		return a.handleAddBot(ctx, command.UserId, payload, now)
	case *value.RemoveBotCommand:
		return a.handleRemoveBot(ctx, command.UserId, payload, now)
	case *value.ReserveBotCommand:
		return a.handleReserveBotSeat(ctx, command.UserId, payload, now)
	case *value.FillBotsCommand:
		return a.handleFillBots(ctx, command.UserId, now)
	case *value.ClaimCommand:
		return a.handleClaim(command.UserId, payload, now)
	case *value.PassCommand:
		return a.handlePass(command.UserId, payload, now)
	case *value.AvatarInteractionCommand:
		return a.handleAvatarInteraction(command.UserId, payload)
	default:
		return status_code.ParamInvalid.ToError("unknown command kind")
	}
}

func (a *Actor) project(_ context.Context, viewerId int64, sinceSeq int64, now int64, spectatorSeat ...*int) *value.TableView {
	var settlement *value.Settlement
	if current := a.table.Hand; current != nil && current.Phase == constant.HandPhaseEnded {
		settlement = a.settlementFor(current.Id)
	}
	var myCoins *int64
	if coins, ok := a.balances[viewerId]; ok {
		current := coins
		myCoins = &current
	}
	nextCommandSeq := a.sequences[viewerId] + 1
	a.updateDiceAnimationView()
	view := a.projector.projectSnapshot(
		a.table,
		viewerId,
		nextCommandSeq,
		a.bus.Seq(),
		now,
		a.closed,
		settlement,
		myCoins,
		a.avatarEventsSince(sinceSeq),
		spectatorSeat...,
	)
	view.AvatarGiftCooldownMS = a.avatarGiftCooldownMS(viewerId)
	if view.MySeat >= 0 && viewerId < constant.BotUserIDBase {
		a.lastSeenSeq[viewerId] = view.Seq
	}
	a.attachActionHint(view, viewerId, now)
	return view
}

func (a *Actor) settlementFor(handId string) *value.Settlement {
	if a.endedSettlement != nil && a.endedSettlement.HandId == handId {
		return a.endedSettlement
	}
	return a.settle.LastSettlement(handId)
}

func (a *Actor) syncMeta() {
	if a.callbacks.OnMeta != nil {
		a.callbacks.OnMeta(a.table.Id, a.Meta())
	}
}

func (a *Actor) handPhase() constant.HandPhase {
	if current := a.table.Hand; current != nil {
		return current.Phase
	}
	return constant.HandPhase(0)
}
