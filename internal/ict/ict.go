// Package ict finds the objects an ICT reading of a chart is built from: fair
// value gaps and their inversions, the liquidity resting above swing highs and
// below swing lows, the sweeps that take it, and the breaks of structure.
//
// Each object is a stated rule over prices, known at the close of a named bar
// and never revised after it. That is the whole difference between this and
// the ICT indicators that look flawless on a chart: a swing high that needs
// five bars to its right is not a swing high until those five bars have
// closed, and an indicator that draws it at the bar itself is showing the
// future. Replay here sees exactly what the live chart would have seen.
//
// What is left out is just as deliberate. Nothing here says what to do with a
// gap or a sweep; deciding which of them matter is the trader's reading, and
// the setups that combine them come later, measured, rather than asserted.
package ict

import (
	"math"
	"time"

	"trader/internal/indicator"
	"trader/internal/market"
)

// Options are the few judgement calls a mechanical reading cannot avoid. Each
// is in bars or in multiples of ATR, so one setting reads the same on BTC as
// on EURUSD.
type Options struct {
	// Swing is how many bars on each side a swing high must top (a swing low,
	// undercut) — and so how many bars after it it becomes known.
	Swing int `json:"swing"`
	// EqualATR is how close two swing highs (lows) must be to count as equal
	// highs (lows): one pool of liquidity rather than two.
	EqualATR float64 `json:"equalAtr"`
	// MinGapATR is the smallest fair value gap kept. Below it a "gap" is tick
	// noise, and a chart full of them hides the ones that mean something.
	MinGapATR float64 `json:"minGapAtr"`
	// DisplaceATR is the body a break candle needs to count as displacement.
	DisplaceATR float64 `json:"displaceAtr"`
	// HTFSwing is Swing on the higher timeframes. It is smaller because a bar
	// there is a session or a day: five daily bars each side would leave the
	// bias a week behind the market.
	HTFSwing int `json:"htfSwing"`
}

// Defaults are the settings the chart opens with.
var Defaults = Options{Swing: 5, EqualATR: 0.1, MinGapATR: 0.1, DisplaceATR: 1.0, HTFSwing: 3}

// Clamp keeps settings inside ranges where the reading still means something,
// filling any left at zero with its default.
func (o Options) Clamp() Options {
	if o.Swing <= 0 {
		o.Swing = Defaults.Swing
	}
	o.Swing = min(max(o.Swing, 2), 20)
	if o.HTFSwing <= 0 {
		o.HTFSwing = Defaults.HTFSwing
	}
	o.HTFSwing = min(max(o.HTFSwing, 1), 10)
	clamp := func(v, def, lo, hi float64) float64 {
		if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return def
		}
		return min(max(v, lo), hi)
	}
	o.EqualATR = clamp(o.EqualATR, Defaults.EqualATR, 0.02, 0.5)
	o.MinGapATR = clamp(o.MinGapATR, Defaults.MinGapATR, 0.01, 1)
	o.DisplaceATR = clamp(o.DisplaceATR, Defaults.DisplaceATR, 0.3, 3)
	return o
}

// Dir is the side an object faces.
type Dir string

const (
	Up   Dir = "up"
	Down Dir = "down"
)

// Gap is a fair value gap: three candles where the third leaves a range the
// first never reached, so price passed through it on one side only.
//
// Times are Unix seconds of a bar's open — where the chart draws it — except
// Known, which is the close that made the gap a fact.
type Gap struct {
	Dir    Dir     `json:"dir"` // up: a bullish gap, support below price
	Top    float64 `json:"top"`
	Bottom float64 `json:"bottom"`
	Start  int64   `json:"start"` // the first of the three candles
	Known  int64   `json:"known"`
	// Touched is the first bar back into the gap.
	Touched int64 `json:"touched,omitempty"`
	// End is the bar that reached the far edge: the gap is filled, or — if
	// that bar closed beyond the edge — inverted.
	End   int64  `json:"end,omitempty"`
	State string `json:"state"` // open | filled | inverted
	// Inversion is the gap's second life. A gap closed through turns: the
	// support a bullish gap gave becomes resistance, and it stays an IFVG
	// until price trades through it the other way.
	Inversion *Inversion `json:"inversion,omitempty"`
	Tag       *Tag       `json:"tag,omitempty"`
}

