package ict

import (
	"container/heap"
	"math"
	"sort"
	"time"

	"trader/internal/market"
)

// ICT22 is the 2022 mentorship model as REFERANS.md writes it down, read bar
// by bar so that every decision uses only the bars closed by then — the same
// formations whether the series ends today or a year later:
//
//  1. liquidity rests beyond a higher frame's short-term swings, the previous
//     day's and week's highs and lows, and for forex the Asian and London
//     ranges;
//  2. a bar trades through it — a wick is enough — and the raid's extreme is
//     the furthest price from then until the break;
//  3. within Turn bars of the extreme a close breaks the short-term swing the
//     run into the extreme started from (the market structure shift);
//  4. the leg from the extreme leaves a fair value gap, its third candle
//     closed by GapAfter bars after the break — no gap, no formation;
//  5. the order waits at the gap, the stop beyond the extreme, the target the
//     nearest untaken liquidity the other way.
//
// What the filters read — the leg's displacement, the killzone, where the
// entry sits in the day's range — is recorded on each formation rather than
// applied, so one reading answers every variant of the blind test.

// ICT22Options are the rules of the reading. REFERANS.md fixes their values.
type ICT22Options struct {
	Turn     int     // bars from the raid's extreme the break may come
	GapAfter int     // bars after the break the gap's third candle may close
	MinGap   float64 // smallest gap kept, in ATR
	Buffer   float64 // stop beyond the raid's extreme, in ATR
	MinR     float64 // least reward over risk a formation must offer
	Entry    string  // "edge": the gap's near side; "ce": its middle
	Sessions bool    // the Asian and London ranges are liquidity (forex)
	// Frame is the higher frame whose short-term swings are liquidity: 15
	// minutes for 5-minute bars, an hour for 15-minute ones.
	Frame time.Duration
	// OnBreak, when set, hears every break of a raid at the bar that made it
	// — before, and whether or not, a gap makes it a formation.
	OnBreak func(Shift)
}

// ICT22Defaults are REFERANS.md's values, for 5-minute bars.
var ICT22Defaults = ICT22Options{Turn: 12, GapAfter: 2, MinGap: 0.1, Buffer: 0.1, MinR: 2, Entry: "edge", Frame: 15 * time.Minute}

// Found22 is an ICT22 formation with what the filters are read from. Its
// Setup.KZ is the old killzone table's (Killzone) at the break.
type Found22 struct {
	Setup
	// Disp is the largest body the leg from the extreme to the break closed
	// its way, in ATR: the displacement.
	Disp float64 `json:"disp"`
	// Took is the most significant liquidity the raid ran: PWH/PWL, PDH/PDL,
	// Asya, Londra, or htf (a swing of Frame).
	Took string `json:"took"`
	// FxKZ is the forex killzone the break closed in: Londra (02–05 New York)
	// or NY (07–10), empty outside them.
	FxKZ string `json:"fxkz,omitempty"`
	// PD says the entry sits in the half of the day's range so far its
	// direction trades from: premium for a short, discount for a long. The day
	// starts at New York midnight.
	PD bool `json:"pd"`
	// Vol is the leg's heaviest bar against the median volume of the 20 bars
	// before the extreme: participation, the volume reading of displacement.
	Vol float64 `json:"vol"`
}

// rank orders what a raid took by significance.
var rank22 = map[string]int{"htf": 1, "Asya": 2, "Londra": 2, "PDH": 3, "PDL": 3, "PWH": 4, "PWL": 4}

type pool22 struct {
	price float64
	kind  string
}

// pools22 is the untaken liquidity on one side, the next to be taken on top:
// the lowest buy-side pool, the highest sell-side one. An untaken pool can
// only be beyond every price since it was known, so the top is also the
// nearest target from inside the range.
type pools22 struct {
	items []pool22
	high  bool // sell-side: highest first
}

func (p *pools22) Len() int { return len(p.items) }
func (p *pools22) Less(i, j int) bool {
	if p.high {
		return p.items[i].price > p.items[j].price
	}
	return p.items[i].price < p.items[j].price
}
func (p *pools22) Swap(i, j int) { p.items[i], p.items[j] = p.items[j], p.items[i] }
func (p *pools22) Push(x any)    { p.items = append(p.items, x.(pool22)) }
func (p *pools22) Pop() any {
	x := p.items[len(p.items)-1]
	p.items = p.items[:len(p.items)-1]
	return x
}

