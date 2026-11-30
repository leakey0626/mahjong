package converter

import (
	"mahjong/src/domain/value"
	"mahjong/src/protocol/httpapi"
)

func toEventDTO(event value.Event) httpapi.EventDTO {
	return httpapi.EventDTO{
		TableId: event.TableId,
		Seq:     event.Seq,
		Kind:    int64(event.Kind),
		At:      event.At,
		Payload: toEventPayload(event.Payload),
	}
}

func toEventPayload(payload value.EventPayload) any {
	switch current := payload.(type) {
	case *value.AvatarInteractionEvent:
		return httpapi.AvatarInteractionPayload{
			InteractionKind: current.InteractionKind, SourceUserId: current.SourceUserId, TargetUserId: current.TargetUserId,
			SourceNickname: current.SourceNickname, TargetNickname: current.TargetNickname,
			SeatIndex: current.SeatIndex, OccurredAtMS: current.OccurredAtMS, Text: current.Text,
		}
	case *value.TableCreatedEvent:
		return httpapi.TableCreatedPayload{HostSeat: current.HostSeat, HostUserId: current.HostUserId}
	case *value.PlayerSeatedEvent:
		return httpapi.PlayerSeatedPayload{SeatIndex: current.SeatIndex, UserId: current.UserId, IsBot: current.IsBot}
	case *value.PlayerPendingLeaveEvent:
		return httpapi.PlayerPendingLeavePayload{SeatIndex: current.SeatIndex, UserId: current.UserId}
	case *value.PlayerLeftEvent:
		return httpapi.PlayerLeftPayload{SeatIndex: current.SeatIndex, UserId: current.UserId, IsBot: current.IsBot}
	case *value.TableEndedEvent:
		return httpapi.TableEndedPayload{}
	case *value.HostChangedEvent:
		return httpapi.HostChangedPayload{SeatIndex: current.SeatIndex, UserId: current.UserId}
	case *value.PlayerReadyEvent:
		return httpapi.PlayerReadyPayload{SeatIndex: current.SeatIndex}
	case *value.DiceRolledEvent:
		return httpapi.DiceRolledPayload{
			HandId: current.HandId, SeatIndex: current.SeatIndex, Stage: int64(current.Stage),
			Round: current.Round, Dice: current.Dice, Forced: current.Forced,
		}
	case *value.ExchangeSelectedEvent:
		return httpapi.ExchangeSelectedPayload{HandId: current.HandId, SeatIndex: current.SeatIndex, Forced: current.Forced}
	case *value.ExchangeCompletedEvent:
		return httpapi.ExchangeCompletedPayload{
			HandId: current.HandId, Direction: int64(current.Direction), DingqueDeadline: current.DingqueDeadline,
		}
	case *value.HandStartedEvent:
		return httpapi.HandStartedPayload{
			HandId:          current.HandId,
			DealerSeat:      current.DealerSeat,
			HandSize:        current.HandSize,
			WallRemaining:   current.WallRemaining,
			DingqueDeadline: current.DingqueDeadline,
		}
	case *value.TilesDealtEvent:
		return httpapi.TilesDealtPayload{
			HandId:    current.HandId,
			SeatIndex: current.SeatIndex,
			Tiles:     toTilesDTO(current.Tiles),
		}
	case *value.DingqueChosenEvent:
		return httpapi.DingqueChosenPayload{
			HandId:    current.HandId,
			SeatIndex: current.SeatIndex,
			Suit:      int64(current.Suit),
			Forced:    current.Forced,
		}
	case *value.DingquePhaseEndedEvent:
		result := httpapi.DingquePhaseEndedPayload{HandId: current.HandId, WallRemaining: current.WallRemaining}
		for seat, suit := range current.Suits {
			result.Suits[seat] = int64(suit)
		}
		return result
	case *value.TileDrawnEvent:
		return httpapi.TileDrawnPayload{
			HandId:        current.HandId,
			SeatIndex:     current.SeatIndex,
			Tile:          toTileDTO(current.Tile),
			WallRemaining: current.WallRemaining,
		}
	case *value.TileDiscardedEvent:
		return httpapi.TileDiscardedPayload{
			HandId:        current.HandId,
			SeatIndex:     current.SeatIndex,
			Tile:          toTileDTO(current.Tile),
			TurnSeq:       current.TurnSeq,
			Forced:        current.Forced,
			WallRemaining: current.WallRemaining,
		}
	case *value.TurnStartedEvent:
		return httpapi.TurnStartedPayload{
			HandId:        current.HandId,
			SeatIndex:     current.SeatIndex,
			Deadline:      current.Deadline,
			TurnSeq:       current.TurnSeq,
			WallRemaining: current.WallRemaining,
		}
	case *value.HandEndedEvent:
		return httpapi.HandEndedPayload{
			HandId:     current.HandId,
			Reason:     int64(current.Reason),
			Settlement: toSettlementDTO(current.Settlement),
		}
	case *value.HandSettledEvent:
		return httpapi.HandSettledPayload{HandId: current.HandId, Settlement: toSettlementDTO(current.Settlement)}
	case *value.ClaimWindowStartedEvent:
		return httpapi.ClaimWindowStartedPayload{
			HandId:   current.HandId,
			WindowId: current.WindowId,
			FromSeat: current.FromSeat,
			Tile:     toTileDTO(current.Tile),
			TurnSeq:  current.TurnSeq,
			RobKong:  current.RobKong,
			Deadline: current.Deadline,
		}
	case *value.ClaimResolvedEvent:
		return httpapi.ClaimResolvedPayload{
			HandId:    current.HandId,
			WindowId:  current.WindowId,
			FromSeat:  current.FromSeat,
			Tile:      toTileDTO(current.Tile),
			SeatIndex: current.SeatIndex,
			Kind:      int64(current.Kind),
			AllPass:   current.AllPass,
		}
	case *value.MeldFormedEvent:
		return httpapi.MeldFormedPayload{
			HandId:    current.HandId,
			SeatIndex: current.SeatIndex,
			Kind:      int64(current.Kind),
			Tiles:     toTilesDTO(current.Tiles),
			FromSeat:  current.FromSeat,
		}
	case *value.HuDeclaredEvent:
		return httpapi.HuDeclaredPayload{
			HandId:     current.HandId,
			SeatIndex:  current.SeatIndex,
			FromSeat:   current.FromSeat,
			Tile:       toTileDTO(current.Tile),
			SelfDraw:   current.SelfDraw,
			RobKong:    current.RobKong,
			AfterKong:  current.AfterKong,
			LastTile:   current.LastTile,
			Fans:       toFanItemsDTO(current.Fans),
			FanTotal:   current.FanTotal,
			Multiplier: current.Multiplier,
		}
	default:
		return nil
	}
}
