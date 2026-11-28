package internal

import (
	"mahjong/src/domain/value"
	"mahjong/src/kit/status_code"
)

// Error 是 DAL 层与上层共享的业务错误类型。
type Error = value.Error

// ParamError 表示调用参数非法。
func ParamError(message string) Error {
	return status_code.ParamInvalid.ToError(message)
}

// NotFoundError 表示记录不存在。
func NotFoundError(message string) Error {
	return status_code.RecordNotFound.ToError(message)
}

// InternalErr 包装不可预期的内部错误。
func InternalErr(err error) Error {
	return status_code.InternalError.WithError(err)
}