// raid22 is a run on liquidity waiting for its break.
type raid22 struct {
	on   bool
	x    int     // the extreme's bar
	ext  float64 // the extreme
	took string
}

// break22 is a break waiting for its gap.
type break22 struct {
	on    bool
	k     int // the breaking bar
	x     int
	ext   float64
	took  string
	level float64 // the swing broken
	disp  float64
	vol   float64
}

// range22 is a high and low built bar by bar; ok once it has a bar.
type range22 struct {
	ok        bool
	high, low float64
}

func (r *range22) add(c market.Candle) {
	if !r.ok {
		r.ok, r.high, r.low = true, c.High, c.Low
		return
	}
	r.high, r.low = max(r.high, c.High), min(r.low, c.Low)
}

// FindICT22 reads closed bars of length d, oldest first.
func FindICT22(cs []market.Candle, d time.Duration, o ICT22Options) []Found22 {
	out := []Found22{}
	n := len(cs)
	if n < atrPeriod+3 {
		return out
	}
	atr := atrSeries(cs)
	ds := int64(d / time.Second)
	t := func(i int) int64 { return cs[i].Time.Unix() }
	contiguous := func(i int) bool { return cs[i].Time.Sub(cs[i-1].Time) <= d+d/2 }

	bsl, ssl := &pools22{}, &pools22{high: true}
	push := func(side *pools22, price float64, kind string) { heap.Push(side, pool22{price, kind}) }

	// The bar's own frame: confirmed short-term swings, by bar, in order.
	var lows, highs []int
	// The higher frame, built from the bars: the bucket being filled and the
	// last three closed.
	q := int64(o.Frame / time.Second)
	if q <= 0 {
		q = 15 * 60
	}
	bucket := int64(math.MinInt64)
	var cur range22
	var closed15 []range22
	// The New York day, week and the forex sessions.
	var day, week, asia, london range22
	dayKey, weekKey := "", 0
	inAsia, inLondon := false, false

	var raid [2]raid22    // 0: down (a raid on buy-side), 1: up
	var brk [2]break22    // a break waiting for its gap
	var waiting []Found22 // known this bar; their targets are read at its end

	for k := 0; k < n; k++ {
		c := cs[k]
		ny := c.Time.In(newYork)
		tod := ny.Hour()*60 + ny.Minute()

		// 0. What closed before this bar opened becomes liquidity now.
		if b := t(k) / q; b != bucket {
			if cur.ok {
				closed15 = append(closed15, cur)
				if len(closed15) > 3 {
					closed15 = closed15[1:]
				}
				if len(closed15) == 3 {
					a, m, z := closed15[0], closed15[1], closed15[2]
					if m.high > a.high && m.high >= z.high {
						push(bsl, m.high, "htf")
					}
					if m.low < a.low && m.low <= z.low {
						push(ssl, m.low, "htf")
					}
				}
			}
			bucket, cur = b, range22{}
		}
		if key := ny.Format("2006-01-02"); key != dayKey {
			if day.ok {
				push(bsl, day.high, "PDH")
				push(ssl, day.low, "PDL")
			}
			dayKey, day = key, range22{}
		}
		if y, w := ny.ISOWeek(); weekKey != y*100+w {
			if week.ok {
				push(bsl, week.high, "PWH")
				push(ssl, week.low, "PWL")
			}
			weekKey, week = y*100+w, range22{}
		}
		if o.Sessions {
			nowAsia, nowLondon := tod >= 20*60, tod >= 2*60 && tod < 5*60
			if inAsia && !nowAsia && asia.ok {
				push(bsl, asia.high, "Asya")
				push(ssl, asia.low, "Asya")
			}
			if inLondon && !nowLondon && london.ok {
				push(bsl, london.high, "Londra")
				push(ssl, london.low, "Londra")
			}
			if nowAsia && !inAsia {
				asia = range22{}
			}
			if nowLondon && !inLondon {
				london = range22{}
			}
			inAsia, inLondon = nowAsia, nowLondon
		}

		// 1. Liquidity this bar traded through starts a raid, or joins one.
		for bsl.Len() > 0 && c.High > bsl.items[0].price {
			p := heap.Pop(bsl).(pool22)
			r := &raid[0]
			if !r.on {
				*r = raid22{on: true, x: k, ext: c.High}
			}
			if rank22[p.kind] > rank22[r.took] {
				r.took = p.kind
			}
		}
		for ssl.Len() > 0 && c.Low < ssl.items[0].price {
			p := heap.Pop(ssl).(pool22)
			r := &raid[1]
			if !r.on {
				*r = raid22{on: true, x: k, ext: c.Low}
			}
			if rank22[p.kind] > rank22[r.took] {
				r.took = p.kind
			}
		}

		// 2. Raids: the extreme moves on, a raid too long without a break lapses,
		// and a close through the swing the run started from breaks it.
		for side := range raid {
			r := &raid[side]
			if !r.on {
				continue
			}
			down := side == 0
			if (down && c.High > r.ext) || (!down && c.Low < r.ext) {
				r.ext, r.x = extremeOf(c, down), k
			}
			if k-r.x > o.Turn {
				r.on = false
				continue
			}
			// The latest short-term swing before the extreme, confirmed by the
			// previous close: the low the run up started from (down), the high
			// the run down started from (up).
			sw := lastBefore(lows, r.x)
			if !down {
				sw = lastBefore(highs, r.x)
			}
			if sw < 0 {
				continue
			}
			level := cs[sw].Low
			if !down {
				level = cs[sw].High
			}
			if (down && !(c.Close < level)) || (!down && !(c.Close > level)) {
				continue
			}
			disp := 0.0
			for i := r.x; i <= k; i++ {
				body := cs[i].Open - cs[i].Close
				if !down {
					body = -body
				}
				if atr[i] > 0 {
					disp = max(disp, body/atr[i])
				}
			}
			r.on = false
			brk[side] = break22{on: true, k: k, x: r.x, ext: r.ext, took: r.took, level: level, disp: disp, vol: relVolume(cs, r.x, k)}
			if o.OnBreak != nil {
				dir := Down
				if !down {
					dir = Up
				}
				o.OnBreak(Shift{Dir: dir, Level: level, From: t(sw), At: t(k), Took: r.took, Sweep: t(r.x), SweepPx: r.ext, Disp: disp})
			}
		}

		// 3. Breaks waiting for their gap: the latest gap in the leg so far, or
		// none — and a break whose extreme is exceeded first has failed.
		for side := range brk {
			b := &brk[side]
			if !b.on {
				continue
			}
			down := side == 0
			if k > b.k && ((down && c.High > b.ext) || (!down && c.Low < b.ext)) {
				b.on = false
				continue
			}
			lo := b.x + 2
			if k > b.k {
				lo = k // earlier thirds were looked at on their own bars
			}
			g := -1
			for i := lo; i <= k; i++ {
				if i < 2 || !contiguous(i-1) || !contiguous(i) {
					continue
				}
				a := cs[i-2]
				least := o.MinGap * atr[i]
				if (down && a.Low-cs[i].High >= least && a.Low > cs[i].High) || (!down && cs[i].Low-a.High >= least && cs[i].Low > a.High) {
					g = i
				}
			}
			if g < 0 {
				if k-b.k >= o.GapAfter {
					b.on = false
				}
				continue
			}
			b.on = false
			waiting = append(waiting, newFound22(cs, atr, b, g, k, down, ds, o, day))
		}

		// 4. This bar's own ranges and swings, known at its close.
		cur.add(c)
		day.add(c)
		week.add(c)
		if o.Sessions && inAsia {
			asia.add(c)
		}
		if o.Sessions && inLondon {
			london.add(c)
		}
		if k >= 2 {
			j := k - 1
			if cs[j].High > cs[j-1].High && cs[j].High >= c.High {
				highs = append(highs, j)
			}
			if cs[j].Low < cs[j-1].Low && cs[j].Low <= c.Low {
				lows = append(lows, j)
			}
		}

		// 5. Targets for what became known at this close: the nearest untaken
		// liquidity the other way, as it stands now.
		for _, f := range waiting {
			if aim22(&f, bsl, ssl, o) {
				out = append(out, f)
			}
		}
		waiting = waiting[:0]
	}
	return out
}

