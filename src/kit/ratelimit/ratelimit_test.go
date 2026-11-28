package ratelimit

import (
	"testing"
	"time"
)

func TestLimiterTakeWithinWindow(t *testing.T) {
	now := time.Unix(100, 0)
	limiter := NewWithClock(time.Minute, 2, func() time.Time { return now })

	if !limiter.Allowed("ip") {
		t.Fatal("fresh key should be allowed")
	}
	if !limiter.Take("ip") {
		t.Fatal("first take should be allowed")
	}
	if !limiter.Take("ip") {
		t.Fatal("second take should be allowed")
	}
	if limiter.Take("ip") {
		t.Fatal("third take should be rejected")
	}
	if limiter.Allowed("ip") {
		t.Fatal("key over limit should not be allowed")
	}
	if !limiter.Allowed("other") {
		t.Fatal("other key should be allowed")
	}

	now = now.Add(time.Minute)
	if !limiter.Allowed("ip") {
		t.Fatal("expired entry should be allowed")
	}
	if !limiter.Take("ip") {
		t.Fatal("take after window should be allowed")
	}
}

func TestLimiterFailAndReset(t *testing.T) {
	now := time.Unix(100, 0)
	limiter := NewWithClock(time.Minute, 2, func() time.Time { return now })

	limiter.Fail("key")
	if !limiter.Allowed("key") {
		t.Fatal("first failure should stay under the limit")
	}
	limiter.Fail("key")
	if limiter.Allowed("key") {
		t.Fatal("failed key should hit the limit")
	}
	limiter.Reset("key")
	if !limiter.Allowed("key") {
		t.Fatal("reset key should be allowed")
	}

	limiter.Fail("key")
	limiter.Fail("key")
	now = now.Add(time.Minute)
	limiter.Fail("key")
	if !limiter.Allowed("key") {
		t.Fatal("window reset should restart the failure count")
	}
	limiter.Fail("key")
	if limiter.Allowed("key") {
		t.Fatal("fresh window should still enforce the limit")
	}
}

func TestLimiterDisabled(t *testing.T) {
	var nilLimiter *Limiter
	if !nilLimiter.Allowed("key") || !nilLimiter.Take("key") {
		t.Fatal("nil limiter should allow everything")
	}
	nilLimiter.Fail("key")
	nilLimiter.Reset("key")

	disabled := NewWithClock(time.Minute, 0, func() time.Time { return time.Unix(100, 0) })
	if !disabled.Allowed("key") || !disabled.Take("key") {
		t.Fatal("zero limit should allow everything")
	}
	disabled.Fail("key")
	disabled.Reset("key")
	if !disabled.Take("key") {
		t.Fatal("zero limit should keep allowing")
	}
}
