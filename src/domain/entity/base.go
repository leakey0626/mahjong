package entity

// Base 是所有持久化实体共享的版本与时间字段。
type Base struct {
	Version    int64
	CreateTime int64
	ModifyTime int64
}
