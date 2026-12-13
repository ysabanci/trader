package bot

import (
	"sync"
	"time"
)

// The bot is open to anyone who finds it, and a chart is real work: a fetch
// from the exchange and a picture. Each chat has a bucket of tokens that
// refills slowly; a message that finds it empty is answered once, then
// ignored until it refills, so a flood costs one reply, not one per line.

type verdict int

const (
	allowed verdict = iota
	warned          // the first refusal of a spell: say so
	refused         // the rest of it: say nothing
)

type bucket struct {
	tokens float64
	at     time.Time
	warned bool
}

type limiter struct {
	mu    sync.Mutex
	burst float64
	every time.Duration // one token back after this long
	chats map[string]*bucket
}

func newLimiter(burst int, every time.Duration) *limiter {
	return &limiter{burst: float64(burst), every: every, chats: map[string]*bucket{}}
}

func (l *limiter) take(chat string, cost int, now time.Time) verdict {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.chats[chat]
	if !ok {
		// A bucket that has refilled is no different from none: dropping the
		// full ones keeps the map the size of the chats talking right now.
		if len(l.chats) > 1000 {
			for k, v := range l.chats {
				if now.Sub(v.at) > time.Duration(l.burst)*l.every {
					delete(l.chats, k)
				}
			}
		}
		b = &bucket{tokens: l.burst, at: now}
		l.chats[chat] = b
	}
	b.tokens = min(l.burst, b.tokens+float64(now.Sub(b.at))/float64(l.every))
	b.at = now
	if b.tokens >= float64(cost) {
		b.tokens -= float64(cost)
		b.warned = false
		return allowed
	}
	if b.warned {
		return refused
	}
	b.warned = true
	return warned
}