// Inversion is when a gap turned and when it was traded through again.
type Inversion struct {
	At  int64 `json:"at"`
	End int64 `json:"end,omitempty"`
	Tag *Tag  `json:"tag,omitempty"`
}

// Pool is liquidity: the stops resting above a swing high (buy-side, BSL) or
// below a swing low (sell-side, SSL). Two or more swings within EqualATR of
// each other are one pool — equal highs, equal lows — priced at the extreme,
// where the stops above all of them sit.
type Pool struct {
	Side   string  `json:"side"` // bsl | ssl
	Price  float64 `json:"price"`
	Points []int64 `json:"points"` // the swings holding it, oldest first
	Known  int64   `json:"known"`  // when the latest of them was confirmed
	// TakenAt is the first bar that traded through the pool. Swept means it
	// closed back on the pool's side — the stops were taken and price turned —
	// rather than breaking through and holding.
	TakenAt int64   `json:"takenAt,omitempty"`
	Swept   bool    `json:"swept,omitempty"`
	Reach   float64 `json:"reach,omitempty"` // how far the taking bar went
	Tag     *Tag    `json:"tag,omitempty"`   // the sweep's place, when swept
}

// Break is a close through the most recent swing high or low. With the trend
// it is a break of structure (BOS); against it, a market structure shift
// (MSS). Strong marks a break candle with displacement.
type Break struct {
	Kind   string  `json:"kind"` // bos | mss
	Dir    Dir     `json:"dir"`
	Price  float64 `json:"price"` // the swing broken
	From   int64   `json:"from"`  // the swing's bar
	At     int64   `json:"at"`    // the bar that closed through
	Strong bool    `json:"strong"`
	Tag    *Tag    `json:"tag,omitempty"`
}

// Point is a swing: its price, its bar, and the close that confirmed it.
type Point struct {
	Price float64 `json:"price"`
	At    int64   `json:"at"`
	Known int64   `json:"known"`
}

// Result is a reading of a series.
type Result struct {
	Gaps   []Gap   `json:"gaps"`
	Pools  []Pool  `json:"pools"`
	Breaks []Break `json:"breaks"`
	// Trend is the direction of the latest break, empty before the first.
	Trend Dir `json:"trend,omitempty"`
	// ATR is the latest average true range, the unit the options are in.
	ATR float64 `json:"atr"`
	// High and Low are the latest confirmed swing high and low, broken or
	// not: with the bars since them, they bound the dealing range.
	High *Point `json:"high,omitempty"`
	Low  *Point `json:"low,omitempty"`
	// Above and Below are the swings a close has yet to clear: the next break
	// up and down, and so what confirms the trend and what turns it. Each is
	// gone once broken, until a new swing forms on that side.
	Above *Point `json:"above,omitempty"`
	Below *Point `json:"below,omitempty"`
}

const atrPeriod = 14

// Find reads a series of closed candles, oldest first, of bar length d.
// Candles still forming must already be gone: an object read off a bar that
// has not closed is one the next tick can take back.
func Find(cs []market.Candle, d time.Duration, o Options) Result {
	o = o.Clamp()
	closeAt := func(i int) int64 { return cs[i].Time.Add(d).Unix() }
	// A missing bar inside a day is the market shut — a holiday, a futures
	// halt — and the jump across it is an opening gap, not a fair value gap.
	// Daily and longer bars skip weekends as a matter of course.
	contiguous := func(i int) bool {
		if d >= 24*time.Hour {
			return true
		}
		return cs[i].Time.Sub(cs[i-1].Time) <= d+d/2
	}
	return read(cs, closeAt, contiguous, o)
}

// FindHTF reads closed higher-timeframe candles of a frame, with the
// higher-timeframe swing. Each object is known at its candle's nominal close.
func FindHTF(htf []HTF, frame string, o Options) Result {
	o = o.Clamp()
	o.Swing = o.HTFSwing
	cs := make([]market.Candle, len(htf))
	for i := range htf {
		cs[i] = htf[i].Candle
	}
	closeAt := func(i int) int64 { return htf[i].End.Unix() }
	d := frames[frame]
	contiguous := func(i int) bool {
		if d >= 24*time.Hour {
			return true
		}
		return htf[i].Time.Sub(htf[i-1].End) <= d/2
	}
	return read(cs, closeAt, contiguous, o)
}

