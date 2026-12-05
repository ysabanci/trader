package market

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// binanceMaxLimit is the largest page size the klines endpoint accepts.
const binanceMaxLimit = 1000

// Binance reads klines from the public REST API — the spot market, or the
// USDⓈ-M futures market (see NewBinanceFutures). No API key is involved:
// market data endpoints are unauthenticated and this client never places orders.
type Binance struct {
	hc   *http.Client
	base string
	name string // "binance" (spot) or "binancef" (futures)
	api  string // "/api/v3" or "/fapi/v1"
	ivs  []Interval

	mu    sync.RWMutex
	pairs map[string]bool // real symbols, loaded by Warm
}

// NewBinance returns a provider backed by api.binance.com.
func NewBinance(hc *http.Client) *Binance {
	return &Binance{hc: hc, base: "https://api.binance.com", name: "binance", api: "/api/v3",
		ivs: []Interval{Sec1, Min1, Min5, Min15, Min30, Hour1, Hour4, Day1, Week1}}
}

// NewBinanceFutures returns a provider backed by fapi.binance.com, Binance's
// USDⓈ-M perpetuals. It is here for what spot does not carry: XAUUSDT, a
// perpetual on spot gold whose index is spot XAU and which trades within a
// dollar of it in real time — where Yahoo's GC=F is the COMEX future, a
// percent above spot and ten minutes late, and PAXG a token half a percent
// under it (measured 2026-12-04). Silver, oil and gas come the same way.
// Futures have no one-second bars.
func NewBinanceFutures(hc *http.Client) *Binance {
	return &Binance{hc: hc, base: "https://fapi.binance.com", name: "binancef", api: "/fapi/v1",
		ivs: []Interval{Min1, Min5, Min15, Min30, Hour1, Hour4, Day1, Week1}}
}

// Name identifies the provider in symbol references.
func (b *Binance) Name() string { return b.name }

// Futures reports whether this is the futures market.
func (b *Binance) Futures() bool { return b.name == "binancef" }

// Intervals lists the bar sizes this market serves.
func (b *Binance) Intervals() []Interval { return b.ivs }

