package ict

import "trader/internal/market"

// CISD is a change in the state of delivery: a close beyond the open of the
// run of candles that delivered price to its latest extreme. Price was being
// delivered up by a run of up-closing candles; a close below where that run
// began says the delivery has turned. It comes before an MSS — no swing has
// to form and break first — which is why it is read as the early warning and
// the MSS as the confirmation.
type CISD struct {
	Dir   Dir     `json:"dir"`   // down: closed below the open of the up-run into the high
	Level float64 `json:"level"` // that open
	From  int64   `json:"from"`  // the run's first candle
	// Extreme is the high (low) the run delivered price to, at its bar.
	Extreme   float64 `json:"extreme"`
	ExtremeAt int64   `json:"extremeAt"`
	At        int64   `json:"at"` // the candle that closed through Level
	Tag       *Tag    `json:"tag,omitempty"`
}

// FindCISD reads closed candles, oldest first. The states alternate: after a
// bearish change only a bullish one can follow, read off the low made since
// the high that turned — a market already delivering down cannot turn down
// again. Each is known at the close of its At bar, from bars before it.
func FindCISD(cs []market.Candle) []CISD {
	out := []CISD{}
	if len(cs) < 2 {
		return out
	}
	var state Dir
	hi, lo := 0, 0 // the extremes since the last change, by index
	for k := 1; k < len(cs); k++ {
		c := cs[k]
		if state != Down {
			if j, level, ok := runStart(cs, hi, true); ok && c.Close < level {
				out = append(out, CISD{
					Dir: Down, Level: level, From: cs[j].Time.Unix(),
					Extreme: cs[hi].High, ExtremeAt: cs[hi].Time.Unix(), At: c.Time.Unix(),
				})
				state = Down
				lo = extremeFrom(cs, hi, k, false)
				continue
			}
		}
		if state != Up {
			if j, level, ok := runStart(cs, lo, false); ok && c.Close > level {
				out = append(out, CISD{
					Dir: Up, Level: level, From: cs[j].Time.Unix(),
					Extreme: cs[lo].Low, ExtremeAt: cs[lo].Time.Unix(), At: c.Time.Unix(),
				})
				state = Up
				hi = extremeFrom(cs, lo, k, true)
				continue
			}
		}
		if c.High > cs[hi].High {
			hi = k
		}
		if c.Low < cs[lo].Low {
			lo = k
		}
	}
	return out
}

// runStart finds the run that delivered price to the extreme at e: the
// consecutive candles closing that way and ending at e — or at the candle
// before, when e itself made the extreme on a wick and closed the other way.
// It returns the run's first candle and that candle's open. With no run there
// was no delivery to change, and ok is false.
func runStart(cs []market.Candle, e int, up bool) (j int, level float64, ok bool) {
	with := func(c market.Candle) bool {
		if up {
			return c.Close > c.Open
		}
		return c.Close < c.Open
	}
	end := e
	if !with(cs[end]) && end > 0 && with(cs[end-1]) {
		end--
	}
	if !with(cs[end]) {
		return 0, 0, false
	}
	j = end
	for j > 0 && with(cs[j-1]) {
		j--
	}
	return j, cs[j].Open, true
}

// extremeFrom is the index of the highest high (lowest low) in cs[from..to],
// the first of equals.
func extremeFrom(cs []market.Candle, from, to int, high bool) int {
	best := from
	for i := from + 1; i <= to; i++ {
		if (high && cs[i].High > cs[best].High) || (!high && cs[i].Low < cs[best].Low) {
			best = i
		}
	}
	return best
}
