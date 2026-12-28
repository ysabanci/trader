// Package feed serves candles from the local cache, downloading only the parts
// that are missing.
package feed

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"trader/internal/instrument"
	"trader/internal/keylevels"
	"trader/internal/level"
	"trader/internal/market"
	"trader/internal/store"
)

// Feed combines a provider registry with the candle cache.
type Feed struct {
	Reg   *market.Registry
	Store *store.Store

	// Level brings gold's bars and quotes to spot (package level); nil leaves
	// every symbol at its source's prices. The database keeps the source's.
	Level *level.Levels

	// TailFresh is how long the bar still being formed may be served from the
	// cache before the provider is asked for it again. Zero selects
	// defaultTailFresh. It is never allowed to exceed one bar.
	TailFresh time.Duration

	now func() time.Time // replaced in tests

	locks  sync.Map // series key -> *sync.Mutex, so one symbol downloads once at a time
	tails  sync.Map // series key -> time.Time the forming bar was last downloaded
	tailWG sync.WaitGroup
}

// defaultTailFresh sets how often the forming bar is chased. Since no caller
// waits for that download any more, this is purely about how much traffic to
// aim at the provider, and one refresh per series per half-minute is plenty:
// the chart's own candle stream is what keeps the last bar live on screen.
const defaultTailFresh = 30 * time.Second

// New returns a feed backed by reg and st.
func New(reg *market.Registry, st *store.Store) *Feed {
	return &Feed{Reg: reg, Store: st}
}

func (f *Feed) clock() time.Time {
	if f.now != nil {
		return f.now()
	}
	return time.Now().UTC()
}

// fetchTimeout bounds the downloads one request starts, whether or not its
// reader is still there: a request may ask for at most 200,000 bars (the
// server's maxBars), which Binance serves in about 200 pages.
const fetchTimeout = 60 * time.Second

// tailRefreshTimeout bounds a background refresh. It is generous: nobody is
// waiting on it, and abandoning it early would only mean doing it again.
const tailRefreshTimeout = 30 * time.Second

// refreshTail downloads the forming bar without anyone waiting for it.
//
// The request's own context is deliberately not carried in: it is cancelled
// the moment the response is written, which is before this work would finish.
// Only its values are kept, so tracing and the like still stitch together.
func (f *Feed) refreshTail(reqCtx context.Context, p market.Provider, sym string, iv market.Interval, key string, from time.Time, gap store.Span) {
	f.tailWG.Add(1)
	go func() {
		defer f.tailWG.Done()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(reqCtx), tailRefreshTimeout)
		defer cancel()

		// Downloaded outside the series lock on purpose. Holding it across the
		// round trip would put this work straight back in front of the reader:
		// the next request for the same series would block on the lock for as
		// long as the provider took, which is the wait this whole path exists
		// to remove — and it measured exactly that way before the split.
		fresh, err := p.Candles(ctx, sym, iv, from, gap.End)
		if err != nil {
			log.Printf("feed: %s oluşan bar tazelenemedi: %v", key, err)
			return
		}

		// The lock is taken only to write, keeping the invariant that one
		// series is written by one goroutine at a time. A foreground fetch that
		// slipped in meanwhile may have stored a newer version of this same
		// bar, and this would put an older one back — but it is the bar still
		// forming, the next refresh corrects it, and the chart's own stream is
		// what the reader is actually watching.
		mu := f.lock(key)
		mu.Lock()
		defer mu.Unlock()

		// No MarkCovered: the forming bar must stay uncovered so it keeps being
		// refreshed instead of freezing half-built.
		if err := f.Store.PutCandles(p.Name(), sym, iv, market.Clean(fresh, from, gap.End)); err != nil {
			log.Printf("feed: %s oluşan bar yazılamadı: %v", key, err)
		}
	}()
}

// tailWindow caps staleness at one bar, so a newly opened bar is never held
// back longer than the timeframe the reader is actually watching.
func (f *Feed) tailWindow(iv market.Interval) time.Duration {
	w := f.TailFresh
	if w <= 0 {
		w = defaultTailFresh
	}
	if d := iv.Duration(); d > 0 && d < w {
		w = d
	}
	return w
}

// Canonical rewrites a symbol reference into its "provider:symbol" form.
func (f *Feed) Canonical(ref string) (string, error) {
	p, sym, err := f.Reg.Resolve(ref)
	if err != nil {
		return "", err
	}
	return p.Name() + ":" + sym, nil
}

func (f *Feed) lock(key string) *sync.Mutex {
	m, _ := f.locks.LoadOrStore(key, &sync.Mutex{})
	return m.(*sync.Mutex)
}

