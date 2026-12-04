package market

import (
	"testing"
	"time"
)

// TestFormingBarKeepsItsRange: Yahoo answers an intraday request with the
// period still forming as a real row and, after it, the current quote as a
// lone row off the grid (open = high = low = close). The two are one bar: its
// open and range come from the row, its close from the quote. Taking the
// quote alone flattened every bar in progress and the day's open with it
// (measured: gold's day open 3–7.7 $ off, the bar a doji on screen).
func TestFormingBarKeepsItsRange(t *testing.T) {
	base := time.Date(2026, 12, 3, 23, 0, 0, 0, time.UTC)
	in := []Candle{
		{Time: base.Add(-15 * time.Minute), Open: 3755, High: 3759.2, Low: 3755, Close: 3758.8},
		{Time: base, Open: 3759.1, High: 3763, Low: 3750.9, Close: 3753.9, Volume: 900},
		{Time: base.Add(11*time.Minute + 57*time.Second), Open: 3756.8, High: 3756.8, Low: 3756.8, Close: 3756.8},
	}
	out := snapToGrid(append([]Candle(nil), in...), Min15)
	if len(out) != 2 {
		t.Fatalf("2 bar bekleniyordu: %v", times(out))
	}
	got := out[1]
	if !got.Time.Equal(base) || got.Open != 3759.1 || got.High != 3763 || got.Low != 3750.9 || got.Close != 3756.8 || got.Volume != 900 {
		t.Fatalf("oluşan bar %+v; açılış 3759.1, tepe 3763, dip 3750.9, kapanış 3756.8 bekleniyordu", got)
	}
	// A quote outside the row's range widens it.
	in[2].High, in[2].Low, in[2].Open, in[2].Close = 3765, 3765, 3765, 3765
	if out := snapToGrid(append([]Candle(nil), in...), Min15); out[1].High != 3765 || out[1].Close != 3765 || out[1].Open != 3759.1 {
		t.Fatalf("aralığı aşan okuma: %+v", out[1])
	}
}
