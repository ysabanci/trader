package ictalert

import (
	"context"
	"log"
	"slices"
	"sort"
	"sync"
	"time"

	"trader/internal/journal"
	"trader/internal/market"
)

// Sub is what one account asked to hear about.
type Sub struct {
	Owner   string
	Symbols []string
	Frames  []market.Interval
	Kinds   []string // empty: every kind
	Zones   []string // killzones (journal.Sessions names); empty: any time
}

// Frames are the timeframes an account can watch: fine enough for an
// intraday method, coarse enough that a watched list is not a flood.
var Frames = []market.Interval{market.Min15, market.Hour1, market.Hour4}

// MaxSymbols bounds how many symbols one account watches.
const MaxSymbols = 10

// wants reports whether e, read on symbol, is something s asked for. The
// killzone is the one the confirming bar ended in.
func (s Sub) wants(symbol string, e Event, zone string) bool {
	if !slices.Contains(s.Symbols, symbol) {
		return false
	}
	if !slices.ContainsFunc(s.Frames, func(iv market.Interval) bool { return string(iv) == e.Frame }) {
		return false
	}
	if len(s.Kinds) > 0 && !slices.Contains(s.Kinds, e.Kind) {
		return false
	}
	return len(s.Zones) == 0 || slices.Contains(s.Zones, zone)
}

// Multi reads, once per close, every symbol and frame some account asked
// for, and tells each event to every account whose choice it fits. A symbol
// two accounts watch is read once.
type Multi struct {
	candles Candles
	subs    func() []Sub
	tell    func(owner, text string)
	now     func() time.Time

	mu       sync.Mutex
	current  []Sub
	watchers map[string]*Watcher // symbol|frame
}

// NewMulti returns a reader for the accounts subs lists, asked again on every
// round so a changed choice takes effect within seconds. tell delivers one
// account's message.
func NewMulti(candles Candles, subs func() []Sub, tell func(owner, text string)) *Multi {
	return &Multi{candles: candles, subs: subs, tell: tell, now: time.Now, watchers: map[string]*Watcher{}}
}

// Run reads until ctx is done.
func (m *Multi) Run(ctx context.Context) {
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			m.Check(ctx)
		}
	}
}

// Check follows the accounts' choices — a symbol and frame nobody asked for
// before starts with nothing from its past, one nobody wants any more is
// dropped — and reads what has closed.
func (m *Multi) Check(ctx context.Context) {
	subs := m.subs()
	m.mu.Lock()
	m.current = subs
	m.mu.Unlock()

	want := map[string]bool{}
	for _, s := range subs {
		for _, sym := range s.Symbols {
			for _, iv := range s.Frames {
				key := sym + "|" + string(iv)
				want[key] = true
				if _, ok := m.watchers[key]; ok {
					continue
				}
				w := New(sym, []market.Interval{iv}, m.candles, m.dispatch(sym))
				w.now = func() time.Time { return m.now() }
				w.begin()
				m.watchers[key] = w
				log.Printf("ictalert: %s %s izleniyor", sym, iv)
			}
		}
	}
	keys := make([]string, 0, len(m.watchers))
	for key := range m.watchers {
		if !want[key] {
			delete(m.watchers, key)
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if ctx.Err() != nil {
			return
		}
		m.watchers[key].Check(ctx)
	}
}

func (m *Multi) dispatch(symbol string) func(Event) {
	return func(e Event) {
		m.mu.Lock()
		subs := m.current
		m.mu.Unlock()
		zone := journal.SessionAt(e.Known.Add(-time.Second))
		for _, s := range subs {
			if s.wants(symbol, e, zone) {
				m.tell(s.Owner, e.Text)
			}
		}
	}
}
