package hand

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/rule"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

// ActionService 处理定缺、出牌、摸牌轮转与荒庄。
type ActionService struct {
	rules  rule.Engine
	settle *SettleService
}

// NewActionService 使用规则引擎与结算服务构造动作服务。
func NewActionService(rules rule.Engine, settle *SettleService) *ActionService {
	return &ActionService{rules: rules, settle: settle}
}

// Dingque 为指定座位定缺；forced 表示这是超时或机器人兜底选择。
func (a *ActionService) Dingque(table *entity.Table, seat int, suit constant.Suit, forced bool, now int64, emit Emitter) Error {
	current, player, err := a.requirePhasePlayer(table, seat, constant.HandPhaseDingque)
	if err != nil {
		return err
	}
	if !suit.Valid() {
		return status_code.ParamInvalid.ToError("invalid dingque suit")
	}
	if player.HasDingque {
		return status_code.ActionNotAllowed.ToError("seat already chose dingque")
	}
	if ruleErr := a.rules.ValidateDingque(table, current, seat, suit); ruleErr != nil {
		return ruleErr
	}

	player.HasDingque = true
	player.DingqueSuit = suit
	current.Actions = append(current.Actions, entity.Action{
		Seat:   seat,
		Kind:   constant.ActionKindDingque,
		Suit:   suit,
		Forced: forced,
		At:     now,
	})
	emit.Emit(constant.EventKindDingqueChosen, &value.DingqueChosenEvent{
		HandId:      current.Id,
		SeatIndex:   seat,
		OwnerUserId: player.UserId,
		Suit:        suit,
		Forced:      forced,
	})

	if current.DingquePending() {
		return nil
	}
	return a.finishDingque(table, current, now, emit)
}

// AutoDingque 为指定座位机械选择手中张数最少的花色。
func (a *ActionService) AutoDingque(table *entity.Table, seat int, now int64, emit Emitter) Error {
	_, player, err := a.requirePhasePlayer(table, seat, constant.HandPhaseDingque)
	if err != nil {
		return err
	}
	if player.HasDingque {
		return status_code.ActionNotAllowed.ToError("seat already chose dingque")
	}
	return a.Dingque(table, seat, autoDingqueSuit(player.Tiles), true, now, emit)
}

// Discard 让指定座位打出一张手牌；forced 表示这是超时或机器人兜底选择。
func (a *ActionService) Discard(table *entity.Table, seat int, tile entity.Tile, forced bool, now int64, emit Emitter) Error {
	current, player, err := a.requirePhasePlayer(table, seat, constant.HandPhasePlaying)
	if err != nil {
		return err
	}
	if current.ActingSeat != seat {
		return status_code.NotActingPlayer.ToError("seat is not acting")
	}
	if !tile.Valid() {
		return status_code.ParamInvalid.ToError("invalid discard tile")
	}
	if ruleErr := a.rules.ValidateDiscard(table, current, seat, tile); ruleErr != nil {
		return ruleErr
	}

	remaining, ok := removeTile(player.Tiles, tile)
	if !ok {
		return status_code.ActionNotAllowed.ToError("tile not in hand")
	}
	afterKong := current.AfterKongSeat == seat
	player.Tiles = remaining
	player.LastDrawn = nil
	current.ClearTurnOptions()
	current.AfterKongSeat = -1

	discard := entity.Discard{
		Seat:    seat,
		Tile:    tile,
		TurnSeq: current.TurnSeq,
		Forced:  forced,
		At:      now,
	}
	current.Discards[seat] = append(current.Discards[seat], tile)
	current.LastDiscard = &discard
	current.Actions = append(current.Actions, entity.Action{
		Seat:    seat,
		Kind:    constant.ActionKindDiscard,
		Tile:    tile,
		Forced:  forced,
		TurnSeq: current.TurnSeq,
		At:      now,
	})
	emit.Emit(constant.EventKindTileDiscarded, &value.TileDiscardedEvent{
		HandId:        current.Id,
		SeatIndex:     seat,
		Tile:          tile,
		TurnSeq:       current.TurnSeq,
		Forced:        forced,
		WallRemaining: current.Wall.Remaining(),
	})

	return a.openDiscardWindow(table, current, seat, tile, afterKong, now, emit)
}