// Candles returns bars for ref in [start, end), as the chart shows them.
//
// Forex, metals and energy are read on the broker's day (keylevels.BrokerDay):
// their 4-hour, daily and weekly bars are built from hourly ones on the
// 17:00 New York day, and the broker's weekend is left out of every
// timeframe. Everything else is the source's own bars. Yahoo's forex is
// sampled, and its bars are joined (see continuous).
func (f *Feed) Candles(ctx context.Context, ref string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
	if !f.sampled(ref) || start.IsZero() || iv == market.Week1 {
		return f.onDay(ctx, ref, iv, start, end)
	}
	// One bar before the window too, so its first bar opens where the one
	// before it closed, as it does when the window is a larger one.
	cs, err := f.onDay(ctx, ref, iv, start.Add(-iv.Duration()), end)
	cs = continuous(cs, iv)
	n := 0
	for n < len(cs) && cs[n].Time.Before(start) {
		n++
	}
	return cs[n:], err
}

// sampled reports whether ref is Yahoo's forex: quoted from samples — on
// EURUSD one a minute, its one-minute bars 99.9 % a single price (measured
// 2026-12-05) — not from every trade.
func (f *Feed) sampled(ref string) bool {
	p, _, err := f.Reg.Resolve(ref)
	if err != nil || p.Name() != "yahoo" {
		return false
	}
	switch instrument.Infer(ref).Class {
	case instrument.ClassForex, instrument.ClassForexJPY:
		return true
	}
	return false
}

// joinGap is the longest pause between two bars across which the market is
// taken to have traded on. Forex pauses longer only over the weekend and the
// holidays, where the gap the chart shows is real.
const joinGap = 6 * time.Hour

// continuous opens each bar where the one before it closed, its range taking
// in that open. A sampled bar opens at its first sample, so the move since the
// bar before's last sample showed as a gap between every two candles — at one
// minute, where a bar is one sample, a row of dashes at different heights. The
// market traded through it: the price went from the one to the other, and the
// bar that opens takes the move in. Weekly bars, and bars across the weekend
// (joinGap), keep the gap that is there.
func continuous(cs []market.Candle, iv market.Interval) []market.Candle {
	out := make([]market.Candle, len(cs))
	copy(out, cs)
	d := iv.Duration()
	for i := 1; i < len(out); i++ {
		prev := out[i-1]
		if out[i].Time.Sub(prev.Time.Add(d)) > joinGap {
			continue
		}
		c := &out[i]
		c.Open = prev.Close
		c.High = max(c.High, c.Open)
		c.Low = min(c.Low, c.Open)
	}
	return out
}

// onDay returns ref's bars on the day its market keeps (see Candles).
func (f *Feed) onDay(ctx context.Context, ref string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
	if !keylevels.BrokerDay(ref) {
		return f.candles(ctx, ref, iv, start, end)
	}
	if !keylevels.Derived(iv) {
		cs, err := f.candles(ctx, ref, iv, start, end)
		return keylevels.DropClosed(cs), err
	}
	return f.brokerBars(ctx, ref, iv, start, end)
}

// brokerHorizon is how far back broker-day bars are built from hourly ones:
// inside Yahoo's 730-day hourly limit. Before it, the source's own bars
// stand — the same market, its day cut at another hour.
const brokerHorizon = 700 * 24 * time.Hour

// brokerGap is how much later than asked the hourly bars may begin before
// the source's own bars are fetched for the part they miss: longer than a
// weekend and a holiday, which leave no hours either.
const brokerGap = 4 * 24 * time.Hour

// partialSlack is how late the first hour may come after the bar it opens
// and still count as that bar's start: Yahoo's forex opens an hour or two
// after Sunday's 17:00.
const partialSlack = 3 * time.Hour

