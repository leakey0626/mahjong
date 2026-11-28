package internal_test

import (
	"errors"
	"testing"

	"github.com/go-sql-driver/mysql"
	"mahjong/src/kit/status_code"
	dalinternal "mahjong/src/manager/dal/internal"
)

func TestIsDuplicateKey(t *testing.T) {
	duplicate := &mysql.MySQLError{Number: 1062, Message: "Duplicate entry"}
	if !dalinternal.IsDuplicateKey(duplicate) {
		t.Fatal("mysql 1062 should be a duplicate key")
	}
	if dalinternal.IsDuplicateKey(&mysql.MySQLError{Number: 1213}) {
		t.Fatal("other mysql errors should not be duplicate keys")
	}
	if dalinternal.IsDuplicateKey(errors.New("plain error")) || dalinternal.IsDuplicateKey(nil) {
		t.Fatal("non-mysql errors should not be duplicate keys")
	}
}

func TestDuplicateKeyMessage(t *testing.T) {
	duplicate := &mysql.MySQLError{Number: 1062, Message: "Duplicate entry 'x'"}
	if got := dalinternal.DuplicateKeyMessage(duplicate); got != "Duplicate entry 'x'" {
		t.Fatalf("duplicate message = %s", got)
	}
	if got := dalinternal.DuplicateKeyMessage(errors.New("plain")); got != "plain" {
		t.Fatalf("plain message = %s", got)
	}
	if got := dalinternal.DuplicateKeyMessage(nil); got != "" {
		t.Fatalf("nil message = %s", got)
	}
}

func TestSQLErrorCodes(t *testing.T) {
	if got := dalinternal.ParamError("bad").Code(); got != status_code.ParamInvalid {
		t.Fatalf("param code = %d", got)
	}
	if got := dalinternal.NotFoundError("missing").Code(); got != status_code.RecordNotFound {
		t.Fatalf("not found code = %d", got)
	}
	cause := errors.New("boom")
	wrapped := dalinternal.SQLInternal("select users", cause)
	if wrapped.Code() != status_code.InternalError {
		t.Fatalf("internal code = %d", wrapped.Code())
	}
	if !errors.Is(wrapped, cause) {
		t.Fatal("sql internal error should wrap cause")
	}
	if got := dalinternal.InternalErr(cause).Code(); got != status_code.InternalError {
		t.Fatalf("internal err code = %d", got)
	}
}
