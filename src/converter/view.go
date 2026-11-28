package converter

import (
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/protocol/httpapi"
)

// ToTableView 将领域视图转换为协议视图。
func ToTableView(view *value.TableView) *httpapi.TableViewDTO {
	if view == nil {
		return nil
	}
	result := &httpapi.TableViewDTO{
		Seq:            view.Seq,
		NextCommandSeq: view.NextCommandSeq,
		ServerTime:     view.ServerTime,
		TableId:        view.TableId,
		Status:         int64(view.Status),
		Phase:          int64(view.Phase),
		HostSeat:       view.HostSeat,
		HostUserId:     view.HostUserId,
		MySeat:         view.MySeat,
		Seats:          make([]httpapi.SeatViewDTO, 0, len(view.Seats)),
		TableEnded:     view.TableEnded,
		Config:         toTableConfigDTO(view.Config),
		Events:         make([]httpapi.EventDTO, 0, len(view.Events)),
	}
	for _, seat := range view.Seats {
		result.Seats = append(result.Seats, httpapi.SeatViewDTO{
			SeatIndex:    seat.SeatIndex,
			UserId:       seat.UserId,
			Nickname:     seat.Nickname,
			Avatar:       seat.Avatar,
			IsBot:        seat.IsBot,
			PendingLeave: seat.PendingLeave,
			Status:       int64(seat.Status),
			DingqueSuit:  int64(seat.DingqueSuit),
			HasDingque:   seat.HasDingque,
		})
	}
	if view.Hand != nil {
		result.Hand = toHandViewDTO(view.Hand)
	}
	for _, event := range view.Events {
		result.Events = append(result.Events, toEventDTO(event))
	}
	return result
}

// ToCommandResult 将命令结果转换为协议结果。
func ToCommandResult(result value.CommandResult) httpapi.CommandResultDTO {
	return httpapi.CommandResultDTO{
		Seq:      result.Seq,
		Accepted: result.Accepted,
		TableId:  result.TableId,
		HandId:   result.HandId,
		View:     ToTableView(result.View),
	}
}

func toHandViewDTO(hand *value.HandView) *httpapi.HandViewDTO {
	result := &httpapi.HandViewDTO{
		HandId:          hand.HandId,
		Phase:           int64(hand.Phase),
		DealerSeat:      hand.DealerSeat,
		ActingSeat:      hand.ActingSeat,
		Deadline:        hand.Deadline,
		DingqueDeadline: hand.DingqueDeadline,
		WallRemaining:   hand.WallRemaining,
		MyTiles:         toTilesDTO(hand.MyTiles),
		Players:         make([]httpapi.HandPlayerViewDTO, 0, len(hand.Players)),
		Settlement:      toSettlementDTO(hand.Settlement),
		ClaimWindow:     toClaimWindowDTO(hand.ClaimWindow),
	}
	for seat := 0; seat < 4; seat++ {
		result.Discards[seat] = toTilesDTO(hand.Discards[seat])
	}
	if hand.LastDiscard != nil {
		result.LastDiscard = &httpapi.DiscardViewDTO{
			SeatIndex: hand.LastDiscard.SeatIndex,
			Tile:      toTileDTO(hand.LastDiscard.Tile),
			TurnSeq:   hand.LastDiscard.TurnSeq,
			Forced:    hand.LastDiscard.Forced,
		}
	}
	if hand.MyDrawnTile != nil {
		drawn := toTileDTO(*hand.MyDrawnTile)
		result.MyDrawnTile = &drawn
	}
	for _, player := range hand.Players {
		result.Players = append(result.Players, httpapi.HandPlayerViewDTO{
			SeatIndex:   player.SeatIndex,
			UserId:      player.UserId,
			Nickname:    player.Nickname,
			Avatar:      player.Avatar,
			IsBot:       player.IsBot,
			TileCount:   player.TileCount,
			DingqueSuit: int64(player.DingqueSuit),
			HasDingque:  player.HasDingque,
			IsDealer:    player.IsDealer,
			IsActing:    player.IsActing,
		})
	}
	return result
}

func toSettlementDTO(settlement *value.Settlement) *httpapi.SettlementDTO {
	if settlement == nil {
		return nil
	}
	result := &httpapi.SettlementDTO{
		HandId:  settlement.HandId,
		Reason:  int64(settlement.Reason),
		Entries: make([]httpapi.SettlementEntryDTO, 0, len(settlement.Entries)),
	}
	for _, entry := range settlement.Entries {
		fans := make([]httpapi.FanItemDTO, 0, len(entry.Fans))
		for _, fan := range entry.Fans {
			fans = append(fans, httpapi.FanItemDTO{Name: fan.Name, Multiplier: fan.Multiplier})
		}
		result.Entries = append(result.Entries, httpapi.SettlementEntryDTO{
			SeatIndex:  entry.SeatIndex,
			UserId:     entry.UserId,
			IsBot:      entry.IsBot,
			DeltaCoins: entry.DeltaCoins,
			Fans:       fans,
		})
	}
	return result
}

func toClaimWindowDTO(claimWindow *value.ClaimWindowView) *httpapi.ClaimWindowDTO {
	if claimWindow == nil {
		return nil
	}
	result := &httpapi.ClaimWindowDTO{
		HandId:   claimWindow.HandId,
		FromSeat: claimWindow.FromSeat,
		Tile:     toTileDTO(claimWindow.Tile),
		Options:  make([]httpapi.ClaimOptionDTO, 0, len(claimWindow.Options)),
		Deadline: claimWindow.Deadline,
	}
	for _, option := range claimWindow.Options {
		result.Options = append(result.Options, httpapi.ClaimOptionDTO{
			Kind:     int64(option.Kind),
			Tile:     toTileDTO(option.Tile),
			FromSeat: option.FromSeat,
		})
	}
	return result
}

func toTableConfigDTO(config *entity.TableConfig) *httpapi.TableConfigDTO {
	if config == nil {
		return nil
	}
	return &httpapi.TableConfigDTO{
		ActionTimeoutSeconds:           config.ActionTimeoutSeconds,
		DingqueTimeoutSeconds:          config.DingqueTimeoutSeconds,
		AutoStartDelaySeconds:          config.AutoStartDelaySeconds,
		DisconnectLeaveSeconds:         config.DisconnectLeaveSeconds,
		PendingLeaveActionDelaySeconds: config.PendingLeaveActionDelaySeconds,
		DisconnectScanIntervalSeconds:  config.DisconnectScanIntervalSeconds,
		EnableBots:                     config.EnableBots,
	}
}
