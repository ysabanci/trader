package market

import (
	"testing"
	"time"
)

// TestSessionBarsFixesFormingBar covers the original defect: Yahoo timestamps
// a period that is still forming with the current quote time, so repeated polls
// wrote a fresh "daily" bar every few minutes. The cache filled with copies of
// one day and previous-close became a price from minutes ago, which made every
// change percentage on a polled instrument read close to zero.
//
// It used to test snapToGrid, which placed daily bars at a fixed 24 hour step
// from the first one; daily bars now follow the exchange's clock instead, so
// the same series goes through sessionBars with GC=F's zone.
func TestSessionBarsFixesFormingBar(t *testing.T) {
	day := func(d, h, m int, close float64) Candle {
		return Candle{
			Time: time.Date(2026, 8, d, h, m, 0, 0, time.UTC),
			Open: 4473.4, High: 4493.1, Low: 4441.4, Close: close,
		}
	}
	// Aligned history at 04:00, then the same day read four times mid-session.
	in := []Candle{
		day(13, 4, 0, 4363.6),
		day(14, 4, 0, 4380.4),
		day(17, 4, 0, 4417.8),
		day(18, 8, 40, 4453.5),
		day(18, 9, 53, 4449.5),
		day(18, 10, 4, 4449.9),
		day(18, 10, 13, 4449.4),
	}
	meta := yahooMeta{ExchangeTimezoneName: "America/New_York",
		RegularMarketTime: in[len(in)-1].Time.Unix()}
	out := sessionBars(append([]Candle(nil), in...), Day1, meta, in[0].Time)

	if len(out) != 4 {
		t.Fatalf("4 bar bekleniyordu, %d bulundu: %v", len(out), times(out))
	}
	last := out[len(out)-1]
	want := time.Date(2026, 8, 18, 4, 0, 0, 0, time.UTC)
	if !last.Time.Equal(want) {
		t.Fatalf("son bar %v, %v bekleniyordu", last.Time, want)
	}
	// The most recent reading wins: it is the same bar, further along.
	if last.Close != 4449.4 {
		t.Fatalf("son kapanış %v, 4449.4 bekleniyordu", last.Close)
	}
	// Previous close must now be yesterday's, which is what change% measures against.
	if prev := out[len(out)-2]; prev.Close != 4417.8 {
		t.Fatalf("önceki kapanış %v, 4417.8 bekleniyordu", prev.Close)
	}
}

func TestSnapToGridIntraday(t *testing.T) {
	base := time.Date(2026, 8, 18, 9, 0, 0, 0, time.UTC)
	in := []Candle{
		{Time: base, Close: 1},
		{Time: base.Add(15 * time.Minute), Close: 2},
		{Time: base.Add(30 * time.Minute), Close: 3},
		{Time: base.Add(37*time.Minute + 41*time.Second), Close: 4}, // oluşan bar
	}
	out := snapToGrid(append([]Candle(nil), in...), Min15)
	if len(out) != 3 {
		t.Fatalf("3 bar bekleniyordu, %d bulundu: %v", len(out), times(out))
	}
	want := base.Add(30 * time.Minute)
	last := out[len(out)-1]
	if !last.Time.Equal(want) {
		t.Fatalf("oluşan bar %v, %v bekleniyordu", last.Time, want)
	}
	if last.Close != 4 {
		t.Fatalf("en yeni okuma kaybedildi: %v", last.Close)
	}
}

// TestSessionBarsLeavesAlignedSeriesAlone guards against the fix disturbing
// data that was already correct.
func TestSessionBarsLeavesAlignedSeriesAlone(t *testing.T) {
	base := time.Date(2026, 8, 10, 4, 0, 0, 0, time.UTC)
	var in []Candle
	for i := 0; i < 6; i++ {
		in = append(in, Candle{Time: base.AddDate(0, 0, i), Close: float64(i)})
	}
	meta := yahooMeta{ExchangeTimezoneName: "America/New_York"}
	out := sessionBars(append([]Candle(nil), in...), Day1, meta, base)
	if len(out) != len(in) {
		t.Fatalf("hizalı seri değişti: %d -> %d", len(in), len(out))
	}
	for i := range in {
		if !out[i].Time.Equal(in[i].Time) {
			t.Fatalf("bar %d kaydı: %v -> %v", i, in[i].Time, out[i].Time)
		}
	}
}

// TestSessionBarsSurvivesGaps: weekends leave holes, and every remaining bar
// must still land on its own day.
func TestSessionBarsSurvivesGaps(t *testing.T) {
	in := []Candle{
		{Time: time.Date(2026, 8, 14, 4, 0, 0, 0, time.UTC), Close: 1}, // Cuma
		{Time: time.Date(2026, 8, 17, 4, 0, 0, 0, time.UTC), Close: 2}, // Pazartesi
		{Time: time.Date(2026, 8, 18, 11, 22, 0, 0, time.UTC), Close: 3},
	}
	meta := yahooMeta{ExchangeTimezoneName: "America/New_York", RegularMarketTime: in[2].Time.Unix()}
	out := sessionBars(append([]Candle(nil), in...), Day1, meta, in[0].Time)
	if len(out) != 3 {
		t.Fatalf("3 bar bekleniyordu, %d: %v", len(out), times(out))
	}
	if !out[1].Time.Equal(in[1].Time) {
		t.Fatalf("hafta sonu boşluğu barı kaydırdı: %v", out[1].Time)
	}
	want := time.Date(2026, 8, 18, 4, 0, 0, 0, time.UTC)
	if !out[2].Time.Equal(want) {
		t.Fatalf("oluşan bar %v, %v bekleniyordu", out[2].Time, want)
	}
}

func times(cs []Candle) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Time.Format("01-02 15:04")
	}
	return out
}