// brokerBars builds iv on the broker's day (see Candles).
func (f *Feed) brokerBars(ctx context.Context, ref string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
	if end.IsZero() {
		end = f.clock()
	}
	from := keylevels.BrokerStart(start, iv)
	hFrom := from
	if horizon := keylevels.BrokerStart(end.Add(-brokerHorizon), iv); horizon.After(hFrom) {
		hFrom = horizon
	}
	hourly, err := f.candles(ctx, ref, market.Hour1, hFrom, end)
	if err != nil {
		return nil, err
	}
	bars := keylevels.BrokerBars(hourly, iv)
	// Where the hourly bars stop short — past the horizon, or on a source
	// that keeps fewer of them than of its daily ones (Hyperliquid: 5000 of
	// each, 208 days of hours) — the source's own bars stand in before them.
	first := func() time.Time {
		if len(bars) > 0 {
			return bars[0].Time
		}
		return end // no hours at all: a window older than the hours kept
	}
	cut := first()
	if hFrom.After(from) || cut.Sub(from) > brokerGap {
		// Hours that begin inside the first bar they build leave it without
		// its start: the source's own bar stands in for it too.
		if len(bars) > 0 && hourly[0].Time.Sub(bars[0].Time) > partialSlack {
			bars = bars[1:]
			cut = first()
		}
		// Weeks are built from the source's days, which are kept for longer
		// than hours are: its own weeks may begin on any weekday
		// (Hyperliquid's on Thursday, as 1970 did).
		olderIv := iv
		if iv == market.Week1 {
			olderIv = market.Day1
		}
		older, oerr := f.candles(ctx, ref, olderIv, from, cut)
		if oerr == nil {
			older = keylevels.DropClosed(older)
			if iv == market.Week1 {
				older = keylevels.BrokerBars(older, market.Week1)
			}
			n := 0
			for n < len(older) && older[n].Time.Before(cut) {
				n++
			}
			bars = append(older[:n:n], bars...)
		}
	}
	return bars, nil
}

// candles returns ref's bars in [start, end) as its source cuts them, gold's at
// spot's level.
func (f *Feed) candles(ctx context.Context, ref string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
	cs, err := f.Raw(ctx, ref, iv, start, end)
	if f.Level != nil {
		if p, sym, rerr := f.Reg.Resolve(ref); rerr == nil {
			f.Level.Candles(p.Name()+":"+strings.ToUpper(sym), cs)
		}
	}
	return cs, err
}

// Raw returns the source's own bars for ref in [start, end), at its own prices.
//
// Only windows that have never been downloaded are fetched; the cache records
// what it asked for, not merely the oldest and newest bar it holds, so a hole in
// the middle of a series is detected and refilled instead of silently persisting.
// If a download fails but the cache already holds bars for the window, those are
// returned rather than an error, so the app keeps working offline.
func (f *Feed) Raw(ctx context.Context, ref string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
	p, sym, err := f.Reg.Resolve(ref)
	if err != nil {
		return nil, err
	}
	if !iv.Valid() {
		return nil, fmt.Errorf("desteklenmeyen periyot %q", iv)
	}
	if end.IsZero() {
		end = time.Now().UTC()
	}
	if !start.Before(end) {
		return nil, fmt.Errorf("başlangıç bitişten önce olmalı")
	}

	key := p.Name() + ":" + sym + ":" + string(iv)
	mu := f.lock(key)
	mu.Lock()
	defer mu.Unlock()

	missing, err := f.Store.Missing(p.Name(), sym, iv, start, end)
	if err != nil {
		return nil, err
	}
	// Coverage stops at the last UTC bar boundary, so the newest window is
	// always refreshed rather than frozen half-formed. A bar that starts before
	// that boundary but has not finished is refreshed through windowStart.
	settled := end.Truncate(iv.Duration())
	// A delayed source has not published its last minutes yet; what it would
	// answer for them now is not what it will answer later.
	if d, ok := p.(market.Delayed); ok {
		if lag := d.Delay(sym); lag > 0 {
			if s := end.Add(-lag).Truncate(iv.Duration()); s.Before(settled) {
				settled = s
			}
		}
	}
	now := f.clock()
	tailFresh := f.tailWindow(iv)

	// A download in front of the reply is finished and kept even when the
	// reader stops waiting for it. Readers leave mid-download all the time — a
	// click on the next pair, a second click on this one — and a download cut
	// off there was thrown away whole, so the same gap was asked for again on
	// every return: 2026-12-05, BTCUSDT's 5-minute hole was started nine times
	// in ten seconds and never finished. Kept, the next request finds it.
	dl, cancelDL := context.WithTimeout(context.WithoutCancel(ctx), fetchTimeout)
	defer cancelDL()

	var failed error
	for _, gap := range missing {
		from, err := f.windowStart(p.Name(), sym, iv, gap.Start)
		if err != nil {
			return nil, err
		}
		// A gap starting at or after the last settled boundary is only the bar
		// still forming. That bar is never marked covered, so it comes back as
		// missing on every single request, and waiting for it is what used to
		// put a provider round trip in front of every symbol switch and every
		// timeframe click while the whole history sat ready in SQLite.
		//
		// A gap of that shape can only exist once everything before it is
		// covered, so the cache already holds bars to answer with: the request
		// is served now and the bar is refreshed behind it. The test is
		// deliberately narrow — a gap that also spans real history fails it and
		// is downloaded in front of the caller, so holes are never served over.
		if !gap.Start.Before(settled) {
			if last, ok := f.tails.Load(key); ok && now.Sub(last.(time.Time)) < tailFresh {
				continue
			}
			// Recording the attempt before starting it is what keeps one
			// refresh in flight per series: every other caller sees a fresh
			// timestamp and moves on. A failure therefore costs one window of
			// waiting rather than a retry storm against a provider that is
			// already unhappy.
			f.tails.Store(key, now)
			f.refreshTail(ctx, p, sym, iv, key, from, gap)
			continue
		}
		fresh, ferr := p.Candles(dl, sym, iv, from, gap.End)
		if ferr != nil {
			failed = ferr
			break
		}
		// Priming is wider than the skip test: any download reaching past the
		// last settled boundary refreshed the forming bar, whether or not that
		// was all it was for. Keying this off the narrow test instead would
		// waste one extra round trip after every cold load, because the first
		// download covers history and the tail together.
		if gap.End.After(settled) {
			f.tails.Store(key, now)
		}
		if err := f.Store.PutCandles(p.Name(), sym, iv, market.Clean(fresh, from, gap.End)); err != nil {
			return nil, fmt.Errorf("önbelleğe yazılamadı: %w", err)
		}
		if covEnd := minTime(gap.End, settled); covEnd.After(gap.Start) {
			if err := f.Store.MarkCovered(p.Name(), sym, iv, gap.Start, covEnd); err != nil {
				return nil, fmt.Errorf("önbellek aralığı yazılamadı: %w", err)
			}
		}
	}

	cached, err := f.Store.GetCandles(p.Name(), sym, iv, start, end)
	if err != nil {
		return nil, err
	}
	if failed != nil {
		if len(cached) == 0 {
			return nil, fmt.Errorf("%s: %w", p.Name(), failed)
		}
		log.Printf("feed: %s indirilemedi, önbellek sunuluyor: %v", key, failed)
	}
	return cached, nil
}

