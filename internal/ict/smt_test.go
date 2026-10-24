package ict

import (
	"testing"
	"time"

	"trader/internal/keylevels"
	"trader/internal/market"
)

// twoPeaks: 5 quiet bars, a peak, 10 quiet, a second peak, 5 quiet — two
// swing highs at bars 5 and 16 (swing 5).
func twoPeaks(first, second, base float64) []market.Candle {
	rows := flat(22, base)
	rows[5] = [4]float64{base, first, base - 0.5, base}
	rows[16] = [4]float64{base, second, base - 0.5, base}
	return bars(rows...)
}

func TestSMTAtHighs(t *testing.T) {
	a := twoPeaks(110, 112, 100) // higher high
	b := twoPeaks(50, 49, 45)    // lower high: the pair failed to confirm
	got := FindSMT(a, b, m15, Defaults, "binance:ETHUSDT", false)
	if len(got) != 1 {
		t.Fatalf("want one divergence, got %+v", got)
	}
	d := got[0]
	if d.Dir != Down || d.From != at(5) || d.To != at(16) || d.PriceTo != 112 || d.OtherTo != 49 || d.With != "binance:ETHUSDT" {
		t.Errorf("bearish SMT at the two highs: %+v", d)
	}
	if d.Known != at(22) {
		t.Errorf("known when the second swing is confirmed (bar 21 closes): %d", d.Known)
	}
	// Both make higher highs: agreement, nothing to read.
	if got := FindSMT(a, twoPeaks(50, 51, 45), m15, Defaults, "x", false); len(got) != 0 {
		t.Errorf("both higher: no divergence, got %+v", got)
	}
	// The pair made the higher high and the chart did not: also SMT.
	if got := FindSMT(twoPeaks(110, 109, 100), twoPeaks(50, 51, 45), m15, Defaults, "x", false); len(got) != 1 || got[0].Dir != Down {
		t.Errorf("the chart failing while the pair runs is SMT too: %+v", got)
	}
}

func TestSMTInverse(t *testing.T) {
	// EURUSD makes a higher high; the dollar index should make a lower low.
	a := twoPeaks(110, 112, 100)
	dipRows := flat(22, 100)
	dipRows[5] = [4]float64{100, 100.5, 95, 100}
	dipRows[16] = [4]float64{100, 100.5, 94, 100}
	if got := FindSMT(a, bars(dipRows...), m15, Defaults, "dxy", true); len(got) != 0 {
		t.Errorf("DXY made the lower low: in step, no divergence, got %+v", got)
	}
	dipRows[16] = [4]float64{100, 100.5, 96, 100}
	if got := FindSMT(a, bars(dipRows...), m15, Defaults, "dxy", true); len(got) != 1 || got[0].Dir != Down || got[0].OtherTo != 96 {
		t.Errorf("DXY held its low while EURUSD made a high: SMT, got %+v", got)
	}
}

func TestSMTNeedsThePairNearby(t *testing.T) {
	a := twoPeaks(110, 112, 100)
	b := twoPeaks(50, 49, 45)
	b = append(b[:3], b[19:]...) // the pair has no bars near either swing
	if got := FindSMT(a, b, m15, Defaults, "x", false); len(got) != 0 {
		t.Errorf("no pair bars around the swings: nothing to compare, got %+v", got)
	}
}

func TestPair(t *testing.T) {
	cases := map[string]string{
		"binance:BTCUSDT": "binance:ETHUSDT", "binance:SOLUSDT": "binance:BTCUSDT",
		"yahoo:EURUSD=X": "yahoo:GBPUSD=X", "binance:PAXGUSDT": "yahoo:SI=F", "yahoo:^GSPC": "yahoo:^NDX",
		"yahoo:AAPL": "",
	}
	for in, want := range cases {
		if got, _ := Pair(in); got != want {
			t.Errorf("Pair(%s) = %q, want %q", in, got, want)
		}
	}
}

// As with the other objects: what was read by bar k is what the full read
// says about bar k — no divergence or range appears early, none is withdrawn
// or changes its outcome later.
func TestCRTAndSMTNoRepaint(t *testing.T) {
	a, b := walk(900, 7), walk(900, 8)
	full := FindSMT(a, b, m15, Defaults, "x", false)
	fullCRT := FindCRT(Resample(hours(a), "4h", keylevels.UTC, a[len(a)-1].Time.Add(m15)), "4h", a)
	if len(full) == 0 || len(fullCRT) == 0 {
		t.Fatalf("the walks should produce both: %d SMT, %d CRT", len(full), len(fullCRT))
	}
	for k := 60; k <= len(a); k += 53 {
		cut := a[k-1].Time.Add(m15)
		for i, d := range FindSMT(a[:k], b[:k], m15, Defaults, "x", false) {
			if i >= len(full) || full[i] != d || d.Known > cut.Unix() {
				t.Fatalf("k %d: divergence %d differs or comes from the future: %+v", k, i, d)
			}
		}
		for _, r := range FindCRT(Resample(hours(a[:k]), "4h", keylevels.UTC, cut), "4h", a[:k]) {
			var f *Range
			for j := range fullCRT {
				if fullCRT[j].Start == r.Start {
					f = &fullCRT[j]
				}
			}
			if f == nil || r.End > cut.Unix() || f.High != r.High || f.Sweep != r.Sweep {
				t.Fatalf("k %d: range %+v not in the full read, or from the future", k, r)
			}
			if r.State != "open" && (r.State != f.State || r.At != f.At) {
				t.Fatalf("k %d: an outcome was rewritten: %+v vs %+v", k, r, *f)
			}
		}
	}
}

// hours folds 15-minute bars into the hourly series Resample takes.
func hours(cs []market.Candle) []market.Candle {
	var out []market.Candle
	for _, c := range cs {
		h := c.Time.Truncate(time.Hour)
		if n := len(out); n > 0 && out[n-1].Time.Equal(h) {
			out[n-1].High = max(out[n-1].High, c.High)
			out[n-1].Low = min(out[n-1].Low, c.Low)
			out[n-1].Close = c.Close
			continue
		}
		c.Time = h
		out = append(out, c)
	}
	return out
}