// AutoDiscard 为指定座位机械选择一张牌打出。
func (a *ActionService) AutoDiscard(table *entity.Table, seat int, now int64, emit Emitter) Error {
	current, player, err := a.requirePhasePlayer(table, seat, constant.HandPhasePlaying)
	if err != nil {
		return err
	}
	if current.ActingSeat != seat {
		return status_code.NotActingPlayer.ToError("seat is not acting")
	}
	tile, ok := autoDiscardTile(player)
	if !ok {
		return status_code.InternalError.ToError("acting player has no tiles")
	}
	return a.Discard(table, seat, tile, true, now, emit)
}

// DingqueTimeout 在定缺截止后为所有未定缺座位自动定缺。
func (a *ActionService) DingqueTimeout(table *entity.Table, now int64, emit Emitter) Error {
	if table == nil || table.Hand == nil || table.Hand.Phase != constant.HandPhaseDingque {
		return nil
	}
	current := table.Hand
	if now < current.DingqueDeadline {
		return nil
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		player := current.Players[seat]
		if player == nil || player.HasDingque {
			continue
		}
		if err := a.AutoDingque(table, seat, now, emit); err != nil {
			return err
		}
		if current.Phase != constant.HandPhaseDingque {
			break
		}
	}
	return nil
}

// ActionTimeout 在行动或鸣牌截止后自动处理当前阶段。
func (a *ActionService) ActionTimeout(table *entity.Table, now int64, emit Emitter) Error {
	if table == nil || table.Hand == nil {
		return nil
	}
	current := table.Hand
	switch current.Phase {
	case constant.HandPhaseClaiming:
		return a.ClaimTimeout(table, now, emit)
	case constant.HandPhasePlaying:
		if current.TurnOptionsDeadline > 0 && now >= current.TurnOptionsDeadline {
			current.ClearTurnOptions()
		}
		if now < current.Deadline {
			return nil
		}
		return a.AutoDiscard(table, current.ActingSeat, now, emit)
	default:
		return nil
	}
}

func (a *ActionService) requirePhasePlayer(table *entity.Table, seat int, phase constant.HandPhase) (*entity.Hand, *entity.HandPlayer, Error) {
	if table == nil || table.Hand == nil {
		return nil, nil, status_code.HandNotFound.ToError("no active hand")
	}
	current := table.Hand
	if current.Phase != phase {
		return nil, nil, status_code.ActionNotAllowed.ToError("action not allowed in current phase")
	}
	player := current.PlayerAt(seat)
	if player == nil {
		return nil, nil, status_code.SeatNotFound.ToError("seat not found in hand")
	}
	return current, player, nil
}

func (a *ActionService) finishDingque(table *entity.Table, current *entity.Hand, now int64, emit Emitter) Error {
	current.Phase = constant.HandPhasePlaying
	current.DingqueDeadline = 0
	var suits [constant.SeatCount]constant.Suit
	for seat := range suits {
		suits[seat] = value.ProjectDingqueSuit(current, seat, -1)
	}
	emit.Emit(constant.EventKindDingquePhaseEnded, &value.DingquePhaseEndedEvent{
		HandId:        current.Id,
		WallRemaining: current.Wall.Remaining(),
		Suits:         suits,
	})

	dealer := current.PlayerAt(current.DealerSeat)
	if dealer == nil {
		return status_code.InternalError.ToError("dealer seat missing")
	}
	if len(dealer.Tiles) == constant.HandSize+1 {
		return a.beginTurn(table, current, current.DealerSeat, false, now, emit)
	}

	tile, ok := current.Wall.Draw()
	if !ok {
		return status_code.InternalError.ToError("wall exhausted before dealer draw")
	}
	dealer.Tiles = append(dealer.Tiles, tile)
	entity.SortTiles(dealer.Tiles)
	drawn := tile
	dealer.LastDrawn = &drawn
	emit.Emit(constant.EventKindTileDrawn, &value.TileDrawnEvent{
		HandId:        current.Id,
		SeatIndex:     current.DealerSeat,
		OwnerUserId:   dealer.UserId,
		Tile:          tile,
		WallRemaining: current.Wall.Remaining(),
	})
	return a.beginTurn(table, current, current.DealerSeat, false, now, emit)
}

