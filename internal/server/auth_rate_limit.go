package server

import (
	"sync"
	"time"
)

const (
	// failureWindow is the time window for tracking failures per (IP, username) key
	failureWindow = 15 * time.Minute
	// maxFailuresPerKey is the maximum number of failures allowed before blocking
	maxFailuresPerKey = 5
	// backoffMultiplier is the exponential backoff multiplier
	backoffMultiplier = 2
	// maxBackoff is the maximum backoff duration (capped at 5 minutes)
	maxBackoff = 5 * time.Minute
	// globalMaxPerIP is the loose global limit per IP address
	globalMaxPerIP = 30
	// globalWindow is the time window for the global IP limit
	globalWindow = 15 * time.Minute
)

type limiterEntry struct {
	failures    int
	windowStart time.Time
	lastFailure time.Time
}

// globalEntry tracks the global per-IP aggregate
type globalEntry struct {
	count       int
	windowStart time.Time
}

// AuthLimiter is a shared in-memory authentication rate limiter
// that tracks failures per (IP, username) with exponential backoff
// and a loose global per-IP aggregate.
type AuthLimiter struct {
	mu             sync.Mutex
	entries        map[string]*limiterEntry // key: "ip|username"
	global         map[string]*globalEntry  // key: "ip"
	clock          func() time.Time
	globalMaxPerIP int // 0 = use package default globalMaxPerIP
	stop           chan struct{}
	stopOnce       sync.Once
}

// NewAuthLimiter creates a new AuthLimiter with the given clock function.
// The clock function enables fake-time testing. Uses default globalMaxPerIP.
func NewAuthLimiter(clock func() time.Time) *AuthLimiter {
	return NewAuthLimiterWithGlobalLimit(clock, 0)
}

// NewAuthLimiterWithGlobalLimit creates a new AuthLimiter with a custom
// global per-IP limit (requests per globalWindow). Use this for endpoints
// that need higher throughput (e.g. sync endpoints during bulk transfers).
func NewAuthLimiterWithGlobalLimit(clock func() time.Time, globalMaxPerIP int) *AuthLimiter {
	if clock == nil {
		clock = time.Now
	}
	l := &AuthLimiter{
		entries:        make(map[string]*limiterEntry),
		global:         make(map[string]*globalEntry),
		clock:          clock,
		globalMaxPerIP: globalMaxPerIP,
		stop:           make(chan struct{}),
	}
	go l.pruneLoop()
	return l
}

// Stop ends the prune loop. Idempotent.
func (l *AuthLimiter) Stop() {
	if l == nil {
		return
	}
	l.stopOnce.Do(func() {
		if l.stop != nil {
			close(l.stop)
		}
	})
}

// key returns the map key for a given IP and username combination.
func key(ip, username string) string {
	return ip + "|" + username
}

// RecordFailure increments the failure count for the given (IP, username) key.
// Returns the Retry-After seconds and whether the key is blocked (exceeded maxFailuresPerKey).
func (l *AuthLimiter) RecordFailure(ip, username string) (retryAfter int, blocked bool) {
	k := key(ip, username)
	now := l.clock()

	l.mu.Lock()
	defer l.mu.Unlock()

	entry, ok := l.entries[k]
	if !ok {
		entry = &limiterEntry{
			failures:    0,
			windowStart: now,
			lastFailure: now,
		}
		l.entries[k] = entry
	}

	// Check if we're in a new window
	if now.Sub(entry.windowStart) > failureWindow {
		entry.failures = 0
		entry.windowStart = now
	}

	entry.failures++
	entry.lastFailure = now

	if entry.failures >= maxFailuresPerKey {
		// Exponential backoff: 2^failures minutes, capped at maxBackoff
		backoff := time.Duration(1<<uint(entry.failures)) * time.Minute
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
		return int(backoff.Seconds()), true
	}

	// Return backoff for current failure count (even if not blocked yet)
	backoff := time.Duration(1<<uint(entry.failures)) * time.Minute
	if backoff > maxBackoff {
		backoff = maxBackoff
	}
	return int(backoff.Seconds()), false
}

// RecordSuccess resets the failure count for the given (IP, username) key.
func (l *AuthLimiter) RecordSuccess(ip, username string) {
	k := key(ip, username)
	now := l.clock()

	l.mu.Lock()
	defer l.mu.Unlock()

	if entry, ok := l.entries[k]; ok {
		entry.failures = 0
		entry.windowStart = now
		entry.lastFailure = now
	}
}

// CheckGlobal checks the loose global per-IP limit.
// Returns the Retry-After seconds and whether the IP is blocked.
func (l *AuthLimiter) CheckGlobal(ip string) (retryAfter int, blocked bool) {
	now := l.clock()

	l.mu.Lock()
	defer l.mu.Unlock()

	entry, ok := l.global[ip]
	if !ok {
		entry = &globalEntry{
			count:       0,
			windowStart: now,
		}
		l.global[ip] = entry
	}

	// Check if we're in a new window
	if now.Sub(entry.windowStart) > globalWindow {
		entry.count = 0
		entry.windowStart = now
	}

	entry.count++

	// Use configurable limit or package default
	maxPerIP := l.globalMaxPerIP
	if maxPerIP <= 0 {
		maxPerIP = globalMaxPerIP
	}
	if entry.count > maxPerIP {
		// Return time until window expires
		retryAfter = int((globalWindow - now.Sub(entry.windowStart)).Seconds())
		if retryAfter < 1 {
			retryAfter = 1
		}
		return retryAfter, true
	}

	return 0, false
}

// pruneLoop runs periodically to clean up expired entries.
func (l *AuthLimiter) pruneLoop() {
	ticker := time.NewTicker(failureWindow)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			l.prune()
		case <-l.stop:
			return
		}
	}
}

// prune removes expired entries from both maps.
func (l *AuthLimiter) prune() {
	now := l.clock()
	cutoff := now.Add(-failureWindow * 2)

	l.mu.Lock()
	defer l.mu.Unlock()

	// Prune per-key entries
	for k, e := range l.entries {
		if e.lastFailure.Before(cutoff) {
			delete(l.entries, k)
		}
	}

	// Prune global entries
	for ip, e := range l.global {
		if e.windowStart.Before(cutoff) {
			delete(l.global, ip)
		}
	}
}