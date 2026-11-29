package converter

import (
	"mahjong/src/constant"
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
		SpectatorSeat:  view.SpectatorSeat,
		TableClosing:   view.TableClosing,
		Seats:          make([]httpapi.SeatViewDTO, 0, len(view.Seats)),
		TableEnded:     view.TableEnded,
		Config:         toTableConfigDTO(view.Config),
		MyCoins:        view.MyCoins,
		Events:         make([]httpapi.EventDTO, 0, len(view.Events)),

		AvatarGiftCooldownMS: view.AvatarGiftCooldownMS,
	}
	for _, seat := range view.Seats {
		result.Seats = append(result.Seats, httpapi.SeatViewDTO{
			SeatIndex:    seat.SeatIndex,
			UserId:       seat.UserId,
			Nickname:     seat.Nickname,
			Avatar:       seat.Avatar,
			IsBot:        seat.IsBot,
			PendingLeave: seat.PendingLeave,
			Ready:        seat.Ready,
			Status:       int64(seat.Status),
			DingqueSuit:  int64(seat.DingqueSuit),
			HasDingque:   seat.HasDingque,
			SessionDelta: seat.SessionDelta,
		})
	}
	result.PreHand = toPreHandViewDTO(view.PreHand)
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

func toPreHandViewDTO(preHand *value.PreHandView) *httpapi.PreHandViewDTO {
	if preHand == nil {
		return nil
	}
	result := &httpapi.PreHandViewDTO{
		HandId: preHand.HandId, Stage: int64(preHand.Stage), DealerSeat: preHand.DealerSeat,
		RollingSeat: preHand.RollingSeat, Round: preHand.Round, Deadline: preHand.Deadline,
		Rolling: preHand.Rolling, AnimationRemainingMS: preHand.AnimationRemainingMS,
		Rolls: make([]httpapi.DiceRollDTO, 0, len(preHand.Rolls)),
	}
	if preHand.ExchangeDirection != nil {
		direction := int64(*preHand.ExchangeDirection)
		result.ExchangeDirection = &direction
	}
	for _, roll := range preHand.Rolls {
		result.Rolls = append(result.Rolls, httpapi.DiceRollDTO{
			SeatIndex: roll.SeatIndex, Stage: int64(roll.Stage), Round: roll.Round, Dice: roll.Dice,
		})
	}
	return result
}

func toHandViewDTO(hand *value.HandView) *httpapi.HandViewDTO {
	result := &httpapi.HandViewDTO{
		HandId:              hand.HandId,
		Phase:               int64(hand.Phase),
		DealerSeat:          hand.DealerSeat,
		ActingSeat:          hand.ActingSeat,
		Deadline:            hand.Deadline,
		DingqueDeadline:     hand.DingqueDeadline,
		ExchangeDeadline:    hand.ExchangeDeadline,
		MyExchangeTiles:     toTilesDTO(hand.MyExchangeTiles),
		MyReceivedTiles:     toTilesDTO(hand.MyReceivedTiles),
		WallRemaining:       hand.WallRemaining,
		MyTiles:             toTilesDTO(hand.MyTiles),
		Players:             make([]httpapi.HandPlayerViewDTO, 0, len(hand.Players)),
		Settlement:          toSettlementDTO(hand.Settlement),
		ClaimWindow:         toClaimWindowDTO(hand.ClaimWindow),
		Wins:                toWinsDTO(hand.Wins),
		TurnOptions:         toClaimOptionsDTO(hand.TurnOptions),
		TurnOptionsDeadline: hand.TurnOptionsDeadline,
		Scoreboard:          toScoreboardDTO(hand.Scoreboard),
		ActionHint:          toActionHintDTO(hand.ActionHint),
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
			SeatIndex:     player.SeatIndex,
			UserId:        player.UserId,
			Nickname:      player.Nickname,
			Avatar:        player.Avatar,
			IsBot:         player.IsBot,
			TileCount:     player.TileCount,
			DingqueSuit:   int64(player.DingqueSuit),
			HasDingque:    player.HasDingque,
			HasExchanged:  player.HasExchanged,
			IsDealer:      player.IsDealer,
			IsActing:      player.IsActing,
			IsWon:         player.IsWon,
			Melds:         toMeldsDTO(player.Melds),
			RevealedTiles: toTilesDTO(player.RevealedTiles),
		})
	}
	return result
}

func toActionHintDTO(hint *value.ActionHintView) *httpapi.ActionHintDTO {
	if hint == nil {
		return nil
	}
	result := &httpapi.ActionHintDTO{
		Task:      int64(hint.Task),
		Suit:      int64(hint.Suit),
		Tiles:     toTilesDTO(hint.Tiles),
		ClaimKind: int64(hint.ClaimKind),
		WindowId:  hint.WindowId,
		TurnSeq:   hint.TurnSeq,
	}
	if hint.Tile != nil {
		tile := toTileDTO(*hint.Tile)
		result.Tile = &tile
	}
	return result
}

