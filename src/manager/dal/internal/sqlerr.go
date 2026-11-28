package internal

import (
	"errors"
	"fmt"

	"github.com/go-sql-driver/mysql"
)

const duplicateEntryNumber = 1062

// SQLInternal 把 SQL 错误包装为带操作名的内部错误。
func SQLInternal(operation string, err error) Error {
	return InternalErr(fmt.Errorf("%s: %w", operation, err))
}

// IsDuplicateKey 报告错误是否为 MySQL 唯一键冲突。
func IsDuplicateKey(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == duplicateEntryNumber
}

// DuplicateKeyMessage 返回唯一键冲突的原始信息。
func DuplicateKeyMessage(err error) string {
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) {
		return mysqlErr.Message
	}
	if err == nil {
		return ""
	}
	return err.Error()
}
