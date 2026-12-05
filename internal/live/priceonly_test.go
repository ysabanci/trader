package live

import (
	"context"
	"sync"
	"testing"
	"time"

	"trader/internal/market"
)

// priceOnly is a provider that publishes its price and nothing else, as
// Hyperliquid does; its day is in its daily bars.
type priceOnly struct {
	mu    sync.Mutex
	days  []market.Candle
	asked int
}

func (s *priceOnly) LastPrice(context.Context, string) (float64, time.Time, error) {
	return 7250, time.Now(), nil
}

func (s *priceOnly) Quote(context.Context, string) (market.Quote, error) {
	return market.Quote{Price: 7250}, nil
}

func (s *priceOnly) Candles(_ context.Context, _ string, iv market.Interval, _, _ time.Time) ([]market.Candle, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if iv == market.Day1 {
		s.asked++
	}
	return append([]market.Candle(nil), s.days...), nil
}

func (s *priceOnly) set(days ...market.Candle) {
	s.mu.Lock()
	s.days = days
	s.mu.Unlock()
}

func (s *priceOnly) dayAsks() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked
}

// TestPriceOnlyQuoteTakesItsDayFromTheBars: a provider's bare price gets the
// day's open, range and previous close from the daily bars, so the row's
// change is measured rather than blank.
func TestPriceOnlyQuoteTakesItsDayFromTheBars(t *testing.T) {
	src := &priceOnly{}
	day := time.Date(2026, 12, 3, 22, 0, 0, 0, time.UTC) // Thursday 17:00 New York
	src.set(
		market.Candle{Time: day.Add(-24 * time.Hour), Open: 7180, High: 7215, Low: 7170, Close: 7200},
		market.Candle{Time: day, Open: 7200, High: 7240, Low: 7190, Close: 7230},
	)
	h := NewHub()
	m := NewManager(h, src)
	m.poller.now = func() time.Time { return day.Add(5 * time.Hour) }
	m.SetWatchlist([]string{"hl:SP500"})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	m.poller.round(ctx)

	q, ok := h.Quotes()["hl:SP500"]
	if !ok {
		t.Fatalf("fiyat yayınlanmadı: %v", keys(h.Quotes()))
	}
	if q.Open != 7200 || q.PrevClose != 7200 || q.High != 7250 || q.Low != 7190 {
		t.Fatalf("gün mumlardan doldurulmadı: %+v", q)
	}
	if q.Change != 50 {
		t.Fatalf("değişim önceki kapanıştan ölçülmedi: %+v", q)
	}
}

// TestSessionTurnsWithTheDay: the cached day is asked for again once it is
// over, not an hour later; while no new day comes (a weekend), at most every
// few minutes.
func TestSessionTurnsWithTheDay(t *testing.T) {
	src := &priceOnly{}
	day := time.Date(2026, 12, 3, 22, 0, 0, 0, time.UTC)
	src.set(market.Candle{Time: day, Open: 7200, High: 7240, Low: 7190, Close: 7230})
	p := NewPoller(NewHub(), src)
	now := day.Add(23*time.Hour + 50*time.Minute) // ten minutes before the turn
	p.now = func() time.Time { return now }
	ctx := context.Background()

	if d, ok := p.session(ctx, "hl:SP500"); !ok || d.open != 7200 {
		t.Fatalf("ilk gün okunmadı: %+v", d)
	}
	now = now.Add(5 * time.Minute)
	p.session(ctx, "hl:SP500")
	if n := src.dayAsks(); n != 1 {
		t.Fatalf("gün bitmeden yeniden soruldu: %d", n)
	}

	// The day turns; the new bar is there.
	src.set(
		market.Candle{Time: day, Open: 7200, High: 7240, Low: 7190, Close: 7230},
		market.Candle{Time: day.Add(24 * time.Hour), Open: 7231, High: 7235, Low: 7228, Close: 7233},
	)
	now = now.Add(6 * time.Minute) // a minute past the turn, eleven after the fetch
	if d, _ := p.session(ctx, "hl:SP500"); d.open != 7231 || d.prevClose != 7230 {
		t.Fatalf("gün dönünce yeni gün okunmadı: %+v", d)
	}

	// No further bar comes (the weekend): asked again only after a while.
	asks := src.dayAsks()
	now = now.Add(24 * time.Hour)
	p.session(ctx, "hl:SP500")
	now = now.Add(time.Minute)
	p.session(ctx, "hl:SP500")
	if n := src.dayAsks() - asks; n != 1 {
		t.Fatalf("hafta sonu her turda soruldu: %d", n)
	}
	now = now.Add(sessionRetry)
	p.session(ctx, "hl:SP500")
	if n := src.dayAsks() - asks; n != 2 {
		t.Fatalf("bekleme sonrası yeniden sorulmadı: %d", n)
	}
}
