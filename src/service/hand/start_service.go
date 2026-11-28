package hand

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

// StartService 负责创建一手牌、发牌并进入定缺阶段。
type StartService struct {
	newWall func() (*entity.Wall, Error)
}

// NewStartService 使用牌墙工厂构造开手服务。
func NewStartService(newWall func() (*entity.Wall, Error)) *StartService {
	return &StartService{newWall: newWall}
}

// Start 在四个座位齐人的牌桌上开启一手新牌，并机械轮转庄家。
func (s *StartService) Start(table *entity.Table, handId string, now int64, emit Emitter) Error {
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
	if table.Hand != nil {
		if next := table.NextOccupiedSeat(table.DealerSeat); next >= 0 {
			dealer = next
		}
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
	for round := 0; round < constant.HandSize; round++ {
		for seat := 0; seat < constant.SeatCount; seat++ {
			tile, ok := wall.Draw()
			if !ok {
				return status_code.InternalError.ToError("wall exhausted while dealing")
			}
			players[seat].Tiles = append(players[seat].Tiles, tile)
		}
	}
	for seat := 0; seat < constant.SeatCount; seat++ {
		entity.SortTiles(players[seat].Tiles)
	}

	dingqueDeadline := deadlineAfter(now, table.Config.DingqueTimeoutSeconds)
	table.Hand = &entity.Hand{
		Id:              handId,
		Phase:           constant.HandPhaseDingque,
		Wall:            wall,
		DealerSeat:      dealer,
		ActingSeat:      -1,
		AfterKongSeat:   -1,
		DingqueDeadline: dingqueDeadline,
		Players:         players,
		StartTime:       now,
	}
	table.Status = constant.TableStatusRunning
	table.DealerSeat = dealer

	emit.Emit(constant.EventKindHandStarted, &value.HandStartedEvent{
		HandId:          handId,
		DealerSeat:      dealer,
		HandSize:        constant.HandSize,
		WallRemaining:   wall.Remaining(),
		DingqueDeadline: dingqueDeadline,
	})
	for seat := 0; seat < constant.SeatCount; seat++ {
		emit.Emit(constant.EventKindTilesDealt, &value.TilesDealtEvent{
			HandId:    handId,
			SeatIndex: seat,
			Tiles:     append([]entity.Tile(nil), players[seat].Tiles...),
		})
	}
	return nil
}
