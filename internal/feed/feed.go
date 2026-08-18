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

	locks sync.Map // series key -> *sync.Mutex, so one symbol downloads once at a time
}

// New returns a feed backed by reg and st.
func New(reg *market.Registry, st *store.Store) *Feed {
	return &Feed{Reg: reg, Store: st}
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

	var failed error
	for _, gap := range missing {
		fresh, ferr := p.Candles(ctx, sym, iv, gap.Start, gap.End)
		if ferr != nil {
			failed = ferr
			break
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
