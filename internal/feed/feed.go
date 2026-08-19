// Package feed serves candles from the local cache, downloading only the parts
// that are missing.
package feed

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"trader/internal/market"
	"trader/internal/store"
)

// Feed combines a provider registry with the candle cache.
type Feed struct {
	Reg   *market.Registry
	Store *store.Store

	// TailFresh is how long the bar still being formed may be served from the
	// cache before the provider is asked for it again. Zero selects
	// defaultTailFresh. It is never allowed to exceed one bar.
	TailFresh time.Duration

	now func() time.Time // replaced in tests

	locks sync.Map // series key -> *sync.Mutex, so one symbol downloads once at a time
	tails sync.Map // series key -> time.Time the forming bar was last downloaded
}

// defaultTailFresh is deliberately short. It exists to collapse the burst of
// identical requests the panel makes — switching timeframes, reopening a
// symbol, a portfolio fanout — not to hold data back.
const defaultTailFresh = 5 * time.Second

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

// Candles returns bars for ref in [start, end).
//
// Only windows that have never been downloaded are fetched; the cache records
// what it asked for, not merely the oldest and newest bar it holds, so a hole in
// the middle of a series is detected and refilled instead of silently persisting.
// If a download fails but the cache already holds bars for the window, those are
// returned rather than an error, so the app keeps working offline.
func (f *Feed) Candles(ctx context.Context, ref string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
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
	// The bar in progress is never marked covered, so the newest window is
	// always refreshed rather than frozen half-formed.
	settled := end.Truncate(iv.Duration())
	now := f.clock()
	tailFresh := f.tailWindow(iv)

	var failed error
	for _, gap := range missing {
		// A gap starting at or after the last settled boundary is only the bar
		// still forming. That bar is never marked covered, so it comes back as
		// missing on every single request: without this the panel pays a full
		// provider round trip to re-download one bar on every symbol switch
		// and every timeframe click, with the whole history already sitting in
		// SQLite. The test is deliberately narrow — a gap that also spans real
		// history fails it and is downloaded, so holes never go unfilled.
		if !gap.Start.Before(settled) {
			if last, ok := f.tails.Load(key); ok && now.Sub(last.(time.Time)) < tailFresh {
				continue
			}
		}
		fresh, ferr := p.Candles(ctx, sym, iv, gap.Start, gap.End)
		if ferr != nil {
			failed = ferr
			break
		}
		// Priming is wider: any download reaching past the last settled
		// boundary refreshed the forming bar, whether or not that was all it
		// was for. Keying this off the narrow test instead would waste one
		// extra round trip after every cold load, because the first download
		// covers history and the tail together.
		if gap.End.After(settled) {
			f.tails.Store(key, now)
		}
		if err := f.Store.PutCandles(p.Name(), sym, iv, market.Clean(fresh, gap.Start, gap.End)); err != nil {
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
	return f.Reg.Quote(ctx, ref)
}
