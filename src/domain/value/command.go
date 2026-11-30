package value

import "mahjong/src/constant"

// CommandPayload 是所有命令载荷的封闭接口。
type CommandPayload interface {
	commandKind() constant.CommandKind
}

// JoinSeatCommand 入座；SeatIndex 为 nil 时取第一个空位。
type JoinSeatCommand struct {
	SeatIndex *int
}

func (JoinSeatCommand) commandKind() constant.CommandKind { return constant.CommandKindJoinSeat }

// LeaveSeatCommand 离座；手内会转为待离开。
type LeaveSeatCommand struct{}

func (LeaveSeatCommand) commandKind() constant.CommandKind { return constant.CommandKindLeaveSeat }

// StartHandCommand 将当前座位标记为准备；保留 kind 3 的命令编号。
type StartHandCommand struct{}

func (StartHandCommand) commandKind() constant.CommandKind { return constant.CommandKindStartHand }

// RollDiceCommand 请求服务端为当前掷骰座位掷骰。
type RollDiceCommand struct {
	HandId  string
	ViewSeq int64
}

func (RollDiceCommand) commandKind() constant.CommandKind { return constant.CommandKindRollDice }

// ExchangeCommand 提交本座位要交换的三张牌。
type ExchangeCommand struct {
	HandId  string
	ViewSeq int64
	Tiles   []Tile
}

func (ExchangeCommand) commandKind() constant.CommandKind { return constant.CommandKindExchange }

// DingqueCommand 定缺。
type DingqueCommand struct {
	HandId string
	Suit   constant.Suit
}

func (DingqueCommand) commandKind() constant.CommandKind { return constant.CommandKindDingque }

// DiscardCommand 出牌。
type DiscardCommand struct {
	HandId  string
	Tile    Tile
	ViewSeq int64
}

func (DiscardCommand) commandKind() constant.CommandKind { return constant.CommandKindDiscard }

// EndTableCommand 由 host 收桌。
type EndTableCommand struct{}

func (EndTableCommand) commandKind() constant.CommandKind { return constant.CommandKindEndTable }

// AddBotCommand 让已入座真人邀请指定系统机器人进入一个空位。
type AddBotCommand struct {
	BotId int64
}

func (AddBotCommand) commandKind() constant.CommandKind { return constant.CommandKindAddBot }

// RemoveBotCommand 请走指定系统机器人。BotUserId 为零时按座位查找。
type RemoveBotCommand struct {
	BotUserId int64
	SeatIndex int
}

func (RemoveBotCommand) commandKind() constant.CommandKind { return constant.CommandKindRemoveBot }

// ReserveBotCommand 让观战者预定一只机器人的座位，本手结束后自动入座。
type ReserveBotCommand struct {
	BotUserId int64
	SeatIndex int
}

func (ReserveBotCommand) commandKind() constant.CommandKind { return constant.CommandKindReserveBot }

// FillBotsCommand 用随机不重复的系统机器人填满所有空位。
type FillBotsCommand struct{}

func (FillBotsCommand) commandKind() constant.CommandKind { return constant.CommandKindFillBots }

// ClaimCommand 是碰/杠/胡或自己回合的暗杠/补杠/自摸命令。
type ClaimCommand struct {
	HandId    string
	ClaimKind constant.ClaimKind
	Tile      Tile
	FromSeat  int
	ViewSeq   int64
	WindowId  string
}

func (ClaimCommand) commandKind() constant.CommandKind { return constant.CommandKindClaim }

// PassCommand 是在鸣牌窗口中过牌的命令。
type PassCommand struct {
	HandId   string
	ViewSeq  int64
	WindowId string
}

func (PassCommand) commandKind() constant.CommandKind { return constant.CommandKindPass }

// Command 是路由到牌桌 actor 的一条命令。
type Command struct {
	UserId  int64
	TableId string
	Seq     int64
	Payload CommandPayload
}

// CommandResult 是命令执行后的响应数据。
type CommandResult struct {
	Seq      int64
	Accepted bool
	TableId  string
	HandId   string
	View     *TableView
}
