package ict

import (
	"math"
	"time"

	"trader/internal/market"
)

// The chart's ICT objects, defined as REFERANS.md defines them and measured
// there: what the chart labels a market structure shift, the liquidity ICT
// names, the order block's two lines and the optimal trade entry. Each is
// read off closed bars and known at the close that made it a fact; nothing
// read later moves an earlier one.

// Shift is ICT's market structure shift: liquidity raided, then within a
// dozen bars a close through the short-term swing the run into the raid
// started from, the leg displaced (a body of at least an ATR its way).
type Shift struct {
	Dir     Dir     `json:"dir"`
	Level   float64 `json:"level"`   // the short-term swing broken
	From    int64   `json:"from"`    // that swing's bar
	At      int64   `json:"at"`      // the bar that closed through it
	Took    string  `json:"took"`    // the liquidity the raid ran: htf, PDH/PDL, PWH/PWL, Asya, Londra
	Sweep   int64   `json:"sweep"`   // the raid's extreme bar
	SweepPx float64 `json:"sweepPx"` // and the extreme
	Disp    float64 `json:"disp"`    // the leg's largest body its way, in ATR
}

// FindShifts reads the displaced shifts off closed bars of length d. The
// liquidity raided is the frame above's short-term swings, the previous
// day's and week's highs and lows, and — for markets with sessions — the
// Asian and London ranges.
func FindShifts(cs []market.Candle, d time.Duration, sessions bool) []Shift {
	out := []Shift{}
	o := ICT22Defaults
	o.Frame, o.Sessions = FrameAbove(d), sessions
	o.OnBreak = func(s Shift) {
		if s.Disp >= 1 {
			out = append(out, s)
		}
	}
	FindICT22(cs, d, o)
	return out
}

// FrameAbove is the frame whose swings are a bar length's liquidity: 15
// minutes for 5-minute bars, four bars' worth from there up.
func FrameAbove(d time.Duration) time.Duration {
	switch {
	case d < 5*time.Minute:
		return 5 * time.Minute
	case d < 15*time.Minute:
		return 15 * time.Minute
	}
	return 4 * d
}

// Liquidity is a level ICT names as resting stops: equal highs or lows (two
// or more short-term swings within a tenth of an ATR, untaken between them)
// and intermediate-term highs or lows (a short-term swing with a lesser one
// each side).
type Liquidity struct {
	Kind    string  `json:"kind"` // EQH | EQL | ITH | ITL
	Side    string  `json:"side"` // bsl | ssl
	Price   float64 `json:"price"`
	Points  []int64 `json:"points"` // the swings' bars, oldest first
	Known   int64   `json:"known"`  // when it was first a fact
	TakenAt int64   `json:"takenAt,omitempty"`
	// Swept: the bar that took it closed back on its side. Reach is how far
	// that bar went.
	Swept bool    `json:"swept,omitempty"`
	Reach float64 `json:"reach,omitempty"`
}