// read is the one pass both readings share, over clamped options.
func read(cs []market.Candle, closeAt func(int) int64, contiguous func(int) bool, o Options) Result {
	res := Result{Gaps: []Gap{}, Pools: []Pool{}, Breaks: []Break{}}
	n := len(cs)
	if n < 3 {
		return res
	}
	atr := atrSeries(cs)
	res.ATR = atr[n-1]
	t := func(i int) int64 { return cs[i].Time.Unix() }

	var gaps []*Gap   // every gap, in order
	var live []*Gap   // gaps still open or inverted and not yet traded back
	var pools []*Pool // every pool, in order
	var open []*Pool  // pools not yet taken
	type swing struct {
		price float64
		at    int
	}
	var lastHigh, lastLow *swing

	for k := 0; k < n; k++ {
		c := cs[k]

		// 1. What this bar did to the gaps known before it.
		kept := live[:0]
		for _, g := range live {
			stepGap(g, c, t(k))
			if g.State == "open" || (g.State == "inverted" && g.Inversion.End == 0) {
				kept = append(kept, g)
			}
		}
		live = kept

		// 2. What it did to the pools known before it.
		still := open[:0]
		for _, p := range open {
			taken := (p.Side == "bsl" && c.High > p.Price) || (p.Side == "ssl" && c.Low < p.Price)
			if !taken {
				still = append(still, p)
				continue
			}
			p.TakenAt = t(k)
			if p.Side == "bsl" {
				p.Swept, p.Reach = c.Close <= p.Price, c.High
			} else {
				p.Swept, p.Reach = c.Close >= p.Price, c.Low
			}
		}
		open = still

		// 3. Breaks, against the swings known by the previous close.
		if lastHigh != nil && c.Close > lastHigh.price {
			res.Breaks = append(res.Breaks, newBreak(Up, res.Trend, lastHigh.price, t(lastHigh.at), t(k), c, atr[k], o))
			res.Trend = Up
			lastHigh = nil
		}
		if lastLow != nil && c.Close < lastLow.price {
			res.Breaks = append(res.Breaks, newBreak(Down, res.Trend, lastLow.price, t(lastLow.at), t(k), c, atr[k], o))
			res.Trend = Down
			lastLow = nil
		}

		// 4. A gap whose third candle is this one.
		if k >= 2 && contiguous(k-1) && contiguous(k) {
			a, b := cs[k-2], c
			least := o.MinGapATR * atr[k]
			if b.Low > a.High && b.Low-a.High >= least {
				g := &Gap{Dir: Up, Top: b.Low, Bottom: a.High, Start: t(k - 2), Known: closeAt(k), State: "open"}
				gaps, live = append(gaps, g), append(live, g)
			} else if b.High < a.Low && a.Low-b.High >= least {
				g := &Gap{Dir: Down, Top: a.Low, Bottom: b.High, Start: t(k - 2), Known: closeAt(k), State: "open"}
				gaps, live = append(gaps, g), append(live, g)
			}
		}

		// 5. A swing whose last confirming bar is this one.
		i := k - o.Swing
		if i < o.Swing {
			continue
		}
		if isSwingHigh(cs, i, o.Swing) {
			lastHigh = &swing{cs[i].High, i}
			res.High = &Point{cs[i].High, t(i), closeAt(k)}
			pools, open = addPool(pools, open, "bsl", cs[i].High, t(i), closeAt(k), o.EqualATR*atr[k])
		}
		if isSwingLow(cs, i, o.Swing) {
			lastLow = &swing{cs[i].Low, i}
			res.Low = &Point{cs[i].Low, t(i), closeAt(k)}
			pools, open = addPool(pools, open, "ssl", cs[i].Low, t(i), closeAt(k), o.EqualATR*atr[k])
		}
	}
	// An unbroken swing is always the latest one on its side: a newer swing
	// replaces it, a close through it clears it.
	if lastHigh != nil {
		p := *res.High
		res.Above = &p
	}
	if lastLow != nil {
		p := *res.Low
		res.Below = &p
	}

	for _, g := range gaps {
		res.Gaps = append(res.Gaps, *g)
	}
	for _, p := range pools {
		res.Pools = append(res.Pools, *p)
	}
	return res
}

