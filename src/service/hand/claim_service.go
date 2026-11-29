package hand

import (
	"fmt"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

// Claim 响应鸣牌窗口，或在行动回合执行自摸、暗杠与补杠。
func (a *ActionService) Claim(table *entity.Table, seat int, windowId string, claimKind constant.ClaimKind, tile entity.Tile, now int64, emit Emitter) Error {
	if table == nil || table.Hand == nil {
		return status_code.HandNotFound.ToError("no active hand")
	}
	current := table.Hand
	player := current.PlayerAt(seat)
	if player == nil {
		return status_code.SeatNotFound.ToError("seat not found in hand")
	}
	if player.Won {
		return status_code.ActionNotAllowed.ToError("seat already won")
	}
	switch current.Phase {
	case constant.HandPhaseClaiming:
		return a.claimWindowOption(table, current, seat, windowId, claimKind, tile, now, emit)
	case constant.HandPhasePlaying:
		return a.claimSelfOption(table, current, seat, claimKind, tile, now, emit)
	default:
		return status_code.ActionNotAllowed.ToError("claim not allowed in current phase")
	}
}

// Pass 跳过鸣牌窗口，或放弃本回合的自摸和杠选项。
func (a *ActionService) Pass(table *entity.Table, seat int, windowId string, now int64, emit Emitter) Error {
	if table == nil || table.Hand == nil {
		return status_code.HandNotFound.ToError("no active hand")
	}
	current := table.Hand
	if current.Phase == constant.HandPhasePlaying && windowId == "" {
		if current.ActingSeat != seat {
			return status_code.NotActingPlayer.ToError("seat is not acting")
		}
		if now >= current.TurnOptionsDeadline || len(current.TurnOptions) == 0 {
			return status_code.ActionNotAllowed.ToError("no active turn options")
		}
		current.ClearTurnOptions()
		return nil
	}
	if current.Phase != constant.HandPhaseClaiming || current.ClaimWindow == nil {
		return status_code.ActionNotAllowed.ToError("no claim window")
	}
	player := current.PlayerAt(seat)
	if player == nil {
		return status_code.SeatNotFound.ToError("seat not found in hand")
	}
	if player.Won {
		return status_code.ActionNotAllowed.ToError("seat already won")
	}
	window := current.ClaimWindow
	if windowId != window.Id {
		return status_code.StaleClaimWindow.ToError("claim window changed")
	}
	if now >= window.Deadline {
		return status_code.ActionNotAllowed.ToError("claim window deadline passed")
	}
	if !eligibleSeat(window, seat) {
		return status_code.ActionNotAllowed.ToError("seat is not eligible to claim")
	}
	if _, responded := window.Responses[seat]; responded {
		return status_code.ActionNotAllowed.ToError("seat already responded")
	}
	window.Responses[seat] = entity.ClaimResponse{Seat: seat, Kind: constant.ClaimKindPass, Tile: window.Tile}
	if len(window.Responses) < len(window.Eligible) {
		return nil
	}
	return a.resolveClaims(table, current, now, emit)
}

// ClaimTimeout 在窗口截止时为所有未响应座位记过牌并结算窗口。
func (a *ActionService) ClaimTimeout(table *entity.Table, now int64, emit Emitter) Error {
	if table == nil || table.Hand == nil {
		return nil
	}
	current := table.Hand
	if current.Phase != constant.HandPhaseClaiming || current.ClaimWindow == nil {
		return nil
	}
	window := current.ClaimWindow
	if now < window.Deadline {
		return nil
	}
	for _, seat := range window.Eligible {
		if _, responded := window.Responses[seat]; responded {
			continue
		}
		window.Responses[seat] = entity.ClaimResponse{Seat: seat, Kind: constant.ClaimKindPass, Tile: window.Tile}
	}
	return a.resolveClaims(table, current, now, emit)
}

// AutoPassInactive 为机器人与待离开座位自动过牌；全部到齐时结算窗口。
func (a *ActionService) AutoPassInactive(table *entity.Table, now int64, emit Emitter) Error {
	return a.AutoPassInactiveSeats(table, now, emit, true)
}

// AutoPassInactiveSeats 自动过牌；includeBots 为 false 时只处理待离开座位，机器人留给调用方决策。
func (a *ActionService) AutoPassInactiveSeats(table *entity.Table, now int64, emit Emitter, includeBots bool) Error {
	if table == nil || table.Hand == nil {
		return nil
	}
	current := table.Hand
	if current.Phase != constant.HandPhaseClaiming || current.ClaimWindow == nil {
		return nil
	}
	window := current.ClaimWindow
	changed := false
	for _, seat := range window.Eligible {
		if _, responded := window.Responses[seat]; responded {
			continue
		}
		if !inactiveSeat(table, seat, includeBots) {
			continue
		}
		window.Responses[seat] = entity.ClaimResponse{Seat: seat, Kind: constant.ClaimKindPass, Tile: window.Tile}
		changed = true
	}
	if !changed {
		return nil
	}
	if len(window.Responses) < len(window.Eligible) {
		return nil
	}
	return a.resolveClaims(table, current, now, emit)
}

func (a *ActionService) claimWindowOption(table *entity.Table, current *entity.Hand, seat int, windowId string, claimKind constant.ClaimKind, tile entity.Tile, now int64, emit Emitter) Error {
	window := current.ClaimWindow
	if window == nil {
		return status_code.ActionNotAllowed.ToError("no claim window")
	}
	if windowId != window.Id {
		return status_code.StaleClaimWindow.ToError("claim window changed")
	}
	if now >= window.Deadline {
		return status_code.ActionNotAllowed.ToError("claim window deadline passed")
	}
	if !eligibleSeat(window, seat) {
		return status_code.ActionNotAllowed.ToError("seat is not eligible to claim")
	}
	if _, responded := window.Responses[seat]; responded {
		return status_code.ActionNotAllowed.ToError("seat already responded")
	}
	switch claimKind {
	case constant.ClaimKindHu, constant.ClaimKindKong, constant.ClaimKindPong:
	default:
		return status_code.ParamInvalid.ToError("invalid claim kind")
	}
	if !tile.Equal(window.Tile) {
		return status_code.ParamInvalid.ToError("claim tile mismatch")
	}
	if !optionExists(window.Options[seat], claimKind, tile) {
		return status_code.ActionNotAllowed.ToError("claim option not available")
	}
	window.Responses[seat] = entity.ClaimResponse{Seat: seat, Kind: claimKind, Tile: tile}
	if len(window.Responses) < len(window.Eligible) {
		return nil
	}
	return a.resolveClaims(table, current, now, emit)
}

func (a *ActionService) claimSelfOption(table *entity.Table, current *entity.Hand, seat int, claimKind constant.ClaimKind, tile entity.Tile, now int64, emit Emitter) Error {
	if current.ActingSeat != seat {
		return status_code.NotActingPlayer.ToError("seat is not acting")
	}
	if now >= current.TurnOptionsDeadline {
		return status_code.ActionNotAllowed.ToError("turn options deadline passed")
	}
	player := current.PlayerAt(seat)
	if player == nil {
		return status_code.SeatNotFound.ToError("seat not found in hand")
	}
	switch claimKind {
	case constant.ClaimKindHu:
		if player.LastDrawn == nil || !tile.Equal(*player.LastDrawn) {
			return status_code.ParamInvalid.ToError("self draw tile mismatch")
		}
		if !optionExists(current.TurnOptions, claimKind, tile) {
			return status_code.ActionNotAllowed.ToError("win option not available")
		}
		return a.selfDrawWin(table, current, seat, now, emit)
	case constant.ClaimKindConcealedKong:
		if !optionExists(current.TurnOptions, claimKind, tile) {
			return status_code.ActionNotAllowed.ToError("concealed kong option not available")
		}
		return a.selfConcealedKong(table, current, seat, tile, now, emit)
	case constant.ClaimKindAddedKong:
		if !optionExists(current.TurnOptions, claimKind, tile) {
			return status_code.ActionNotAllowed.ToError("added kong option not available")
		}
		return a.selfAddedKong(table, current, seat, tile, now, emit)
	default:
		return status_code.ActionNotAllowed.ToError("claim not allowed during own turn")
	}
}

func (a *ActionService) openDiscardWindow(table *entity.Table, current *entity.Hand, fromSeat int, tile entity.Tile, afterKong bool, now int64, emit Emitter) Error {
	input := value.ClaimInput{FromSeat: fromSeat, Tile: tile, AfterKong: afterKong}
	options, eligible := a.collectClaimOptions(table, current, fromSeat, input)
	if len(eligible) == 0 {
		return a.afterNoClaim(table, current, fromSeat, now, emit)
	}
	return a.openClaimWindow(table, current, fromSeat, tile, afterKong, false, options, eligible, now, emit)
}

func (a *ActionService) collectClaimOptions(table *entity.Table, current *entity.Hand, fromSeat int, input value.ClaimInput) (map[int][]entity.ClaimOption, []int) {
	options := make(map[int][]entity.ClaimOption)
	eligible := make([]int, 0, constant.SeatCount-1)
	for seat := 0; seat < constant.SeatCount; seat++ {
		if seat == fromSeat {
			continue
		}
		player := current.PlayerAt(seat)
		if player == nil || player.Won {
			continue
		}
		values := optionValues(a.rules.ClaimOptions(table, current, seat, input))
		if len(values) == 0 {
			continue
		}
		options[seat] = values
		eligible = append(eligible, seat)
	}
	return options, eligible
}

func (a *ActionService) openClaimWindow(table *entity.Table, current *entity.Hand, fromSeat int, tile entity.Tile, afterKong bool, robKong bool, options map[int][]entity.ClaimOption, eligible []int, now int64, emit Emitter) Error {
	if table.Config == nil {
		return status_code.InternalError.ToError("table config missing")
	}
	current.ClaimSeq++
	window := &entity.ClaimWindow{
		Id:        fmt.Sprintf("%s-%d", current.Id, current.ClaimSeq),
		FromSeat:  fromSeat,
		Tile:      tile,
		TurnSeq:   current.TurnSeq,
		AfterKong: afterKong,
		RobKong:   robKong,
		Deadline:  deadlineAfter(now, constant.ClaimTimeoutSeconds),
		Eligible:  eligible,
		Options:   options,
		Responses: make(map[int]entity.ClaimResponse),
	}
	current.ClaimWindow = window
	current.Phase = constant.HandPhaseClaiming
	current.ActingSeat = -1
	current.Deadline = window.Deadline
	current.ClearTurnOptions()
	emit.Emit(constant.EventKindClaimWindowStarted, &value.ClaimWindowStartedEvent{
		HandId:   current.Id,
		WindowId: window.Id,
		FromSeat: fromSeat,
		Tile:     tile,
		TurnSeq:  window.TurnSeq,
		RobKong:  robKong,
		Deadline: window.Deadline,
	})
	return nil
}

func (a *ActionService) resolveClaims(table *entity.Table, current *entity.Hand, now int64, emit Emitter) Error {
	window := current.ClaimWindow
	if window == nil {
		return nil
	}
	huSeats := make([]int, 0, len(window.Eligible))
	kongSeat := -1
	pongSeat := -1
	for _, seat := range window.Eligible {
		response, responded := window.Responses[seat]
		if !responded {
			continue
		}
		switch response.Kind {
		case constant.ClaimKindHu:
			huSeats = append(huSeats, seat)
		case constant.ClaimKindKong:
			if kongSeat < 0 {
				kongSeat = seat
			}
		case constant.ClaimKindPong:
			if pongSeat < 0 {
				pongSeat = seat
			}
		}
	}

	current.ClaimWindow = nil
	current.Deadline = 0
	current.ClearTurnOptions()
	current.Phase = constant.HandPhasePlaying

	if len(huSeats) > 0 {
		return a.resolveHuClaims(table, current, window, huSeats, now, emit)
	}
	if kongSeat >= 0 {
		return a.resolveKongClaim(table, current, window, kongSeat, now, emit)
	}
	if pongSeat >= 0 {
		return a.resolvePongClaim(table, current, window, pongSeat, now, emit)
	}

	emitAllPass(current, window, emit)
	if window.RobKong {
		return a.completeAddedKong(table, current, window.FromSeat, window.Tile, now, emit)
	}
	if current.Wall == nil || current.Wall.Empty() {
		_, err := a.settle.Settle(table, constant.HandEndReasonWallEmpty, now, emit)
		return err
	}
	return a.advanceTurn(table, current, window.FromSeat, now, emit)
}

func (a *ActionService) resolveHuClaims(table *entity.Table, current *entity.Hand, window *entity.ClaimWindow, huSeats []int, now int64, emit Emitter) Error {
	wins := make([]*value.Win, 0, len(huSeats))
	for _, seat := range huSeats {
		win := a.rules.EvaluateWin(table, current, seat, value.WinInput{
			FromSeat:  window.FromSeat,
			Tile:      window.Tile,
			RobKong:   window.RobKong,
			AfterKong: window.AfterKong,
		})
		if win != nil {
			wins = append(wins, win)
		}
	}
	if len(wins) == 0 {
		emitAllPass(current, window, emit)
		if window.RobKong {
			return a.completeAddedKong(table, current, window.FromSeat, window.Tile, now, emit)
		}
		if current.Wall == nil || current.Wall.Empty() {
			_, err := a.settle.Settle(table, constant.HandEndReasonWallEmpty, now, emit)
			return err
		}
		return a.advanceTurn(table, current, window.FromSeat, now, emit)
	}

	source := current.PlayerAt(window.FromSeat)
	if source == nil {
		return status_code.InternalError.ToError("claim source seat missing")
	}
	if window.RobKong {
		remaining, ok := removeTile(source.Tiles, window.Tile)
		if !ok {
			return status_code.InternalError.ToError("robbed kong tile not in hand")
		}
		source.Tiles = remaining
		source.LastDrawn = nil
		current.AfterKongSeat = -1
	} else {
		if !removeDiscardTile(current, window.FromSeat, window.Tile) {
			return status_code.InternalError.ToError("claimed discard not in river")
		}
		current.LastDiscard = nil
	}
	current.WinTiles = append(current.WinTiles, window.Tile)

	for _, win := range wins {
		player := current.PlayerAt(win.Seat)
		if player == nil {
			continue
		}
		win.At = now
		player.Won = true
		current.Wins = append(current.Wins, *win)
		for _, payer := range win.Payers {
			current.ScoreLedger = append(current.ScoreLedger, entity.ScoreTransfer{
				FromSeat: payer,
				ToSeat:   win.Seat,
				Amount:   win.Multiplier,
				Kind:     constant.ScoreKindHu,
			})
		}
		emitHuDeclared(current, win, emit)
		emitClaimResolved(current, window, win.Seat, constant.ClaimKindHu, false, emit)
	}

	if current.WonCount() >= constant.SeatCount-1 {
		_, err := a.settle.Settle(table, constant.HandEndReasonAllWon, now, emit)
		return err
	}
	if current.Wall == nil || current.Wall.Empty() {
		_, err := a.settle.Settle(table, constant.HandEndReasonWallEmpty, now, emit)
		return err
	}
	return a.advanceTurn(table, current, window.FromSeat, now, emit)
}

func (a *ActionService) resolveKongClaim(table *entity.Table, current *entity.Hand, window *entity.ClaimWindow, seat int, now int64, emit Emitter) Error {
	if current.Wall == nil || current.Wall.Empty() {
		return status_code.ActionNotAllowed.ToError("kong requires a non-empty wall")
	}
	player := current.PlayerAt(seat)
	if player == nil {
		return status_code.InternalError.ToError("kong seat missing")
	}
	if !removeDiscardTile(current, window.FromSeat, window.Tile) {
		return status_code.InternalError.ToError("claimed discard not in river")
	}
	remaining := player.Tiles
	for count := 0; count < 3; count++ {
		next, ok := removeTile(remaining, window.Tile)
		if !ok {
			return status_code.InternalError.ToError("kong tile not in hand")
		}
		remaining = next
	}
	player.Tiles = remaining
	player.LastDrawn = nil
	meld := entity.Meld{
		Kind:     constant.MeldKindKongExposed,
		Tiles:    []entity.Tile{window.Tile, window.Tile, window.Tile, window.Tile},
		FromSeat: window.FromSeat,
	}
	player.Melds = append(player.Melds, meld)
	current.LastDiscard = nil
	current.AfterKongSeat = -1
	for _, transfer := range a.rules.KongTransfers(table, current, seat, constant.MeldKindKongExposed, window.FromSeat) {
		current.ScoreLedger = append(current.ScoreLedger, transfer)
	}
	emitMeldFormed(current, seat, meld, emit)
	emitClaimResolved(current, window, seat, constant.ClaimKindKong, false, emit)
	return a.drawReplacement(table, current, seat, now, emit)
}

func (a *ActionService) resolvePongClaim(table *entity.Table, current *entity.Hand, window *entity.ClaimWindow, seat int, now int64, emit Emitter) Error {
	player := current.PlayerAt(seat)
	if player == nil {
		return status_code.InternalError.ToError("pong seat missing")
	}
	if !removeDiscardTile(current, window.FromSeat, window.Tile) {
		return status_code.InternalError.ToError("claimed discard not in river")
	}
	remaining := player.Tiles
	for count := 0; count < 2; count++ {
		next, ok := removeTile(remaining, window.Tile)
		if !ok {
			return status_code.InternalError.ToError("pong tile not in hand")
		}
		remaining = next
	}
	player.Tiles = remaining
	player.LastDrawn = nil
	meld := entity.Meld{
		Kind:     constant.MeldKindPong,
		Tiles:    []entity.Tile{window.Tile, window.Tile, window.Tile},
		FromSeat: window.FromSeat,
	}
	player.Melds = append(player.Melds, meld)
	current.LastDiscard = nil
	current.AfterKongSeat = -1
	emitMeldFormed(current, seat, meld, emit)
	emitClaimResolved(current, window, seat, constant.ClaimKindPong, false, emit)
	return a.beginTurn(table, current, seat, false, now, emit)
}

func (a *ActionService) selfDrawWin(table *entity.Table, current *entity.Hand, seat int, now int64, emit Emitter) Error {
	player := current.PlayerAt(seat)
	if player == nil || player.LastDrawn == nil {
		return status_code.ActionNotAllowed.ToError("no self draw tile")
	}
	win := a.rules.EvaluateWin(table, current, seat, value.WinInput{
		FromSeat:  -1,
		Tile:      *player.LastDrawn,
		SelfDraw:  true,
		AfterKong: current.AfterKongSeat == seat,
		LastTile:  current.Wall != nil && current.Wall.Empty(),
	})
	if win == nil {
		return status_code.ActionNotAllowed.ToError("win not available")
	}
	win.At = now
	player.Won = true
	current.Wins = append(current.Wins, *win)
	for _, payer := range win.Payers {
		current.ScoreLedger = append(current.ScoreLedger, entity.ScoreTransfer{
			FromSeat: payer,
			ToSeat:   seat,
			Amount:   win.Multiplier,
			Kind:     constant.ScoreKindHu,
		})
	}
	current.ClearTurnOptions()
	current.Deadline = 0
	current.ActingSeat = -1
	current.AfterKongSeat = -1
	emitHuDeclared(current, win, emit)

	if current.WonCount() >= constant.SeatCount-1 {
		_, err := a.settle.Settle(table, constant.HandEndReasonAllWon, now, emit)
		return err
	}
	if current.Wall == nil || current.Wall.Empty() {
		_, err := a.settle.Settle(table, constant.HandEndReasonWallEmpty, now, emit)
		return err
	}
	return a.advanceTurn(table, current, seat, now, emit)
}

func (a *ActionService) selfConcealedKong(table *entity.Table, current *entity.Hand, seat int, tile entity.Tile, now int64, emit Emitter) Error {
	if current.Wall == nil || current.Wall.Empty() {
		return status_code.ActionNotAllowed.ToError("kong requires a non-empty wall")
	}
	player := current.PlayerAt(seat)
	if player == nil {
		return status_code.InternalError.ToError("kong seat missing")
	}
	remaining := player.Tiles
	for count := 0; count < constant.CopiesPerTile; count++ {
		next, ok := removeTile(remaining, tile)
		if !ok {
			return status_code.InternalError.ToError("concealed kong tile not in hand")
		}
		remaining = next
	}
	player.Tiles = remaining
	player.LastDrawn = nil
	meld := entity.Meld{
		Kind:     constant.MeldKindKongConcealed,
		Tiles:    []entity.Tile{tile, tile, tile, tile},
		FromSeat: -1,
	}
	player.Melds = append(player.Melds, meld)
	current.ClearTurnOptions()
	for _, transfer := range a.rules.KongTransfers(table, current, seat, constant.MeldKindKongConcealed, -1) {
		current.ScoreLedger = append(current.ScoreLedger, transfer)
	}
	emitMeldFormed(current, seat, meld, emit)
	return a.drawReplacement(table, current, seat, now, emit)
}

func (a *ActionService) selfAddedKong(table *entity.Table, current *entity.Hand, seat int, tile entity.Tile, now int64, emit Emitter) Error {
	if current.Wall == nil || current.Wall.Empty() {
		return status_code.ActionNotAllowed.ToError("kong requires a non-empty wall")
	}
	player := current.PlayerAt(seat)
	if player == nil {
		return status_code.InternalError.ToError("kong seat missing")
	}
	if _, meld := current.FindMeld(seat, tile, constant.MeldKindPong); meld == nil {
		return status_code.ActionNotAllowed.ToError("pong meld missing")
	}
	if countTileInTiles(player.Tiles, tile) == 0 {
		return status_code.ActionNotAllowed.ToError("kong tile not in hand")
	}
	input := value.ClaimInput{FromSeat: seat, Tile: tile, RobKong: true}
	options, eligible := a.collectClaimOptions(table, current, seat, input)
	current.ClearTurnOptions()
	if len(eligible) == 0 {
		return a.completeAddedKong(table, current, seat, tile, now, emit)
	}
	return a.openClaimWindow(table, current, seat, tile, false, true, options, eligible, now, emit)
}

func (a *ActionService) completeAddedKong(table *entity.Table, current *entity.Hand, seat int, tile entity.Tile, now int64, emit Emitter) Error {
	player := current.PlayerAt(seat)
	if player == nil {
		return status_code.InternalError.ToError("kong seat missing")
	}
	_, meld := current.FindMeld(seat, tile, constant.MeldKindPong)
	if meld == nil {
		return status_code.ActionNotAllowed.ToError("pong meld missing")
	}
	remaining, ok := removeTile(player.Tiles, tile)
	if !ok {
		return status_code.ActionNotAllowed.ToError("kong tile not in hand")
	}
	player.Tiles = remaining
	player.LastDrawn = nil
	meld.Kind = constant.MeldKindKongAdded
	meld.Tiles = []entity.Tile{tile, tile, tile, tile}
	current.ClaimWindow = nil
	current.Phase = constant.HandPhasePlaying
	current.Deadline = 0
	current.ClearTurnOptions()
	for _, transfer := range a.rules.KongTransfers(table, current, seat, constant.MeldKindKongAdded, -1) {
		current.ScoreLedger = append(current.ScoreLedger, transfer)
	}
	emitMeldFormed(current, seat, *meld, emit)
	return a.drawReplacement(table, current, seat, now, emit)
}

func (a *ActionService) afterNoClaim(table *entity.Table, current *entity.Hand, fromSeat int, now int64, emit Emitter) Error {
	current.ClaimWindow = nil
	current.Deadline = 0
	current.Phase = constant.HandPhasePlaying
	current.ActingSeat = -1
	if current.Wall == nil || current.Wall.Empty() {
		_, err := a.settle.Settle(table, constant.HandEndReasonWallEmpty, now, emit)
		return err
	}
	return a.advanceTurn(table, current, fromSeat, now, emit)
}

func eligibleSeat(window *entity.ClaimWindow, seat int) bool {
	if window == nil {
		return false
	}
	for _, eligible := range window.Eligible {
		if eligible == seat {
			return true
		}
	}
	return false
}

func optionExists(options []entity.ClaimOption, kind constant.ClaimKind, tile entity.Tile) bool {
	for _, option := range options {
		if option.Kind == kind && option.Tile.Equal(tile) {
			return true
		}
	}
	return false
}

func inactiveSeat(table *entity.Table, seat int, includeBots bool) bool {
	current := table.SeatAt(seat)
	if current == nil {
		return false
	}
	if current.PendingLeave {
		return true
	}
	return includeBots && current.IsBot
}

func countTileInTiles(tiles []entity.Tile, target entity.Tile) int {
	count := 0
	for _, tile := range tiles {
		if tile.Equal(target) {
			count++
		}
	}
	return count
}

func removeDiscardTile(current *entity.Hand, seat int, tile entity.Tile) bool {
	if current == nil || seat < 0 || seat >= constant.SeatCount {
		return false
	}
	discards := current.Discards[seat]
	for index := len(discards) - 1; index >= 0; index-- {
		if discards[index].Equal(tile) {
			current.Discards[seat] = append(discards[:index], discards[index+1:]...)
			return true
		}
	}
	return false
}

func emitMeldFormed(current *entity.Hand, seat int, meld entity.Meld, emit Emitter) {
	emit.Emit(constant.EventKindMeldFormed, &value.MeldFormedEvent{
		HandId:    current.Id,
		SeatIndex: seat,
		Kind:      meld.Kind,
		Tiles:     append([]entity.Tile(nil), meld.Tiles...),
		FromSeat:  meld.FromSeat,
	})
}

func emitHuDeclared(current *entity.Hand, win *value.Win, emit Emitter) {
	emit.Emit(constant.EventKindHuDeclared, &value.HuDeclaredEvent{
		HandId:     current.Id,
		SeatIndex:  win.Seat,
		FromSeat:   win.FromSeat,
		Tile:       win.Tile,
		SelfDraw:   win.SelfDraw,
		RobKong:    win.RobKong,
		AfterKong:  win.AfterKong,
		LastTile:   win.LastTile,
		Fans:       append([]value.FanItem(nil), win.Fans...),
		FanTotal:   win.FanTotal,
		Multiplier: win.Multiplier,
	})
}

func emitClaimResolved(current *entity.Hand, window *entity.ClaimWindow, seat int, kind constant.ClaimKind, allPass bool, emit Emitter) {
	emit.Emit(constant.EventKindClaimResolved, &value.ClaimResolvedEvent{
		HandId:    current.Id,
		WindowId:  window.Id,
		FromSeat:  window.FromSeat,
		Tile:      window.Tile,
		SeatIndex: seat,
		Kind:      kind,
		AllPass:   allPass,
	})
}

func emitAllPass(current *entity.Hand, window *entity.ClaimWindow, emit Emitter) {
	emitClaimResolved(current, window, -1, constant.ClaimKindPass, true, emit)
}
