package table

import (
	"context"
	"testing"

	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/manager/dal/botprofile"
)

func TestProjectorMasksPrivateEvents(t *testing.T) {
	botUserId := botprofile.BotUserId(1)
	drawn := entity.Tile{Suit: constant.SuitTong, Rank: 9}

	table := &entity.Table{
		Id:         "table-p",
		Config:     &entity.TableConfig{EnableBots: true},
		Status:     constant.TableStatusRunning,
		HostUserId: 100,
		HostSeat:   0,
		DealerSeat: 1,
	}
	table.Seats[0] = &entity.Seat{UserId: 100, Status: constant.SeatStatusActive}
	table.Seats[1] = &entity.Seat{UserId: botUserId, IsBot: true, Status: constant.SeatStatusActive}
	table.Seats[2] = &entity.Seat{UserId: 200, Status: constant.SeatStatusActive}

	hand := &entity.Hand{
		Id:         "hand-p",
		Phase:      constant.HandPhaseDingque,
		Wall:       entity.NewWall(),
		DealerSeat: 1,
		ActingSeat: -1,
		Players: map[int]*entity.HandPlayer{
			0: {
				UserId:      100,
				Tiles:       []entity.Tile{{Suit: constant.SuitWan, Rank: 1}, {Suit: constant.SuitTiao, Rank: 2}},
				DingqueSuit: constant.SuitWan,
				HasDingque:  true,
				LastDrawn:   &drawn,
			},
			1: {
				UserId: botUserId,
				IsBot:  true,
				Tiles:  []entity.Tile{{Suit: constant.SuitWan, Rank: 3}},
			},
			2: {
				UserId: 200,
				Tiles:  []entity.Tile{{Suit: constant.SuitTong, Rank: 4}},
			},
		},
	}
	hand.Discards[1] = []entity.Tile{{Suit: constant.SuitTong, Rank: 5}}
	table.Hand = hand

	loader := func(_ context.Context, userIds []int64) (map[int64]*entity.User, value.Error) {
		users := make(map[int64]*entity.User, len(userIds))
		for _, userId := range userIds {
			switch userId {
			case 100:
				users[userId] = &entity.User{Id: userId, Nickname: "host", Avatar: "host.png"}
			case 200:
				users[userId] = &entity.User{Id: userId, Nickname: "human", Avatar: "human.png"}
			}
		}
		return users, nil
	}
	projector := NewProjector(loader, botprofile.New())

	events := []value.Event{
		{
			TableId: table.Id,
			Seq:     1,
			Kind:    constant.EventKindTableCreated,
			Payload: &value.TableCreatedEvent{HostSeat: 0, HostUserId: 100},
		},
		{
			TableId: table.Id,
			Seq:     2,
			Kind:    constant.EventKindTilesDealt,
			Payload: &value.TilesDealtEvent{HandId: hand.Id, SeatIndex: 0, OwnerUserId: 100, Tiles: []entity.Tile{{Suit: constant.SuitWan, Rank: 1}}},
		},
		{
			TableId: table.Id,
			Seq:     3,
			Kind:    constant.EventKindTilesDealt,
			Payload: &value.TilesDealtEvent{HandId: hand.Id, SeatIndex: 1, OwnerUserId: botUserId, Tiles: []entity.Tile{{Suit: constant.SuitWan, Rank: 2}}},
		},
		{
			TableId: table.Id,
			Seq:     4,
			Kind:    constant.EventKindTileDrawn,
			Payload: &value.TileDrawnEvent{HandId: hand.Id, SeatIndex: 2, OwnerUserId: 200, Tile: entity.Tile{Suit: constant.SuitTiao, Rank: 3}, WallRemaining: 55},
		},
		{
			TableId: table.Id,
			Seq:     5,
			Kind:    constant.EventKindTileDiscarded,
			Payload: &value.TileDiscardedEvent{
				HandId:        hand.Id,
				SeatIndex:     1,
				Tile:          entity.Tile{Suit: constant.SuitTong, Rank: 5},
				TurnSeq:       1,
				WallRemaining: 55,
			},
		},
	}

	hostView := projector.Project(context.Background(), table, 100, 7, 5, 999, false, nil, nil, events)
	if hostView.TableId != table.Id || hostView.Seq != 5 || hostView.NextCommandSeq != 7 || hostView.ServerTime != 999 {
		t.Fatalf("unexpected header %+v", hostView)
	}
	if hostView.MySeat != 0 {
		t.Fatalf("expected host seat 0, got %d", hostView.MySeat)
	}
	if len(hostView.Seats) != constant.SeatCount {
		t.Fatalf("expected %d seats, got %d", constant.SeatCount, len(hostView.Seats))
	}
	if hostView.Seats[0].Nickname != "host" || hostView.Seats[0].Avatar != "host.png" {
		t.Fatalf("unexpected host identity %+v", hostView.Seats[0])
	}
	if !hostView.Seats[0].HasDingque || hostView.Seats[0].DingqueSuit != constant.SuitWan {
		t.Fatalf("unexpected host dingque %+v", hostView.Seats[0])
	}
	if !hostView.Seats[1].IsBot || hostView.Seats[1].Nickname != "团子" || hostView.Seats[1].Avatar != "golden-dog" {
		t.Fatalf("unexpected bot seat %+v", hostView.Seats[1])
	}
	if hostView.Seats[2].Nickname != "human" {
		t.Fatalf("unexpected human seat %+v", hostView.Seats[2])
	}
	if hostView.Seats[3].Status != constant.SeatStatusEmpty || hostView.Seats[3].DingqueSuit != constant.Suit(-1) {
		t.Fatalf("unexpected empty seat %+v", hostView.Seats[3])
	}

	if hostView.Hand == nil {
		t.Fatalf("expected hand view")
	}
	if hostView.Hand.HandId != hand.Id || hostView.Hand.Phase != constant.HandPhaseDingque {
		t.Fatalf("unexpected hand header %+v", hostView.Hand)
	}
	if hostView.Hand.WallRemaining != constant.WallSize {
		t.Fatalf("unexpected wall remaining %d", hostView.Hand.WallRemaining)
	}
	if len(hostView.Hand.MyTiles) != 2 {
		t.Fatalf("expected host tiles, got %d", len(hostView.Hand.MyTiles))
	}
	if hostView.Hand.MyDrawnTile == nil || !hostView.Hand.MyDrawnTile.Equal(drawn) {
		t.Fatalf("unexpected drawn tile %+v", hostView.Hand.MyDrawnTile)
	}
	if len(hostView.Hand.Players) != 3 {
		t.Fatalf("expected 3 hand players, got %d", len(hostView.Hand.Players))
	}
	if len(hostView.Hand.Discards[1]) != 1 {
		t.Fatalf("expected one discard at seat 1")
	}

	hostEventSeqs := make(map[int64]bool, len(hostView.Events))
	for _, event := range hostView.Events {
		hostEventSeqs[event.Seq] = true
		switch payload := event.Payload.(type) {
		case *value.TilesDealtEvent:
			if payload.SeatIndex != 0 {
				t.Fatalf("host must not see seat %d dealt tiles", payload.SeatIndex)
			}
		case *value.TileDrawnEvent:
			t.Fatalf("host must not see other seat drawn tiles")
		}
	}
	if len(hostView.Events) != 3 || !hostEventSeqs[1] || !hostEventSeqs[2] || !hostEventSeqs[5] {
		t.Fatalf("unexpected host events %+v", hostView.Events)
	}

	observerView := projector.Project(context.Background(), table, 999, 1, 5, 999, false, nil, nil, events)
	if observerView.MySeat != -1 {
		t.Fatalf("expected observer seat -1, got %d", observerView.MySeat)
	}
	if observerView.Hand == nil || observerView.Hand.MyTiles != nil || observerView.Hand.MyDrawnTile != nil {
		t.Fatalf("observer must not see private tiles: %+v", observerView.Hand)
	}
	if len(observerView.Events) != 2 || observerView.Events[0].Seq != 1 || observerView.Events[1].Seq != 5 {
		t.Fatalf("unexpected observer events %+v", observerView.Events)
	}
	for _, event := range observerView.Events {
		switch event.Kind {
		case constant.EventKindTilesDealt, constant.EventKindTileDrawn:
			t.Fatalf("observer must not see private event kind %d", event.Kind)
		}
	}

	hand.Phase = constant.HandPhaseEnded
	table.Seats[2] = &entity.Seat{UserId: 201, Status: constant.SeatStatusActive}
	replacement := projector.Project(context.Background(), table, 201, 1, 5, 999, false, nil, nil, events)
	if replacement.MySeat != 2 || len(replacement.Events) != 2 || len(replacement.Hand.MyTiles) != 0 || replacement.Hand.MyDrawnTile != nil {
		t.Fatalf("replacement received former player's private data: %+v", replacement)
	}
	if player := replacement.Hand.Players[2]; player.UserId != 200 || player.Nickname != "human" || player.Avatar != "human.png" || len(player.RevealedTiles) != 1 {
		t.Fatalf("ended hand lost the original player after replacement: %+v", player)
	}
	former := projector.Project(context.Background(), table, 200, 1, 5, 999, false, nil, nil, events)
	if former.MySeat != -1 || len(former.Events) != 3 || former.Events[1].Kind != constant.EventKindTileDrawn {
		t.Fatalf("former player no longer has access to their own private event: %+v", former.Events)
	}
}

