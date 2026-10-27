package ict

import (
	"math"
	"testing"
	"time"

	"trader/internal/market"
)

// TestBreakEvenAndConfirmed: a long that goes 1R its way and comes back to
// the entry closes at zero; one that runs on reaches its target. A short whose
// gap is touched and closed below is entered at that close.
func TestBreakEvenAndConfirmed(t *testing.T) {
	at := time.Date(2023, 3, 1, 12, 0, 0, 0, time.UTC)
	bar := func(i int, o, h, l, c float64) market.Candle {
		return market.Candle{Time: at.Add(time.Duration(i) * 5 * time.Minute), Open: o, High: h, Low: l, Close: c}
	}
	back := []market.Candle{bar(0, 100.5, 100.6, 100.4, 100.5), bar(1, 100.5, 100.5, 99.8, 100.2), bar(2, 100.2, 101.2, 100.5, 101), bar(3, 101, 101.1, 99.9, 100), bar(4, 100, 103.5, 100, 103)}
	run := []market.Candle{bar(0, 100.5, 100.6, 100.4, 100.5), bar(1, 100.5, 100.5, 99.8, 100.2), bar(2, 100.2, 101.2, 100.5, 101), bar(3, 101, 103.2, 100.8, 103)}
	for _, tc := range []struct {
		cs    []market.Candle
		state string
		r     float64
	}{{back, "closed", 0}, {run, "won", 3}} {
		ss := []Setup{{Dir: Up, Known: at.Add(5 * time.Minute).Unix(), Entry: 100, Stop: 99, Target: 103, R: 3}}
		Follow(ss, tc.cs, 5*time.Minute, SetupDefaults)
		breakEven(tape{cs: tc.cs, d: 300}, ss, SetupDefaults)
		if ss[0].State != tc.state || ss[0].Result != tc.r {
			t.Fatalf("başa baş: %s %v, beklenen %s %v", ss[0].State, ss[0].Result, tc.state, tc.r)
		}
	}
	short := Setup{Dir: Down, Known: at.Unix(), Bottom: 105, Top: 109, Entry: 105, Stop: 111, Target: 90}
	cs := []market.Candle{bar(0, 104, 104.5, 103.5, 104), bar(1, 104, 105.5, 103.8, 104.5)}
	got := confirmed(tape{cs: cs, d: 300}, []Setup{short})
	if len(got) != 1 || got[0].Entry != 104.5 || got[0].Known != cs[1].Time.Unix()+300 || math.Abs(got[0].R-14.5/6.5) > 1e-9 {
		t.Fatalf("onaylı giriş: %+v", got)
	}
}
