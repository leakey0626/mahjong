package auth

import (
	"testing"
	"time"
)

func TestStoreLifecycle(t *testing.T) {
	now := int64(1000)
	store := NewStoreWithClock(time.Hour, func() int64 { return now })

	token, err := store.Create(42)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if len(token) != 64 {
		t.Fatalf("token length = %d, want 64", len(token))
	}
	userId, ok := store.Validate(token)
	if !ok || userId != 42 {
		t.Fatalf("validate = (%d, %v), want (42, true)", userId, ok)
	}

	now += int64(time.Hour / time.Second)
	if _, ok := store.Validate(token); ok {
		t.Fatal("token should be expired at ttl boundary")
	}

	store.Delete(token)
	store.Delete("")
	if _, ok := store.Validate(""); ok {
		t.Fatal("empty token must not validate")
	}
}

func TestStoreNonPositiveTTLUsesDefault(t *testing.T) {
	now := int64(0)
	store := NewStoreWithClock(0, func() int64 { return now })
	token, err := store.Create(7)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	now = int64((24 * time.Hour / time.Second) - 1)
	if _, ok := store.Validate(token); !ok {
		t.Fatal("token should still be valid before default ttl")
	}
	now++
	if _, ok := store.Validate(token); ok {
		t.Fatal("token should expire after default ttl")
	}
}

func TestStoreSweepExpiredSessions(t *testing.T) {
	now := int64(0)
	store := NewStoreWithClock(time.Minute, func() int64 { return now })
	tokens := make([]string, 0, sweepThreshold+1)
	for i := 0; i <= sweepThreshold; i++ {
		token, err := store.Create(int64(i + 1))
		if err != nil {
			t.Fatalf("create session %d: %v", i, err)
		}
		tokens = append(tokens, token)
	}

	now += 61
	fresh, err := store.Create(9999)
	if err != nil {
		t.Fatalf("create fresh session: %v", err)
	}
	for _, token := range []string{tokens[0], tokens[len(tokens)/2], tokens[len(tokens)-1]} {
		if _, ok := store.Validate(token); ok {
			t.Fatal("expired token survived sweep")
		}
	}
	if userId, ok := store.Validate(fresh); !ok || userId != 9999 {
		t.Fatalf("fresh session = (%d, %v), want (9999, true)", userId, ok)
	}
}
