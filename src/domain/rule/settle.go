package rule

import (
	"mahjong/src/constant"
	"mahjong/src/domain/entity"
	"mahjong/src/domain/value"
)

// KongTransfers 计算一次杠成立时的即时转账；已胡玩家不付。
func (s *Sichuan) KongTransfers(_ *entity.Table, hand *entity.Hand, seat int, kind constant.MeldKind, fromSeat int) []value.ScoreTransfer {
	if hand == nil || seat < 0 || seat >= constant.SeatCount {
		return nil
	}
	player := hand.PlayerAt(seat)
	if player == nil || player.Won {
		return nil
	}
	switch kind {
	case constant.MeldKindKongExposed:
		if fromSeat < 0 || fromSeat >= constant.SeatCount || fromSeat == seat {
			return nil
		}
		source := hand.PlayerAt(fromSeat)
		if source == nil || source.Won {
			return nil
		}
		return []value.ScoreTransfer{{
			FromSeat: fromSeat,
			ToSeat:   seat,
			Amount:   kongExposedPayment * baseScore,
			Kind:     constant.ScoreKindKongExposed,
		}}
	case constant.MeldKindKongAdded:
		return kongPayers(hand, seat, kongAddedPayment*baseScore, constant.ScoreKindKongAdded)
	case constant.MeldKindKongConcealed:
		return kongPayers(hand, seat, kongConcealedPayment*baseScore, constant.ScoreKindKongConcealed)
	default:
		return nil
	}
}

func kongPayers(hand *entity.Hand, seat int, amount int64, kind constant.ScoreKind) []value.ScoreTransfer {
	transfers := make([]value.ScoreTransfer, 0, constant.SeatCount-1)
	for other := 0; other < constant.SeatCount; other++ {
		if other == seat {
			continue
		}
		current := hand.PlayerAt(other)
		if current == nil || current.Won {
			continue
		}
		transfers = append(transfers, value.ScoreTransfer{
			FromSeat: other,
			ToSeat:   seat,
			Amount:   amount,
			Kind:     kind,
		})
	}
	return transfers
}

// Settle 汇总账本；荒庄时追加花猪 16 倍与查大叫。
func (s *Sichuan) Settle(table *entity.Table, hand *entity.Hand, reason constant.HandEndReason, _ int64) *value.Settlement {
	if hand == nil {
		return nil
	}
	entries := make([]value.SettlementEntry, constant.SeatCount)
	for seat := 0; seat < constant.SeatCount; seat++ {
		entries[seat].SeatIndex = seat
		player := hand.PlayerAt(seat)
		if player == nil {
			continue
		}
		entries[seat].UserId = player.UserId
		entries[seat].IsBot = player.IsBot
		entries[seat].Won = player.Won
	}

	for _, transfer := range hand.ScoreLedger {
		amount := transfer.Amount
		if transfer.FromSeat >= 0 && transfer.FromSeat < constant.SeatCount {
			entries[transfer.FromSeat].DeltaCoins -= amount
			entries[transfer.FromSeat].Items = append(entries[transfer.FromSeat].Items,
				scoreTransferItem(transfer.Kind, -amount, transfer.ToSeat))
		}
		if transfer.ToSeat >= 0 && transfer.ToSeat < constant.SeatCount {
			entries[transfer.ToSeat].DeltaCoins += amount
			entries[transfer.ToSeat].Items = append(entries[transfer.ToSeat].Items,
				scoreTransferItem(transfer.Kind, amount, transfer.FromSeat))
		}
	}

	for _, win := range hand.Wins {
		if win.Seat < 0 || win.Seat >= constant.SeatCount {
			continue
		}
		entries[win.Seat].FanTotal = win.FanTotal
		entries[win.Seat].Multiplier = win.Multiplier
		entries[win.Seat].Fans = append([]value.FanItem(nil), win.Fans...)
	}

	if reason == constant.HandEndReasonWallEmpty {
		s.applyCheck(table, hand, entries)
	}

	return &value.Settlement{HandId: hand.Id, Reason: reason, Entries: entries}
}

func scoreTransferItem(kind constant.ScoreKind, amount int64, counterpartySeat int) value.ScoreItem {
	item := value.ScoreItem{Kind: kind, Amount: amount}
	if kind == constant.ScoreKindHu && counterpartySeat >= 0 && counterpartySeat < constant.SeatCount {
		item.CounterpartySeat = &counterpartySeat
	}
	return item
}

func (s *Sichuan) applyCheck(table *entity.Table, hand *entity.Hand, entries []value.SettlementEntry) {
	pigs := make([]int, 0, constant.SeatCount)
	nonPigs := make([]int, 0, constant.SeatCount)
	for seat := 0; seat < constant.SeatCount; seat++ {
		player := hand.PlayerAt(seat)
		if player == nil || player.Won {
			continue
		}
		if hand.HasDingqueTiles(seat) {
			pigs = append(pigs, seat)
			continue
		}
		nonPigs = append(nonPigs, seat)
	}

	flowerPigAmount := flowerPigMultiplier * baseScore
	for _, pig := range pigs {
		entries[pig].HuaZhu = true
		for _, other := range nonPigs {
			entries[pig].DeltaCoins -= flowerPigAmount
			entries[pig].Items = append(entries[pig].Items,
				value.ScoreItem{Kind: constant.ScoreKindCheckHuazhu, Amount: -flowerPigAmount})
			entries[other].DeltaCoins += flowerPigAmount
			entries[other].Items = append(entries[other].Items,
				value.ScoreItem{Kind: constant.ScoreKindCheckHuazhu, Amount: flowerPigAmount})
		}
	}

	listeners := make([]int, 0, len(nonPigs))
	listenerMultipliers := make([]int64, 0, len(nonPigs))
	nonListeners := make([]int, 0, len(nonPigs))
	for _, seat := range nonPigs {
		waits := s.Waits(table, hand, seat)
		if len(waits) == 0 {
			nonListeners = append(nonListeners, seat)
			continue
		}
		fanTotal, multiplier := s.maxWaitFan(hand, seat, waits)
		entries[seat].Tings = waits
		entries[seat].TingFanTotal = fanTotal
		entries[seat].TingMultiplier = multiplier
		listeners = append(listeners, seat)
		listenerMultipliers = append(listenerMultipliers, multiplier)
	}

	for _, payer := range nonListeners {
		for index, listener := range listeners {
			amount := listenerMultipliers[index]
			entries[payer].DeltaCoins -= amount
			entries[payer].Items = append(entries[payer].Items,
				value.ScoreItem{Kind: constant.ScoreKindCheckDajiao, Amount: -amount})
			entries[listener].DeltaCoins += amount
			entries[listener].Items = append(entries[listener].Items,
				value.ScoreItem{Kind: constant.ScoreKindCheckDajiao, Amount: amount})
		}
	}
}

func (s *Sichuan) maxWaitFan(hand *entity.Hand, seat int, waits []entity.Tile) (int64, int64) {
	player := hand.PlayerAt(seat)
	if player == nil {
		return 0, FanMultiplier(0)
	}
	best := int64(0)
	for _, tile := range waits {
		concealed := append(copyTiles(player.Tiles), tile)
		entity.SortTiles(concealed)
		result := evaluateFan(concealed, player.Melds, value.WinInput{})
		if result == nil || result.total <= best {
			continue
		}
		best = result.total
	}
	return best, FanMultiplier(best)
}
