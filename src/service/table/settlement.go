package table

import (
	"context"
	"time"

	"mahjong/src/constant"
	"mahjong/src/domain/value"
	"mahjong/src/kit/log"
	"mahjong/src/manager/dal/txn"
)

const (
	settlementPersistTimeout    = 3 * time.Second
	settlementRetryDelaySeconds = int64(5)
	maxPendingSettlements       = 16
	finalViewTimeout            = 3 * time.Second
)

type pendingSettlement struct {
	param       txn.HandSettleParam
	settlement  *value.Settlement
	nextRetryAt int64
}

func (a *Actor) captureSettlement(ctx context.Context, now int64) {
	settlement := a.endedSettlement
	if settlement == nil || settlement.HandId == "" || settlement.HandId == a.capturedHandId {
		return
	}
	a.capturedHandId = settlement.HandId
	for _, entry := range settlement.Entries {
		seatIndex := a.table.SeatOf(entry.UserId)
		if seatIndex < 0 {
			continue
		}
		a.table.Seats[seatIndex].Score += entry.DeltaCoins
	}

	param, ok := a.settlementParam(settlement, now)
	if !ok {
		return
	}
	if err := a.persistSettlement(param, settlement); err != nil {
		if len(a.pendingSettlements) >= maxPendingSettlements {
			log.CtxErrorFmt(ctx, "drop hand settlement table %s hand %s: %v", a.table.Id, settlement.HandId, err)
			return
		}
		a.pendingSettlements[settlement.HandId] = &pendingSettlement{
			param:       param,
			settlement:  settlement,
			nextRetryAt: now + settlementRetryDelaySeconds,
		}
		log.CtxErrorFmt(ctx, "persist hand settlement table %s hand %s: %v", a.table.Id, settlement.HandId, err)
	}
}

func (a *Actor) settlementParam(settlement *value.Settlement, now int64) (txn.HandSettleParam, bool) {
	entries := make([]txn.HandSettleEntry, 0, len(settlement.Entries))
	for _, entry := range settlement.Entries {
		if entry.IsBot || entry.UserId <= 0 || entry.UserId >= constant.BotUserIDBase {
			continue
		}
		seatIndex := entry.SeatIndex
		seat := a.table.SeatAt(seatIndex)
		if !seat.Occupied() || seat.UserId != entry.UserId {
			seatIndex = a.table.SeatOf(entry.UserId)
			if seatIndex < 0 {
				continue
			}
			seat = a.table.Seats[seatIndex]
		}
		if seat.StintId == "" {
			continue
		}
		entries = append(entries, txn.HandSettleEntry{
			StintId:    seat.StintId,
			UserId:     entry.UserId,
			SeatIndex:  seatIndex,
			DeltaCoins: entry.DeltaCoins,
			Won:        entry.Won,
			FanTotal:   entry.FanTotal,
			Multiplier: entry.Multiplier,
			HuaZhu:     entry.HuaZhu,
		})
	}
	if len(entries) == 0 {
		return txn.HandSettleParam{}, false
	}
	return txn.HandSettleParam{
		HandId:  settlement.HandId,
		TableId: a.table.Id,
		Reason:  settlement.Reason,
		Now:     now,
		Entries: entries,
	}, true
}

func (a *Actor) persistSettlement(param txn.HandSettleParam, settlement *value.Settlement) value.Error {
	ctx, cancel := context.WithTimeout(context.Background(), settlementPersistTimeout)
	defer cancel()
	balances, err := a.deps.SettleHand(ctx, param)
	if err != nil {
		return err
	}
	for userId, coins := range balances {
		a.balances[userId] = coins
	}
	delete(a.pendingSettlements, param.HandId)
	a.Emit(constant.EventKindHandSettled, &value.HandSettledEvent{
		HandId:     param.HandId,
		Settlement: settlement,
	})
	return nil
}

func (a *Actor) retryPendingSettlements(ctx context.Context, now int64, force bool) {
	for handId, pending := range a.pendingSettlements {
		if !force && now < pending.nextRetryAt {
			continue
		}
		if err := a.persistSettlement(pending.param, pending.settlement); err != nil {
			pending.nextRetryAt = now + settlementRetryDelaySeconds
			log.CtxErrorFmt(ctx, "retry hand settlement table %s hand %s: %v", a.table.Id, handId, err)
		}
	}
}

func (a *Actor) hasPendingSettlement() bool {
	return len(a.pendingSettlements) > 0
}

func (a *Actor) buildFinalViews(ctx context.Context, now int64) {
	a.finalViews = make(map[int64]*value.TableView, constant.SeatCount)
	for seat := 0; seat < constant.SeatCount; seat++ {
		current := a.table.Seats[seat]
		if !current.Occupied() || current.IsBot {
			continue
		}
		since := a.lastSeenSeq[current.UserId]
		if since <= 0 {
			since = a.bus.Seq()
		}
		a.finalViews[current.UserId] = a.project(ctx, current.UserId, since, now)
	}
}
