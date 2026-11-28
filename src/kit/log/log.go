package log

import (
	"context"
	"log"
	"os"
)

var std = log.New(os.Stderr, "", log.LstdFlags|log.Lmicroseconds)

// CtxInfoFmt 输出信息级日志。
func CtxInfoFmt(_ context.Context, format string, args ...any) {
	std.Printf(format, args...)
}

// CtxErrorFmt 输出错误级日志。
func CtxErrorFmt(_ context.Context, format string, args ...any) {
	std.Printf(format, args...)
}

// CtxError 输出带异常的错误日志。
func CtxError(_ context.Context, message string, err error) {
	if err == nil {
		std.Print(message)
		return
	}
	std.Printf("%s, err=%v", message, err)
}
