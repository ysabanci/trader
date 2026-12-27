package feed

import (
	"context"
	"testing"
	"time"

	"trader/internal/keylevels"
	"trader/internal/market"
)

// clockProvider serves bars of any size on its own grid, around the clock and
// through the weekend, as Binance does — each bar's prices its hour of the
// week, so a built bar shows which it holds. It names itself binancef.
type clockProvider struct{}

func (clockProvider) Name() string         { return "binancef" }
func (clockProvider) Supports(string) bool { return true }
func (clockProvider) Intervals() []market.Interval {
	return []market.Interval{market.Min15, market.Hour1, market.Hour4, market.Day1, market.Week1}
}
func (clockProvider) Candles(_ context.Context, _ string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
	var out []market.Candle
	for t := start.Truncate(iv.Duration()); t.Before(end); t = t.Add(iv.Duration()) {
		if t.Before(start) {
			continue
		}
		v := float64(t.Unix()/3600) - 497000
		out = append(out, market.Candle{Time: t, Open: v, High: v + 1, Low: v - 1, Close: v, Volume: 1})
	}
	return out, nil
}

// TestGoldIsReadOnTheBrokersDay: gold's daily bars come from hourly ones on
// the 17:00 New York day, stamped where they opened, the weekend nowhere —
// not the source's UTC days; its intraday bars leave the weekend out; and a
// crypto pair on the same source is left as the source draws it.
func TestGoldIsReadOnTheBrokersDay(t *testing.T) {
	f, _ := newFeed(t, clockProvider{})
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC) // Wednesday
	f.now = func() time.Time { return now }
	ctx := context.Background()

	days, err := f.Candles(ctx, "binancef:XAUUSDT", market.Day1, now.AddDate(0, 0, -10), now)
	if err != nil || len(days) == 0 {
		t.Fatalf("%v %v", days, err)
	}
	for _, d := range days {
		if h := d.Time.Hour(); h != 22 {
			t.Fatalf("gün 17:00 NY'de (22:00 UTC) açılmıyor: %s", d.Time)
		}
		if keylevels.NY17.Closed(d.Time) {
			t.Fatalf("hafta sonu günü: %s", d.Time)
		}
		if d.Volume != 24 && !d.Time.Equal(days[len(days)-1].Time) {
			t.Fatalf("%s günü %v saat tutuyor, 24 olmalı", d.Time, d.Volume)
		}
	}
	q, _ := f.Candles(ctx, "binancef:XAUUSDT", market.Min15, time.Date(2026, 12, 4, 20, 0, 0, 0, time.UTC), time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC))
	for _, c := range q {
		if keylevels.NY17.Closed(c.Time) {
			t.Fatalf("hafta sonu 15 dakikalık bar: %s", c.Time)
		}
	}
	has := map[time.Time]bool{}
	for _, c := range q {
		has[c.Time] = true
	}
	if !has[time.Date(2026, 12, 4, 21, 45, 0, 0, time.UTC)] || !has[time.Date(2026, 12, 6, 22, 0, 0, 0, time.UTC)] {
		t.Fatalf("Cuma'nın son (21:45) ya da Pazar'ın ilk (22:00 UTC) barı yok: %v … %v", q[0].Time, q[len(q)-1].Time)
	}
	btc, _ := f.Candles(ctx, "binancef:BTCUSDT", market.Day1, now.AddDate(0, 0, -10), now)
	for _, d := range btc {
		if d.Time.Hour() != 0 {
			t.Fatalf("kripto günü değişti: %s", d.Time)
		}
	}
	if len(btc) != 10 {
		t.Fatalf("kriptonun hafta sonu kayboldu: %d gün", len(btc))
	}
}

// TestHolidayHoursAreLeftOutOnRead: a perpetual's Christmas is downloaded and
// kept like any other hours, and never handed on, whether it comes from the
// source or from what was stored before the holiday was known.
func TestHolidayHoursAreLeftOutOnRead(t *testing.T) {
	f, st := newFeed(t, clockProvider{})
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) // Monday
	f.now = func() time.Time { return now }
	ctx := context.Background()
	from, noon := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	for _, round := range []string{"downloaded", "stored"} {
		hours, err := f.Candles(ctx, "binancef:XAUUSDT", market.Hour1, from, now)
		if err != nil || len(hours) == 0 {
			t.Fatal(round, len(hours), err)
		}
		for _, c := range hours {
			if keylevels.BrokerClosed(c.Time) {
				t.Fatalf("%s: a bar while the market is shut: %s", round, c.Time)
			}
		}
		kept, err := st.GetCandles("binancef", "XAUUSDT", market.Hour1, noon, noon.Add(time.Hour))
		if err != nil || len(kept) != 1 {
			t.Fatalf("%s: the holiday's hour is not in the store: %v %v", round, kept, err)
		}
		days, err := f.Candles(ctx, "binancef:XAUUSDT", market.Day1, from, now)
		if err != nil || len(days) < 2 {
			t.Fatal(round, days, err)
		}
		last, before := days[len(days)-1], days[len(days)-2]
		if !last.Time.Equal(time.Date(2026, 12, 27, 22, 0, 0, 0, time.UTC)) || !before.Time.Equal(time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC)) || before.Volume != 24 {
			t.Fatalf("%s: Monday follows Thursday: %+v, %+v", round, before, last)
		}
	}
	// A coin and an exchange's index keep their Christmas.
	for _, ref := range []string{"binancef:BTCUSDT", "binancef:^N225"} {
		cs, err := f.Candles(ctx, ref, market.Hour1, noon, noon.Add(3*time.Hour))
		if err != nil || len(cs) != 3 {
			t.Errorf("%s: %d hours, %v", ref, len(cs), err)
		}
	}
}
