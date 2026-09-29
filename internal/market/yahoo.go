package market

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Yahoo reads candles from the public Yahoo Finance chart endpoint. It covers
// forex (EURUSD=X), commodity futures (GC=F), indices (^GSPC) and equities.
type Yahoo struct {
	hc   *http.Client
	base string
}

// yahooUserAgent is browser-like because Yahoo answers 429 without one.
const yahooUserAgent = "Mozilla/5.0 (compatible; trader/1.0)"

// NewYahoo returns a provider backed by query1.finance.yahoo.com.
func NewYahoo(hc *http.Client) *Yahoo {
	return &Yahoo{hc: hc, base: "https://query1.finance.yahoo.com"}
}

// Name identifies the provider in symbol references.
func (y *Yahoo) Name() string { return "yahoo" }

// Supports claims every symbol: Yahoo is the registry's fallback provider.
func (y *Yahoo) Supports(string) bool { return true }

// Intervals lists the bar sizes Yahoo serves. It has no 4-hour bar, which is
// why the panel asks per symbol rather than offering one global list.
func (y *Yahoo) Intervals() []Interval {
	return []Interval{Min1, Min5, Min15, Min30, Hour1, Day1, Week1}
}

var yahooInterval = map[Interval]string{
	Min1: "1m", Min5: "5m", Min15: "15m", Min30: "30m",
	Hour1: "60m", Day1: "1d", Week1: "1wk",
}

// yahooMaxRange caps how far back each interval may be requested. Yahoo rejects
// (or silently truncates) intraday requests beyond its 60 and 730 day windows.
//
// The caps sit one day inside those limits. Yahoo measures "the last 60 days"
// against its own clock, so a window of exactly 60 days by ours is refused with
// a 422 and the chart comes back empty; one day of margin absorbs the skew. One
// minute bars keep 7 days: that is already inside Yahoo's 8 day per-request cap.
var yahooMaxRange = map[Interval]time.Duration{
	Min1:  7 * 24 * time.Hour,
	Min5:  59 * 24 * time.Hour,
	Min15: 59 * 24 * time.Hour,
	Min30: 59 * 24 * time.Hour,
	Hour1: 729 * 24 * time.Hour,
}

type yahooResponse struct {
	Chart struct {
		Result []struct {
			Timestamp  []int64 `json:"timestamp"`
			Indicators struct {
				Quote []struct {
					Open   []*float64 `json:"open"`
					High   []*float64 `json:"high"`
					Low    []*float64 `json:"low"`
					Close  []*float64 `json:"close"`
					Volume []*float64 `json:"volume"`
				} `json:"quote"`
			} `json:"indicators"`
		} `json:"result"`
		Error *struct {
			Code        string `json:"code"`
			Description string `json:"description"`
		} `json:"error"`
	} `json:"chart"`
}

// Candles fetches the requested window in one call; Yahoo returns whole series
// rather than pages.
func (y *Yahoo) Candles(ctx context.Context, symbol string, interval Interval, start, end time.Time) ([]Candle, error) {
	native, ok := yahooInterval[interval]
	if !ok {
		return nil, fmt.Errorf("Yahoo %q periyodunu sunmuyor", interval)
	}
	if end.IsZero() {
		end = time.Now().UTC()
	}
	if max, ok := yahooMaxRange[interval]; ok {
		if earliest := end.Add(-max); start.Before(earliest) {
			start = earliest
		}
	}

	q := url.Values{}
	q.Set("interval", native)
	q.Set("period1", strconv.FormatInt(start.Unix(), 10))
	q.Set("period2", strconv.FormatInt(end.Unix(), 10))
	u := y.base + "/v8/finance/chart/" + url.PathEscape(symbol) + "?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", yahooUserAgent)
	resp, err := y.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}

	var yr yahooResponse
	if err := json.Unmarshal(body, &yr); err != nil {
		return nil, fmt.Errorf("chart %s: http %d: %s", symbol, resp.StatusCode, snippet(body))
	}
	if e := yr.Chart.Error; e != nil {
		return nil, fmt.Errorf("chart %s: %s: %s", symbol, e.Code, e.Description)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("chart %s: http %d", symbol, resp.StatusCode)
	}
	if len(yr.Chart.Result) == 0 || len(yr.Chart.Result[0].Indicators.Quote) == 0 {
		return nil, nil
	}

	res := yr.Chart.Result[0]
	qt := res.Indicators.Quote[0]
	out := make([]Candle, 0, len(res.Timestamp))
	for i, ts := range res.Timestamp {
		// Yahoo pads its arrays with nulls for bars with no trades.
		o, hi := at(qt.Open, i), at(qt.High, i)
		lo, cl := at(qt.Low, i), at(qt.Close, i)
		if o == nil || hi == nil || lo == nil || cl == nil {
			continue
		}
		c := Candle{Time: time.Unix(ts, 0).UTC(), Open: *o, High: *hi, Low: *lo, Close: *cl}
		if v := at(qt.Volume, i); v != nil {
			c.Volume = *v
		}
		out = append(out, c)
	}
	return snapToGrid(out, interval), nil
}

// snapToGrid puts candle timestamps back on the series' own grid.
//
// Yahoo stamps a period that is still forming with the current quote time
// rather than the period's start. Polling the same day repeatedly therefore
// yields a new "daily" bar every few minutes: the cache fills with copies of a
// single bar, the chart grows a cluster of false candles at its right edge, and
// the previous close — which the change percentage is measured against —
// becomes a price from minutes ago instead of yesterday's.
//
// The grid is anchored on the first bar rather than on midnight, because Yahoo
// places daily bars at the exchange's opening time (04:00 UTC for metals
// futures); a fixed UTC grid would shift every one of them.
func snapToGrid(cs []Candle, iv Interval) []Candle {
	if len(cs) < 2 {
		return cs
	}
	step := int64(iv.Duration() / time.Second)
	if step <= 0 {
		return cs
	}
	anchor := cs[0].Time.Unix()

	out := cs[:0]
	for _, c := range cs {
		if sec := c.Time.Unix(); sec >= anchor {
			c.Time = time.Unix(anchor+(sec-anchor)/step*step, 0).UTC()
		}
		// A later reading of the same period replaces the earlier one: it is the
		// same bar, simply further along.
		if n := len(out); n > 0 && out[n-1].Time.Equal(c.Time) {
			out[n-1] = c
			continue
		}
		out = append(out, c)
	}
	return out
}

func at(s []*float64, i int) *float64 {
	if i < len(s) {
		return s[i]
	}
	return nil
}