func TestProjectorRevealsDingqueOnlyAfterEveryPlayerChooses(t *testing.T) {
	table := &entity.Table{Hand: &entity.Hand{
		Id: "hand-dingque", Phase: constant.HandPhaseDingque,
		Players: map[int]*entity.HandPlayer{},
	}}
	for seat := 0; seat < constant.SeatCount; seat++ {
		userId := int64(100 + seat)
		table.Seats[seat] = &entity.Seat{UserId: userId, Status: constant.SeatStatusActive}
		table.Hand.Players[seat] = &entity.HandPlayer{UserId: userId}
	}
	table.Hand.Players[0].HasDingque = true
	table.Hand.Players[0].DingqueSuit = constant.SuitTong
	chosen := &value.DingqueChosenEvent{HandId: table.Hand.Id, SeatIndex: 0, OwnerUserId: 100, Suit: constant.SuitTong}
	events := []value.Event{{Kind: constant.EventKindDingqueChosen, Payload: chosen}}
	projector := NewProjector(nil, botprofile.New())
	ctx := context.Background()

	owner := projector.Project(ctx, table, 100, 1, 1, 999, false, nil, nil, events)
	if owner.Seats[0].DingqueSuit != constant.SuitTong || owner.Hand.Players[0].DingqueSuit != constant.SuitTong ||
		owner.Events[0].Payload.(*value.DingqueChosenEvent).Suit != constant.SuitTong {
		t.Fatalf("player cannot see own choice: %+v", owner)
	}
	for _, viewer := range []int64{101, 999} {
		other := projector.Project(ctx, table, viewer, 1, 1, 999, false, nil, nil, events)
		if other.Seats[0].DingqueSuit.Valid() || !other.Seats[0].HasDingque ||
			other.Hand.Players[0].DingqueSuit.Valid() || !other.Hand.Players[0].HasDingque ||
			other.Events[0].Payload.(*value.DingqueChosenEvent).Suit.Valid() {
			t.Fatalf("viewer %d received dark choice: %+v", viewer, other)
		}
	}
	if chosen.Suit != constant.SuitTong {
		t.Fatal("projection modified the event bus payload")
	}
	for seat := 1; seat < constant.SeatCount; seat++ {
		player := table.Hand.Players[seat]
		player.HasDingque = true
		player.DingqueSuit = constant.SuitWan
	}
	reveal := &value.DingquePhaseEndedEvent{HandId: table.Hand.Id, Suits: [4]constant.Suit{constant.SuitTong, constant.SuitWan, constant.SuitWan, constant.SuitWan}}
	table.Hand.Phase = constant.HandPhasePlaying
	end := projector.Project(ctx, table, 101, 1, 2, 999, false, nil, nil, []value.Event{{Kind: constant.EventKindDingquePhaseEnded, Payload: reveal}})
	if end.Seats[0].DingqueSuit != constant.SuitTong || end.Hand.Players[0].DingqueSuit != constant.SuitTong ||
		end.Events[0].Payload.(*value.DingquePhaseEndedEvent).Suits != reveal.Suits {
		t.Fatalf("completed selection did not reveal the suits: %+v", end)
	}
}
