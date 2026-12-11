package auth

import (
	"sync"
	"time"
)

const (
	loginFailureLimit = 8
	loginLockDuration = 10 * time.Minute
)

type loginState struct {
	failures int
	lockedTo time.Time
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
	state := l.states[key]
	if state.lockedTo.After(l.now()) {
		return false
	}
	return true
}

func (l *LoginLimiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	state := l.states[key]
	if state.lockedTo.After(l.now()) {
		return
	}
	state.failures++
	if state.failures >= loginFailureLimit {
		state.lockedTo = l.now().Add(loginLockDuration)
		state.failures = 0
	}
	l.states[key] = state
}

func (l *LoginLimiter) Success(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.states, key)
}
