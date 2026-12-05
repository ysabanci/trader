package market

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Hyperliquid reads the perpetuals of Hyperliquid's "xyz" market (trade.xyz)
// on US indices: hl:SP500 and hl:XYZ100 (the Nasdaq 100). They trade around
// the clock at the cash index's level, as a broker's US500 and NAS100 do, in
// real time and free to read; Yahoo's cash index stops at the bell and its
// futures are ten minutes late. Measured against CME futures (2026-12-05)
// they agree as closely as Binance's gold does with COMEX; the venue's forex
// and Nikkei markets trade too thinly to be offered.
//
// The API keeps only the latest 5000 bars of each interval, so a chart's
// history at one minute reaches back three and a half days.
type Hyperliquid struct {
	hc   *http.Client
	base string
	dex  string

	mu      sync.Mutex
	mids    map[string]string
	midsAt  time.Time
	midsTTL time.Duration
}

// NewHyperliquid returns a provider backed by api.hyperliquid.xyz.
func NewHyperliquid(hc *http.Client) *Hyperliquid {
	return &Hyperliquid{hc: hc, base: "https://api.hyperliquid.xyz", dex: "xyz", midsTTL: 3 * time.Second}
}

// Name identifies the provider in symbol references.
func (h *Hyperliquid) Name() string { return "hl" }

// Supports claims no bare symbol: SP500 is reached as hl:SP500, by name.
func (h *Hyperliquid) Supports(string) bool { return false }

var hlInterval = map[Interval]string{
	Min1: "1m", Min5: "5m", Min15: "15m", Min30: "30m",
	Hour1: "1h", Hour4: "4h", Day1: "1d", Week1: "1w",
}

// Intervals lists the bar sizes the venue serves that the panel uses.
func (h *Hyperliquid) Intervals() []Interval {
	return []Interval{Min1, Min5, Min15, Min30, Hour1, Hour4, Day1, Week1}
}

func (h *Hyperliquid) coin(symbol string) string {
	return h.dex + ":" + strings.ToUpper(strings.TrimSpace(symbol))
}

// hlCandle is one bar as the API sends it. Both times are declared: the open
// is "t" and the close "T", and encoding/json, which also matches keys
// case-insensitively, would otherwise write the close over the open.
type hlCandle struct {
	Open   int64  `json:"t"`
	Close  int64  `json:"T"`
	O      string `json:"o"`
	H      string `json:"h"`
	L      string `json:"l"`
	C      string `json:"c"`
	V      string `json:"v"`
	Trades int    `json:"n"`
}

// Candles returns the bars in [start, end). One request covers any window:
// the venue holds no more than one page of each interval.
func (h *Hyperliquid) Candles(ctx context.Context, symbol string, interval Interval, start, end time.Time) ([]Candle, error) {
	native, ok := hlInterval[interval]
	if !ok {
		return nil, fmt.Errorf("%q periyodu desteklenmiyor", interval)
	}
	if end.IsZero() {
		end = time.Now()
	}
	req := map[string]any{"type": "candleSnapshot", "req": map[string]any{
		"coin": h.coin(symbol), "interval": native,
		"startTime": start.UnixMilli(), "endTime": end.UnixMilli(),
	}}
	var raw []hlCandle
	if err := h.post(ctx, req, &raw); err != nil {
		return nil, fmt.Errorf("candleSnapshot %s: %w", symbol, err)
	}
	out := make([]Candle, 0, len(raw))
	for _, r := range raw {
		t := time.UnixMilli(r.Open).UTC()
		if t.Before(start) || !t.Before(end) {
			continue
		}
		c := Candle{Time: t}
		var err error
		for _, f := range []struct {
			dst *float64
			src string
		}{{&c.Open, r.O}, {&c.High, r.H}, {&c.Low, r.L}, {&c.Close, r.C}, {&c.Volume, r.V}} {
			if *f.dst, err = strconv.ParseFloat(f.src, 64); err != nil {
				break
			}
		}
		if err != nil {
			continue
		}
		out = append(out, c)
	}
	return out, nil
}

// Quote is the market's mid price now. The venue publishes no day of the
// broker's kind, so the day's open and range are left to the candles.
func (h *Hyperliquid) Quote(ctx context.Context, symbol string) (Quote, error) {
	mids, err := h.allMids(ctx)
	if err != nil {
		return Quote{}, err
	}
	v, ok := mids[h.coin(symbol)]
	if !ok {
		return Quote{}, fmt.Errorf("%s Hyperliquid'de yok", symbol)
	}
	p, err := strconv.ParseFloat(v, 64)
	if err != nil || p <= 0 {
		return Quote{}, fmt.Errorf("%s fiyatı okunamadı: %q", symbol, v)
	}
	return Quote{Price: p, Time: time.Now().UTC()}, nil
}

// allMids is every market's mid in one request, kept a few seconds: the
// poller asks for each symbol in turn and one answer serves them all.
func (h *Hyperliquid) allMids(ctx context.Context) (map[string]string, error) {
	h.mu.Lock()
	if h.mids != nil && time.Since(h.midsAt) < h.midsTTL {
		m := h.mids
		h.mu.Unlock()
		return m, nil
	}
	h.mu.Unlock()
	var mids map[string]string
	if err := h.post(ctx, map[string]any{"type": "allMids", "dex": h.dex}, &mids); err != nil {
		return nil, fmt.Errorf("allMids: %w", err)
	}
	h.mu.Lock()
	h.mids, h.midsAt = mids, time.Now()
	h.mu.Unlock()
	return mids, nil
}

func (h *Hyperliquid) post(ctx context.Context, body any, out any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.base+"/info", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("http %d: %s", resp.StatusCode, snippet(data))
	}
	return json.Unmarshal(data, out)
}
