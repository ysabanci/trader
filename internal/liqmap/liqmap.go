// Package liqmap estimates where leveraged futures positions on a symbol
// would be liquidated — the zones the public heatmaps draw — and tells when
// price walks into one.
//
// Nobody publishes where positions sit, so this is an estimate, made the way
// those heatmaps make theirs: the open interest added in each hour is taken
// as new positions opened at that hour's price, long and short alike, spread
// over the leverage traders use; each slice is liquidated at its leverage's
// distance, and dropped once price has traded through it. Open interest that
// falls closes positions everywhere in proportion. What is left, gathered by
// price, is where liquidations are waiting.
package liqmap

import (
	"math"
	"slices"
	"sort"
	"time"
)

// Bar is one hour of the futures market: its range and its open interest at
// the close, in the base coin.
type Bar struct {
	Time             time.Time
	High, Low, Close float64
	OI               float64
}

// tiers is the leverage new positions are spread over, with each one's share.
var tiers = []struct{ lev, share float64 }{
	{5, 0.10}, {10, 0.25}, {25, 0.30}, {50, 0.25}, {100, 0.10},
}

// mmr is the maintenance margin a position is liquidated at.
const mmr = 0.005

// slice is positions of one leverage opened in one hour.
type slice struct {
	price float64 // where they are liquidated
	usd   float64
	long  bool
}

// Estimate returns the zones where the positions opened over bars, oldest
// first, wait to be liquidated, as seen from price.
func Estimate(bars []Bar, price float64) []Zone {
	return zones(pending(bars), price)
}

// pending walks the bars, oldest first, and returns the positions not yet
// liquidated.
func pending(bars []Bar) []slice {
	var open []slice
	for i := 1; i < len(bars); i++ {
		b, prev := bars[i], bars[i-1]
		// The hour's range liquidates what it reached.
		kept := open[:0]
		for _, s := range open {
			if (s.long && b.Low <= s.price) || (!s.long && b.High >= s.price) {
				continue
			}
			kept = append(kept, s)
		}
		open = kept
		switch d := b.OI - prev.OI; {
		case d > 0:
			p := (b.High + b.Low + b.Close) / 3
			usd := d * p
			for _, t := range tiers {
				open = append(open,
					slice{price: p * (1 - 1/t.lev + mmr), usd: usd * t.share, long: true},
					slice{price: p * (1 + 1/t.lev - mmr), usd: usd * t.share, long: false})
			}
		case d < 0 && prev.OI > 0:
			f := b.OI / prev.OI
			for k := range open {
				open[k].usd *= f
			}
		}
	}
	return open
}

// Zone is a band of price where liquidations gather: longs' below price,
// shorts' above.
type Zone struct {
	Long      bool
	Low, High float64
	USD       float64
}

// maxDistance is how far from price a zone is looked for.
const maxDistance = 0.10

// perSide is how many clusters each side keeps: the largest ones. A cluster
// under a fifth of its side's largest is noise — but a smaller one near price
// is still kept, as it is the one price meets first.
const perSide = 4

// zones gathers what is pending into bins near price and returns each side's
// largest clusters, nearest first, those that overlap made one. A cluster is a
// bin heavier than its neighbours, spanning it and them.
func zones(open []slice, price float64) []Zone {
	step := Step(price)
	type key struct {
		bin  int
		long bool
	}
	w := map[key]float64{}
	for _, s := range open {
		if math.Abs(s.price/price-1) > maxDistance || s.long != (s.price < price) {
			continue
		}
		w[key{int(math.Floor(s.price / step)), s.long}] += s.usd
	}
	var out []Zone
	for _, long := range []bool{true, false} {
		near := func(b int) float64 { return w[key{b - 1, long}] + w[key{b, long}] + w[key{b + 1, long}] }
		// A bin outweighs another by its neighbourhood, and on a tie by
		// itself: a lone bin ties with both its neighbours' neighbourhoods.
		better := func(a, b int) bool {
			na, nb := near(a), near(b)
			return na > nb || (na == nb && w[key{a, long}] > w[key{b, long}])
		}
		var peaks []Zone
		top := 0.0
		for k := range w {
			if k.long != long {
				continue
			}
			if !better(k.bin, k.bin-1) || better(k.bin+1, k.bin) {
				continue // not a peak
			}
			v := near(k.bin)
			peaks = append(peaks, Zone{Long: long, Low: float64(k.bin-1) * step, High: float64(k.bin+2) * step, USD: v})
			top = math.Max(top, v)
		}
		sort.Slice(peaks, func(i, j int) bool { return peaks[i].USD > peaks[j].USD })
		var kept []Zone
		for _, z := range peaks {
			if len(kept) == perSide || z.USD < top/5 {
				break
			}
			kept = append(kept, z)
		}
		// The nearest cluster of some weight, however it ranks.
		var first *Zone
		for k := range peaks {
			z := &peaks[k]
			if z.USD >= top/10 && (first == nil || math.Abs(mid(*z)-price) < math.Abs(mid(*first)-price)) {
				first = z
			}
		}
		if first != nil && !slices.Contains(kept, *first) {
			kept = append(kept, *first)
		}
		out = append(out, merged(kept, price)...)
	}
	return out
}

// merged joins one side's overlapping zones and orders them nearest first.
func merged(zs []Zone, price float64) []Zone {
	sort.Slice(zs, func(i, j int) bool { return zs[i].Low < zs[j].Low })
	var out []Zone
	for _, z := range zs {
		if n := len(out); n > 0 && z.Low <= out[n-1].High {
			out[n-1].High = math.Max(out[n-1].High, z.High)
			out[n-1].USD += z.USD
			continue
		}
		out = append(out, z)
	}
	sort.Slice(out, func(i, j int) bool { return math.Abs(mid(out[i])-price) < math.Abs(mid(out[j])-price) })
	return out
}

func mid(z Zone) float64 { return (z.Low + z.High) / 2 }

// Step is a bin's width: a round number near a fifth of a percent of price —
// 200 for BTC at 80,000, 0.2 for SOL at 96.
func Step(price float64) float64 {
	raw := price * 0.002
	exp := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if m*exp >= raw {
			return m * exp
		}
	}
	return 10 * exp
}