// Warm loads the real spot symbol list so routing is a lookup rather than a
// guess. USDTRY, for one, ends in a quote asset Binance uses but is not a pair
// it lists; only the real list can tell the two apart.
func (b *Binance) Warm(ctx context.Context) error {
	info := b.base + b.api + "/exchangeInfo"
	if !b.Futures() {
		info += "?permissions=SPOT"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info, nil)
	if err != nil {
		return err
	}
	resp, err := b.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("exchangeInfo: http %d: %s", resp.StatusCode, snippet(body))
	}
	var list struct {
		Symbols []struct {
			Symbol       string `json:"symbol"`
			Status       string `json:"status"`
			ContractType string `json:"contractType"`
		} `json:"symbols"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return fmt.Errorf("exchangeInfo: %w", err)
	}
	pairs := make(map[string]bool, len(list.Symbols))
	for _, s := range list.Symbols {
		// Futures: perpetuals only — a dated contract (BTCUSDT_261226) expires.
		if s.Status == "TRADING" && (!b.Futures() || s.ContractType == "PERPETUAL" || s.ContractType == "TRADIFI_PERPETUAL") {
			pairs[strings.ToUpper(s.Symbol)] = true
		}
	}
	if len(pairs) == 0 {
		return fmt.Errorf("exchangeInfo: işlem gören sembol yok")
	}
	b.mu.Lock()
	b.pairs = pairs
	b.mu.Unlock()
	return nil
}

var quoteAssets = []string{"USDT", "USDC", "FDUSD", "BTC", "ETH", "TRY", "EUR", "BNB"}

// Supports reports whether a bare symbol is a Binance spot pair. Once Warm has
// loaded the real list this is exact; before that, or if the load failed, it
// falls back to the quote-asset suffix heuristic.
func (b *Binance) Supports(symbol string) bool {
	s := strings.ToUpper(symbol)
	if strings.ContainsAny(s, "=-^./") {
		return false
	}
	b.mu.RLock()
	pairs := b.pairs
	b.mu.RUnlock()
	if pairs != nil {
		return pairs[s]
	}
	// Futures are only ever reached by name ("binancef:XAUUSDT"): guessing
	// would hand spot's bare pairs to the futures market.
	if b.Futures() {
		return false
	}
	for _, q := range quoteAssets {
		if len(s) > len(q) && strings.HasSuffix(s, q) {
			return true
		}
	}
	return false
}

var binanceInterval = map[Interval]string{
	Sec1: "1s", Min1: "1m", Min5: "5m", Min15: "15m", Min30: "30m",
	Hour1: "1h", Hour4: "4h", Day1: "1d", Week1: "1w",
}

// Candles pages through the klines endpoint until it covers [start, end).
func (b *Binance) Candles(ctx context.Context, symbol string, interval Interval, start, end time.Time) ([]Candle, error) {
	native, ok := binanceInterval[interval]
	if !ok || (b.Futures() && interval == Sec1) {
		return nil, fmt.Errorf("%q periyodu desteklenmiyor", interval)
	}
	if d := interval.Duration(); d > 0 && !start.IsZero() && !end.IsZero() &&
		end.Sub(start) > time.Duration(binanceMaxLimit)*d {
		return b.pages(ctx, strings.ToUpper(symbol), native, d, start, end)
	}
	var out []Candle
	cursor := start
	for {
		page, err := b.page(ctx, strings.ToUpper(symbol), native, cursor, end)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			break
		}
		out = append(out, page...)
		next := page[len(page)-1].Time.Add(interval.Duration())
		// A short page means the server ran out of data, not out of room.
		if len(page) < binanceMaxLimit || !next.Before(end) {
			break
		}
		// A page that does not carry the cursor forward would be requested again
		// with the same arguments, forever. That needs a server ignoring
		// startTime or replaying stale bars, but the cost of it happening is an
		// unkillable loop hammering the endpoint until the address is banned.
		if !next.After(cursor) {
			return nil, fmt.Errorf("klines %s: sayfalama ilerlemiyor (%s)", symbol, next.UTC().Format(time.RFC3339))
		}
		cursor = next
	}
	return out, nil
}

// binancePagesAtOnce is how many pages of a long window are asked for
// together. One page is about 0.35–0.85 s from the server (measured
// 2026-12-05), so sixteen days of 5-minute bars, five pages, took 4–6 s one
// after another in front of a chart switch. A page weighs 2 of the 6000 an
// address may spend a minute.
const binancePagesAtOnce = 4

// pages reads a window of more than one page with several requests at once.
// The pages are laid out in time — binanceMaxLimit bars each, so none can be
// cut short by the limit — rather than each starting where the last ended.
func (b *Binance) pages(ctx context.Context, symbol, native string, d time.Duration, start, end time.Time) ([]Candle, error) {
	span := time.Duration(binanceMaxLimit) * d
	var froms []time.Time
	for t := start; t.Before(end); t = t.Add(span) {
		froms = append(froms, t)
	}
	got := make([][]Candle, len(froms))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		mu    sync.Mutex
		first error
		wg    sync.WaitGroup
	)
	sem := make(chan struct{}, binancePagesAtOnce)
	for i, from := range froms {
		to := from.Add(span)
		if to.After(end) {
			to = end
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			// endTime is inclusive: each page stops a millisecond short of
			// where the next one starts.
			page, err := b.page(ctx, symbol, native, from, to.Add(-time.Millisecond))
			if err != nil {
				mu.Lock()
				if first == nil {
					first = err
				}
				mu.Unlock()
				cancel()
				return
			}
			// Only the page's own span is kept: a server ignoring startTime
			// would otherwise hand every page the same bars.
			for _, c := range page {
				if !c.Time.Before(from) && c.Time.Before(to) {
					got[i] = append(got[i], c)
				}
			}
		}()
	}
	wg.Wait()
	if first == nil {
		first = ctx.Err()
	}
	if first != nil {
		return nil, first
	}
	var out []Candle
	for _, page := range got {
		out = append(out, page...)
	}
	return out, nil
}

func (b *Binance) page(ctx context.Context, symbol, interval string, start, end time.Time) ([]Candle, error) {
	q := url.Values{}
	q.Set("symbol", symbol)
	q.Set("interval", interval)
	q.Set("limit", strconv.Itoa(binanceMaxLimit))
	if !start.IsZero() {
		q.Set("startTime", strconv.FormatInt(start.UnixMilli(), 10))
	}
	if !end.IsZero() {
		q.Set("endTime", strconv.FormatInt(end.UnixMilli(), 10))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.base+b.api+"/klines?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := b.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("klines %s: http %d: %s", symbol, resp.StatusCode, snippet(body))
	}
	// Each kline is a heterogeneous array: [openTime, o, h, l, c, v, ...].
	var raw [][]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("klines %s: %w", symbol, err)
	}
	out := make([]Candle, 0, len(raw))
	for _, row := range raw {
		if len(row) < 6 {
			continue
		}
		ms, err := jsonInt(row[0])
		if err != nil {
			continue
		}
		c := Candle{Time: time.UnixMilli(ms).UTC()}
		vals := [...]*float64{&c.Open, &c.High, &c.Low, &c.Close, &c.Volume}
		for i, dst := range vals {
			if *dst, err = jsonFloat(row[i+1]); err != nil {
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

func jsonInt(r json.RawMessage) (int64, error) {
	var n int64
	err := json.Unmarshal(r, &n)
	return n, err
}

// jsonFloat parses a number that Binance encodes as a quoted string.
func jsonFloat(r json.RawMessage) (float64, error) {
	var s string
	if err := json.Unmarshal(r, &s); err == nil {
		return strconv.ParseFloat(s, 64)
	}
	var f float64
	err := json.Unmarshal(r, &f)
	return f, err
}

func snippet(b []byte) string {
	const max = 200
	s := strings.TrimSpace(string(b))
	if len(s) > max {
		return s[:max] + "…"
	}
	return s
}
