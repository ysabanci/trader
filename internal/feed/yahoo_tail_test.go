package feed

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"trader/internal/market"
)

// yahooEmu answers the chart endpoint the way Yahoo does for EURUSD=X daily
// bars, so the real provider can be driven through the feed offline:
//
//   - one bar per London day that has traded, stamped at London midnight
//     (23:00 UTC in summer), for every day overlapping [period1, period2) —
//     including the one holding period1, which starts before it;
//   - the bar of the day still forming lags the market a little;
//   - then a live reading stamped with the last trade time, whose OHLC is a
//     reading and not the day's.
//
// The market trades from Sunday 23:00 UTC to Friday 21:00 UTC.
type yahooEmu struct {
	mu  sync.Mutex
	now time.Time
}

var london = mustZone("Europe/London")

func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

func (e *yahooEmu) set(t time.Time) { e.mu.Lock(); e.now = t; e.mu.Unlock() }
func (e *yahooEmu) clock() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.now
}

// emuPrice is the market's price at minute t: deterministic, and different
// enough from one minute to the next that a stale close is visible.
func emuPrice(t time.Time) float64 {
	m := t.Unix() / 60
	return 1.1 + float64(m%997)/1e5
}

func trading(t time.Time) bool {
	switch t.Weekday() {
	case time.Saturday:
		return false
	case time.Sunday:
		return t.Hour() >= 23
	case time.Friday:
		return t.Hour() < 21
	}
	return true
}

// lastTrade is the start of the last minute that traded before now.
func lastTrade(now time.Time) time.Time {
	t := now.Add(-time.Second).Truncate(time.Minute)
	for !trading(t) {
		t = t.Add(-time.Minute)
	}
	return t
}

func londonDay(t time.Time) time.Time {
	y, m, d := t.In(london).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, london)
}

type emuRow struct {
	t          time.Time
	o, h, l, c float64
}

// aggregate is the OHLC of the minutes traded in [from, to).
func aggregate(from, to time.Time) (emuRow, bool) {
	var r emuRow
	ok := false
	for t := from; t.Before(to); t = t.Add(time.Minute) {
		if !trading(t) {
			continue
		}
		p := emuPrice(t)
		if !ok {
			r = emuRow{t: from, o: p, h: p, l: p, c: p}
			ok = true
			continue
		}
		r.h, r.l, r.c = max(r.h, p), min(r.l, p), p
	}
	return r, ok
}

func (e *yahooEmu) RoundTrip(req *http.Request) (*http.Response, error) {
	q := req.URL.Query()
	p1, _ := strconv.ParseInt(q.Get("period1"), 10, 64)
	p2, _ := strconv.ParseInt(q.Get("period2"), 10, 64)
	period1, period2 := time.Unix(p1, 0), time.Unix(p2, 0)
	now := e.clock()
	last := lastTrade(now)

	var rows []emuRow
	for d := londonDay(period1); d.Before(period2); d = d.AddDate(0, 0, 1) {
		upto := d.AddDate(0, 0, 1)
		if upto.After(now) {
			upto = now.Add(-20 * time.Minute) // the forming day's bar lags
		}
		if r, ok := aggregate(d, upto); ok {
			rows = append(rows, r)
		}
	}
	if !last.Before(period1) && last.Before(period2) {
		o, c := emuPrice(last.Add(-time.Minute)), emuPrice(last)
		rows = append(rows, emuRow{t: last, o: o, h: max(o, c), l: min(o, c), c: c})
	}

	var ts []int64
	var o, h, l, c, v []float64
	for _, r := range rows {
		ts = append(ts, r.t.Unix())
		o, h, l, c, v = append(o, r.o), append(h, r.h), append(l, r.l), append(c, r.c), append(v, 0)
	}
	body, _ := json.Marshal(map[string]any{"chart": map[string]any{
		"result": []any{map[string]any{
			"meta": map[string]any{
				"exchangeTimezoneName": "Europe/London",
				"regularMarketTime":    last.Unix(),
			},
			"timestamp": ts,
			"indicators": map[string]any{"quote": []any{map[string]any{
				"open": o, "high": h, "low": l, "close": c, "volume": v,
			}}},
		}},
		"error": nil,
	}})
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(body)),
		Request:    req,
	}, nil
}

func newYahooFeed(t *testing.T) (*Feed, *yahooEmu) {
	t.Helper()
	emu := &yahooEmu{}
	y := market.NewYahoo(&http.Client{Transport: emu})
	f, _ := newFeed(t, y)
	f.now = emu.clock
	return f, emu
}

