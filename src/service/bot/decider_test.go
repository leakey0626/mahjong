package bot_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"mahjong/src/service/bot"
)

func TestStubAlwaysReturnsNotImplemented(t *testing.T) {
	decision, err := bot.NewStub().Decide(context.Background(), bot.Observation{Seat: 1})
	if !errors.Is(err, bot.ErrNotImplemented) {
		t.Fatalf("stub error = %v, want ErrNotImplemented", err)
	}
	if !reflect.DeepEqual(decision, bot.Decision{}) {
		t.Fatalf("stub decision = %+v, want zero", decision)
	}
}
