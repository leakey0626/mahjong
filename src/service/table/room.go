package table

import (
	"context"
	"sync/atomic"
)

type room struct {
	actor  *Actor
	cancel context.CancelFunc
	meta   atomic.Pointer[Meta]
}
