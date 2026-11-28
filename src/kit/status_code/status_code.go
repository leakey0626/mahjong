package status_code

import "fmt"

// Code 是跨层传递的业务错误码，0 表示成功。
type Code int64

const (
	Success Code = 0

	ParamInvalid     Code = 10001
	PermissionDenied Code = 10002
	RequestCanceled  Code = 10003
	RecordNotFound   Code = 10004
	Unauthorized     Code = 10005
	AlreadyExists    Code = 10006
	TooManyRequests  Code = 10007

	SeatNotFound     Code = 20004
	SeatOccupied     Code = 20005
	PlayerNotFound   Code = 20006
	HandNotFound     Code = 20007
	HandMismatch     Code = 20008
	NotActingPlayer  Code = 20009
	ActionNotAllowed Code = 20010
	StaleSequence    Code = 20011
	EntryNotAllowed  Code = 20012
	StaleView        Code = 20013
	StaleBotVersion  Code = 20014
	TableNotFound    Code = 20015
	StaleClaimWindow Code = 20016

	InternalError Code = 99999
)

var messages = map[Code]string{
	Success: "success",

	ParamInvalid:     "param invalid",
	PermissionDenied: "permission denied",
	RequestCanceled:  "request canceled",
	RecordNotFound:   "record not found",
	Unauthorized:     "unauthorized",
	AlreadyExists:    "already exists",
	TooManyRequests:  "too many requests",

	SeatNotFound:     "seat not found",
	SeatOccupied:     "seat occupied",
	PlayerNotFound:   "player not found",
	HandNotFound:     "hand not found",
	HandMismatch:     "hand id mismatch",
	NotActingPlayer:  "not the acting player",
	ActionNotAllowed: "action not allowed",
	StaleSequence:    "stale sequence",
	EntryNotAllowed:  "entry not allowed",
	StaleView:        "stale view",
	StaleBotVersion:  "stale bot version",
	TableNotFound:    "table not found",
	StaleClaimWindow: "stale claim window",

	InternalError: "internal error",
}

// Message 返回错误码的默认描述。
func (c Code) Message() string {
	if message, ok := messages[c]; ok {
		return message
	}
	return "unknown error"
}

// ToError 使用自定义描述构造业务错误。
func (c Code) ToError(message string) Error {
	return &codeError{code: c, message: message}
}

// WithError 构造保留原始异常链的业务错误。
func (c Code) WithError(err error) Error {
	return &codeError{code: c, message: c.Message(), cause: err}
}

// Error 是进程内统一的业务错误。
type Error interface {
	error
	Code() Code
	Message() string
}

type codeError struct {
	code    Code
	message string
	cause   error
}

func (e *codeError) Error() string {
	if e.cause == nil {
		return e.message
	}
	return fmt.Sprintf("%s: %v", e.message, e.cause)
}

func (e *codeError) Unwrap() error {
	return e.cause
}

func (e *codeError) Code() Code {
	return e.code
}

func (e *codeError) Message() string {
	return e.message
}
