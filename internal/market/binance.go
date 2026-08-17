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
	"time"
)

// binanceMaxLimit is the largest page size the klines endpoint accepts.
const binanceMaxLimit = 1000

// Binance reads spot klines from the public REST API. No API key is involved:
// market data endpoints are unauthenticated and this client never places orders.
type Binance struct {
	hc   *http.Client
	base string
}

// NewBinance returns a provider backed by api.binance.com.
func NewBinance(hc *http.Client) *Binance {
	return &Binance{hc: hc, base: "https://api.binance.com"}
}

// Name identifies the provider in symbol references.
func (b *Binance) Name() string { return "binance" }

var quoteAssets = []string{"USDT", "USDC", "FDUSD", "BTC", "ETH", "TRY", "EUR", "BNB"}

// Supports claims bare symbols that look like spot pairs, e.g. BTCUSDT.
func (b *Binance) Supports(symbol string) bool {
	s := strings.ToUpper(symbol)
	if strings.ContainsAny(s, "=-^./") {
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
	Min1: "1m", Min5: "5m", Min15: "15m", Min30: "30m",
	Hour1: "1h", Hour4: "4h", Day1: "1d", Week1: "1w",
}

// Candles pages through the klines endpoint until it covers [start, end).
func (b *Binance) Candles(ctx context.Context, symbol string, interval Interval, start, end time.Time) ([]Candle, error) {
	native, ok := binanceInterval[interval]
	if !ok {
		return nil, fmt.Errorf("interval %q not supported", interval)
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
		cursor = next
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.base+"/api/v3/klines?"+q.Encode(), nil)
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
