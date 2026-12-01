package market

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Quote is an instrument's current state as the provider itself reports it.
//
// It is deliberately not derived from candles. A provider publishes the
// reference price its own change figures are measured against, and for futures
// that is the prior settlement rather than the previous bar's close: rebuilding
// it from the series produced a number that disagreed with every other screen.
type Quote struct {
	Symbol    string
	Price     float64
	Open      float64
	High      float64
	Low       float64
	PrevClose float64
	Volume    float64
	Time      time.Time
}

// Quoter is implemented by providers that can report a full quote in one call.
type Quoter interface {
	Quote(ctx context.Context, symbol string) (Quote, error)
}

// Quote returns the provider's own quote for a symbol reference.
func (r *Registry) Quote(ctx context.Context, ref string) (Quote, error) {
	p, sym, err := r.Resolve(ref)
	if err != nil {
		return Quote{}, err
	}
	q, ok := p.(Quoter)
	if !ok {
		return Quote{}, fmt.Errorf("%s kotasyon uçu sunmuyor", p.Name())
	}
	out, err := q.Quote(ctx, sym)
	if err != nil {
		return Quote{}, fmt.Errorf("%s: %w", p.Name(), err)
	}
	out.Symbol = p.Name() + ":" + sym
	return out, nil
}

// yahooMeta is the summary block Yahoo returns alongside the candles.
type yahooMeta struct {
	RegularMarketPrice   float64 `json:"regularMarketPrice"`
	ChartPreviousClose   float64 `json:"chartPreviousClose"`
	PreviousClose        float64 `json:"previousClose"`
	RegularMarketDayHigh float64 `json:"regularMarketDayHigh"`
	RegularMarketDayLow  float64 `json:"regularMarketDayLow"`
	RegularMarketVolume  float64 `json:"regularMarketVolume"`
	RegularMarketTime    int64   `json:"regularMarketTime"`
	// ExchangeTimezoneName is the IANA zone daily and weekly bars follow, e.g.
	// "Europe/London" for EURUSD=X and "America/New_York" for GC=F.
	ExchangeTimezoneName string `json:"exchangeTimezoneName"`
	CurrentTradingPeriod struct {
		Regular struct {
			Start int64 `json:"start"`
		} `json:"regular"`
	} `json:"currentTradingPeriod"`
}

// location resolves the exchange's zone. Without one the bars are taken as UTC,
// which is all the old fixed grid ever assumed.
func (m yahooMeta) location() *time.Location {
	if m.ExchangeTimezoneName != "" {
		if loc, err := time.LoadLocation(m.ExchangeTimezoneName); err == nil {
			return loc
		}
	}
	return time.UTC
}

// Quote reads the summary block from the chart endpoint. One request replaces
// the pair the poller used to make — a price lookup and a day of candles — and
// carries the day's own high, low and reference close with it.
func (y *Yahoo) Quote(ctx context.Context, symbol string) (Quote, error) {
	q := url.Values{}
	q.Set("interval", "1d")
	// One day, not more: chartPreviousClose is the close before the range's
	// first bar, so over one day it is the previous session's close (for a
	// future, its settlement) — the reference Yahoo's own change uses. Over
	// five days it was the close a week back, and every change read weekly.
	q.Set("range", "1d")
	u := y.base + "/v8/finance/chart/" + url.PathEscape(symbol) + "?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return Quote{}, err
	}
	req.Header.Set("User-Agent", yahooUserAgent)
	resp, err := y.hc.Do(req)
	if err != nil {
		return Quote{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return Quote{}, err
	}

	var parsed struct {
		Chart struct {
			Result []struct {
				Meta       yahooMeta `json:"meta"`
				Indicators struct {
					Quote []struct {
						Open []*float64 `json:"open"`
					} `json:"quote"`
				} `json:"indicators"`
			} `json:"result"`
			Error *struct {
				Description string `json:"description"`
			} `json:"error"`
		} `json:"chart"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return Quote{}, fmt.Errorf("kotasyon %s: http %d: %s", symbol, resp.StatusCode, snippet(body))
	}
	if e := parsed.Chart.Error; e != nil {
		return Quote{}, fmt.Errorf("kotasyon %s: %s", symbol, e.Description)
	}
	if len(parsed.Chart.Result) == 0 {
		return Quote{}, fmt.Errorf("kotasyon %s: veri yok", symbol)
	}

	res := parsed.Chart.Result[0]
	m := res.Meta
	if m.RegularMarketPrice <= 0 {
		return Quote{}, fmt.Errorf("kotasyon %s: fiyat yok", symbol)
	}
	out := Quote{
		Price:     m.RegularMarketPrice,
		High:      m.RegularMarketDayHigh,
		Low:       m.RegularMarketDayLow,
		Volume:    m.RegularMarketVolume,
		PrevClose: m.ChartPreviousClose,
		Time:      time.Unix(m.RegularMarketTime, 0).UTC(),
	}
	if out.PrevClose == 0 {
		out.PrevClose = m.PreviousClose
	}
	// The day's one bar carries its open. Without it the previous close, the
	// reference the change is measured from, stands in.
	out.Open = out.PrevClose
	if qs := res.Indicators.Quote; len(qs) > 0 && len(qs[0].Open) > 0 {
		if o := qs[0].Open[len(qs[0].Open)-1]; o != nil && *o > 0 {
			out.Open = *o
		}
	}
	if m.RegularMarketTime == 0 {
		out.Time = time.Now().UTC()
	}
	return out, nil
}
