package table

import (
	"context"
	"math/rand/v2"
	"sync"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/manager/dal/botprofile"
)

// Projector 按观察者投影牌桌视图并过滤私有事件。
type Projector struct {
	loadUsers func(ctx context.Context, userIds []int64) (map[int64]*entity.User, value.Error)
	profiles  *botprofile.Store
	usersMu   sync.RWMutex
	users     map[int64]*entity.User
}

// NewProjector 构造视图投影器。
func NewProjector(
	loadUsers func(ctx context.Context, userIds []int64) (map[int64]*entity.User, value.Error),
	profiles *botprofile.Store,
) *Projector {
	return &Projector{loadUsers: loadUsers, profiles: profiles}
}

// Project 生成带有玩家资料的普通视图。
func (p *Projector) Project(
	ctx context.Context,
	table *entity.Table,
	viewerId int64,
	nextCommandSeq int64,
	seq int64,
	serverTime int64,
	closed bool,
	settlement *value.Settlement,
	myCoins *int64,
	events []value.Event,
) *value.TableView {
	return p.withUsers(ctx, p.projectSnapshot(table, viewerId, nextCommandSeq, seq, serverTime, closed, settlement, myCoins, events))
}

func (p *Projector) projectSnapshot(
	table *entity.Table,
	viewerId int64,
	nextCommandSeq int64,
	seq int64,
	serverTime int64,
	closed bool,
	settlement *value.Settlement,
	myCoins *int64,
	events []value.Event,
	requestedSeat ...*int,
) *value.TableView {
	viewerSeat := table.SeatOf(viewerId)
	privateSeat := -1
	if player := table.Hand.PlayerAt(viewerSeat); player != nil && player.UserId == viewerId {
		privateSeat = viewerSeat
	}

	cardsSeat := privateSeat
	var spectatorSeat *int
	if viewerSeat < 0 && !closed && len(requestedSeat) > 0 && requestedSeat[0] != nil {
		seat := *requestedSeat[0]
		if !table.SeatAt(seat).Occupied() {
			seat = -1
			occupied := make([]int, 0, constant.SeatCount)
			for index, candidate := range table.Seats {
				if candidate.Occupied() {
					occupied = append(occupied, index)
				}
			}
			if len(occupied) > 0 {
				seat = occupied[rand.IntN(len(occupied))]
			}
		}
		if seat >= 0 {
			spectatorSeat = &seat
			player := table.Hand.PlayerAt(seat)
			if player != nil && player.UserId == table.Seats[seat].UserId {
				cardsSeat = seat
			}
		}
	}

	seats := make([]value.SeatView, 0, constant.SeatCount)
	for seat := 0; seat < constant.SeatCount; seat++ {
		view := value.SeatView{
			SeatIndex:   seat,
			Status:      constant.SeatStatusEmpty,
			DingqueSuit: constant.Suit(-1),
		}
		if current := table.Seats[seat]; current.Occupied() {
			view.UserId = current.UserId
			view.IsBot = current.IsBot
			view.PendingLeave = current.PendingLeave
			view.Ready = current.IsBot || current.Ready
			view.Status = constant.SeatStatusActive
			view.SessionDelta = current.Score
			view.Nickname, view.Avatar = p.identity(current.UserId, current.IsBot, nil)
			if player := table.Hand.PlayerAt(seat); !table.PreHandActive() && player != nil && player.UserId == current.UserId && player.HasDingque {
				view.DingqueSuit = value.ProjectDingqueSuit(table.Hand, seat, privateSeat)
				view.HasDingque = true
			}
		}
		seats = append(seats, view)
	}

	phase := constant.HandPhase(0)
	var handView *value.HandView
	if current := table.Hand; current != nil {
		phase = current.Phase
		handView = p.projectHand(current, privateSeat, cardsSeat, settlement)
	}

	if table.PreHandActive() && handView != nil {
		handView.MyTiles = nil
		handView.MyDrawnTile = nil
		handView.MyExchangeTiles = nil
		handView.MyReceivedTiles = nil
		for index := range handView.Players {
			handView.Players[index].RevealedTiles = nil
		}
	}
	return &value.TableView{
		Seq:            seq,
		NextCommandSeq: nextCommandSeq,
		ServerTime:     serverTime,
		TableId:        table.Id,
		Status:         table.Status,
		Phase:          phase,
		HostSeat:       table.HostSeat,
		HostUserId:     table.HostUserId,
		MySeat:         viewerSeat,
		SpectatorSeat:  spectatorSeat,
		TableClosing:   table.Closing,
		Seats:          seats,
		Hand:           handView,
		PreHand:        projectPreHand(table.PreHand),
		TableEnded:     closed,
		Config:         table.Config,
		MyCoins:        myCoins,
		Events:         p.filterEvents(events, viewerId, privateSeat, table.Hand),
	}
}

