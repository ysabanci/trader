package feed

import (
	"context"
	"testing"
	"time"

	"trader/internal/level"
	"trader/internal/market"
)

type goldProvider struct{ fakeProvider }

func (g *goldProvider) Name() string { return "binancef" }
func (g *goldProvider) Intervals() []market.Interval {
	return []market.Interval{market.Day1, market.Hour1, market.Min15}
}
func (g *goldProvider) Candles(_ context.Context, _ string, iv market.Interval, start, end time.Time) ([]market.Candle, error) {
	var out []market.Candle
	for t := start.Truncate(iv.Duration()); t.Before(end); t = t.Add(iv.Duration()) {
		if !t.Before(start) {
			out = append(out, market.Candle{Time: t, Open: 4000, High: 4010, Low: 3990, Close: 4000, Volume: 1})
		}
	}
	return out, nil
}
func (g *goldProvider) Quote(context.Context, string) (market.Quote, error) {
	return market.Quote{Price: 4000, Open: 3990, High: 4010, Low: 3980, PrevClose: 3990, Volume: 5}, nil
}

// Gold's bars and quote are read at spot, each day by its own factor, the 4-hour and
// daily ones built from bars that already are; the database keeps the contract's.
func TestGoldIsReadAtSpot(t *testing.T) {
	f, st := newFeed(t, &goldProvider{})
	tuesday := time.Date(2026, 12, 21, 22, 0, 0, 0, time.UTC) // Tuesday the 22nd opens
	now := tuesday.Add(30 * time.Hour)
	f.now = func() time.Time { return now }
	f.Level = &level.Levels{}
	f.Level.Set(tuesday.Add(-24*time.Hour), 0.999)
	f.Level.Set(tuesday, 0.998)
	f.Level.Set(tuesday.Add(24*time.Hour), 0.997)

	for _, iv := range []market.Interval{market.Min15, market.Hour1, market.Hour4, market.Day1} {
		cs, err := f.Candles(t.Context(), level.Gold, iv, tuesday.Add(-24*time.Hour), now)
		if err != nil || len(cs) == 0 {
			t.Fatalf("%s: %v", iv, err)
		}
		for _, c := range cs {
			want := 3992.0
			switch {
			case c.Time.Before(tuesday):
				want = 3996
			case !c.Time.Before(tuesday.Add(24 * time.Hour)):
				want = 3988
			}
			if c.Close != want || c.High != want+10 && c.High != roundCent(4010*want/4000) {
				t.Errorf("%s %s: %+v, kapanış %v bekleniyordu", iv, c.Time, c, want)
			}
		}
	}
	raw, err := st.GetCandles("binancef", "XAUUSDT", market.Hour1, tuesday, tuesday.Add(2*time.Hour))
	if err != nil || len(raw) == 0 || raw[0].Close != 4000 {
		t.Errorf("saklanan mumlar kontratın kendisi olmalı: %v %v", raw, err)
	}
	own, err := f.Raw(t.Context(), level.Gold, market.Hour1, tuesday, tuesday.Add(2*time.Hour))
	if err != nil || own[0].Close != 4000 {
		t.Errorf("ham mum: %v %v", own, err)
	}
	q, err := f.Quote(t.Context(), level.Gold)
	if err != nil || q.Price != 3988 || q.PrevClose != 3978.03 || q.Volume != 5 {
		t.Errorf("fiyat %+v %v", q, err)
	}
	if p, _, err := f.LastPrice(t.Context(), "binancef:XAGUSDT"); err != nil || p != 4000 {
		t.Errorf("gümüş yerinde kalmalı: %v %v", p, err)
	}
}

func roundCent(v float64) float64 { return float64(int64(v*100+0.5)) / 100 }
