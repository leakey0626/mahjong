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
		if request.SeatIndex == nil {
			return nil, status_code.ParamInvalid.ToError("seat_index is required")
		}
		return &value.RemoveBotCommand{SeatIndex: *request.SeatIndex}, nil
	case constant.CommandKindClaim:
		return &value.ClaimCommand{
			HandId:    request.HandId,
			ClaimKind: constant.ClaimKind(request.ClaimKind),
			Tile:      toEntityTile(request.Tile),
			FromSeat:  request.FromSeat,
			ViewSeq:   request.ViewSeq,
		}, nil
	case constant.CommandKindPass:
		return &value.PassCommand{HandId: request.HandId}, nil
	default:
		return nil, status_code.ParamInvalid.ToError("unknown command kind")
	}
}
