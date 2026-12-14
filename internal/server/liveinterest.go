package server

import (
	"net/http"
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

// liveInterest reads what r's page can show. Nil, which lets everything
// through, when the store cannot say: a page with every price beats a page
// with none.
func (s *Server) liveInterest(r *http.Request) *liveInterest {
	interestReads.Add(1)
	syms, err := s.store.LiveSymbols(owner(r), time.Now().Add(-livePositionAge))
	if err != nil {
		return nil
	}
	in := &liveInterest{quotes: map[string]bool{}, bars: map[string]bool{}}
	for _, sym := range syms {
		// Journal trades keep the symbol as typed ("XAUUSD"); the quotes go
		// by the canonical name, as the prop panel prices them.
		if canon, err := s.feed.Canonical(sym); err == nil {
			sym = canon
		}
		in.quotes[sym] = true
	}
	if s.manager != nil {
		for _, c := range s.manager.ViewerCharts(viewerKey(r)) {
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

// signal wakes everyone waiting on it at once: each event stream waits for
// "what a page may show has changed" (a watchlist edit, a demo fill, a chart
// switched) and re-reads its interest. The zero value is ready to use.
type signal struct {
	mu sync.Mutex
	ch chan struct{}
}

// wait returns a channel closed by the next fire. Take it before reading the
// state it guards, so a change made in between is not missed.
func (g *signal) wait() <-chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ch == nil {
		g.ch = make(chan struct{})
	}
	return g.ch
}

func (g *signal) fire() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ch != nil {
		close(g.ch)
		g.ch = nil
	}
}