// FindLiquidity reads the equal and intermediate highs and lows off closed
// bars of length d.
func FindLiquidity(cs []market.Candle, d time.Duration) []Liquidity {
	n := len(cs)
	if n < 3 {
		return []Liquidity{}
	}
	atr := atrSeries(cs)
	t := func(i int) int64 { return cs[i].Time.Unix() }
	closeAt := func(i int) int64 { return cs[i].Time.Add(d).Unix() }
	type swing struct {
		i     int
		price float64
	}
	var all, live []*Liquidity
	var highs, lows []swing  // confirmed short-term swings, in order
	var openH, openL []swing // those no bar has traded through since
	untaken := func(list []swing, i int) bool {
		for _, s := range list {
			if s.i == i {
				return true
			}
		}
		return false
	}
	// confirm records a short-term swing at its confirming close k: equal
	// with an untaken one, or the middle of three an intermediate one.
	confirm := func(s swing, k int, high bool) {
		side, eq, it := "bsl", "EQH", "ITH"
		open, list := &openH, &highs
		if !high {
			side, eq, it = "ssl", "EQL", "ITL"
			open, list = &openL, &lows
		}
		beyond := func(a, b float64) bool { return (high && a > b) || (!high && a < b) }
		tol := 0.1 * atr[k]
		joined := false
		for _, l := range live {
			if l.Kind == eq && math.Abs(l.Price-s.price) <= tol {
				l.Points = append(l.Points, t(s.i))
				if beyond(s.price, l.Price) {
					l.Price = s.price
				}
				joined = true
				break
			}
		}
		if !joined {
			for i := len(*open) - 1; i >= 0; i-- {
				q := (*open)[i]
				if math.Abs(q.price-s.price) <= tol {
					p := q.price
					if beyond(s.price, p) {
						p = s.price
					}
					l := &Liquidity{Kind: eq, Side: side, Price: p, Points: []int64{t(q.i), t(s.i)}, Known: closeAt(k)}
					all, live = append(all, l), append(live, l)
					break
				}
			}
		}
		*list = append(*list, s)
		*open = append(*open, s)
		if m := len(*list); m >= 3 {
			a, mid, z := (*list)[m-3], (*list)[m-2], (*list)[m-1]
			if beyond(mid.price, a.price) && beyond(mid.price, z.price) && untaken(*open, mid.i) {
				l := &Liquidity{Kind: it, Side: side, Price: mid.price, Points: []int64{t(mid.i)}, Known: closeAt(k)}
				all, live = append(all, l), append(live, l)
			}
		}
	}
	for k := 0; k < n; k++ {
		c := cs[k]
		kept := live[:0]
		for _, l := range live {
			if (l.Side == "bsl" && c.High > l.Price) || (l.Side == "ssl" && c.Low < l.Price) {
				l.TakenAt = t(k)
				if l.Side == "bsl" {
					l.Swept, l.Reach = c.Close <= l.Price, c.High
				} else {
					l.Swept, l.Reach = c.Close >= l.Price, c.Low
				}
				continue
			}
			kept = append(kept, l)
		}
		live = kept
		keepH := openH[:0]
		for _, s := range openH {
			if c.High <= s.price {
				keepH = append(keepH, s)
			}
		}
		openH = keepH
		keepL := openL[:0]
		for _, s := range openL {
			if c.Low >= s.price {
				keepL = append(keepL, s)
			}
		}
		openL = keepL
		if k < 2 {
			continue
		}
		j := k - 1
		if cs[j].High > cs[j-1].High && cs[j].High >= c.High {
			confirm(swing{j, cs[j].High}, k, true)
		}
		if cs[j].Low < cs[j-1].Low && cs[j].Low <= c.Low {
			confirm(swing{j, cs[j].Low}, k, false)
		}
	}
	out := make([]Liquidity, len(all))
	for i, l := range all {
		out[i] = *l
	}
	return out
}

// OrderBlock is ICT's order block: before a displaced break of structure,
// the run of opposite candles at the leg's start — "all one continuous order
// block". ICT trades its two lines: the run's first open, and the mean
// threshold halfway through its bodies.
type OrderBlock struct {
	Dir    Dir     `json:"dir"` // up: bullish, support below price
	Top    float64 `json:"top"`
	Bottom float64 `json:"bottom"`
	Open   float64 `json:"open"`
	MT     float64 `json:"mt"`
	From   int64   `json:"from"`  // the run's first candle
	Known  int64   `json:"known"` // the close that broke structure
	// Broken is the first close through its far side: support (resistance)
	// no more.
	Broken int64 `json:"broken,omitempty"`
}

// OTE is the optimal trade entry: 62 to 79 per cent back into a displaced
// leg, known when the leg's end is a confirmed short-term swing.
type OTE struct {
	Dir    Dir     `json:"dir"` // up: a long's retracement, support
	Top    float64 `json:"top"`
	Bottom float64 `json:"bottom"`
	High   float64 `json:"high"` // the leg
	Low    float64 `json:"low"`
	From   int64   `json:"from"` // the leg's end bar
	Known  int64   `json:"known"`
	// End is the bar that went past the leg's start: no longer a retracement.
	End int64 `json:"end,omitempty"`
}

