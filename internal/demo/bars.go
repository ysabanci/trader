package demo

import (
	"context"
	"errors"
	"log"
	"slices"
	"time"

	"trader/internal/market"
	"trader/internal/store"
)

// The samples a price comes in — one a second from a stream, one every few
// from a polled market — miss what the market did between two of them. A
// closed one-minute candle has it: a stop its low went through was hit,
// though no sample stood there. The alerts read their candles the same way.

// BarSource returns a symbol's candles in [from, to), oldest first.
type BarSource func(ctx context.Context, symbol string, iv market.Interval, from, to time.Time) ([]market.Candle, error)

// barEvery is how often closed candles are looked for, barReadTimeout how long
// one read may take, and barLookback how far back a pause is read: what a stop
// would have done in half a day is still what it did.
const (
	barEvery       = 15 * time.Second
	barReadTimeout = 30 * time.Second
	barLookback    = 12 * time.Hour
	// firstLook is how long a run waits for the candles of the time before it.
	firstLook = 20 * time.Second
)

// lookKey keeps when the candles were last read, for the run after this one.
const lookKey = "demo.look"

// ReadBars sets where closed candles come from; without it only the samples
// are held against the orders and positions.
func (e *Engine) ReadBars(src BarSource) { e.bars = src }

func (e *Engine) lastLook() time.Time {
	var t time.Time
	if err := e.store.Pref("", lookKey, &t); err != nil && !errors.Is(err, store.ErrNoPref) {
		log.Printf("demo: son bakış okunamadı: %v", err)
	}
	return t
}

func (e *Engine) barLoop(ctx context.Context) {
	t := time.NewTicker(barEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			e.CheckBars(ctx)
		}
	}
}

// CheckBars reads the one-minute candles that closed since the last look and
// does what the orders and positions would have done in them.
func (e *Engine) CheckBars(ctx context.Context) {
	if e.bars == nil {
		return
	}
	now := e.now()
	forming := now.Truncate(time.Minute)
	newest := forming.Add(-time.Minute)
	e.mu.Lock()
	var symbols []string
	for sym, list := range e.orders {
		if len(list) > 0 {
			symbols = append(symbols, sym)
		}
	}
	for sym, list := range e.open {
		if len(list) > 0 && !slices.Contains(symbols, sym) {
			symbols = append(symbols, sym)
		}
	}
	e.mu.Unlock()
	behind := false
	for _, sym := range symbols {
		if ctx.Err() != nil {
			return
		}
		done, seen := e.barDone[sym]
		if seen && !done.Before(newest) {
			continue
		}
		from := newest
		switch oldest := forming.Add(-barLookback); {
		case seen:
			from = later(done.Add(time.Minute), oldest)
		case !e.away.IsZero() && e.away.Before(newest):
			// A run's first look begins with the minute the last run ended in.
			from = later(e.away.Truncate(time.Minute), oldest)
		}
		c, cancel := context.WithTimeout(ctx, barReadTimeout)
		cs, err := e.bars(c, sym, market.Min1, from, forming)
		cancel()
		if err != nil {
			log.Printf("demo: %s dakika mumları okunamadı: %v", sym, err)
			behind = true
			continue
		}
		e.barDone[sym] = newest
		for _, b := range cs {
			if !b.Time.Before(from) && !b.Time.After(newest) {
				e.onBar(sym, b)
			}
		}
	}
	if !behind && now.Sub(e.looked) >= time.Minute {
		if err := e.store.SetPref("", lookKey, now, now); err != nil {
			log.Printf("demo: son bakış yazılamadı: %v", err)
			return
		}
		e.looked = now
	}
}

