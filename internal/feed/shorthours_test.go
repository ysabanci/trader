package feed

import (
	"context"
	"testing"
	"time"

	"trader/internal/market"
)

// shortHours is a market whose daily bars reach back further than its hourly
// ones, as Hyperliquid's do: it keeps the latest 5000 bars of each.
type shortHours struct{ listed, hoursFrom time.Time }

func (shortHours) Name() string         { return "hl" }
func (shortHours) Supports(string) bool { return true }
func (shortHours) Intervals() []market.Interval {
	return []market.Interval{market.Hour1, market.Day1}
}
func (s shortHours) Candles(_ context.Context, _ string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
	first := s.listed
	if iv == market.Hour1 {
		first = s.hoursFrom
	}
	var out []market.Candle
	for t := start.Truncate(iv.Duration()); t.Before(end); t = t.Add(iv.Duration()) {
		if t.Before(start) || t.Before(first) {
			continue
		}
		out = append(out, market.Candle{Time: t, Open: 100, High: 101, Low: 99, Close: 100, Volume: 1})
	}
	return out, nil
}

// TestBrokerDaysBeforeTheHoursKept: an index perpetual's daily chart reaches
// back to its listing — the source's own days stand where its hours have
// gone — and a window wholly before the hours still has its days.
func TestBrokerDaysBeforeTheHoursKept(t *testing.T) {
	listed := time.Date(2026, 3, 18, 0, 0, 0, 0, time.UTC)
	hoursFrom := time.Date(2026, 5, 10, 20, 0, 0, 0, time.UTC)
	f, _ := newFeed(t, shortHours{listed, hoursFrom})
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	f.now = func() time.Time { return now }
	ctx := context.Background()

	days, err := f.Candles(ctx, "hl:SP500", market.Day1, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), now)
	if err != nil || len(days) == 0 {
		t.Fatalf("%d gün, %v", len(days), err)
	}
	if !days[0].Time.Equal(listed) {
		t.Fatalf("grafik listelenmeden değil %s'den başlıyor", days[0].Time)
	}
	for i := 1; i < len(days); i++ {
		if !days[i].Time.After(days[i-1].Time) {
			t.Fatalf("sıra bozuk: %s sonra %s", days[i-1].Time, days[i].Time)
		}
		if gap := days[i].Time.Sub(days[i-1].Time); gap > 4*24*time.Hour {
			t.Fatalf("%s ile %s arası boş", days[i-1].Time, days[i].Time)
		}
	}
	if last := days[len(days)-1]; last.Time.Hour() != 22 && last.Time.Hour() != 21 {
		t.Fatalf("son gün broker gününde değil: %s", last.Time)
	}

	old, err := f.Candles(ctx, "hl:SP500", market.Day1, time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC), time.Date(2026, 4, 20, 0, 0, 0, 0, time.UTC))
	if err != nil || len(old) < 15 {
		t.Fatalf("saatlerden eski pencere boş: %d gün, %v", len(old), err)
	}
}

// TestBrokerWeeksBeforeTheHoursKept: weeks before the hours are built from
// the source's days on the broker's week — every one opens at Sunday's
// 17:00 New York, none overlaps the next — and a first day whose hours begin
// halfway through is the source's own, not a fragment.
func TestBrokerWeeksBeforeTheHoursKept(t *testing.T) {
	listed := time.Date(2026, 3, 18, 0, 0, 0, 0, time.UTC)
	hoursFrom := time.Date(2026, 5, 13, 12, 0, 0, 0, time.UTC) // a Wednesday noon
	f, _ := newFeed(t, shortHours{listed, hoursFrom})
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	f.now = func() time.Time { return now }
	ctx := context.Background()

	weeks, err := f.Candles(ctx, "hl:SP500", market.Week1, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), now)
	if err != nil || len(weeks) < 30 {
		t.Fatalf("%d hafta, %v", len(weeks), err)
	}
	for i, w := range weeks {
		ny := w.Time.In(time.FixedZone("", 0))
		if ny.Weekday() != time.Sunday || (ny.Hour() != 21 && ny.Hour() != 22) {
			t.Fatalf("hafta Pazar 17:00 NY'de açılmıyor: %s", w.Time)
		}
		if i > 0 && w.Time.Sub(weeks[i-1].Time) != 7*24*time.Hour && w.Time.Sub(weeks[i-1].Time) != 7*24*time.Hour+time.Hour && w.Time.Sub(weeks[i-1].Time) != 7*24*time.Hour-time.Hour {
			t.Fatalf("%s ile %s arası bir hafta değil", weeks[i-1].Time, w.Time)
		}
	}

	days, err := f.Candles(ctx, "hl:SP500", market.Day1, time.Date(2026, 5, 4, 0, 0, 0, 0, time.UTC), time.Date(2026, 5, 20, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range days {
		if d.Time.Equal(time.Date(2026, 5, 12, 21, 0, 0, 0, time.UTC)) {
			t.Fatalf("saatleri öğlen başlayan gün yarım kuruldu: %+v", d)
		}
	}
	if !has(days, time.Date(2026, 5, 13, 0, 0, 0, 0, time.UTC)) || !has(days, time.Date(2026, 5, 13, 21, 0, 0, 0, time.UTC)) {
		t.Fatalf("kaynağın günü ya da ertesi broker günü yok: %v", stamps(days))
	}
}

func has(cs []market.Candle, t time.Time) bool {
	for _, c := range cs {
		if c.Time.Equal(t) {
			return true
		}
	}
	return false
}

func stamps(cs []market.Candle) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Time.Format("Mon 01-02 15:04")
	}
	return out
}
