// Package ratelimit 提供进程内固定窗口的失败尝试限流。
package ratelimit

import (
	"sync"
	"time"
)

const sweepThreshold = 4096

type entry struct {
	count int
	since time.Time
}

// Limiter 限制单个 key 在窗口内的失败次数；limit 非正值表示关闭限流。
type Limiter struct {
	mu      sync.Mutex
	window  time.Duration
	limit   int
	now     func() time.Time
	entries map[string]*entry
}

// New 返回窗口内最多允许 limit 次失败尝试的限流器。
func New(window time.Duration, limit int) *Limiter {
	return NewWithClock(window, limit, time.Now)
}

// NewWithClock 使用自定义时钟构造限流器，便于测试。
func NewWithClock(window time.Duration, limit int, now func() time.Time) *Limiter {
	return &Limiter{window: window, limit: limit, now: now, entries: make(map[string]*entry)}
}

// Allowed 报告 key 是否仍在允许范围内；不改变计数。
func (l *Limiter) Allowed(key string) bool {
	if l == nil || l.limit <= 0 {
		return true
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	current, ok := l.entries[key]
	if !ok {
		return true
	}
	if l.now().Sub(current.since) >= l.window {
		delete(l.entries, key)
		return true
	}
	return current.count < l.limit
}

// Take 记录一次尝试并报告是否仍在窗口内允许的次数内。
func (l *Limiter) Take(key string) bool {
	if l == nil || l.limit <= 0 {
		return true
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	current, ok := l.entries[key]
	if !ok || now.Sub(current.since) >= l.window {
		l.entries[key] = &entry{count: 1, since: now}
		l.sweep(now)
		return true
	}
	if current.count >= l.limit {
		return false
	}
	current.count++
	return true
}

// Fail 记录一次失败；窗口过期后重新计数。
func (l *Limiter) Fail(key string) {
	if l == nil || l.limit <= 0 {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	current, ok := l.entries[key]
	if !ok || now.Sub(current.since) >= l.window {
		l.entries[key] = &entry{count: 1, since: now}
	} else {
		current.count++
	}
	l.sweep(now)
}

// Reset 清除 key 的失败计数。
func (l *Limiter) Reset(key string) {
	if l == nil || l.limit <= 0 {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}

func (l *Limiter) sweep(now time.Time) {
	if len(l.entries) <= sweepThreshold {
		return
	}
	for key, current := range l.entries {
		if now.Sub(current.since) >= l.window {
			delete(l.entries, key)
		}
	}
}