// FindOrderBlocks reads order blocks and optimal trade entries off closed
// bars of length d. A break is a close through the latest short-term swing;
// it is displaced when the leg from the lowest low (highest high) of the 20
// bars to it holds a body of an ATR its way. The order block is the last
// opposite candle at most five bars before that extreme, with the unbroken
// run of its colour before it (ten at most).
func FindOrderBlocks(cs []market.Candle, d time.Duration) ([]OrderBlock, []OTE) {
	obs, otes := []OrderBlock{}, []OTE{}
	n := len(cs)
	if n < 3 {
		return obs, otes
	}
	atr := atrSeries(cs)
	t := func(i int) int64 { return cs[i].Time.Unix() }
	closeAt := func(i int) int64 { return cs[i].Time.Add(d).Unix() }
	upBar := func(i int) bool { return cs[i].Close > cs[i].Open }
	downBar := func(i int) bool { return cs[i].Close < cs[i].Open }
	block := func(m, k int, up bool) {
		colour := downBar
		if !up {
			colour = upBar
		}
		e := -1
		for i := m; i >= max(m-5, 0); i-- {
			if colour(i) {
				e = i
				break
			}
		}
		if e < 0 {
			return
		}
		s := e
		for s > 0 && e-s < 9 && colour(s-1) {
			s--
		}
		lo, hi := math.Inf(1), math.Inf(-1)
		for i := s; i <= e; i++ {
			lo, hi = min(lo, cs[i].Low), max(hi, cs[i].High)
		}
		ob := OrderBlock{Dir: Up, Top: hi, Bottom: lo, Open: cs[s].Open, MT: (cs[s].Open + cs[e].Close) / 2, From: t(s), Known: closeAt(k)}
		if !up {
			ob.Dir = Down
		}
		for j := k + 1; j < n; j++ {
			if (up && cs[j].Close < lo) || (!up && cs[j].Close > hi) {
				ob.Broken = t(j)
				break
			}
		}
		obs = append(obs, ob)
	}
	type leg struct {
		on  bool
		ext float64 // the leg's start: its low (up) or high (down)
		at  int     // the break
	}
	var hi, lo float64
	haveHi, haveLo := false, false
	var upLeg, downLeg leg
	var live []*OTE
	all := []*OTE{}
	for k := 0; k < n; k++ {
		c := cs[k]
		kept := live[:0]
		for _, o := range live {
			if (o.Dir == Up && c.Low < o.Low) || (o.Dir == Down && c.High > o.High) {
				o.End = t(k)
				continue
			}
			kept = append(kept, o)
		}
		live = kept
		if haveHi && c.Close > hi {
			haveHi = false
			m := k
			for i := max(0, k-19); i <= k; i++ {
				if cs[i].Low < cs[m].Low {
					m = i
				}
			}
			if displaced(cs, atr, m, k, true) {
				block(m, k, true)
				upLeg = leg{true, cs[m].Low, k}
			}
		}
		if haveLo && c.Close < lo {
			haveLo = false
			m := k
			for i := max(0, k-19); i <= k; i++ {
				if cs[i].High > cs[m].High {
					m = i
				}
			}
			if displaced(cs, atr, m, k, false) {
				block(m, k, false)
				downLeg = leg{true, cs[m].High, k}
			}
		}
		if upLeg.on && c.Low < upLeg.ext {
			upLeg.on = false
		}
		if downLeg.on && c.High > downLeg.ext {
			downLeg.on = false
		}
		if k < 2 {
			continue
		}
		j := k - 1
		if cs[j].High > cs[j-1].High && cs[j].High >= c.High {
			hi, haveHi = cs[j].High, true
			if upLeg.on && j >= upLeg.at {
				h, l := cs[j].High, upLeg.ext
				o := &OTE{Dir: Up, Top: h - 0.62*(h-l), Bottom: h - 0.79*(h-l), High: h, Low: l, From: t(j), Known: closeAt(k)}
				all, live = append(all, o), append(live, o)
				upLeg.on = false
			}
		}
		if cs[j].Low < cs[j-1].Low && cs[j].Low <= c.Low {
			lo, haveLo = cs[j].Low, true
			if downLeg.on && j >= downLeg.at {
				h, l := downLeg.ext, cs[j].Low
				o := &OTE{Dir: Down, Top: l + 0.79*(h-l), Bottom: l + 0.62*(h-l), High: h, Low: l, From: t(j), Known: closeAt(k)}
				all, live = append(all, o), append(live, o)
				downLeg.on = false
			}
		}
	}
	for _, o := range all {
		otes = append(otes, *o)
	}
	return obs, otes
}

// displaced says whether a bar from m to k closed its way with a body of at
// least an ATR.
func displaced(cs []market.Candle, atr []float64, m, k int, up bool) bool {
	for i := m; i <= k; i++ {
		body := cs[i].Close - cs[i].Open
		if !up {
			body = -body
		}
		if body >= atr[i] {
			return true
		}
	}
	return false
}