func (a *ActionService) advanceTurn(table *entity.Table, current *entity.Hand, fromSeat int, now int64, emit Emitter) Error {
	next := current.NextActiveSeat(fromSeat)
	if next < 0 {
		return status_code.InternalError.ToError("no next active seat")
	}
	tile, ok := current.Wall.Draw()
	if !ok {
		return status_code.InternalError.ToError("wall exhausted before draw")
	}
	player := current.PlayerAt(next)
	if player == nil {
		return status_code.InternalError.ToError("next seat missing")
	}
	player.Tiles = append(player.Tiles, tile)
	entity.SortTiles(player.Tiles)
	drawn := tile
	player.LastDrawn = &drawn
	emit.Emit(constant.EventKindTileDrawn, &value.TileDrawnEvent{
		HandId:        current.Id,
		SeatIndex:     next,
		OwnerUserId:   player.UserId,
		Tile:          tile,
		WallRemaining: current.Wall.Remaining(),
	})
	return a.beginTurn(table, current, next, false, now, emit)
}

func (a *ActionService) beginTurn(table *entity.Table, current *entity.Hand, seat int, afterKong bool, now int64, emit Emitter) Error {
	if table.Config == nil {
		return status_code.InternalError.ToError("table config missing")
	}
	current.Phase = constant.HandPhasePlaying
	current.ClaimWindow = nil
	current.TurnSeq++
	current.ActingSeat = seat
	if afterKong {
		current.AfterKongSeat = seat
	} else {
		current.AfterKongSeat = -1
	}
	current.Deadline = deadlineAfter(now, constant.DiscardTimeoutSeconds)
	current.ClearTurnOptions()
	current.TurnOptions = optionValues(a.rules.TurnOptions(table, current, seat))
	if len(current.TurnOptions) > 0 {
		current.TurnOptionsDeadline = deadlineAfter(now, constant.ClaimTimeoutSeconds)
	}
	emit.Emit(constant.EventKindTurnStarted, &value.TurnStartedEvent{
		HandId:        current.Id,
		SeatIndex:     seat,
		Deadline:      current.Deadline,
		TurnSeq:       current.TurnSeq,
		WallRemaining: current.Wall.Remaining(),
	})
	return nil
}

func (a *ActionService) drawReplacement(table *entity.Table, current *entity.Hand, seat int, now int64, emit Emitter) Error {
	tile, ok := current.Wall.DrawReplacement()
	if !ok {
		return status_code.InternalError.ToError("wall exhausted before kong replacement draw")
	}
	player := current.PlayerAt(seat)
	if player == nil {
		return status_code.InternalError.ToError("single seat missing")
	}
	player.Tiles = append(player.Tiles, tile)
	entity.SortTiles(player.Tiles)
	drawn := tile
	player.LastDrawn = &drawn
	emit.Emit(constant.EventKindTileDrawn, &value.TileDrawnEvent{
		HandId:        current.Id,
		SeatIndex:     seat,
		OwnerUserId:   player.UserId,
		Tile:          tile,
		WallRemaining: current.Wall.Remaining(),
	})
	return a.beginTurn(table, current, seat, true, now, emit)
}

func optionValues(options []*value.ClaimOption) []entity.ClaimOption {
	if len(options) == 0 {
		return nil
	}
	values := make([]entity.ClaimOption, 0, len(options))
	for _, option := range options {
		if option == nil {
			continue
		}
		values = append(values, *option)
	}
	if len(values) == 0 {
		return nil
	}
	return values
}
