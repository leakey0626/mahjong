package txn

// TableCloseParam 在一个事务内关闭整桌所有在座记录；只置 end_time。
type TableCloseParam struct {
	StintIds []string
	Now      int64
}
