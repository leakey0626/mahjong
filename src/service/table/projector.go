package table

import (
	"context"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/log"
	"mahjong/src/manager/dal/botprofile"
)

// Projector 按观察者投影牌桌视图并过滤私有事件。
type Projector struct {
	loadUsers func(ctx context.Context, userIds []int64) (map[int64]*entity.User, value.Error)
	profiles  *botprofile.Store
}

// NewProjector 构造视图投影器。
func NewProjector(
	loadUsers func(ctx context.Context, userIds []int64) (map[int64]*entity.User, value.Error),
	profiles *botprofile.Store,
) *Projector {
	return &Projector{loadUsers: loadUsers, profiles: profiles}
}

// Project 生成指定观察者的视图；私有牌只出现在观察者本人对应座位。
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
	users := p.loadViewUsers(ctx, table)
	viewerSeat := table.SeatOf(viewerId)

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
			view.Status = constant.SeatStatusActive
			view.SessionDelta = current.Score
			view.Nickname, view.Avatar = p.identity(current.UserId, current.IsBot, users)
			if player := table.Hand.PlayerAt(seat); player != nil && player.UserId == current.UserId && player.HasDingque {
				view.DingqueSuit = player.DingqueSuit
				view.HasDingque = true
			}
		}
		seats = append(seats, view)
	}

	phase := constant.HandPhase(0)
	var handView *value.HandView
	if current := table.Hand; current != nil {
		phase = current.Phase
		handView = p.projectHand(current, viewerSeat, users, settlement)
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
		Seats:          seats,
		Hand:           handView,
		TableEnded:     closed,
		Config:         table.Config,
		MyCoins:        myCoins,
		Events:         p.filterEvents(events, viewerSeat),
	}
}

func (p *Projector) projectHand(
	current *entity.Hand,
	viewerSeat int,
	users map[int64]*entity.User,
	settlement *value.Settlement,
) *value.HandView {
	view := &value.HandView{
		HandId:          current.Id,
		Phase:           current.Phase,
		DealerSeat:      current.DealerSeat,
		ActingSeat:      current.ActingSeat,
		Deadline:        current.Deadline,
		DingqueDeadline: current.DingqueDeadline,
		WallRemaining:   current.Wall.Remaining(),
		Settlement:      settlement,
		Players:         make([]value.HandPlayerView, 0, constant.SeatCount),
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
	if viewerSeat >= 0 {
		if player := current.PlayerAt(viewerSeat); player != nil {
			view.MyTiles = append([]entity.Tile{}, player.Tiles...)
			if player.LastDrawn != nil {
				drawn := *player.LastDrawn
				view.MyDrawnTile = &drawn
			}
		}
		if viewerSeat == current.ActingSeat {
			view.TurnOptions = append([]value.ClaimOption(nil), current.TurnOptions...)
		}
	}
	view.Wins = copyWins(current.Wins)
	view.Scoreboard = projectScoreboard(current, settlement)
	view.ClaimWindow = projectClaimWindow(current, viewerSeat)

	for seat := 0; seat < constant.SeatCount; seat++ {
		player := current.Players[seat]
		if player == nil {
			continue
		}
		nickname, avatar := p.identity(player.UserId, player.IsBot, users)
		dingque := constant.Suit(-1)
		if player.HasDingque {
			dingque = player.DingqueSuit
		}
		melds := make([]value.MeldView, 0, len(player.Melds))
		for _, meld := range player.Melds {
			melds = append(melds, value.MeldView{
				Kind:     meld.Kind,
				Tiles:    append([]entity.Tile(nil), meld.Tiles...),
				FromSeat: meld.FromSeat,
			})
		}
		var revealed []entity.Tile
		if player.Won || current.Phase == constant.HandPhaseEnded {
			revealed = append([]entity.Tile{}, player.Tiles...)
		}
		view.Players = append(view.Players, value.HandPlayerView{
			SeatIndex:     seat,
			UserId:        player.UserId,
			Nickname:      nickname,
			Avatar:        avatar,
			IsBot:         player.IsBot,
			TileCount:     len(player.Tiles),
			DingqueSuit:   dingque,
			HasDingque:    player.HasDingque,
			IsDealer:      seat == current.DealerSeat,
			IsActing:      seat == current.ActingSeat,
			IsWon:         player.Won,
			Melds:         melds,
			RevealedTiles: revealed,
		})
	}
	return view
}

func copyWins(wins []entity.Win) []value.Win {
	if len(wins) == 0 {
		return nil
	}
	copied := make([]value.Win, 0, len(wins))
	for _, win := range wins {
		current := win
		current.Fans = append([]value.FanItem(nil), win.Fans...)
		current.Payers = append([]int(nil), win.Payers...)
		copied = append(copied, current)
	}
	return copied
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
	for _, transfer := range current.ScoreLedger {
		if transfer.FromSeat >= 0 && transfer.FromSeat < constant.SeatCount {
			entries[transfer.FromSeat].Delta -= transfer.Amount
		}
		if transfer.ToSeat >= 0 && transfer.ToSeat < constant.SeatCount {
			entries[transfer.ToSeat].Delta += transfer.Amount
		}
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
		Deadline: window.Deadline,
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
		break
	}
	return view
}

func (p *Projector) filterEvents(events []value.Event, viewerSeat int) []value.Event {
	filtered := make([]value.Event, 0, len(events))
	for _, event := range events {
		switch payload := event.Payload.(type) {
		case *value.TilesDealtEvent:
			if payload.SeatIndex != viewerSeat {
				continue
			}
		case *value.TileDrawnEvent:
			if payload.SeatIndex != viewerSeat {
				continue
			}
		}
		filtered = append(filtered, event)
	}
	return filtered
}

func (p *Projector) loadViewUsers(ctx context.Context, table *entity.Table) map[int64]*entity.User {
	ids := make([]int64, 0, constant.SeatCount)
	for seat := 0; seat < constant.SeatCount; seat++ {
		current := table.Seats[seat]
		if current.Occupied() && !current.IsBot {
			ids = append(ids, current.UserId)
		}
	}
	if len(ids) == 0 || p.loadUsers == nil {
		return map[int64]*entity.User{}
	}
	users, err := p.loadUsers(ctx, ids)
	if err != nil {
		log.CtxErrorFmt(ctx, "load view users: %v", err)
		return map[int64]*entity.User{}
	}
	if users == nil {
		return map[int64]*entity.User{}
	}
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
