package bot

import (
	"context"
	"testing"
	"time"
)

func TestConfigFingerprintStableAndSensitive(t *testing.T) {
	config := DefaultConfig()
	first := config.Fingerprint()
	second := config.Fingerprint()
	if first != second {
		t.Fatalf("fingerprint is not stable: %s vs %s", first, second)
	}
	if len(first) != 64 {
		t.Fatalf("fingerprint length = %d, want 64", len(first))
	}
	changed := config
	changed.DefenseWeight += 0.1
	if changed.Fingerprint() == first {
		t.Fatalf("fingerprint ignores defense weight change")
	}
	changed = config
	changed.Budget.Deterministic = true
	if changed.Fingerprint() == first {
		t.Fatalf("fingerprint ignores deterministic change")
	}
}

func TestExpiredHonorsDeterministicBudget(t *testing.T) {
	config := DefaultConfig()
	session := &decisionSession{
		engine:   &Engine{config: config},
		ctx:      context.Background(),
		deadline: time.Now().Add(-time.Second),
	}
	if !session.expired() {
		t.Fatalf("wall-clock session should expire after deadline")
	}
	config.Budget.Deterministic = true
	session.engine = &Engine{config: config}
	if session.expired() {
		t.Fatalf("deterministic session must ignore wall clock")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	session.ctx = ctx
	if !session.expired() {
		t.Fatalf("deterministic session must still honor context cancellation")
	}
}
