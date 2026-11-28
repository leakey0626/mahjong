package table

import (
	"context"

	"mahjong/src/domain/value"
)

// Service 是多桌牌桌服务对上层暴露的边界。
type Service interface {
	Create(ctx context.Context, userId int64, options value.CreateTableOptions) (*value.TableView, value.Error)
	Submit(ctx context.Context, command value.Command) (value.CommandResult, value.Error)
	View(ctx context.Context, param value.ViewQueryParam) (*value.TableView, value.Error)
	List(ctx context.Context, userId int64) ([]value.TableSummary, value.Error)
	Stop(ctx context.Context)
}

var _ Service = (*Manager)(nil)