// stepGap applies one bar to a gap that was known before it.
func stepGap(g *Gap, c market.Candle, at int64) {
	switch g.State {
	case "open":
		var entered, through, closedBeyond bool
		if g.Dir == Up {
			entered, through, closedBeyond = c.Low <= g.Top, c.Low <= g.Bottom, c.Close < g.Bottom
		} else {
			entered, through, closedBeyond = c.High >= g.Bottom, c.High >= g.Top, c.Close > g.Top
		}
		if entered && g.Touched == 0 {
			g.Touched = at
		}
		if !through {
			return
		}
		g.End = at
		if closedBeyond {
			g.State = "inverted"
			g.Inversion = &Inversion{At: at}
		} else {
			g.State = "filled"
		}
	case "inverted":
		// Traded back through the edge it used to be supported from.
		if g.Inversion.End == 0 && g.Inversion.At != at {
			if (g.Dir == Up && c.High >= g.Top) || (g.Dir == Down && c.Low <= g.Bottom) {
				g.Inversion.End = at
			}
		}
	}
}

func newBreak(dir, trend Dir, price float64, from, at int64, c market.Candle, atr float64, o Options) Break {
	kind := "bos"
	if trend != "" && trend != dir {
		kind = "mss"
	}
	return Break{
		Kind: kind, Dir: dir, Price: price, From: from, At: at,
		Strong: math.Abs(c.Close-c.Open) >= o.DisplaceATR*atr,
	}
}

// addPool records a new swing as liquidity, folding it into the latest
// untaken pool on the same side within tol of it: that is what equal highs
// are, one cluster of stops, not two.
//
// Only a swing that stopped short of the pool can fold into it. One that went
// over, by however little, ran those stops on its own bar — a sweep, recorded
// then — and stands as a pool of its own. Merging the two afterwards would
// take a sweep back that the chart had already shown.
func addPool(pools, open []*Pool, side string, price float64, at, known int64, tol float64) ([]*Pool, []*Pool) {
	for k := len(open) - 1; k >= 0; k-- {
		p := open[k]
		if p.Side != side || math.Abs(p.Price-price) > tol {
			continue
		}
		p.Points = append(p.Points, at)
		p.Known = known
		if (side == "bsl" && price > p.Price) || (side == "ssl" && price < p.Price) {
			p.Price = price
		}
		return pools, open
	}
	p := &Pool{Side: side, Price: price, Points: []int64{at}, Known: known}
	return append(pools, p), append(open, p)
}

// isSwingHigh: higher than the bars before it, and not topped by those after.
// The asymmetry keeps a flat top of two equal bars to one swing, the first.
func isSwingHigh(cs []market.Candle, i, n int) bool {
	h := cs[i].High
	for j := i - n; j < i; j++ {
		if cs[j].High >= h {
			return false
		}
	}
	for j := i + 1; j <= i+n; j++ {
		if cs[j].High > h {
			return false
		}
	}
	return true
}

func isSwingLow(cs []market.Candle, i, n int) bool {
	l := cs[i].Low
	for j := i - n; j < i; j++ {
		if cs[j].Low <= l {
			return false
		}
	}
	for j := i + 1; j <= i+n; j++ {
		if cs[j].Low < l {
			return false
		}
	}
	return true
}

// atrSeries is Wilder's ATR with its warm-up filled by the first value, so the
// tolerances have a unit from the first bar. A series too short for the
// period uses its mean range.
func atrSeries(cs []market.Candle) []float64 {
	n := len(cs)
	hi, lo, cl := make([]float64, n), make([]float64, n), make([]float64, n)
	sum := 0.0
	for i, c := range cs {
		hi[i], lo[i], cl[i] = c.High, c.Low, c.Close
		sum += c.High - c.Low
	}
	out := indicator.ATR(hi, lo, cl, atrPeriod)
	first := sum / float64(n)
	if n > atrPeriod {
		first = out[atrPeriod]
	}
	for i := range out {
		if math.IsNaN(out[i]) {
			out[i] = first
		}
	}
	return out
}
