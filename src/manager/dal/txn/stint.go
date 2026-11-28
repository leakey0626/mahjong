package txn

import "mahjong/src/domain/entity"

// StintCreateParam 新建一条在座记录。
type StintCreateParam struct {
	Stint *entity.Stint
}

// StintCloseParam 关闭一条在座记录；积分已在每手结算时入账，这里只落 end_time。
type StintCloseParam struct {
	StintId string
	Now     int64
}
