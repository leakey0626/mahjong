package converter

import (
	"mahjong/src/constant"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
	"mahjong/src/protocol/httpapi"
)

// ToCommandPayload 将协议命令转换为领域命令载荷。
func ToCommandPayload(request httpapi.CommandRequest) (value.CommandPayload, value.Error) {
	switch constant.CommandKind(request.Kind) {
	case constant.CommandKindAvatarInteraction:
		return &value.AvatarInteractionCommand{InteractionKind: request.InteractionKind, TargetUserId: request.TargetUserId}, nil
	case constant.CommandKindJoinSeat:
		var seatIndex *int
		if request.SeatIndex != nil {
			copied := *request.SeatIndex
			seatIndex = &copied
		}
		return &value.JoinSeatCommand{SeatIndex: seatIndex}, nil
	case constant.CommandKindLeaveSeat:
		return &value.LeaveSeatCommand{}, nil
	case constant.CommandKindStartHand:
		return &value.StartHandCommand{}, nil
	case constant.CommandKindRollDice:
		return &value.RollDiceCommand{HandId: request.HandId, ViewSeq: request.ViewSeq}, nil
	case constant.CommandKindExchange:
		if len(request.Tiles) != constant.ExchangeTileCount {
			return nil, status_code.ParamInvalid.ToError("exactly three tiles are required")
		}
		tiles := make([]value.Tile, 0, len(request.Tiles))
		for _, tile := range request.Tiles {
			tiles = append(tiles, toEntityTile(&tile))
		}
		return &value.ExchangeCommand{HandId: request.HandId, ViewSeq: request.ViewSeq, Tiles: tiles}, nil
	case constant.CommandKindDingque:
		if request.DingqueSuit == nil {
			return nil, status_code.ParamInvalid.ToError("dingque_suit is required")
		}
		return &value.DingqueCommand{
			HandId: request.HandId,
			Suit:   constant.Suit(*request.DingqueSuit),
		}, nil
	case constant.CommandKindDiscard:
		if request.Tile == nil {
			return nil, status_code.ParamInvalid.ToError("tile is required")
		}
		return &value.DiscardCommand{
			HandId:  request.HandId,
			Tile:    toEntityTile(request.Tile),
			ViewSeq: request.ViewSeq,
		}, nil
	case constant.CommandKindEndTable:
		return &value.EndTableCommand{}, nil
	case constant.CommandKindAddBot:
		return &value.AddBotCommand{BotId: request.BotId}, nil
	case constant.CommandKindRemoveBot:
		if request.BotUserId != nil {
			if *request.BotUserId <= 0 {
				return nil, status_code.ParamInvalid.ToError("invalid bot user id")
			}
			return &value.RemoveBotCommand{BotUserId: *request.BotUserId}, nil
		}
		if request.SeatIndex == nil {
			return nil, status_code.ParamInvalid.ToError("bot_user_id or seat_index is required")
		}
		return &value.RemoveBotCommand{SeatIndex: *request.SeatIndex}, nil
	case constant.CommandKindReserveBot:
		if request.BotUserId != nil {
			if *request.BotUserId <= 0 {
				return nil, status_code.ParamInvalid.ToError("invalid bot user id")
			}
			return &value.ReserveBotCommand{BotUserId: *request.BotUserId}, nil
		}
		if request.SeatIndex == nil {
			return nil, status_code.ParamInvalid.ToError("bot_user_id or seat_index is required")
		}
		return &value.ReserveBotCommand{SeatIndex: *request.SeatIndex}, nil
	case constant.CommandKindFillBots:
		return &value.FillBotsCommand{}, nil
	case constant.CommandKindClaim:
		if request.Tile == nil {
			return nil, status_code.ParamInvalid.ToError("tile is required")
		}
		tile := toEntityTile(request.Tile)
		if !tile.Valid() {
			return nil, status_code.ParamInvalid.ToError("invalid tile")
		}
		claimKind := constant.ClaimKind(request.ClaimKind)
		switch claimKind {
		case constant.ClaimKindPong, constant.ClaimKindKong, constant.ClaimKindHu,
			constant.ClaimKindConcealedKong, constant.ClaimKindAddedKong:
		default:
			return nil, status_code.ParamInvalid.ToError("invalid claim_kind")
		}
		if request.FromSeat < -1 || request.FromSeat >= constant.SeatCount {
			return nil, status_code.ParamInvalid.ToError("invalid from_seat")
		}
		return &value.ClaimCommand{
			HandId:    request.HandId,
			ClaimKind: claimKind,
			Tile:      tile,
			FromSeat:  request.FromSeat,
			ViewSeq:   request.ViewSeq,
			WindowId:  request.WindowId,
		}, nil
	case constant.CommandKindPass:
		return &value.PassCommand{
			HandId:   request.HandId,
			ViewSeq:  request.ViewSeq,
			WindowId: request.WindowId,
		}, nil
	default:
		return nil, status_code.ParamInvalid.ToError("unknown command kind")
	}
}