// onBar fills the orders and closes the positions closed candle b went
// through. One that was placed or changed after the candle began is left to
// the samples: its range may come from before.
func (e *Engine) onBar(symbol string, b market.Candle) {
	type fill struct {
		o  store.DemoOrder
		px float64
	}
	type hit struct {
		p       store.DemoPosition
		px      float64
		outcome string
	}
	var fills []fill
	var hits []hit
	e.deal.Lock()
	e.mu.Lock()
	for _, t := range e.heldLocked(symbol) {
		e.turnLocked(t, b.Time)
	}
	spread := 0.0
	if q, ok := e.quotes[symbol]; ok {
		spread = q.Ask - q.Bid
	}
	e.orders[symbol] = slices.DeleteFunc(e.orders[symbol], func(o store.DemoOrder) bool {
		px, ok := filledIn(o, b, spread)
		if ok = ok && !b.Time.Before(o.Changed); ok {
			fills = append(fills, fill{o, px})
		}
		return ok
	})
	stay := e.open[symbol][:0]
	for _, p := range e.open[symbol] {
		px, outcome := 0.0, ""
		if !b.Time.Before(p.Changed) {
			px, outcome = endedIn(p, b, spread)
			if best := bestIn(p, b, spread); outcome == "" && p.Follow(best, b.Time) {
				// The candle was held to the stop as it stood, and only now moves it.
				// One that ended past where its own best price put the stop went
				// through it on the way back.
				p.Changed, e.followed[p.ID] = b.Time.Add(time.Minute), true
				if p.Ahead(b.Close, p.Stop) <= 0 {
					p.Stretch(best)
					px, outcome = p.Stop, store.DemoHitSL
				}
			}
		}
		if outcome != "" {
			delete(e.moved, p.ID)
			delete(e.followed, p.ID)
			hits = append(hits, hit{p, px, outcome})
			continue
		}
		if !b.Time.Before(p.EntryTime) {
			low, high := p.Stretch(b.Low), p.Stretch(b.High)
			if low || high {
				e.moved[p.ID] = true
			}
		}
		stay = append(stay, p)
	}
	e.open[symbol] = stay
	e.mu.Unlock()

	when := b.Time.In(trTime).Format("15:04") + " mumunda"
	for _, h := range hits {
		e.close(h.p, h.px, h.outcome, when)
	}
	e.judgeBar(symbol, b, when)
	e.deal.Unlock()
	for _, f := range fills {
		at := Quote{Bid: f.px, Ask: f.px, At: b.Time}
		e.fill(f.o, at, when)
	}
}

var trTime = time.FixedZone("TRT", 3*3600)

// filledIn says whether candle b reached a pending order, and at what price it
// filled: its own, or the candle's open where the market had jumped past it. A
// candle is made of trades; what is bought at the ask, or sold at the bid,
// has the spread to cover beyond the last of them.
func filledIn(o store.DemoOrder, b market.Candle, spread float64) (float64, bool) {
	switch {
	case o.Side == "long" && o.Type == store.DemoLimit:
		return min(o.Price, b.Open+spread), b.Low+spread <= o.Price
	case o.Side == "long":
		return max(o.Price, b.Open), b.High >= o.Price
	case o.Type == store.DemoLimit:
		return max(o.Price, b.Open-spread), b.High-spread >= o.Price
	}
	return min(o.Price, b.Open), b.Low <= o.Price
}

// endedIn says how candle b ended an open position, "" while it did not. The
// candle does not tell which of a stop and a target it met first: the stop is
// taken, as the one that flatters nobody.
func endedIn(p store.DemoPosition, b market.Candle, spread float64) (float64, string) {
	if p.Side == "long" {
		switch {
		case p.Stop > 0 && b.Low <= p.Stop:
			return min(p.Stop, b.Open), store.DemoHitSL
		case p.Target > 0 && b.High-spread >= p.Target:
			return max(p.Target, b.Open-spread), store.DemoHitTP
		}
		return 0, ""
	}
	switch {
	case p.Stop > 0 && b.High >= p.Stop:
		return max(p.Stop, b.Open), store.DemoHitSL
	case p.Target > 0 && b.Low+spread <= p.Target:
		return min(p.Target, b.Open+spread), store.DemoHitTP
	}
	return 0, ""
}

// bestIn is the best price candle b offered to close p at: its trades' best, less
// the spread, as endedIn weighs a target.
func bestIn(p store.DemoPosition, b market.Candle, spread float64) float64 {
	if p.Side == "short" {
		return b.Low + spread
	}
	return b.High - spread
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