func toMeldsDTO(melds []value.MeldView) []httpapi.MeldDTO {
	result := make([]httpapi.MeldDTO, 0, len(melds))
	for _, meld := range melds {
		result = append(result, httpapi.MeldDTO{
			Kind:     int64(meld.Kind),
			Tiles:    toTilesDTO(meld.Tiles),
			FromSeat: meld.FromSeat,
		})
	}
	return result
}

func toWinsDTO(wins []value.Win) []httpapi.WinDTO {
	result := make([]httpapi.WinDTO, 0, len(wins))
	for _, win := range wins {
		result = append(result, httpapi.WinDTO{
			Seat:       win.Seat,
			FromSeat:   win.FromSeat,
			Tile:       toTileDTO(win.Tile),
			SelfDraw:   win.SelfDraw,
			RobKong:    win.RobKong,
			AfterKong:  win.AfterKong,
			LastTile:   win.LastTile,
			Fans:       toFanItemsDTO(win.Fans),
			FanTotal:   win.FanTotal,
			Multiplier: win.Multiplier,
			Payers:     append([]int(nil), win.Payers...),
		})
	}
	return result
}

func toScoreboardDTO(entries []value.ScoreboardEntry) []httpapi.ScoreboardEntryDTO {
	result := make([]httpapi.ScoreboardEntryDTO, 0, len(entries))
	for _, entry := range entries {
		result = append(result, httpapi.ScoreboardEntryDTO{
			SeatIndex: entry.SeatIndex,
			Delta:     entry.Delta,
		})
	}
	return result
}

func toFanItemsDTO(fans []value.FanItem) []httpapi.FanItemDTO {
	result := make([]httpapi.FanItemDTO, 0, len(fans))
	for _, fan := range fans {
		result = append(result, httpapi.FanItemDTO{Name: fan.Name, Fan: fan.Fan})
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
		result.Entries = append(result.Entries, httpapi.SettlementEntryDTO{
			SeatIndex:      entry.SeatIndex,
			UserId:         entry.UserId,
			IsBot:          entry.IsBot,
			DeltaCoins:     entry.DeltaCoins,
			Won:            entry.Won,
			FanTotal:       entry.FanTotal,
			Multiplier:     entry.Multiplier,
			Fans:           toFanItemsDTO(entry.Fans),
			Items:          toScoreItemsDTO(entry.Items),
			HuaZhu:         entry.HuaZhu,
			Tings:          toTilesDTO(entry.Tings),
			TingFanTotal:   entry.TingFanTotal,
			TingMultiplier: entry.TingMultiplier,
		})
	}
	return result
}

func toScoreItemsDTO(items []value.ScoreItem) []httpapi.ScoreItemDTO {
	result := make([]httpapi.ScoreItemDTO, 0, len(items))
	for _, item := range items {
		result = append(result, httpapi.ScoreItemDTO{
			Kind:             int64(item.Kind),
			Amount:           item.Amount,
			CounterpartySeat: item.CounterpartySeat,
		})
	}
	return result
}

func toClaimWindowDTO(claimWindow *value.ClaimWindowView) *httpapi.ClaimWindowDTO {
	if claimWindow == nil {
		return nil
	}
	return &httpapi.ClaimWindowDTO{
		HandId:     claimWindow.HandId,
		WindowId:   claimWindow.WindowId,
		FromSeat:   claimWindow.FromSeat,
		Tile:       toTileDTO(claimWindow.Tile),
		TurnSeq:    claimWindow.TurnSeq,
		RobKong:    claimWindow.RobKong,
		Deadline:   claimWindow.Deadline,
		Options:    toClaimOptionsDTO(claimWindow.Options),
		Responded:  claimWindow.Responded,
		MyResponse: int64(claimWindow.MyResponse),
	}
}

func toClaimOptionsDTO(options []value.ClaimOption) []httpapi.ClaimOptionDTO {
	result := make([]httpapi.ClaimOptionDTO, 0, len(options))
	for _, option := range options {
		result = append(result, httpapi.ClaimOptionDTO{
			Kind:       int64(option.Kind),
			Tile:       toTileDTO(option.Tile),
			FromSeat:   option.FromSeat,
			Fans:       toFanItemsDTO(option.Fans),
			FanTotal:   option.FanTotal,
			Multiplier: option.Multiplier,
		})
	}
	return result
}

func toTableConfigDTO(config *entity.TableConfig) *httpapi.TableConfigDTO {
	if config == nil {
		return nil
	}
	return &httpapi.TableConfigDTO{
		ActionTimeoutSeconds:           constant.DiscardTimeoutSeconds,
		DingqueTimeoutSeconds:          constant.DingqueTimeoutSeconds,
		ClaimTimeoutSeconds:            constant.ClaimTimeoutSeconds,
		DiceTimeoutSeconds:             constant.DiceTimeoutSeconds,
		ExchangeTimeoutSeconds:         constant.ExchangeTimeoutSeconds,
		DisconnectLeaveSeconds:         config.DisconnectLeaveSeconds,
		PendingLeaveActionDelaySeconds: config.PendingLeaveActionDelaySeconds,
		DisconnectScanIntervalSeconds:  config.DisconnectScanIntervalSeconds,
		EnableBots:                     config.EnableBots,
	}
}