func projectPreHand(current *entity.PreHand) *value.PreHandView {
	if current == nil {
		return nil
	}
	view := &value.PreHandView{
		HandId: current.HandId, Stage: current.Stage, DealerSeat: current.DealerSeat,
		RollingSeat: current.RollingSeat, Round: current.Round, Deadline: current.Deadline,
		Rolling: current.Rolling, AnimationRemainingMS: current.AnimationRemainingMS,
		Rolls: append([]entity.DiceRoll(nil), current.Rolls...),
	}
	if current.Stage == constant.PreHandDiceComplete {
		direction := current.ExchangeDirection
		view.ExchangeDirection = &direction
	}
	return view
}

func (p *Projector) projectHand(
	current *entity.Hand,
	viewerSeat int,
	cardsSeat int,
	settlement *value.Settlement,
) *value.HandView {
	view := &value.HandView{
		HandId:           current.Id,
		Phase:            current.Phase,
		DealerSeat:       current.DealerSeat,
		ActingSeat:       current.ActingSeat,
		DingqueDeadline:  current.DingqueDeadline,
		ExchangeDeadline: current.ExchangeDeadline,
		WallRemaining:    current.Wall.Remaining(),
		Settlement:       settlement,
		Players:          make([]value.HandPlayerView, 0, constant.SeatCount),
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		view.Discards[seat] = append([]entity.Tile{}, current.Discards[seat]...)
	}
	if current.LastDiscard != nil {
		view.LastDiscard = &value.DiscardView{
			SeatIndex: current.LastDiscard.Seat,
			Tile:      current.LastDiscard.Tile,
			TurnSeq:   current.LastDiscard.TurnSeq,
			Forced:    current.LastDiscard.Forced,
		}
	}
	if cardsSeat >= 0 {
		if player := current.PlayerAt(cardsSeat); player != nil {
			view.MyTiles = append([]entity.Tile{}, player.Tiles...)
			if cardsSeat == viewerSeat {
				view.MyExchangeTiles = append([]entity.Tile(nil), player.ExchangeTiles...)
				view.MyReceivedTiles = append([]entity.Tile(nil), player.ReceivedTiles...)
			}
			if player.LastDrawn != nil {
				drawn := *player.LastDrawn
				view.MyDrawnTile = &drawn
			}
		}
	}
	if viewerSeat >= 0 && current.Phase == constant.HandPhasePlaying && viewerSeat == current.ActingSeat {
		view.Deadline = current.Deadline
		view.TurnOptions = append([]value.ClaimOption(nil), current.TurnOptions...)
		view.TurnOptionsDeadline = current.TurnOptionsDeadline
	}
	view.Wins = value.ProjectWins(current, viewerSeat)
	view.Scoreboard = projectScoreboard(current, settlement)
	view.ClaimWindow = projectClaimWindow(current, viewerSeat)

	for seat := 0; seat < constant.SeatCount; seat++ {
		player := current.Players[seat]
		if player == nil {
			continue
		}
		nickname, avatar := p.identity(player.UserId, player.IsBot, nil)
		melds := make([]value.MeldView, 0, len(player.Melds))
		for _, meld := range player.Melds {
			melds = append(melds, value.MeldView{
				Kind:     meld.Kind,
				Tiles:    append([]entity.Tile(nil), meld.Tiles...),
				FromSeat: meld.FromSeat,
			})
		}
		view.Players = append(view.Players, value.HandPlayerView{
			SeatIndex:     seat,
			UserId:        player.UserId,
			Nickname:      nickname,
			Avatar:        avatar,
			IsBot:         player.IsBot,
			TileCount:     len(player.Tiles),
			DingqueSuit:   value.ProjectDingqueSuit(current, seat, viewerSeat),
			HasDingque:    player.HasDingque,
			HasExchanged:  len(player.ExchangeTiles) == constant.ExchangeTileCount,
			IsDealer:      seat == current.DealerSeat,
			IsActing:      seat == current.ActingSeat,
			IsWon:         player.Won,
			Melds:         melds,
			RevealedTiles: value.ProjectRevealedTiles(current, seat),
		})
	}
	return view
}

func projectScoreboard(current *entity.Hand, settlement *value.Settlement) []value.ScoreboardEntry {
	entries := make([]value.ScoreboardEntry, constant.SeatCount)
	for seat := range entries {
		entries[seat].SeatIndex = seat
	}
	if settlement != nil {
		for _, entry := range settlement.Entries {
			if entry.SeatIndex < 0 || entry.SeatIndex >= constant.SeatCount {
				continue
			}
			entries[entry.SeatIndex].Delta = entry.DeltaCoins
		}
		return entries
	}
	for seat, delta := range value.ProjectScoreDeltas(current) {
		entries[seat].Delta = delta
	}
	return entries
}

