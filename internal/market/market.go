// Package market fetches OHLCV candles from public market data endpoints.
package market

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Candle is a single OHLCV bar. Time is the bar's open time in UTC.
type Candle struct {
	Time   time.Time `json:"time"`
	Open   float64   `json:"open"`
	High   float64   `json:"high"`
	Low    float64   `json:"low"`
	Close  float64   `json:"close"`
	Volume float64   `json:"volume"`
}

// Interval is a normalized bar size. Providers map it onto their own vocabulary.
type Interval string

// Supported bar sizes.
const (
	Min1  Interval = "1m"
	Min5  Interval = "5m"
	Min15 Interval = "15m"
	Min30 Interval = "30m"
	Hour1 Interval = "1h"
	Hour4 Interval = "4h"
	Day1  Interval = "1d"
	Week1 Interval = "1w"
)

var intervalDur = map[Interval]time.Duration{
	Min1:  time.Minute,
	Min5:  5 * time.Minute,
	Min15: 15 * time.Minute,
	Min30: 30 * time.Minute,
	Hour1: time.Hour,
	Hour4: 4 * time.Hour,
	Day1:  24 * time.Hour,
	Week1: 7 * 24 * time.Hour,
}

// Duration returns the wall-clock length of one bar, or 0 if the interval is unknown.
func (i Interval) Duration() time.Duration { return intervalDur[i] }

// Valid reports whether the interval is one this package understands.
func (i Interval) Valid() bool { _, ok := intervalDur[i]; return ok }

// BarsPerYear is used to annualize backtest metrics.
func (i Interval) BarsPerYear() float64 {
	d := i.Duration()
	if d == 0 {
		return 252
	}
	return float64(365*24*time.Hour) / float64(d)
}

// Intervals lists supported bar sizes shortest first.
func Intervals() []Interval {
	out := make([]Interval, 0, len(intervalDur))
	for i := range intervalDur {
		out = append(out, i)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Duration() < out[b].Duration() })
	return out
}

// Provider fetches candles for the symbols it recognizes.
type Provider interface {
	// Name is the provider key used in "provider:symbol" references.
	Name() string
	// Supports reports whether a bare (unprefixed) symbol belongs to this provider.
	Supports(symbol string) bool
	// Candles returns bars in [start, end), ascending by time.
	Candles(ctx context.Context, symbol string, interval Interval, start, end time.Time) ([]Candle, error)
}

// Registry routes symbol references to providers.
type Registry struct {
	providers []Provider
}

// NewRegistry builds the default registry: Binance for crypto, Yahoo for everything else.
func NewRegistry() *Registry {
	hc := &http.Client{Timeout: 20 * time.Second}
	return &Registry{providers: []Provider{NewBinance(hc), NewYahoo(hc)}}
}

// Providers returns the registered providers in routing order.
func (r *Registry) Providers() []Provider { return r.providers }

// Resolve splits a symbol reference into its provider and provider-native symbol.
// A reference may be explicit ("binance:BTCUSDT") or bare ("BTCUSDT"), in which
// case the first provider that claims it wins. Yahoo is last and claims anything,
// so bare references always resolve.
func (r *Registry) Resolve(ref string) (Provider, string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, "", fmt.Errorf("empty symbol")
	}
	if name, sym, ok := strings.Cut(ref, ":"); ok {
		for _, p := range r.providers {
			if strings.EqualFold(p.Name(), name) {
				return p, sym, nil
			}
		}
		return nil, "", fmt.Errorf("unknown provider %q", name)
	}
	for _, p := range r.providers {
		if p.Supports(ref) {
			return p, ref, nil
		}
	}
	return nil, "", fmt.Errorf("no provider for symbol %q", ref)
}

// Candles fetches bars for a symbol reference in [start, end).
func (r *Registry) Candles(ctx context.Context, ref string, interval Interval, start, end time.Time) ([]Candle, error) {
	p, sym, err := r.Resolve(ref)
	if err != nil {
		return nil, err
	}
	if !interval.Valid() {
		return nil, fmt.Errorf("unsupported interval %q", interval)
	}
	cs, err := p.Candles(ctx, sym, interval, start, end)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p.Name(), err)
	}
	return clean(cs, start, end), nil
}

// LastPrice returns the most recent close for a symbol reference.
func (r *Registry) LastPrice(ctx context.Context, ref string) (float64, time.Time, error) {
	end := time.Now().UTC()
	cs, err := r.Candles(ctx, ref, Min15, end.Add(-7*24*time.Hour), end)
	if err != nil || len(cs) == 0 {
		// Thinly traded or closed markets may have no recent intraday bars.
		cs, err = r.Candles(ctx, ref, Day1, end.Add(-30*24*time.Hour), end)
		if err != nil {
			return 0, time.Time{}, err
		}
	}
	if len(cs) == 0 {
		return 0, time.Time{}, fmt.Errorf("no price data for %q", ref)
	}
	last := cs[len(cs)-1]
	return last.Close, last.Time, nil
}

// clean sorts candles, drops out-of-range bars, and removes duplicate timestamps
// that pagination overlap can introduce.
func clean(cs []Candle, start, end time.Time) []Candle {
	sort.Slice(cs, func(a, b int) bool { return cs[a].Time.Before(cs[b].Time) })
	out := cs[:0]
	var prev time.Time
	for _, c := range cs {
		if c.Time.Equal(prev) || c.Close <= 0 {
			continue
		}
		if !start.IsZero() && c.Time.Before(start) {
			continue
		}
		if !end.IsZero() && !c.Time.Before(end) {
			continue
		}
		prev = c.Time
		out = append(out, c)
	}
	return out
}
