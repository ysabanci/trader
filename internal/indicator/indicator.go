// Package indicator implements the technical indicators the strategies use.
// Every function returns a slice the same length as its input; positions with
// too little history to compute are NaN, so callers can index by bar number.
package indicator

import "math"

// NaN marks a bar that lacks enough history for the indicator.
var NaN = math.NaN()

// SMA returns the simple moving average over period bars.
func SMA(xs []float64, period int) []float64 {
	out := fill(len(xs))
	if period <= 0 || len(xs) < period {
		return out
	}
	var sum float64
	for i, x := range xs {
		sum += x
		if i >= period {
			sum -= xs[i-period]
		}
		if i >= period-1 {
			out[i] = sum / float64(period)
		}
	}
	return out
}

// EMA returns the exponential moving average, seeded with the first SMA value.
func EMA(xs []float64, period int) []float64 {
	out := fill(len(xs))
	if period <= 0 || len(xs) < period {
		return out
	}
	k := 2 / (float64(period) + 1)
	var seed float64
	for i := 0; i < period; i++ {
		seed += xs[i]
	}
	out[period-1] = seed / float64(period)
	for i := period; i < len(xs); i++ {
		out[i] = (xs[i]-out[i-1])*k + out[i-1]
	}
	return out
}

// RSI returns Wilder's relative strength index in the 0..100 range.
func RSI(xs []float64, period int) []float64 {
	out := fill(len(xs))
	if period <= 0 || len(xs) <= period {
		return out
	}
	var gain, loss float64
	for i := 1; i <= period; i++ {
		d := xs[i] - xs[i-1]
		if d > 0 {
			gain += d
		} else {
			loss -= d
		}
	}
	gain /= float64(period)
	loss /= float64(period)
	out[period] = rsiFrom(gain, loss)
	for i := period + 1; i < len(xs); i++ {
		d := xs[i] - xs[i-1]
		var g, l float64
		if d > 0 {
			g = d
		} else {
			l = -d
		}
		// Wilder smoothing: an EMA with k = 1/period.
		gain = (gain*float64(period-1) + g) / float64(period)
		loss = (loss*float64(period-1) + l) / float64(period)
		out[i] = rsiFrom(gain, loss)
	}
	return out
}

func rsiFrom(gain, loss float64) float64 {
	if loss == 0 {
		if gain == 0 {
			return 50
		}
		return 100
	}
	return 100 - 100/(1+gain/loss)
}

// Highest returns the rolling maximum of the previous period bars, excluding the
// current one, so a breakout test never compares a bar against itself.
func Highest(xs []float64, period int) []float64 {
	out := fill(len(xs))
	if period <= 0 {
		return out
	}
	for i := period; i < len(xs); i++ {
		m := xs[i-period]
		for j := i - period + 1; j < i; j++ {
			m = max(m, xs[j])
		}
		out[i] = m
	}
	return out
}

// Lowest returns the rolling minimum of the previous period bars, excluding the
// current one.
func Lowest(xs []float64, period int) []float64 {
	out := fill(len(xs))
	if period <= 0 {
		return out
	}
	for i := period; i < len(xs); i++ {
		m := xs[i-period]
		for j := i - period + 1; j < i; j++ {
			m = min(m, xs[j])
		}
		out[i] = m
	}
	return out
}

// ATR returns Wilder's average true range. The first value, at index period,
// is the plain mean of the first period true ranges; every later one is
// smoothed with k = 1/period, the same scheme RSI uses. Bar 0 has no previous
// close, so its true range is not defined and the series starts after it.
func ATR(high, low, close []float64, period int) []float64 {
	n := len(close)
	out := fill(n)
	if period <= 0 || len(high) != n || len(low) != n || n <= period {
		return out
	}
	tr := func(i int) float64 {
		return max(high[i]-low[i], math.Abs(high[i]-close[i-1]), math.Abs(low[i]-close[i-1]))
	}
	var sum float64
	for i := 1; i <= period; i++ {
		sum += tr(i)
	}
	atr := sum / float64(period)
	out[period] = atr
	for i := period + 1; i < n; i++ {
		atr = (atr*float64(period-1) + tr(i)) / float64(period)
		out[i] = atr
	}
	return out
}

// Stdev returns the rolling population standard deviation over period bars.
func Stdev(xs []float64, period int) []float64 {
	out := fill(len(xs))
	if period <= 1 || len(xs) < period {
		return out
	}
	for i := period - 1; i < len(xs); i++ {
		var sum float64
		for j := i - period + 1; j <= i; j++ {
			sum += xs[j]
		}
		mean := sum / float64(period)
		var ss float64
		for j := i - period + 1; j <= i; j++ {
			d := xs[j] - mean
			ss += d * d
		}
		out[i] = math.Sqrt(ss / float64(period))
	}
	return out
}

func fill(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = NaN
	}
	return out
}
