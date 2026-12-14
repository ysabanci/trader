package server

import (
	"sync"
	"sync/atomic"
	"time"

	"trader/internal/live"
)

// liveInterest is what one event stream's page can show live: the quotes of
// the account's watchlist, demo orders and positions and open journal trades,
// and of the session's charts, and the candles of those charts.
//
// The hub carries every symbol anyone streams — every account's watchlist,
// every armed alert, every session's charts — and it used to reach every
// page whole. On a phone that is the data plan and the battery spent on
// prices nobody there is shown, and it grows with each account that joins.
type liveInterest struct {
	quotes map[string]bool
	bars   map[string]bool
}

// wants reports whether ev goes to this stream. Only quotes and candles are
// narrowed; every other event (an alert firing, a demo fill, the calendar)
// was already addressed by owner or meant for everyone.
func (in *liveInterest) wants(ev live.Event) bool {
	if in == nil {
		return true
	}
	switch d := ev.Data.(type) {
	case live.Quote:
		return in.quotes[d.Symbol]
	case live.Bar:
		// By symbol, not timeframe: a page shows one timeframe per chart,
		// but the bars of another are a handful and the chart's own may
		// arrive under a name the page has not announced yet.
		return in.bars[d.Symbol]
	}
	return true
}

// accountSymbols reads the symbols owner's pages price live, made
// canonical. ok is false when the store cannot say.
func (s *Server) accountSymbols(owner string) (syms []string, ok bool) {
	interestReads.Add(1)
	syms, err := s.store.LiveSymbols(owner, time.Now().Add(-livePositionAge))
	if err != nil {
		return nil, false
	}
	for i, sym := range syms {
		// Journal trades keep the symbol as typed ("XAUUSD"); the quotes go
		// by the canonical name, as the prop panel prices them.
		if canon, err := s.feed.Canonical(sym); err == nil {
			syms[i] = canon
		}
	}
	return syms, true
}

// interestOf is what a page can show: its account's symbols and its
// session's charts. Nil, which lets everything through, when the store
// could not say (ok false): a page with every price beats a page with none.
func (s *Server) interestOf(syms []string, ok bool, viewer string) *liveInterest {
	if !ok {
		return nil
	}
	in := &liveInterest{quotes: map[string]bool{}, bars: map[string]bool{}}
	for _, sym := range syms {
		in.quotes[sym] = true
	}
	if s.manager != nil {
		for _, c := range s.manager.ViewerCharts(viewer) {
			in.quotes[c.Symbol] = true
			in.bars[c.Symbol] = true
		}
	}
	return in
}

var interestReads atomic.Int64

// InterestReads is how many times an event stream has read its page's
// symbols from the store since the process started: one query each, so it
// is what a wake-up of the streams costs the database. cmd/livebench
// reports it.
func InterestReads() int64 { return interestReads.Load() }

// added lists the quote symbols next has that prev did not: their latest
// price goes out at once, or a symbol just added to the watchlist on a quiet
// market would show nothing until its next tick.
func (in *liveInterest) added(prev *liveInterest) []string {
	if in == nil || prev == nil {
		return nil
	}
	var out []string
	for sym := range in.quotes {
		if !prev.quotes[sym] {
			out = append(out, sym)
		}
	}
	return out
}

// wakeups wakes the event streams of one key: an account's (owner) when
// what its pages may price changed (a watchlist edit, a demo order or fill,
// a trade), a session's (viewerKey) when its charts did. It used to wake
// every open stream on any change, and each re-read its symbols from the
// store: with a thousand pages open, one person switching charts cost a
// thousand queries through the store's four connections, and everyone's
// requests waited behind them. The zero value is ready to use.
type wakeups struct {
	mu sync.Mutex
	by map[string]*wakeup
}

type wakeup struct {
	streams int           // streams joined under the key
	ch      chan struct{} // closed by the next fire; nil until waited on
}

// join registers one stream under key. wait returns a channel closed by the
// next fire of key: take it before reading the state it guards, so a change
// made in between is not missed. leave ends the registration; the key goes
// with its last stream, so the map only holds keys with a stream open.
func (g *wakeups) join(key string) (wait func() <-chan struct{}, leave func()) {
	g.mu.Lock()
	if g.by == nil {
		g.by = map[string]*wakeup{}
	}
	e := g.by[key]
	if e == nil {
		e = &wakeup{}
		g.by[key] = e
	}
	e.streams++
	g.mu.Unlock()
	wait = func() <-chan struct{} {
		g.mu.Lock()
		defer g.mu.Unlock()
		if e.ch == nil {
			e.ch = make(chan struct{})
		}
		return e.ch
	}
	var once sync.Once
	leave = func() {
		once.Do(func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if e.streams--; e.streams == 0 {
				delete(g.by, key)
			}
		})
	}
	return wait, leave
}

// fire wakes the streams joined under key; a key with none costs nothing.
func (g *wakeups) fire(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if e := g.by[key]; e != nil && e.ch != nil {
		close(e.ch)
		e.ch = nil
	}
}
