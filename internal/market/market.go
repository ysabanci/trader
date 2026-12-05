// Package market fetches OHLCV candles from public market data endpoints.
package market

import (
	"context"
	"fmt"
	"log"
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
	Sec1  Interval = "1s"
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
	Sec1:  time.Second,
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
	// Intervals lists the bar sizes this provider can serve, shortest first.
	Intervals() []Interval
	// Candles returns bars in [start, end), ascending by time.
	Candles(ctx context.Context, symbol string, interval Interval, start, end time.Time) ([]Candle, error)
}

// Delayed is implemented by a provider whose data for some symbols arrives
// late. Bars that recent are not final at the source yet, so the cache must not
// record them as downloaded: a bar fetched the moment the clock passed its end
// holds only what the source had published by then, and would be kept that way.
type Delayed interface {
	Delay(symbol string) time.Duration
}

// Registry routes symbol references to providers.
type Registry struct {
	providers []Provider
}

// NewRegistry builds the default registry: Binance for crypto, metals and
// energy, Hyperliquid for US indices, Yahoo for everything else.
func NewRegistry() *Registry {
	hc := &http.Client{Timeout: 20 * time.Second}
	return &Registry{providers: []Provider{NewBinance(hc), NewBinanceFutures(hc), NewHyperliquid(hc), NewYahoo(hc)}}
}

// NewRegistryWith builds a registry over an explicit provider list, in routing
// order. The last provider should claim every symbol, or bare references can
// fail to resolve.
func NewRegistryWith(providers ...Provider) *Registry {
	return &Registry{providers: providers}
}

// Warm lets providers load whatever they need to route symbols accurately.
// Failures are not fatal; a provider that cannot warm up falls back to guessing.
func (r *Registry) Warm(ctx context.Context) {
	for _, p := range r.providers {
		if w, ok := p.(interface{ Warm(context.Context) error }); ok {
			if err := w.Warm(ctx); err != nil {
				log.Printf("market: %s sembol listesi yüklenemedi, sezgisel eşleme kullanılacak: %v", p.Name(), err)
			}
		}
	}
}

// Providers returns the registered providers in routing order.
func (r *Registry) Providers() []Provider { return r.providers }

// maxRefLen bounds a symbol reference. Real tickers are well under twenty
// characters; the cap exists because Yahoo is the fallback provider and claims
// anything, so without it any string at all becomes a "valid" symbol that can be
// stored in the watchlist and polled forever.
const maxRefLen = 64

// validRef rejects references that cannot be a symbol, before one reaches the
// watchlist, a cache key or a provider URL.
func validRef(ref string) error {
	if len(ref) > maxRefLen {
		return fmt.Errorf("sembol çok uzun (%d karakter, en fazla %d)", len(ref), maxRefLen)
	}
	for _, r := range ref {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("sembol yazdırılamayan karakter içeriyor")
		}
	}
	return nil
}

// Resolve splits a symbol reference into its provider and provider-native symbol.
// A reference may be explicit ("binance:BTCUSDT") or bare ("BTCUSDT"), in which
// case the first provider that claims it wins. Yahoo is last and claims anything,
// so bare references always resolve.
func (r *Registry) Resolve(ref string) (Provider, string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, "", fmt.Errorf("sembol boş")
	}
	if err := validRef(ref); err != nil {
		return nil, "", err
	}
	if name, sym, ok := strings.Cut(ref, ":"); ok {
		for _, p := range r.providers {
			if strings.EqualFold(p.Name(), name) {
				return p, sym, nil
			}
		}
		return nil, "", fmt.Errorf("bilinmeyen sağlayıcı %q", name)
	}
	for _, p := range r.providers {
		if p.Supports(ref) {
			return p, ref, nil
		}
	}
	return nil, "", fmt.Errorf("%q için sağlayıcı bulunamadı", ref)
}

// Clean sorts candles, drops out-of-range bars, and removes duplicate timestamps
// that pagination overlap can introduce. Callers apply it to whatever a provider
// returns before storing it.
func Clean(cs []Candle, start, end time.Time) []Candle {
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
