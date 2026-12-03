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
	_ "time/tzdata" // exchange zones must resolve on a host without zoneinfo
)

// Yahoo reads candles from the public Yahoo Finance chart endpoint. It covers
// forex (EURUSD=X), commodity futures (GC=F), indices (^GSPC) and equities.
type Yahoo struct {
	hc   *http.Client
	base string
	now  func() time.Time // Yahoo's intraday limits count back from now; replaced in tests
}

// yahooUserAgent is browser-like because Yahoo answers 429 without one.
const yahooUserAgent = "Mozilla/5.0 (compatible; trader/1.0)"

// NewYahoo returns a provider backed by query1.finance.yahoo.com.
func NewYahoo(hc *http.Client) *Yahoo {
	return &Yahoo{hc: hc, base: "https://query1.finance.yahoo.com", now: time.Now}
}

// Name identifies the provider in symbol references.
func (y *Yahoo) Name() string { return "yahoo" }

// futuresDelay is how late Yahoo's futures can be. CME licensing puts the
// public feed ten minutes behind; measured, it runs later than that at times,
// so the margin is doubled. Gold opened after a while came back with a 91-minute
// hole in its 1m bars and a 15m bar holding one price where the market had
// moved ten dollars — both cached as final from a source still catching up.
const futuresDelay = 20 * time.Minute

// Delay reports how late Yahoo publishes a symbol.
func (y *Yahoo) Delay(symbol string) time.Duration {
	if strings.HasSuffix(strings.ToUpper(symbol), "=F") {
		return futuresDelay
	}
	return 0
}

// Supports claims every symbol: Yahoo is the registry's fallback provider.
func (y *Yahoo) Supports(string) bool { return true }

// Intervals lists the bar sizes served for Yahoo symbols. Yahoo itself has no
// 4-hour bar; it is built here from hourly ones (see hour4).
func (y *Yahoo) Intervals() []Interval {
	return []Interval{Min1, Min5, Min15, Min30, Hour1, Hour4, Day1, Week1}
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
			Meta       yahooMeta `json:"meta"`
			Timestamp  []int64   `json:"timestamp"`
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
	if interval == Hour4 {
		// The hourly window is widened to whole 4h buckets at both ends. The
		// feed asks for windows that start and end anywhere, and a bucket built
		// from only some of its hours is stored as if it were the whole bar —
		// with the open or close of the wrong hour, never corrected.
		from := start.Truncate(4 * time.Hour)
		to := end
		if !end.IsZero() {
			if to = end.Truncate(4 * time.Hour); to.Before(end) {
				to = to.Add(4 * time.Hour)
			}
		}
		hourly, err := y.Candles(ctx, symbol, Hour1, from, to)
		if err != nil {
			return nil, err
		}
		return hour4(hourly), nil
	}
	native, ok := yahooInterval[interval]
	if !ok {
		return nil, fmt.Errorf("Yahoo %q periyodunu sunmuyor", interval)
	}
	now := time.Now
	if y.now != nil {
		now = y.now
	}
	if end.IsZero() {
		end = now().UTC()
	}
	// Yahoo keeps intraday bars for a window that ends now, not at the end of
	// the request: scrolling back asks for windows that end in the past, and
	// measuring the limit from there sent requests Yahoo refuses outright. Past
	// the window there is simply nothing, and that is the answer.
	if max, ok := yahooMaxRange[interval]; ok {
		if earliest := now().Add(-max); start.Before(earliest) {
			start = earliest
		}
		if !start.Before(end) {
			return nil, nil
		}
	}
	// Daily and weekly bars are placed from the bars Yahoo has already
	// finished, so a few whole periods before the window are always asked for:
	// a window that holds only the forming period would otherwise come back as
	// a lone live reading with nothing to say where its period starts.
	period1 := start
	switch interval {
	case Day1:
		period1 = start.AddDate(0, 0, -10)
	case Week1:
		period1 = start.AddDate(0, 0, -28)
	default:
		// Yahoo answers a window of only a minute or two with no bars at all,
		// although the bars exist. The feed asks for exactly that whenever it
		// tops up a series it already holds, and an empty answer is recorded as
		// "nothing traded here": the hole is never filled again and the chart
		// stops moving. A wider request costs a few rows, trimmed below.
		if min := yahooMinBars * interval.Duration(); end.Sub(period1) < min {
			period1 = end.Add(-min)
		}
	}

	q := url.Values{}
	q.Set("interval", native)
	q.Set("period1", strconv.FormatInt(period1.Unix(), 10))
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
	switch interval {
	case Day1, Week1:
		return sessionBars(out, interval, res.Meta, start), nil
	}
	return fromBar(snapToGrid(out, interval), interval, start), nil
}

// yahooMinBars is the narrowest intraday window, in bars, ever sent to Yahoo.
const yahooMinBars = 30

// fromBar drops the bars that ended before start, which a widened request
// brings back. The bar holding start stays: it is the one being topped up.
func fromBar(cs []Candle, iv Interval, start time.Time) []Candle {
	d := iv.Duration()
	i := 0
	for i < len(cs) && !cs[i].Time.Add(d).After(start) {
		i++
	}
	return cs[i:]
}

