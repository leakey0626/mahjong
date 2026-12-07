package table

import (
	"context"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/service/bot"
	"mahjong/src/service/hand"
)

// actionHintBudget 是单次提示计算的时间预算。S 级引擎在最后一次策略更新后
// 把换三张的对手换牌采样从 48 提到 2048，最坏手牌实测已达 ~230ms，叠加多座位
// 并发计算很容易超过 250ms，而提示只按 key 计算一次、超时即永久丢弃（不重试），
// 于是整个换三张窗口都没有提示。各阶段窗口最短也有 30s，放宽到 3s 让计算能完成。
const actionHintBudget = 3 * time.Second

type actionHintKey struct {
	handId          string
	userId          int64
	phase           constant.HandPhase
	seat            int
	turnSeq         int64
	windowId        string
	deadline        int64
	optionsDeadline int64
	task            bot.TaskKind
}

type actionHintTurn struct {
	key    actionHintKey
	cancel context.CancelFunc
	done   bool
	hint   *value.ActionHintView
}

func (a *Actor) syncActionHints(ctx context.Context) {
	if a.deps.HintDecider == nil {
		return
	}
	if a.closed || a.table.Closing {
		a.clearActionHints()
		return
	}
	now := a.deps.Now()
	current := a.table.Hand
	if current == nil || current.Phase == constant.HandPhaseEnded || a.table.PreHandActive() {
		a.clearActionHints()
		return
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		key, ok := a.hintKeyFor(current, seat, now)
		if !ok {
			a.dropActionHint(seat)
			continue
		}
		if turn := a.actionHints[seat]; turn != nil && turn.key == key {
			continue
		}
		a.launchActionHint(ctx, current, seat, key)
	}
}

func (a *Actor) hintKeyFor(current *entity.Hand, seat int, now int64) (actionHintKey, bool) {
	if current == nil {
		return actionHintKey{}, false
	}
	seatState := a.table.SeatAt(seat)
	player := current.PlayerAt(seat)
	if !seatState.Occupied() || seatState.IsBot || seatState.PendingLeave {
		return actionHintKey{}, false
	}
	if player == nil || player.IsBot || player.Won || player.UserId != seatState.UserId {
		return actionHintKey{}, false
	}
	key := actionHintKey{
		handId:  current.Id,
		userId:  player.UserId,
		phase:   current.Phase,
		seat:    seat,
		turnSeq: current.TurnSeq,
	}
	switch current.Phase {
	case constant.HandPhaseExchange:
		if now >= current.ExchangeDeadline || len(player.ExchangeTiles) != 0 {
			return actionHintKey{}, false
		}
		key.task = bot.TaskKindExchange
		key.deadline = current.ExchangeDeadline
	case constant.HandPhaseDingque:
		if now >= current.DingqueDeadline || player.HasDingque {
			return actionHintKey{}, false
		}
		key.task = bot.TaskKindDingque
		key.deadline = current.DingqueDeadline
	case constant.HandPhasePlaying:
		if current.ActingSeat != seat || now >= current.Deadline {
			return actionHintKey{}, false
		}
		// 自摸/杠选项刚过期但 tick 尚未清理时先不排提示，避免给出已失效的建议；
		// ActionTimeout 清空选项后 TurnOptionsDeadline 归零，key 变化再算出牌提示。
		if current.TurnOptionsDeadline > 0 && now >= current.TurnOptionsDeadline {
			return actionHintKey{}, false
		}
		key.task = bot.TaskKindTurn
		key.deadline = current.Deadline
		key.optionsDeadline = current.TurnOptionsDeadline
	case constant.HandPhaseClaiming:
		window := current.ClaimWindow
		if window == nil || now >= window.Deadline || !botClaimSeatEligible(window, seat) {
			return actionHintKey{}, false
		}
		if _, responded := window.Responses[seat]; responded || len(window.Options[seat]) == 0 {
			return actionHintKey{}, false
		}
		key.task = bot.TaskKindClaim
		key.windowId = window.Id
		key.deadline = window.Deadline
	default:
		return actionHintKey{}, false
	}
	return key, true
}

func (a *Actor) launchActionHint(ctx context.Context, current *entity.Hand, seat int, key actionHintKey) {
	observation := bot.Observe(a.table, current, seat)
	decider := a.deps.HintDecider
	runCtx := a.runCtx
	if runCtx == nil {
		runCtx = ctx
	}
	if runCtx == nil {
		runCtx = context.Background()
	}
	hintCtx, cancel := context.WithCancel(runCtx)
	if previous := a.actionHints[seat]; previous != nil && previous.cancel != nil {
		previous.cancel()
	}
	turn := &actionHintTurn{key: key, cancel: cancel}
	a.actionHints[seat] = turn
	done := a.done
	go func() {
		defer cancel()
		event := internalEvent{kind: internalKindActionHint, seat: seat, hint: turn}
		decideCtx, decideCancel := context.WithTimeout(hintCtx, actionHintBudget)
		event.decision, event.err = decideBot(decideCtx, decider, observation)
		if event.err == nil {
			event.err = decideCtx.Err()
		}
		decideCancel()
		select {
		case a.internals <- event:
		case <-hintCtx.Done():
		case <-done:
		}
	}()
}

