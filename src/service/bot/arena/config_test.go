package arena

import (
	"testing"
	"time"
)

func TestDeterministicGameTimeout(t *testing.T) {
	if got := normalizeConfig(GameConfig{Deterministic: true}).DecisionTimeout; got != time.Hour {
		t.Fatalf("deterministic timeout = %v, want %v", got, time.Hour)
	}
	if got := normalizeConfig(GameConfig{}).DecisionTimeout; got != 5*time.Second {
		t.Fatalf("default timeout = %v, want 5s", got)
	}
	if got := normalizeConfig(GameConfig{Deterministic: true, DecisionTimeout: time.Second}).DecisionTimeout; got != time.Second {
		t.Fatalf("explicit timeout = %v, want 1s", got)
	}
}
