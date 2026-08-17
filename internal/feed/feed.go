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

// Candles returns bars for ref in [start, end). Cached bars are reused and only
// the uncovered head and the still-moving tail are downloaded. If the network
// call fails but the cache holds data, the cached data is returned instead of
// an error, so the app keeps working offline.
func (f *Feed) Candles(ctx context.Context, ref string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
	p, sym, err := f.Reg.Resolve(ref)
	if err != nil {
		return nil, err
	}
	if !iv.Valid() {
		return nil, fmt.Errorf("unsupported interval %q", iv)
	}
	if end.IsZero() {
		end = time.Now().UTC()
	}
	if !start.Before(end) {
		return nil, fmt.Errorf("start must be before end")
	}

	key := p.Name() + ":" + sym + ":" + string(iv)
	mu := f.lock(key)
	mu.Lock()
	defer mu.Unlock()

	first, last, cached, err := f.Store.CandleRange(p.Name(), sym, iv)
	if err != nil {
		return nil, err
	}

	fetchFrom := start
	if cached && !first.After(start) {
		// The head is covered; refresh only from the last stored bar, which may
		// still have been forming when it was written.
		fetchFrom = last
	}
	if fetchFrom.Before(end) {
		fresh, ferr := p.Candles(ctx, sym, iv, fetchFrom, end)
		if ferr != nil {
			if !cached {
				return nil, fmt.Errorf("%s: %w", p.Name(), ferr)
			}
			log.Printf("feed: %s download failed, serving cache: %v", key, ferr)
		} else if err := f.Store.PutCandles(p.Name(), sym, iv, fresh); err != nil {
			return nil, fmt.Errorf("cache write: %w", err)
		}
	}

	return f.Store.GetCandles(p.Name(), sym, iv, start, end)
}

// LastPrice returns the most recent cached-or-downloaded close for ref.
func (f *Feed) LastPrice(ctx context.Context, ref string) (float64, time.Time, error) {
	now := time.Now().UTC()
	for _, w := range []struct {
		iv   market.Interval
		back time.Duration
	}{
		{market.Min15, 7 * 24 * time.Hour},
		{market.Day1, 45 * 24 * time.Hour},
	} {
		cs, err := f.Candles(ctx, ref, w.iv, now.Add(-w.back), now)
		if err == nil && len(cs) > 0 {
			last := cs[len(cs)-1]
			return last.Close, last.Time, nil
		}
	}
	return 0, time.Time{}, fmt.Errorf("no price data for %q", ref)
}