func extremeOf(c market.Candle, down bool) float64 {
	if down {
		return c.High
	}
	return c.Low
}

// lastBefore is the latest of the swings (bar indexes, in order) before bar x,
// or -1.
// relVolume is the heaviest bar from x to k against the median volume of the
// 20 bars before x; 0 when there is no volume to compare with.
func relVolume(cs []market.Candle, x, k int) float64 {
	if x < 20 {
		return 0
	}
	base := make([]float64, 0, 20)
	for i := x - 20; i < x; i++ {
		base = append(base, cs[i].Volume)
	}
	sort.Float64s(base)
	med := (base[9] + base[10]) / 2
	if !(med > 0) {
		return 0
	}
	top := 0.0
	for i := x; i <= k; i++ {
		top = max(top, cs[i].Volume)
	}
	return top / med
}

func lastBefore(swings []int, x int) int {
	for i := len(swings) - 1; i >= 0; i-- {
		if swings[i] < x {
			return swings[i]
		}
	}
	return -1
}

// newFound22 builds the formation of break b with its gap's third candle g,
// known at the close of bar k.
func newFound22(cs []market.Candle, atr []float64, b *break22, g, k int, down bool, ds int64, o ICT22Options, day range22) Found22 {
	t := func(i int) int64 { return cs[i].Time.Unix() }
	a := cs[g-2]
	s := Setup{Model: "ICT22", Sweep: t(b.x), SweepPx: b.ext, Shift: t(b.k), ShiftPx: b.level, From: t(g - 2), Known: t(k) + ds}
	buf := o.Buffer * atr[b.k]
	if down {
		s.Dir, s.Top, s.Bottom = Down, a.Low, cs[g].High
		s.Entry, s.Stop = s.Bottom, b.ext+buf
	} else {
		s.Dir, s.Top, s.Bottom = Up, cs[g].Low, a.High
		s.Entry, s.Stop = s.Top, b.ext-buf
	}
	if o.Entry == "ce" {
		s.Entry = (s.Top + s.Bottom) / 2
	}
	s.Strong = b.disp >= 1
	s.KZ = Killzone(time.Unix(s.Shift, 0))
	f := Found22{Setup: s, Disp: b.disp, Took: b.took, FxKZ: fxKillzone(time.Unix(s.Shift, 0)), Vol: b.vol}
	// The day so far includes this bar: it closed before the order exists.
	day.add(cs[k])
	mid := (day.high + day.low) / 2
	f.PD = (down && s.Entry > mid) || (!down && s.Entry < mid)
	return f
}

// aim22 sets the target and R from the pools as they stand, and reports
// whether the formation offers enough.
func aim22(f *Found22, bsl, ssl *pools22, o ICT22Options) bool {
	s := &f.Setup
	risk := math.Abs(s.Entry - s.Stop)
	if !(risk > 0) || (s.Dir == Up) != (s.Entry > s.Stop) {
		return false
	}
	side := ssl
	if s.Dir == Up {
		side = bsl
	}
	if side.Len() == 0 {
		return false
	}
	p := side.items[0]
	if (s.Dir == Down && !(p.price < s.Entry)) || (s.Dir == Up && !(p.price > s.Entry)) {
		return false
	}
	s.Target, s.Aim = p.price, p.kind
	s.R = math.Abs(s.Target-s.Entry) / risk
	return s.R >= o.MinR
}

// fxKillzone is the forex killzone t falls in, New York time: London 02–05,
// New York 07–10.
func fxKillzone(t time.Time) string {
	ny := t.In(newYork)
	m := ny.Hour()*60 + ny.Minute()
	switch {
	case m >= 2*60 && m < 5*60:
		return "Londra"
	case m >= 7*60 && m < 10*60:
		return "NY"
	}
	return ""
}