// windowStart is where the download for a gap starting at gapStart begins.
//
// Coverage ends on a UTC bar boundary, but a provider whose bars follow the
// exchange's clock starts the bar holding that boundary earlier: Yahoo's
// EURUSD day begins at 23:00 UTC in summer. That bar was stored while it was
// still forming, and a download starting at the boundary would neither refresh
// it — cleaning drops it as before the window — nor stop the provider's live
// reading of it from being written as a second bar. So the window reaches back
// to the cached bar that spans the boundary and rewrites it whole.
//
// A bar that merely ends on the boundary is left alone. That is every bar of a
// UTC-aligned provider like Binance, whose downloads therefore stay exactly as
// they were.
func (f *Feed) windowStart(provider, sym string, iv market.Interval, gapStart time.Time) (time.Time, error) {
	c, ok, err := f.Store.CandleAtOrBefore(provider, sym, iv, gapStart)
	if err != nil {
		return time.Time{}, err
	}
	if ok && c.Time.Add(iv.Duration()).After(gapStart) {
		return c.Time, nil
	}
	return gapStart, nil
}

// LastPrice returns the most recent cached-or-downloaded close for ref.
func (f *Feed) LastPrice(ctx context.Context, ref string) (float64, time.Time, error) {
	now := time.Now().UTC()
	var firstErr error
	for _, w := range []struct {
		iv   market.Interval
		back time.Duration
	}{
		{market.Min15, 7 * 24 * time.Hour},
		{market.Day1, 45 * 24 * time.Hour},
	} {
		cs, err := f.Candles(ctx, ref, w.iv, now.Add(-w.back), now)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if len(cs) > 0 {
			last := cs[len(cs)-1]
			return last.Close, last.Time, nil
		}
	}
	if firstErr != nil {
		return 0, time.Time{}, firstErr
	}
	return 0, time.Time{}, fmt.Errorf("%q için fiyat verisi yok", ref)
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// Quote asks the provider for its own view of an instrument: the price it is
// publishing right now and the reference close its change figures are measured
// against. Deriving those from cached candles gave a number that disagreed with
// every other screen, because a futures contract's reference is the prior
// settlement rather than the previous bar's close.
func (f *Feed) Quote(ctx context.Context, ref string) (market.Quote, error) {
	q, err := f.Reg.Quote(ctx, ref)
	if err == nil && f.Level.At(q.Symbol, f.clock()) != 1 {
		for _, p := range []*float64{&q.Price, &q.Open, &q.High, &q.Low, &q.PrevClose} {
			*p = f.Level.Price(q.Symbol, f.clock(), *p)
		}
	}
	return q, err
}
