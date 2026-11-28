package server

import (
	"context"
	"time"

	"mahjong/src/kit/log"
	dal "mahjong/src/manager/dal"
	"mahjong/src/manager/dal/txn"
)

func reconcileOpenStints(ctx context.Context, backend dal.Backend) {
	if backend == nil {
		return
	}
	open, err := backend.Stints().MGetOpen(ctx)
	if err != nil {
		log.CtxErrorFmt(ctx, "reconcile open stints: %v", err)
		return
	}
	if len(open) == 0 {
		return
	}

	ids := make([]string, 0, len(open))
	for _, current := range open {
		ids = append(ids, current.Id)
	}
	if err := backend.Txn().CloseTable(ctx, txn.TableCloseParam{StintIds: ids, Now: time.Now().Unix()}); err != nil {
		log.CtxErrorFmt(ctx, "reconcile open stints: close %d stints: %v", len(open), err)
		return
	}
	for _, current := range open {
		log.CtxInfoFmt(ctx, "reconciled open stint id=%s table=%s user=%d seat=%d entry=%d exit=%d",
			current.Id, current.TableId, current.UserId, current.SeatIndex, current.Entry, current.ExitCoins)
	}
}
