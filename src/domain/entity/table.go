package entity

import "mahjong/src/constant"

// TableConfig 是创建牌桌时快照的运行参数。
type TableConfig struct {
	ActionTimeoutSeconds           int  `json:"action_timeout_seconds"`
	DingqueTimeoutSeconds          int  `json:"dingque_timeout_seconds"`
	AutoStartDelaySeconds          int  `json:"auto_start_delay_seconds"`
	DisconnectLeaveSeconds         int  `json:"disconnect_leave_seconds"`
	PendingLeaveActionDelaySeconds int  `json:"pending_leave_action_delay_seconds"`
	DisconnectScanIntervalSeconds  int  `json:"disconnect_scan_interval_seconds"`
	EnableBots                     bool `json:"enable_bots"`
}

// Table 是一张牌桌的运行时状态，只由该桌 actor 访问。
type Table struct {
	Id         string
	Config     *TableConfig
	Status     constant.TableStatus
	HostUserId int64
	HostSeat   int
	Seats      [constant.SeatCount]*Seat
	Hand       *Hand
	DealerSeat int
	CreatedAt  int64
}

// SeatAt 返回指定座位，座位越界时返回 nil。
func (t *Table) SeatAt(seat int) *Seat {
	if seat < 0 || seat >= constant.SeatCount {
		return nil
	}
	return t.Seats[seat]
}

// SeatOf 返回玩家所在的座位号，未入座返回 -1。
func (t *Table) SeatOf(userId int64) int {
	if userId <= 0 {
		return -1
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		if current := t.Seats[seat]; current.Occupied() && current.UserId == userId {
			return seat
		}
	}
	return -1
}

// OccupiedCount 返回已入座的座位数。
func (t *Table) OccupiedCount() int {
	count := 0
	for seat := 0; seat < constant.SeatCount; seat++ {
		if t.Seats[seat].Occupied() {
			count++
		}
	}
	return count
}

// HumanCount 返回已入座的真人数量。
func (t *Table) HumanCount() int {
	count := 0
	for seat := 0; seat < constant.SeatCount; seat++ {
		current := t.Seats[seat]
		if current.Occupied() && !current.IsBot {
			count++
		}
	}
	return count
}

// Full 报告四个座位是否都有人。
func (t *Table) Full() bool {
	return t.OccupiedCount() == constant.SeatCount
}

// FirstEmptySeat 返回第一个空座位，没有空位返回 -1。
func (t *Table) FirstEmptySeat() int {
	for seat := 0; seat < constant.SeatCount; seat++ {
		if !t.Seats[seat].Occupied() {
			return seat
		}
	}
	return -1
}

// NextHumanSeat 从 after 开始按座位序找到下一个真人座位，找不到返回 -1。
func (t *Table) NextHumanSeat(after int) int {
	for offset := 1; offset <= constant.SeatCount; offset++ {
		seat := (after + offset) % constant.SeatCount
		current := t.Seats[seat]
		if current.Occupied() && !current.IsBot {
			return seat
		}
	}
	return -1
}

// NextOccupiedSeat 从 after 开始按座位序找到下一个有人的座位，找不到返回 -1。
func (t *Table) NextOccupiedSeat(after int) int {
	for offset := 1; offset <= constant.SeatCount; offset++ {
		seat := (after + offset) % constant.SeatCount
		if t.Seats[seat].Occupied() {
			return seat
		}
	}
	return -1
}
