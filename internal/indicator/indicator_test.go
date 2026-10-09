package indicator

import (
	"math"
	"testing"
)

func approx(t *testing.T, got, want, tol float64, msg string) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s: got %v, want %v (±%v)", msg, got, want, tol)
	}
}

func TestSMA(t *testing.T) {
	xs := []float64{1, 2, 3, 4, 5}
	got := SMA(xs, 3)
	if !math.IsNaN(got[0]) || !math.IsNaN(got[1]) {
		t.Errorf("first %d values must be NaN, got %v", 2, got[:2])
	}
	approx(t, got[2], 2, 1e-9, "SMA[2]")
	approx(t, got[4], 4, 1e-9, "SMA[4]")
}

func TestSMAShortInput(t *testing.T) {
	got := SMA([]float64{1, 2}, 5)
	for i, v := range got {
		if !math.IsNaN(v) {
			t.Errorf("index %d: want NaN, got %v", i, v)
		}
	}
}

func TestEMASeedsWithSMA(t *testing.T) {
	xs := []float64{1, 2, 3, 4, 5, 6}
	got := EMA(xs, 3)
	approx(t, got[2], 2, 1e-9, "EMA seed")
	// k = 2/(3+1) = 0.5, so EMA[3] = (4-2)*0.5 + 2 = 3.
	approx(t, got[3], 3, 1e-9, "EMA[3]")
	approx(t, got[4], 4, 1e-9, "EMA[4]")
}

func TestRSIAllGainsIs100(t *testing.T) {
	xs := make([]float64, 30)
	for i := range xs {
		xs[i] = float64(i + 1)
	}
	got := RSI(xs, 14)
	approx(t, got[len(got)-1], 100, 1e-9, "RSI of a pure uptrend")
}

func TestRSIAllLossesIsZero(t *testing.T) {
	xs := make([]float64, 30)
	for i := range xs {
		xs[i] = float64(100 - i)
	}
	got := RSI(xs, 14)
	approx(t, got[len(got)-1], 0, 1e-9, "RSI of a pure downtrend")
}

func TestRSIInRange(t *testing.T) {
	xs := []float64{44, 44.34, 44.09, 44.15, 43.61, 44.33, 44.83, 45.10, 45.42, 45.84,
		46.08, 45.89, 46.03, 45.61, 46.28, 46.28, 46.00, 46.03, 46.41, 46.22}
	got := RSI(xs, 14)
	for i := 14; i < len(got); i++ {
		if got[i] < 0 || got[i] > 100 {
			t.Fatalf("RSI[%d] = %v out of range", i, got[i])
		}
	}
	// Cross-checked against an independent Wilder implementation.
	approx(t, got[14], 72.4409, 1e-3, "RSI[14]")
	approx(t, got[16], 68.0885, 1e-3, "RSI[16]")
	approx(t, got[19], 67.8905, 1e-3, "RSI[19]")
}

func TestHighestExcludesCurrentBar(t *testing.T) {
	xs := []float64{1, 5, 2, 3}
	got := Highest(xs, 2)
	if !math.IsNaN(got[1]) {
		t.Errorf("index 1 needs 2 prior bars, want NaN, got %v", got[1])
	}
	approx(t, got[2], 5, 1e-9, "Highest[2] over bars 0..1")
	approx(t, got[3], 5, 1e-9, "Highest[3] over bars 1..2")
}

func TestLowestExcludesCurrentBar(t *testing.T) {
	xs := []float64{4, 1, 3, 2}
	got := Lowest(xs, 2)
	approx(t, got[2], 1, 1e-9, "Lowest[2]")
	approx(t, got[3], 1, 1e-9, "Lowest[3]")
}

func TestStdev(t *testing.T) {
	got := Stdev([]float64{2, 4, 4, 4, 5, 5, 7, 9}, 8)
	approx(t, got[7], 2, 1e-9, "population stdev")
}

func TestATRUsesTrueRangeAndWilderSmoothing(t *testing.T) {
	// Bar 2 gaps up: its own range is 1, but measured from the previous close
	// it moved 5, which is what the true range counts.
	high := []float64{11, 11, 16, 16}
	low := []float64{9, 9, 15, 14}
	close := []float64{10, 10, 15.5, 15}
	got := ATR(high, low, close, 2)
	if !math.IsNaN(got[0]) || !math.IsNaN(got[1]) {
		t.Fatalf("ısınma barları tanımsız olmalı: %v", got)
	}
	// TR1 = 2, TR2 = max(1, 6, 5) = 6 → first ATR = 4.
	approx(t, got[2], 4, 1e-12, "ilk ATR")
	// TR3 = max(2, 0.5, 1.5) = 2 → (4·1 + 2)/2 = 3.
	approx(t, got[3], 3, 1e-12, "Wilder yumuşatması")
}

// A lookback of zero or less has no previous bars to read. It used to index
// before the start of the slice and panic.
func TestRollingExtremesWithoutALookbackAreUndefined(t *testing.T) {
	xs := []float64{1, 2, 3, 4}
	for _, period := range []int{0, -1, -5} {
		for name, got := range map[string][]float64{
			"Highest": Highest(xs, period), "Lowest": Lowest(xs, period),
		} {
			if len(got) != len(xs) {
				t.Fatalf("%s(%d): %d değer", name, period, len(got))
			}
			for i, v := range got {
				if !math.IsNaN(v) {
					t.Fatalf("%s(%d)[%d] = %v, NaN olmalı", name, period, i, v)
				}
			}
		}
	}
}

func TestAllReturnFullLengthSlices(t *testing.T) {
	xs := []float64{1, 2, 3, 4, 5, 6, 7, 8}
	for name, got := range map[string][]float64{
		"SMA": SMA(xs, 3), "EMA": EMA(xs, 3), "RSI": RSI(xs, 3),
		"Highest": Highest(xs, 3), "Lowest": Lowest(xs, 3), "Stdev": Stdev(xs, 3),
	} {
		if len(got) != len(xs) {
			t.Errorf("%s returned %d values for %d inputs", name, len(got), len(xs))
		}
	}
}
