package feed

import (
	"context"
	"testing"
	"time"

	"trader/internal/market"
)

// laggingProvider publishes a one-minute bar only lag after it closed, as
// Yahoo does with futures, and says so through market.Delayed when declares
// is set.
type laggingProvider struct {
	now      func() time.Time
	lag      time.Duration
	declares bool
}

func (l *laggingProvider) Name() string                 { return "lag" }
func (l *laggingProvider) Supports(string) bool         { return true }
func (l *laggingProvider) Intervals() []market.Interval { return []market.Interval{market.Min1} }

func (l *laggingProvider) Delay(string) time.Duration {
	if l.declares {
		return l.lag
	}
	return 0
}

func (l *laggingProvider) Candles(_ context.Context, _ string, _ market.Interval, start, end time.Time) ([]market.Candle, error) {
	published := l.now().Add(-l.lag)
	var out []market.Candle
	for t := start.Truncate(time.Minute); t.Before(end); t = t.Add(time.Minute) {
		if t.Before(start) || t.Add(time.Minute).After(published) {
			continue
		}
		out = append(out, market.Candle{Time: t, Open: 1, High: 2, Low: 0.5, Close: 1.5, Volume: 1})
	}
	return out, nil
}

// holdsAfterReopen opens a chart, opens it again an hour later, and returns
// how many bars it then has and how many the source has published by then.
func holdsAfterReopen(t *testing.T, declares bool) (got, want int) {
	t.Helper()
	clock := time.Date(2026, 10, 22, 18, 25, 30, 0, time.UTC)
	lp := &laggingProvider{now: func() time.Time { return clock }, lag: 15 * time.Minute, declares: declares}
	f, _ := newFeed(t, lp)
	f.now = func() time.Time { return clock }
	start := time.Date(2026, 10, 22, 17, 0, 0, 0, time.UTC)

	if _, err := f.Candles(context.Background(), "GC=F", market.Min1, start, clock); err != nil {
		t.Fatal(err)
	}
	f.tailWG.Wait()
	clock = clock.Add(time.Hour)
	if _, err := f.Candles(context.Background(), "GC=F", market.Min1, start, clock); err != nil {
		t.Fatal(err)
	}
	f.tailWG.Wait()
	cs, err := f.Store.GetCandles("lag", "GC=F", market.Min1, start, clock)
	if err != nil {
		t.Fatal(err)
	}
	// Published by now: every minute that closed at least lag ago.
	return len(cs), int(clock.Add(-lp.lag).Truncate(time.Minute).Sub(start) / time.Minute)
}

// A delayed source's last minutes were recorded as fetched before the source
// had published them, and stayed a hole for good: gold's 1m chart came back
// with 91 minutes missing. With the delay declared they are fetched later.
func TestDelayedSourceLeavesNoHole(t *testing.T) {
	got, want := holdsAfterReopen(t, false)
	if got >= want {
		t.Fatalf("kurgu deliği yeniden üretmiyor: gecikme bildirilmeden %d/%d bar", got, want)
	}
	got, want = holdsAfterReopen(t, true)
	if got < want {
		t.Fatalf("gecikme bildirildiği hâlde delik: %d bar, beklenen %d", got, want)
	}
}
