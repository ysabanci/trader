package feed

import (
	"context"
	"testing"
	"time"

	"trader/internal/market"
)

// sampledYahoo is Yahoo's forex at one minute: one price a bar, each a step
// from the last, around a weekend. Its futures have their own opens.
type sampledYahoo struct{}

func (sampledYahoo) Name() string         { return "yahoo" }
func (sampledYahoo) Supports(string) bool { return true }
func (sampledYahoo) Intervals() []market.Interval {
	return []market.Interval{market.Min1, market.Min15, market.Hour1}
}
func (sampledYahoo) Candles(_ context.Context, _ string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
	var out []market.Candle
	for t := start.Truncate(iv.Duration()); t.Before(end); t = t.Add(iv.Duration()) {
		if t.Before(start) {
			continue
		}
		// Friday 21:00 UTC to Sunday 22:00 UTC: closed, no bars.
		if wd := t.Weekday(); (wd == time.Friday && t.Hour() >= 21) || wd == time.Saturday || (wd == time.Sunday && t.Hour() < 22) {
			continue
		}
		v := 1.08 + float64(t.Unix()/60%7)*0.0001 // a different price each minute
		if t.Weekday() == time.Sunday {
			v += 0.0040 // the weekend moved it
		}
		out = append(out, market.Candle{Time: t, Open: v, High: v, Low: v, Close: v})
	}
	return out, nil
}

// TestSampledForexIsJoined: each of Yahoo's forex bars opens where the one
// before it closed, its range taking that open in — the first of a window
// too — while the weekend's gap stays and futures are left as they are.
func TestSampledForexIsJoined(t *testing.T) {
	f, _ := newFeed(t, sampledYahoo{})
	ctx := context.Background()
	fri := time.Date(2026, 12, 4, 20, 50, 0, 0, time.UTC)
	cs, err := f.Candles(ctx, "yahoo:EURUSD=X", market.Min1, fri, time.Date(2026, 12, 6, 22, 10, 0, 0, time.UTC))
	if err != nil || len(cs) < 15 {
		t.Fatalf("%d bar, %v", len(cs), err)
	}
	if !cs[0].Time.Equal(fri) {
		t.Fatalf("pencere %s'den başlamıyor", cs[0].Time)
	}
	joined := 0
	for i := 1; i < len(cs); i++ {
		a, b := cs[i-1], cs[i]
		if b.Time.Sub(a.Time) > time.Hour {
			if b.Open == a.Close {
				t.Fatalf("hafta sonu boşluğu kapatıldı: %s → %s", a.Time, b.Time)
			}
			continue
		}
		if b.Open != a.Close || b.High < b.Open || b.Low > b.Open || b.High < b.Close || b.Low > b.Close {
			t.Fatalf("%s barı önceki kapanıştan açılmıyor: önceki %+v, bu %+v", b.Time, a, b)
		}
		joined++
	}
	if joined < 10 {
		t.Fatalf("yalnız %d bar bağlandı", joined)
	}
	// The window's first bar opens at the close of the bar before the window.
	before, _ := f.Candles(ctx, "yahoo:EURUSD=X", market.Min1, fri.Add(-time.Minute), fri)
	if len(before) != 1 || cs[0].Open != before[0].Close {
		t.Fatalf("pencerenin ilk barı öncekinden açılmıyor: %+v, önceki %+v", cs[0], before)
	}

	gc, _ := f.Candles(ctx, "yahoo:GC=F", market.Min1, fri, fri.Add(5*time.Minute))
	for _, c := range gc {
		if c.Open != c.Close {
			t.Fatalf("vadeli barına dokunuldu: %+v", c)
		}
	}
}
