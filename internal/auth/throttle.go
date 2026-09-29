package auth

import (
	"sync"
	"time"
)

// Throttle slows repeated failures on a key down without ever locking it.
//
// A hard lockout ("five wrong tries and the account is closed") hands anyone
// who knows the address a way to keep its owner out. Here each failure past a
// free allowance doubles the wait before the next attempt is even looked at,
// up to a ceiling; the owner, arriving later, waits at most that ceiling, and
// a success clears the key.
//
// Keys are namespaced by the caller — one for the account, one for the client
// address — so a single source cannot spread its guesses across accounts, and
// many sources cannot pile onto one account faster than the account allows.
type Throttle struct {
	free    int           // failures allowed before any delay
	base    time.Duration // first delay
	ceiling time.Duration
	forget  time.Duration // idle time after which a key is dropped

	mu      sync.Mutex
	entries map[string]*throttleEntry
	sweep   time.Time
}

type throttleEntry struct {
	failures int
	until    time.Time // no attempt is considered before this
	last     time.Time
}

// NewThrottle returns a throttle: free failures, then base, 2·base, 4·base…
// capped at ceiling. A key untouched for forget is dropped entirely.
func NewThrottle(free int, base, ceiling, forget time.Duration) *Throttle {
	return &Throttle{free: free, base: base, ceiling: ceiling, forget: forget, entries: map[string]*throttleEntry{}}
}

// Wait reports how long key must still wait before an attempt is allowed.
// Zero means go ahead.
func (t *Throttle) Wait(key string, now time.Time) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.gc(now)
	e := t.entries[key]
	if e == nil || !now.Before(e.until) {
		return 0
	}
	return e.until.Sub(now)
}

// maxEntries bounds the map. Attempts against random addresses each create a
// key; under a sustained flood the map would otherwise grow for a full forget
// period, and the service runs under a 512 MB memory limit.
const maxEntries = 50_000

// Fail records a failed attempt on key.
func (t *Throttle) Fail(key string, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	e := t.entries[key]
	if e == nil {
		if len(t.entries) >= maxEntries {
			// Make room by dropping keys that are not holding anyone back
			// right now. If the map is still full, the new key goes
			// untracked: keys already being slowed down — the account under
			// attack among them — keep their state.
			for k, old := range t.entries {
				if !now.Before(old.until) {
					delete(t.entries, k)
				}
			}
			if len(t.entries) >= maxEntries {
				return
			}
		}
		e = &throttleEntry{}
		t.entries[key] = e
	}
	e.failures++
	e.last = now
	if over := e.failures - t.free; over > 0 {
		d := t.base
		for i := 1; i < over && d < t.ceiling; i++ {
			d *= 2
		}
		if d > t.ceiling {
			d = t.ceiling
		}
		e.until = now.Add(d)
	}
}

// Reset clears key after a success.
func (t *Throttle) Reset(key string) {
	t.mu.Lock()
	delete(t.entries, key)
	t.mu.Unlock()
}

// Failures reports the failure count recorded on key.
func (t *Throttle) Failures(key string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	if e := t.entries[key]; e != nil {
		return e.failures
	}
	return 0
}

// gc drops keys idle for longer than forget, at most once a minute, so a
// stream of attempts from random addresses cannot grow the map without bound.
func (t *Throttle) gc(now time.Time) {
	if now.Before(t.sweep) {
		return
	}
	t.sweep = now.Add(time.Minute)
	for k, e := range t.entries {
		if now.Sub(e.last) > t.forget && !now.Before(e.until) {
			delete(t.entries, k)
		}
	}
}