func projectClaimWindow(current *entity.Hand, viewerSeat int) *value.ClaimWindowView {
	window := current.ClaimWindow
	if window == nil {
		return nil
	}
	view := &value.ClaimWindowView{
		HandId:   current.Id,
		WindowId: window.Id,
		FromSeat: window.FromSeat,
		Tile:     window.Tile,
		TurnSeq:  window.TurnSeq,
		RobKong:  window.RobKong,
	}
	if viewerSeat < 0 {
		return view
	}
	if response, responded := window.Responses[viewerSeat]; responded {
		view.Responded = true
		view.MyResponse = response.Kind
		return view
	}
	for _, seat := range window.Eligible {
		if seat != viewerSeat {
			continue
		}
		view.Options = append([]value.ClaimOption(nil), window.Options[viewerSeat]...)
		if len(view.Options) > 0 {
			view.Deadline = window.Deadline
		}
		break
	}
	return view
}

func (p *Projector) filterEvents(events []value.Event, viewerId int64, viewerSeat int, hand *entity.Hand) []value.Event {
	filtered := make([]value.Event, 0, len(events))
	for _, event := range events {
		switch payload := event.Payload.(type) {
		case *value.TilesDealtEvent:
			if viewerId <= 0 || payload.OwnerUserId != viewerId {
				continue
			}
		case *value.TileDrawnEvent:
			if viewerId <= 0 || payload.OwnerUserId != viewerId {
				continue
			}
		case *value.DingqueChosenEvent:
			if viewerId <= 0 || payload.OwnerUserId != viewerId {
				public := *payload
				public.Suit = constant.Suit(-1)
				event.Payload = &public
			}
		case *value.HuDeclaredEvent:
			if hand != nil && hand.Id == payload.HandId && hand.Phase != constant.HandPhaseEnded && payload.SeatIndex != viewerSeat {
				public := *payload
				public.Fans = nil
				public.FanTotal = 0
				public.Multiplier = 0
				event.Payload = &public
			}
		case *value.TurnStartedEvent:
			if hand == nil || hand.Id != payload.HandId || payload.SeatIndex != viewerSeat {
				public := *payload
				public.Deadline = 0
				event.Payload = &public
			}
		case *value.ClaimWindowStartedEvent:
			public := *payload
			public.Deadline = 0
			event.Payload = &public
		}
		filtered = append(filtered, event)
	}
	return filtered
}

// withUsers enriches a detached snapshot on the caller's goroutine. A slow
// profile query cannot hold up the actor, its timers, or other player commands.
func (p *Projector) withUsers(ctx context.Context, view *value.TableView) *value.TableView {
	if view == nil || p.loadUsers == nil {
		return view
	}
	ids := make([]int64, 0, constant.SeatCount)
	seen := make(map[int64]bool)
	add := func(id int64, bot bool) {
		if id > 0 && !bot && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, seat := range view.Seats {
		add(seat.UserId, seat.IsBot)
	}
	if view.Hand != nil {
		for _, player := range view.Hand.Players {
			add(player.UserId, player.IsBot)
		}
	}
	users := p.humanProfiles(ctx, ids)
	if len(users) == 0 {
		return view
	}

	result := *view
	result.Seats = append([]value.SeatView(nil), view.Seats...)
	for index := range result.Seats {
		seat := &result.Seats[index]
		if user := users[seat.UserId]; !seat.IsBot && user != nil {
			seat.Nickname, seat.Avatar = user.Nickname, user.Avatar
		}
	}
	if view.Hand != nil {
		hand := *view.Hand
		hand.Players = append([]value.HandPlayerView(nil), view.Hand.Players...)
		for index := range hand.Players {
			player := &hand.Players[index]
			if user := users[player.UserId]; !player.IsBot && user != nil {
				player.Nickname, player.Avatar = user.Nickname, user.Avatar
			}
		}
		result.Hand = &hand
	}
	return &result
}

func (p *Projector) humanProfiles(ctx context.Context, ids []int64) map[int64]*entity.User {
	if len(ids) == 0 || p.loadUsers == nil {
		return nil
	}
	loadCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	users, err := p.loadUsers(loadCtx, ids)
	cancel()
	if err != nil || users == nil {
		p.usersMu.RLock()
		defer p.usersMu.RUnlock()
		return p.users
	}
	p.usersMu.Lock()
	p.users = users
	p.usersMu.Unlock()
	return users
}

func (p *Projector) identity(userId int64, isBot bool, users map[int64]*entity.User) (string, string) {
	if isBot {
		if profile := p.profiles.ByUserId(userId); profile != nil {
			return profile.Name, profile.Avatar
		}
		return "机器人", ""
	}
	if current := users[userId]; current != nil {
		return current.Nickname, current.Avatar
	}
	return "", ""
}