// sessionBars places daily and weekly bars on the exchange's own calendar and
// folds the live reading into the period it belongs to.
//
// Yahoo starts these periods at a local time of day in the exchange's zone:
// midnight in London for EURUSD=X, midnight in New York for GC=F, the opening
// bell for an equity. In UTC that moves by an hour twice a year, so no fixed
// step from any one bar can hold a series that crosses a clock change — it
// shifted the bars on one side of it by an hour, or pushed them back onto the
// previous date.
//
// The period still forming is not reported as a bar but as a reading stamped
// with regularMarketTime, off the grid. Depending on the window asked for it
// may also come alongside the bar that period already has. Either way it is
// one bar, and it is merged into it: the open is kept from the earlier row,
// because a reading's open is not the period's; high and low widen; the close
// is the newest; volume is the larger, since both count the same period.
//
// Bars before the period holding start are dropped: they were fetched only to
// learn the grid.
func sessionBars(cs []Candle, iv Interval, meta yahooMeta, start time.Time) []Candle {
	if len(cs) == 0 {
		return cs
	}
	loc := meta.location()
	minute := gridMinute(cs, loc, meta)
	weekly := iv == Week1
	from := periodStart(start, loc, minute, weekly)

	out := cs[:0]
	for _, c := range cs {
		c.Time = periodStart(c.Time, loc, minute, weekly)
		if c.Time.Before(from) {
			continue
		}
		if n := len(out); n > 0 && out[n-1].Time.Equal(c.Time) {
			prev := &out[n-1]
			prev.High = max(prev.High, c.High)
			prev.Low = min(prev.Low, c.Low)
			prev.Close = c.Close
			prev.Volume = max(prev.Volume, c.Volume)
			continue
		}
		out = append(out, c)
	}
	return out
}

// gridMinute is the local time of day, in minutes, at which the exchange's
// periods start. It is read from the bars Yahoo has already closed, the ones
// not stamped with the live market time; the most common value wins, so a
// stray row cannot move it. With no closed bar at all the current trading
// period's start stands in, and failing that local midnight, which is where
// Yahoo puts every non-equity market.
func gridMinute(cs []Candle, loc *time.Location, meta yahooMeta) int {
	count := map[int]int{}
	best, bestN := 0, 0
	for _, c := range cs {
		if meta.RegularMarketTime != 0 && c.Time.Unix() == meta.RegularMarketTime {
			continue
		}
		lt := c.Time.In(loc)
		m := lt.Hour()*60 + lt.Minute()
		count[m]++
		if count[m] > bestN {
			best, bestN = m, count[m]
		}
	}
	if bestN > 0 {
		return best
	}
	if s := meta.CurrentTradingPeriod.Regular.Start; s != 0 {
		lt := time.Unix(s, 0).In(loc)
		return lt.Hour()*60 + lt.Minute()
	}
	return 0
}

// periodStart returns the start of the day, or of the Monday-based week, that
// holds t, with periods beginning at minute past local midnight in loc.
func periodStart(t time.Time, loc *time.Location, minute int, weekly bool) time.Time {
	lt := t.In(loc)
	y, m, d := lt.Date()
	if weekly {
		d -= (int(lt.Weekday()) + 6) % 7 // back to Monday
	}
	s := time.Date(y, m, d, minute/60, minute%60, 0, 0, loc)
	if s.After(t) {
		// t falls before the period boundary of its own local date, so it
		// belongs to the period that started one step earlier.
		if weekly {
			d -= 7
		} else {
			d--
		}
		s = time.Date(y, m, d, minute/60, minute%60, 0, 0, loc)
	}
	return s.UTC()
}

// snapToGrid puts intraday candle timestamps back on the series' own grid.
// Daily and weekly bars go through sessionBars instead: their grid follows the
// exchange's clock, which a fixed step cannot.
//
// Yahoo stamps a period that is still forming with the current quote time
// rather than the period's start. Polling the same day repeatedly therefore
// yields a new "daily" bar every few minutes: the cache fills with copies of a
// single bar, the chart grows a cluster of false candles at its right edge, and
// the previous close — which the change percentage is measured against —
// becomes a price from minutes ago instead of yesterday's.
//
// The grid is anchored on the first bar rather than on the hour, because an
// exchange that opens at half past (09:30 in New York) puts every intraday bar
// of an hour or more on the half hour.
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
		// A later row of the same period is the same bar further along — and
		// usually a lone reading stamped off the grid, carrying only the price
		// at that moment (O=H=L=C). It is merged, not swapped in: the open stays
		// the period's, the high and low widen, the close is the newest, volume
		// the larger. Swapped, every bar still forming came out flat, its open
		// the last price — and so did the day's open read from it.
		if n := len(out); n > 0 && out[n-1].Time.Equal(c.Time) {
			prev := &out[n-1]
			prev.High = max(prev.High, c.High)
			prev.Low = min(prev.Low, c.Low)
			prev.Close = c.Close
			prev.Volume = max(prev.Volume, c.Volume)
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

// hour4 builds 4-hour bars from hourly ones on the UTC grid (00, 04, 08 …),
// the same grid Binance uses, so a 4h chart reads alike on both providers.
func hour4(hourly []Candle) []Candle {
	var out []Candle
	for _, c := range hourly {
		at := c.Time.Truncate(4 * time.Hour)
		if n := len(out); n > 0 && out[n-1].Time.Equal(at) {
			b := &out[n-1]
			b.High = max(b.High, c.High)
			b.Low = min(b.Low, c.Low)
			b.Close = c.Close
			b.Volume += c.Volume
			continue
		}
		c.Time = at
		out = append(out, c)
	}
	return out
}
