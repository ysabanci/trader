package market

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// The fixtures below follow the shape of real chart responses taken on
// 2026-09-29/30: the meta block with the exchange's zone and the live market
// time, then the rows. Daily and weekly rows sit at a local time of day in that
// zone, and the last row is a live reading stamped with regularMarketTime.

type yrow struct {
	t          time.Time
	o, h, l, c float64
	v          float64
	null       bool // Yahoo pads a bar with no trades with nulls
}

func utc(mo time.Month, d, h, m int) time.Time {
	return time.Date(2026, mo, d, h, m, 0, 0, time.UTC)
}

func chartJSON(t *testing.T, zone string, live time.Time, tradingStart time.Time, rows []yrow) []byte {
	t.Helper()
	meta := map[string]any{"exchangeTimezoneName": zone}
	if !live.IsZero() {
		meta["regularMarketTime"] = live.Unix()
	}
	if !tradingStart.IsZero() {
		meta["currentTradingPeriod"] = map[string]any{
			"regular": map[string]any{"start": tradingStart.Unix()},
		}
	}
	var ts []int64
	var o, h, l, c, v []*float64
	for _, r := range rows {
		ts = append(ts, r.t.Unix())
		if r.null {
			o, h, l, c, v = append(o, nil), append(h, nil), append(l, nil), append(c, nil), append(v, nil)
			continue
		}
		o, h, l, c, v = append(o, &r.o), append(h, &r.h), append(l, &r.l), append(c, &r.c), append(v, &r.v)
	}
	body, err := json.Marshal(map[string]any{"chart": map[string]any{
		"result": []any{map[string]any{
			"meta":      meta,
			"timestamp": ts,
			"indicators": map[string]any{"quote": []any{map[string]any{
				"open": o, "high": h, "low": l, "close": c, "volume": v,
			}}},
		}},
		"error": nil,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// serveChart answers every request with body and reports the period1 asked for.
func serveChart(t *testing.T, body []byte) (*Yahoo, *int64) {
	t.Helper()
	var period1 int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		period1, _ = strconv.ParseInt(r.URL.Query().Get("period1"), 10, 64)
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	y := NewYahoo(srv.Client())
	y.base = srv.URL
	return y, &period1
}

func flat(t time.Time, p float64) yrow { return yrow{t: t, o: p, h: p, l: p, c: p} }

func wantTimes(t *testing.T, got []Candle, want ...time.Time) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d bar bekleniyordu, %d geldi: %v", len(want), len(got), times(got))
	}
	for i := range want {
		if !got[i].Time.Equal(want[i]) {
			t.Fatalf("bar %d: %v, beklenen %v (hepsi: %v)", i,
				got[i].Time.Format("01-02 15:04"), want[i].Format("01-02 15:04"), times(got))
		}
	}
}

// TestYahooDailyKeepsLondonStampsAcrossDST: EURUSD=X's daily bars start at
// midnight in London, which is 00:00 UTC in winter and 23:00 UTC in summer. The
// old fixed 24 hour grid, anchored on the first bar, moved every bar on the
// other side of the clock change by an hour.
func TestYahooDailyKeepsLondonStampsAcrossDST(t *testing.T) {
	live := utc(3, 31, 10, 5)
	rows := []yrow{
		flat(utc(3, 25, 0, 0), 1.08),
		flat(utc(3, 26, 0, 0), 1.081),
		flat(utc(3, 27, 0, 0), 1.082),  // Cuma, GMT
		flat(utc(3, 29, 23, 0), 1.083), // Pazartesi, BST
		flat(utc(3, 30, 23, 0), 1.084),
		{t: live, o: 1.0845, h: 1.086, l: 1.084, c: 1.085},
	}
	y, _ := serveChart(t, chartJSON(t, "Europe/London", live, time.Time{}, rows))
	got, err := y.Candles(context.Background(), "EURUSD=X", Day1, utc(3, 20, 0, 0), utc(4, 1, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	wantTimes(t, got,
		utc(3, 25, 0, 0), utc(3, 26, 0, 0), utc(3, 27, 0, 0),
		utc(3, 29, 23, 0), utc(3, 30, 23, 0))
	if last := got[len(got)-1]; last.Close != 1.085 || last.Open != 1.084 {
		t.Fatalf("canlı okuma 03-31 (Londra) barına katılmadı: %+v", last)
	}

	// With the winter bars first, a grid anchored on the first bar put every
	// summer bar at 00:00 UTC, a day late; Yahoo's own stamps must survive.
	rows = []yrow{
		flat(utc(3, 26, 0, 0), 1.081), flat(utc(3, 27, 0, 0), 1.082),
		flat(utc(3, 29, 23, 0), 1.083), flat(utc(3, 30, 23, 0), 1.084),
	}
	y, _ = serveChart(t, chartJSON(t, "Europe/London", time.Time{}, time.Time{}, rows))
	got, err = y.Candles(context.Background(), "EURUSD=X", Day1, utc(3, 20, 0, 0), utc(4, 1, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	wantTimes(t, got, utc(3, 26, 0, 0), utc(3, 27, 0, 0), utc(3, 29, 23, 0), utc(3, 30, 23, 0))
}

// TestYahooDailyMergesLiveRowIntoItsDay is the response Yahoo gave on
// 2026-09-29 22:50 UTC for period1 = that day's 00:00 UTC: the bar of the
// London day holding period1, then a live reading. The reading's OHLC is not
// the day's; merged, the day keeps its open and takes the newest close.
func TestYahooDailyMergesLiveRowIntoItsDay(t *testing.T) {
	live := utc(9, 29, 22, 50)
	rows := []yrow{
		flat(utc(9, 24, 23, 0), 1.1402),
		flat(utc(9, 27, 23, 0), 1.1391), // Pazartesi 09-28 (Londra)
		{t: utc(9, 28, 23, 0), o: 1.13707, h: 1.13790, l: 1.13520, c: 1.13727, v: 0},
		{t: live, o: 1.13469, h: 1.13480, l: 1.13390, c: 1.13417, v: 0},
	}
	y, period1 := serveChart(t, chartJSON(t, "Europe/London", live, time.Time{}, rows))
	start := utc(9, 29, 0, 0)
	got, err := y.Candles(context.Background(), "EURUSD=X", Day1, start, live.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	// Only the day holding start is returned; the earlier ones were asked for
	// to learn the grid.
	wantTimes(t, got, utc(9, 28, 23, 0))
	b := got[0]
	if b.Open != 1.13707 {
		t.Errorf("açılış %v, beklenen 1.13707 (canlı okumanın açılışı günü ezmemeli)", b.Open)
	}
	if b.High != 1.13790 || b.Low != 1.13390 {
		t.Errorf("yüksek/düşük %v/%v, beklenen 1.13790/1.13390", b.High, b.Low)
	}
	if b.Close != 1.13417 {
		t.Errorf("kapanış %v, beklenen en yeni okuma 1.13417", b.Close)
	}
	if asked := time.Unix(*period1, 0); !asked.Before(start.AddDate(0, 0, -3)) {
		t.Errorf("period1 geri çekilmedi: %v", asked.UTC())
	}
}

// TestYahooWeeklyMergesLiveRowIntoItsWeek: weekly bars start on Monday at
// midnight in London, which is Sunday 23:00 UTC in summer.
func TestYahooWeeklyMergesLiveRowIntoItsWeek(t *testing.T) {
	live := utc(9, 29, 22, 50)
	rows := []yrow{
		flat(utc(3, 23, 0, 0), 1.08),   // Pazartesi 00:00 GMT
		flat(utc(3, 29, 23, 0), 1.081), // Pazartesi 00:00 BST
		flat(utc(9, 13, 23, 0), 1.14),
		flat(utc(9, 20, 23, 0), 1.141),
		{t: utc(9, 27, 23, 0), o: 1.1390, h: 1.1395, l: 1.1350, c: 1.1372},
		{t: live, o: 1.1347, h: 1.1398, l: 1.1339, c: 1.1342},
	}
	y, _ := serveChart(t, chartJSON(t, "Europe/London", live, time.Time{}, rows))
	got, err := y.Candles(context.Background(), "EURUSD=X", Week1, utc(3, 1, 0, 0), live.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	wantTimes(t, got, utc(3, 23, 0, 0), utc(3, 29, 23, 0), utc(9, 13, 23, 0), utc(9, 20, 23, 0), utc(9, 27, 23, 0))
	b := got[len(got)-1]
	if b.Open != 1.1390 || b.High != 1.1398 || b.Low != 1.1339 || b.Close != 1.1342 {
		t.Fatalf("haftalık birleşme yanlış: %+v", b)
	}
}

// TestYahooGoldDailyFollowsNewYork: GC=F's bars start at midnight in New York,
// 05:00 UTC under EST and 04:00 UTC under EDT, with a null-padded bar between.
func TestYahooGoldDailyFollowsNewYork(t *testing.T) {
	live := utc(3, 10, 18, 30)
	rows := []yrow{
		flat(utc(3, 5, 5, 0), 5100),
		flat(utc(3, 6, 5, 0), 5110), // Cuma, EST
		{t: utc(3, 8, 5, 0), null: true},
		flat(utc(3, 9, 4, 0), 5120), // Pazartesi, EDT
		{t: utc(3, 10, 4, 0), o: 5125, h: 5130, l: 5118, c: 5122, v: 900},
		{t: live, o: 5140, h: 5141, l: 5128, c: 5139, v: 1200},
	}
	y, _ := serveChart(t, chartJSON(t, "America/New_York", live, time.Time{}, rows))
	got, err := y.Candles(context.Background(), "GC=F", Day1, utc(3, 1, 0, 0), live.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	wantTimes(t, got, utc(3, 5, 5, 0), utc(3, 6, 5, 0), utc(3, 9, 4, 0), utc(3, 10, 4, 0))
	b := got[len(got)-1]
	if b.Open != 5125 || b.High != 5141 || b.Low != 5118 || b.Close != 5139 || b.Volume != 1200 {
		t.Fatalf("GC=F birleşmesi yanlış: %+v", b)
	}
}

// TestYahooLoneRowStillLandsOnTheGrid: a response holding nothing but the live
// reading has no closed bar to learn the time of day from.
func TestYahooLoneRowStillLandsOnTheGrid(t *testing.T) {
	for _, c := range []struct {
		name, zone   string
		live         time.Time
		tradingStart time.Time
		want         time.Time
	}{
		// Nothing to go on but the zone: local midnight.
		{"EURUSD", "Europe/London", utc(9, 29, 22, 50), time.Time{}, utc(9, 28, 23, 0)},
		{"GC=F", "America/New_York", utc(9, 29, 18, 0), time.Time{}, utc(9, 29, 4, 0)},
		// An equity's day opens at 09:30 New York, which the trading period says.
		{"^GSPC", "America/New_York", utc(9, 29, 18, 0), utc(9, 29, 13, 30), utc(9, 29, 13, 30)},
	} {
		body := chartJSON(t, c.zone, c.live, c.tradingStart,
			[]yrow{{t: c.live, o: 1, h: 2, l: 0.5, c: 1.5}})
		y, _ := serveChart(t, body)
		got, err := y.Candles(context.Background(), c.name, Day1, c.live.Add(-time.Hour), c.live.Add(time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || !got[0].Time.Equal(c.want) {
			t.Errorf("%s: tek satır %v oldu, beklenen %v", c.name, times(got), c.want.Format("01-02 15:04"))
		}
	}

	// A lone closed bar is its own evidence and keeps its stamp.
	body := chartJSON(t, "America/New_York", utc(9, 29, 20, 0), time.Time{},
		[]yrow{flat(utc(9, 25, 13, 30), 10)})
	y, _ := serveChart(t, body)
	got, err := y.Candles(context.Background(), "AAPL", Day1, utc(9, 25, 0, 0), utc(9, 26, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	wantTimes(t, got, utc(9, 25, 13, 30))
}