func (a *Actor) handleActionHintResult(event internalEvent) {
	turn := event.hint
	if turn == nil || event.seat < 0 || event.seat >= constant.SeatCount || a.actionHints[event.seat] != turn {
		return
	}
	turn.done = true
	if event.err != nil || a.closed || a.table.Closing {
		return
	}
	now := a.deps.Now()
	current := a.table.Hand
	key, ok := a.hintKeyFor(current, event.seat, now)
	if !ok || key != turn.key {
		return
	}
	turn.hint = a.legalActionHint(current, event.seat, turn.key, event.decision)
}

func (a *Actor) legalActionHint(current *entity.Hand, seat int, key actionHintKey, decision bot.Decision) *value.ActionHintView {
	player := current.PlayerAt(seat)
	if player == nil || decision.Kind != key.task {
		return nil
	}
	switch key.task {
	case bot.TaskKindExchange:
		tiles := decision.ExchangeTiles[:]
		if hand.ValidateExchangeSelection(tiles, player.Tiles) != nil {
			return nil
		}
		return &value.ActionHintView{
			Task:    constant.HintTaskExchange,
			Tiles:   append([]value.Tile(nil), tiles...),
			TurnSeq: current.TurnSeq,
		}
	case bot.TaskKindDingque:
		if !decision.Suit.Valid() || player.HasDingque {
			return nil
		}
		if a.deps.Rules.ValidateDingque(a.table, current, seat, decision.Suit) != nil {
			return nil
		}
		return &value.ActionHintView{
			Task:    constant.HintTaskDingque,
			Suit:    decision.Suit,
			TurnSeq: current.TurnSeq,
		}
	case bot.TaskKindTurn:
		return a.legalTurnHint(current, seat, player, decision)
	case bot.TaskKindClaim:
		return a.legalClaimHint(current, seat, decision)
	}
	return nil
}

func (a *Actor) legalTurnHint(current *entity.Hand, seat int, player *entity.HandPlayer, decision bot.Decision) *value.ActionHintView {
	if current.ActingSeat != seat || !decision.Tile.Valid() {
		return nil
	}
	switch decision.ClaimKind {
	case constant.ClaimKind(0):
		if !tileInHand(player.Tiles, decision.Tile) {
			return nil
		}
		if a.deps.Rules.ValidateDiscard(a.table, current, seat, decision.Tile) != nil {
			return nil
		}
	case constant.ClaimKindHu, constant.ClaimKindConcealedKong, constant.ClaimKindAddedKong:
		if current.TurnOptionsDeadline <= 0 || a.deps.Now() >= current.TurnOptionsDeadline {
			return nil
		}
		if !botOptionExists(current.TurnOptions, decision.ClaimKind, decision.Tile) {
			return nil
		}
		if decision.ClaimKind == constant.ClaimKindHu && (player.LastDrawn == nil || !player.LastDrawn.Equal(decision.Tile)) {
			return nil
		}
	default:
		return nil
	}
	tile := decision.Tile
	return &value.ActionHintView{
		Task:      constant.HintTaskTurn,
		Tile:      &tile,
		ClaimKind: decision.ClaimKind,
		TurnSeq:   current.TurnSeq,
	}
}

func (a *Actor) legalClaimHint(current *entity.Hand, seat int, decision bot.Decision) *value.ActionHintView {
	window := current.ClaimWindow
	if window == nil || !decision.Tile.Equal(window.Tile) {
		return nil
	}
	switch decision.ClaimKind {
	case constant.ClaimKindPass:
	case constant.ClaimKindHu, constant.ClaimKindKong, constant.ClaimKindPong:
		if !botOptionExists(window.Options[seat], decision.ClaimKind, decision.Tile) {
			return nil
		}
	default:
		return nil
	}
	tile := window.Tile
	return &value.ActionHintView{
		Task:      constant.HintTaskClaim,
		Tile:      &tile,
		ClaimKind: decision.ClaimKind,
		WindowId:  window.Id,
		TurnSeq:   current.TurnSeq,
	}
}

func (a *Actor) attachActionHint(view *value.TableView, viewerId int64, now int64) {
	if view == nil || view.Hand == nil || a.deps.HintDecider == nil || a.closed {
		return
	}
	seat := a.table.SeatOf(viewerId)
	if seat < 0 {
		return
	}
	current := a.table.Hand
	if current == nil || current.Id != view.Hand.HandId {
		return
	}
	turn := a.actionHints[seat]
	if turn == nil || !turn.done || turn.hint == nil {
		return
	}
	key, ok := a.hintKeyFor(current, seat, now)
	if !ok || key != turn.key {
		return
	}
	hint := *turn.hint
	hint.Tiles = append([]value.Tile(nil), turn.hint.Tiles...)
	if turn.hint.Tile != nil {
		tile := *turn.hint.Tile
		hint.Tile = &tile
	}
	view.Hand.ActionHint = &hint
}

func (a *Actor) dropActionHint(seat int) {
	turn := a.actionHints[seat]
	if turn == nil {
		return
	}
	if turn.cancel != nil {
		turn.cancel()
	}
	a.actionHints[seat] = nil
}

func (a *Actor) clearActionHints() {
	for seat := 0; seat < constant.SeatCount; seat++ {
		a.dropActionHint(seat)
	}
}
