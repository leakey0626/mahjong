package hand

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

// StartService 负责发牌与开局的换三张。
type StartService struct {
	newWall func() (*entity.Wall, Error)
}

// NewStartService 使用牌墙工厂构造开手服务。
func NewStartService(newWall func() (*entity.Wall, Error)) *StartService {
	return &StartService{newWall: newWall}
}

// Start 供独立的牌局服务调用者直接发牌定缺。
func (s *StartService) Start(table *entity.Table, handId string, now int64, emit Emitter) Error {
	return s.start(table, handId, now, emit, nil)
}

// StartExchange 使用已完成并确定庄家的掷骰状态发牌。
func (s *StartService) StartExchange(table *entity.Table, handId string, now int64, emit Emitter) Error {
	if table == nil || !table.PreHandActive() || table.PreHand.Stage != constant.PreHandDiceComplete ||
		table.PreHand.HandId != handId || len(table.PreHand.Rolls) == 0 {
		return status_code.ActionNotAllowed.ToError("dice rolls not complete")
	}
	return s.start(table, handId, now, emit, table.PreHand)
}

func (s *StartService) start(table *entity.Table, handId string, now int64, emit Emitter, preparation *entity.PreHand) Error {
	if table == nil || table.Config == nil || handId == "" {
		return status_code.ParamInvalid.ToError("invalid start hand param")
	}
	if !table.Full() {
		return status_code.ActionNotAllowed.ToError("table is not full")
	}
	if table.Hand != nil && table.Hand.Phase != constant.HandPhaseEnded {
		return status_code.ActionNotAllowed.ToError("hand already in progress")
	}

	wall, err := s.newWall()
	if err != nil {
		return err
	}
	if wall == nil || wall.Remaining() != constant.WallSize {
		return status_code.InternalError.ToError("wall size mismatch")
	}

	dealer := table.DealerSeat
	if preparation != nil {
		dealer = preparation.DealerSeat
	} else if table.Hand != nil {
		if next := table.NextOccupiedSeat(table.DealerSeat); next >= 0 {
			dealer = next
		}
	}
	if dealer < 0 || dealer >= constant.SeatCount {
		return status_code.InternalError.ToError("invalid dealer seat")
	}

	players := make(map[int]*entity.HandPlayer, constant.SeatCount)
	for seat := 0; seat < constant.SeatCount; seat++ {
		current := table.Seats[seat]
		players[seat] = &entity.HandPlayer{
			UserId: current.UserId,
			IsBot:  current.IsBot,
			Tiles:  make([]entity.Tile, 0, constant.HandSize),
		}
	}
	if preparation != nil {
		dice := preparation.Rolls[len(preparation.Rolls)-1].Dice
		if err := cutPhysicalWall(wall, dealer, dice); err != nil {
			return err
		}
	}
	if err := dealHands(wall, dealer, players, preparation != nil); err != nil {
		return err
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		entity.SortTiles(players[seat].Tiles)
	}

	current := &entity.Hand{
		Id:              handId,
		Phase:           constant.HandPhaseDingque,
		Wall:            wall,
		DealerSeat:      dealer,
		ActingSeat:      -1,
		AfterKongSeat:   -1,
		DingqueDeadline: deadlineAfter(now, constant.DingqueTimeoutSeconds),
		Players:         players,
		StartTime:       now,
	}
	if preparation != nil {
		current.Phase = constant.HandPhaseExchange
		current.DingqueDeadline = 0
		current.ExchangeDeadline = deadlineAfter(now, constant.ExchangeTimeoutSeconds)
		current.ExchangeDirection = preparation.ExchangeDirection
	}
	table.Hand = current
	table.Status = constant.TableStatusRunning
	table.DealerSeat = dealer

	emit.Emit(constant.EventKindHandStarted, &value.HandStartedEvent{
		HandId:          handId,
		DealerSeat:      dealer,
		HandSize:        constant.HandSize,
		WallRemaining:   wall.Remaining(),
		DingqueDeadline: current.DingqueDeadline,
	})
	for seat := 0; seat < constant.SeatCount; seat++ {
		emit.Emit(constant.EventKindTilesDealt, &value.TilesDealtEvent{
			HandId:      handId,
			SeatIndex:   seat,
			OwnerUserId: players[seat].UserId,
			Tiles:       append([]entity.Tile(nil), players[seat].Tiles...),
		})
	}
	return nil
}
