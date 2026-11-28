package server

import (
	"context"
	"time"

	"mahjong/src/domain/entity"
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

	param := txn.TableEndParam{
		Stints: make([]*entity.Stint, 0, len(open)),
		Now:    time.Now().Unix(),
	}
	for _, current := range open {
		param.Stints = append(param.Stints, &entity.Stint{Id: current.Id, ExitCoins: current.Entry})
	}
	if err := backend.Txn().EndTable(ctx, param); err != nil {
		log.CtxErrorFmt(ctx, "reconcile open stints: close %d stints: %v", len(open), err)
		return
	}
	for _, current := range open {
		log.CtxInfoFmt(ctx, "reconciled open stint id=%s table=%s user=%d seat=%d entry=%d",
			current.Id, current.TableId, current.UserId, current.SeatIndex, current.Entry)
	}
}
