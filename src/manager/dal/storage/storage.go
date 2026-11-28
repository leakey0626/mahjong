package storage

import (
	"context"
	"errors"

	dal "mahjong/src/manager/dal"
	"mahjong/src/manager/dal/botprofile"
	"mahjong/src/manager/dal/mysqlstore"
)

// Bundle 是服务进程使用的持久化资源集合。
type Bundle struct {
	Core     dal.Backend
	Profiles *botprofile.Store
}

// Open 连接 MySQL 并加载机器人档案。
func Open(ctx context.Context, dsn string) (*Bundle, error) {
	core, err := mysqlstore.Open(ctx, dsn)
	if err != nil {
		return nil, err
	}
	return &Bundle{Core: core, Profiles: botprofile.New()}, nil
}

// Health 检查底层存储是否可用。
func (b *Bundle) Health(ctx context.Context) error {
	if b == nil || b.Core == nil {
		return errors.New("storage is not open")
	}
	return b.Core.Health(ctx)
}

// Close 释放存储资源。
func (b *Bundle) Close() error {
	if b == nil || b.Core == nil {
		return nil
	}
	return b.Core.Close()
}