// load asks for the last 30 days of Yahoo's own daily bars and waits for any
// background refresh to land. (The chart's daily EURUSD is built on the
// broker's day from hourly bars — see Candles; Yahoo's own days are what
// stand beyond that, and what this cache keeps.)
func load(t *testing.T, f *Feed, emu *yahooEmu, now time.Time) {
	t.Helper()
	emu.set(now)
	if _, err := f.candles(context.Background(), "yahoo:EURUSD=X", market.Day1, now.AddDate(0, 0, -30), now); err != nil {
		t.Fatal(err)
	}
	f.tailWG.Wait()
}

// checkOnePerLondonDay fails unless every cached bar sits at London midnight
// and no London day has two of them, and returns the bars.
func checkOnePerLondonDay(t *testing.T, f *Feed, from, to time.Time) []market.Candle {
	t.Helper()
	cs, err := f.Store.GetCandles("yahoo", "EURUSD=X", market.Day1, from, to)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, c := range cs {
		lt := c.Time.In(london)
		if lt.Hour() != 0 || lt.Minute() != 0 {
			t.Errorf("bar Londra gece yarısında değil: %v", c.Time)
		}
		day := lt.Format("2006-01-02")
		if seen[day] {
			t.Errorf("%s Londra günü için birden fazla bar var", day)
		}
		seen[day] = true
	}
	return cs
}

// TestYahooFormingDayIsRefreshedNotDuplicated is the live failure: the first
// load stored the forming day at 23:00 UTC and marked it covered, then every
// tail refresh began at 00:00 UTC, dropped that bar as before the window and
// wrote Yahoo's live reading beside it — a second bar for the same day, while
// the real one froze at its first value.
func TestYahooFormingDayIsRefreshedNotDuplicated(t *testing.T) {
	f, emu := newYahooFeed(t)
	day := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC) // Salı

	for _, hm := range [][2]int{{10, 0}, {11, 16}, {14, 0}} {
		load(t, f, emu, day.Add(time.Duration(hm[0])*time.Hour+time.Duration(hm[1])*time.Minute))
	}

	cs := checkOnePerLondonDay(t, f, day.AddDate(0, 0, -31), day.AddDate(0, 0, 1))
	if len(cs) == 0 {
		t.Fatal("önbellek boş")
	}
	last := cs[len(cs)-1]
	if want := time.Date(2026, 9, 28, 23, 0, 0, 0, time.UTC); !last.Time.Equal(want) {
		t.Fatalf("son bar %v, beklenen %v", last.Time, want)
	}
	now := day.Add(14 * time.Hour)
	if want := emuPrice(lastTrade(now)); last.Close != want {
		t.Errorf("oluşan günün kapanışı %v, beklenen en son okuma %v", last.Close, want)
	}
	if want := emuPrice(time.Date(2026, 9, 28, 23, 0, 0, 0, time.UTC)); last.Open != want {
		t.Errorf("oluşan günün açılışı %v, beklenen günün açılışı %v", last.Open, want)
	}
}

// TestYahooFridayCloseLandsOverTheWeekend: Friday's bar was stored mid-session;
// the refresh on Saturday must give it the final close rather than leave it at
// the midday reading.
func TestYahooFridayCloseLandsOverTheWeekend(t *testing.T) {
	f, emu := newYahooFeed(t)
	fri := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)

	load(t, f, emu, fri.Add(14*time.Hour))
	load(t, f, emu, fri.AddDate(0, 0, 1).Add(10*time.Hour)) // Cumartesi
	load(t, f, emu, fri.AddDate(0, 0, 2).Add(12*time.Hour)) // Pazar, piyasa kapalı

	cs := checkOnePerLondonDay(t, f, fri.AddDate(0, 0, -31), fri.AddDate(0, 0, 3))
	last := cs[len(cs)-1]
	if want := time.Date(2026, 10, 1, 23, 0, 0, 0, time.UTC); !last.Time.Equal(want) {
		t.Fatalf("son bar %v, beklenen cuma %v", last.Time, want)
	}
	if want := emuPrice(time.Date(2026, 10, 2, 20, 59, 0, 0, time.UTC)); last.Close != want {
		t.Errorf("cuma kapanışı %v, beklenen son işlem %v", last.Close, want)
	}
}
