// Package auth 提供进程内的登录会话存储。
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

const (
	defaultTTL     = 7 * 24 * time.Hour
	sweepThreshold = 4096
)

type session struct {
	userId    int64
	expiresAt int64
}

// Store 是进程内的会话表；token 随机生成并在 TTL 后失效。
type Store struct {
	mu       sync.Mutex
	ttl      int64
	now      func() int64
	sessions map[string]session
}

// NewStore 使用系统时钟构造指定 TTL 的会话表；非正 TTL 使用 7 天。
func NewStore(ttl time.Duration) *Store {
	return NewStoreWithClock(ttl, func() int64 { return time.Now().Unix() })
}

// NewStoreWithClock 使用自定义时钟构造会话表，便于测试。
func NewStoreWithClock(ttl time.Duration, now func() int64) *Store {
	seconds := int64(ttl / time.Second)
	if seconds <= 0 {
		seconds = int64(defaultTTL / time.Second)
	}
	if now == nil {
		now = func() int64 { return time.Now().Unix() }
	}
	return &Store{
		ttl:      seconds,
		now:      now,
		sessions: make(map[string]session),
	}
}

// Create 为玩家生成一个新的会话 token。
func (s *Store) Create(userId int64) (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf[:])
	now := s.now()
	s.mu.Lock()
	s.sessions[token] = session{userId: userId, expiresAt: now + s.ttl}
	s.sweepLocked(now)
	s.mu.Unlock()
	return token, nil
}

// Validate 返回 token 对应的玩家；token 不存在或已过期时返回 false。
func (s *Store) Validate(token string) (int64, bool) {
	if s == nil || token == "" {
		return 0, false
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.sessions[token]
	if !ok {
		return 0, false
	}
	if current.expiresAt <= now {
		delete(s.sessions, token)
		return 0, false
	}
	return current.userId, true
}

// Delete 使 token 立即失效。
func (s *Store) Delete(token string) {
	if s == nil || token == "" {
		return
	}
	s.mu.Lock()
	delete(s.sessions, token)
	s.mu.Unlock()
}

func (s *Store) sweepLocked(now int64) {
	if len(s.sessions) <= sweepThreshold {
		return
	}
	for token, current := range s.sessions {
		if current.expiresAt <= now {
			delete(s.sessions, token)
		}
	}
}
