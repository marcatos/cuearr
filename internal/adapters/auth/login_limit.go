package auth

import (
	"sync"
	"time"
)

const (
	loginFailureLimit = 8
	loginLockDuration = 10 * time.Minute
	loginStateTTL     = 10 * time.Minute
)

var loginStateCap = 1024

type loginState struct {
	failures int
	lockedTo time.Time
	lastSeen time.Time
}

// LoginLimiter locks a client key after repeated failed passwords.
type LoginLimiter struct {
	mu     sync.Mutex
	states map[string]loginState
	now    func() time.Time
}

func NewLoginLimiter() *LoginLimiter {
	return &LoginLimiter{states: map[string]loginState{}, now: time.Now}
}

func (l *LoginLimiter) Allowed(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep()
	state := l.states[key]
	if state.lockedTo.After(l.now()) {
		return false
	}
	return true
}

func (l *LoginLimiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep()
	now := l.now()
	state := l.states[key]
	if state.lockedTo.After(now) {
		return
	}
	state.failures++
	state.lastSeen = now
	if state.failures >= loginFailureLimit {
		state.lockedTo = now.Add(loginLockDuration)
		state.failures = 0
	}
	l.states[key] = state
	l.evictOldest()
}

func (l *LoginLimiter) Success(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.states, key)
	l.sweep()
}

func (l *LoginLimiter) sweep() {
	now := l.now()
	for key, state := range l.states {
		if state.lockedTo.After(now) {
			continue
		}
		seen := state.lastSeen
		if seen.IsZero() {
			seen = state.lockedTo
		}
		if seen.IsZero() || !now.Before(seen.Add(loginStateTTL)) {
			delete(l.states, key)
		}
	}
}

func (l *LoginLimiter) evictOldest() {
	for len(l.states) > loginStateCap {
		var oldestKey string
		var oldest time.Time
		first := true
		for key, state := range l.states {
			if first || state.lastSeen.Before(oldest) {
				oldestKey = key
				oldest = state.lastSeen
				first = false
			}
		}
		delete(l.states, oldestKey)
	}
}
