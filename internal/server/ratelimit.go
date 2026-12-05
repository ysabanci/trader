package server

import (
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Per-account request limits.
//
// Every account draws on what the server shares: the providers answer its one
// address (Yahoo, Binance and Hyperliquid throttle by it), its Telegram bot
// and its news fetches. One account asking too fast — a script, a page stuck
// in a loop — would have the address throttled for everyone. So each account
// has buckets of requests that refill at a steady pace, and a request that
// finds one empty is answered 429 with the seconds to wait.
//
// The sizes sit far above real use. The owner's busiest moments in the access
// log (2026-11-27 to 12-05) were 25 requests in a second and 65 in a minute,
// 25 a minute of market data, 18 writes a minute; the buckets allow 300 at
// once and 5 a second, 120 and 2 a second, 60 and 1 a second. The admin is
// not limited: it is the server's owner, and the browser suites sign in as one.

// limitClass is a bucket. Every request draws from limitAPI and, by what it
// does, from at most one more.
type limitClass int

const (
	limitAPI    limitClass = iota // every API request
	limitMarket                   // may download from a provider
	limitWrite                    // changes what is stored
	limitSlow                     // starts work for the whole server
	limitClasses
)

var limitNames = [limitClasses]string{"api", "piyasa", "yazma", "yavaş"}

// rate is a bucket's size: burst requests at once, one more every every.
type rate struct {
	burst int
	every time.Duration
}

var limitRates = [limitClasses]rate{
	limitAPI:    {burst: 300, every: 200 * time.Millisecond},
	limitMarket: {burst: 120, every: 500 * time.Millisecond},
	limitWrite:  {burst: 60, every: time.Second},
	// A news refresh fetches every account's feeds; a test alert is a
	// Telegram message from the shared bot.
	limitSlow: {burst: 3, every: 30 * time.Second},
}

// marketPaths are the GET endpoints that can reach a provider: a symbol or
// range not yet in the cache is downloaded in front of the reply.
var marketPaths = map[string]bool{
	"/api/candles": true, "/api/quote": true, "/api/resolve": true, "/api/symbols": true,
	"/api/keylevels": true, "/api/ict": true, "/api/instrument": true, "/api/portfolio": true,
}

// marketPosts are the writes that are market reads in substance.
var marketPosts = map[string]bool{"/api/backtest": true, "/api/journal/resolve": true}

var slowPaths = map[string]bool{"/api/news/refresh": true, "/api/alerts/test": true}

// limitClassOf is the bucket r draws from besides limitAPI; ok is false when
// it draws from none, and limited is false when r is not limited at all.
func limitClassOf(r *http.Request) (c limitClass, ok, limited bool) {
	p := r.URL.Path
	if !strings.HasPrefix(p, "/api/") {
		return 0, false, false
	}
	// The event stream is one long request; sign-in, sign-out and the
	// password have throttles of their own, and sign-out must always work.
	if p == "/api/live" || p == "/api/health" || strings.HasPrefix(p, "/api/auth/") {
		return 0, false, false
	}
	switch {
	case slowPaths[p]:
		return limitSlow, true, true
	case r.Method == http.MethodGet || r.Method == http.MethodHead:
		return limitMarket, marketPaths[p], true
	case marketPosts[p]:
		return limitMarket, true, true
	}
	return limitWrite, true, true
}

// bucket holds tokens, refilled from at to now when next looked at.
type bucket struct {
	tokens float64
	at     time.Time
}

func (b *bucket) refill(r rate, now time.Time) {
	b.tokens = min(float64(r.burst), b.tokens+float64(now.Sub(b.at))/float64(r.every))
	b.at = now
}

// wait is how long until b holds a whole token.
func (b *bucket) wait(r rate) time.Duration {
	if b.tokens >= 1 {
		return 0
	}
	return time.Duration((1 - b.tokens) * float64(r.every))
}

type accountLimits struct {
	buckets [limitClasses]bucket
	seen    time.Time
	logged  [limitClasses]time.Time // when a refusal was last logged
}

// limiter is every account's buckets.
type limiter struct {
	mu       sync.Mutex
	now      func() time.Time
	accounts map[int64]*accountLimits
	swept    time.Time
}

func newLimiter() *limiter {
	return &limiter{now: time.Now, accounts: map[int64]*accountLimits{}}
}

// limitIdle is how long an account's buckets are kept unused. Every bucket is
// full again well within it, so dropping one forgets nothing.
const limitIdle = 10 * time.Minute

// limitLogEvery spaces the log lines of one account's refusals.
const limitLogEvery = 10 * time.Minute

// take draws one token from each of classes for account, or none: a refused
// request costs nothing, so a client that waits as told gets through. It
// returns how long to wait when it refused, the bucket that refused, and
// whether to log the refusal.
func (l *limiter) take(account int64, classes ...limitClass) (time.Duration, limitClass, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.swept) > limitIdle {
		for id, a := range l.accounts {
			if now.Sub(a.seen) > limitIdle {
				delete(l.accounts, id)
			}
		}
		l.swept = now
	}
	a := l.accounts[account]
	if a == nil {
		a = &accountLimits{}
		for c := range a.buckets {
			a.buckets[c] = bucket{tokens: float64(limitRates[c].burst), at: now}
		}
		l.accounts[account] = a
	}
	a.seen = now
	var wait time.Duration
	var by limitClass
	for _, c := range classes {
		a.buckets[c].refill(limitRates[c], now)
		if w := a.buckets[c].wait(limitRates[c]); w > wait {
			wait, by = w, c
		}
	}
	if wait > 0 {
		logIt := now.Sub(a.logged[by]) > limitLogEvery
		if logIt {
			a.logged[by] = now
		}
		return wait, by, logIt
	}
	for _, c := range classes {
		a.buckets[c].tokens--
	}
	return 0, 0, false
}

// limit applies the per-account limits to signed-in requests that are not
// the admin's. It runs inside withOwner, which has resolved the account.
func (s *Server) limit(next http.Handler) http.Handler {
	if s.reqLimits == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := authedOf(r)
		c, extra, limited := limitClassOf(r)
		if a == nil || a.user.IsAdmin() || !limited {
			next.ServeHTTP(w, r)
			return
		}
		classes := []limitClass{limitAPI}
		if extra {
			classes = append(classes, c)
		}
		wait, by, logIt := s.reqLimits.take(a.user.ID, classes...)
		if wait == 0 {
			next.ServeHTTP(w, r)
			return
		}
		secs := int((wait + time.Second - 1) / time.Second)
		if logIt {
			log.Printf("limit: hesap %d %s sınırında (%s %s), %d sn beklemesi istendi",
				a.user.ID, limitNames[by], r.Method, r.URL.Path, secs)
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeErr(w, http.StatusTooManyRequests, fmt.Errorf("Çok fazla istek; %d saniye sonra tekrar deneyin", secs))
	})
}
