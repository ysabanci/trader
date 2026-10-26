package ict

import (
	"math"
	"sort"
	"time"

	"trader/internal/market"
)

// A formation is a whole story rather than one of its parts: liquidity taken,
// the delivery turning, and somewhere to get in — with the stop the story
// puts beyond the run and the target it points at. Each is known at the close
// that completes it, and followed on the bars after that to what came of it,
// so a model's record is measured rather than asserted.
//
// Two models:
//
//	A  süpürme → MSS → FVG (ICT's 2022 model): the move into a swing extreme
//	   takes the liquidity resting there, a close then breaks the swing on the
//	   other side, and the leg that broke it leaves a fair value gap. Entry in
//	   the gap, stop beyond the extreme, target the liquidity opposite.
//	B  CRT → CISD (the TTrades model): a setup-timeframe candle runs one end of
//	   the one before and closes back inside; during the next one the chart
//	   changes its state of delivery in that direction. Entry on the retrace
//	   to the CISD level, stop beyond the run, target the range's far end.

// Setup is one formation and what came of it. Times are Unix seconds of a
// bar's open, except Known.
type Setup struct {
	Model string `json:"model"` // A | B
	Dir   Dir    `json:"dir"`
	// Sweep is the turn: the bar of the extreme that took the liquidity (A),
	// or the setup-timeframe candle that ran the range (B). SweepPx is the
	// extreme itself.
	Sweep   int64   `json:"sweep"`
	SweepPx float64 `json:"sweepPx"`
	// Shift is the bar that changed the delivery — the MSS (A) or the CISD
	// (B) — and ShiftPx the level it closed through.
	Shift   int64   `json:"shift"`
	ShiftPx float64 `json:"shiftPx"`
	// The gap the entry is taken in (A), and the CRT's range (B).
	Top    float64 `json:"top,omitempty"`
	Bottom float64 `json:"bottom,omitempty"`
	From   int64   `json:"from,omitempty"`
	// Known is the close that completed the formation: the order exists from
	// then on, never earlier.
	Known  int64   `json:"known"`
	Entry  float64 `json:"entry"`
	Stop   float64 `json:"stop"`
	Target float64 `json:"target"`
	Aim    string  `json:"aim"` // what the target is: BSL, SSL, CRT, 2R…
	R      float64 `json:"r"`   // reward over risk at the entry
	KZ     string  `json:"kz,omitempty"`
	Align  string  `json:"align,omitempty"` // with | against the bias then
	// Strong marks an A whose break was displacement.
	Strong bool `json:"strong,omitempty"`
	// The trade: pending until the entry is touched, then open until the
	// stop or the target; missed when the target came first, void when the
	// stop did, expired when the entry never came.
	State  string  `json:"state"` // pending | open | won | lost | closed | missed | void | expired
	Filled int64   `json:"filled,omitempty"`
	Closed int64   `json:"closed,omitempty"`
	Result float64 `json:"result"` // in R, once closed
}

// SetupOptions are the rules a formation is read and traded by.
type SetupOptions struct {
	// Turn is how many bars after the extreme the break may come (A).
	Turn int
	// Fill is how many bars an entry order stays working.
	Fill int
	// Hold is how many bars a filled trade is kept before it is closed at the
	// bar's close.
	Hold int
	// MinR is the least reward over risk a formation must offer.
	MinR float64
	// Buffer is how far beyond the extreme the stop sits, in ATR.
	Buffer float64
	// Entry: "ce", the gap's middle (A) or the CISD level (B), on a retrace;
	// "edge", the gap's near side (A); "close", at the close that completed
	// the formation.
	Entry string
	// Aim: "liq" for the nearest liquidity opposite (A) or the range's far
	// end (B); "2r" or "3r" for a fixed multiple of the risk.
	Aim string
}

// SetupDefaults are the rules the chart reads formations by.
var SetupDefaults = SetupOptions{Turn: 12, Fill: 12, Hold: 96, MinR: 2, Buffer: 0.1, Entry: "ce", Aim: "liq"}

func (o SetupOptions) clamp() SetupOptions {
	def := SetupDefaults
	if o.Turn <= 0 {
		o.Turn = def.Turn
	}
	if o.Fill <= 0 {
		o.Fill = def.Fill
	}
	if o.Hold <= 0 {
		o.Hold = def.Hold
	}
	if !(o.MinR > 0) {
		o.MinR = def.MinR
	}
	if !(o.Buffer >= 0) || math.IsInf(o.Buffer, 0) {
		o.Buffer = def.Buffer
	}
	if o.Entry != "edge" && o.Entry != "close" {
		o.Entry = "ce"
	}
	switch o.Aim {
	case "2r", "3r":
	default:
		o.Aim = "liq"
	}
	return o
}

// tape indexes a series by bar time.
type tape struct {
	cs  []market.Candle
	d   int64
	atr []float64
}

func newTape(cs []market.Candle, d time.Duration) tape {
	b := tape{cs: cs, d: int64(d / time.Second)}
	if len(cs) > 0 {
		b.atr = atrSeries(cs)
	}
	return b
}

func (b tape) t(i int) int64 { return b.cs[i].Time.Unix() }

// at is the index of the first bar at or after t.
func (b tape) at(t int64) int {
	return sort.Search(len(b.cs), func(i int) bool { return b.cs[i].Time.Unix() >= t })
}

// FindSetupsA reads model A off a chart's reading. Only MSSes form it: a
// break with the trend is a continuation, not a turn.
func FindSetupsA(cs []market.Candle, d time.Duration, res Result, o SetupOptions) []Setup {
	o = o.clamp()
	b := newTape(cs, d)
	out := []Setup{}
	for _, br := range res.Breaks {
		if br.Kind != "mss" {
			continue
		}
		up := br.Dir == Up
		k := b.at(br.At)
		f := b.at(br.From)
		if k >= len(cs) || f > k {
			continue
		}
		// The extreme the move turned from, between the swing broken and the
		// bar that broke it.
		x := f
		for i := f; i <= k; i++ {
			if (up && cs[i].Low < cs[x].Low) || (!up && cs[i].High > cs[x].High) {
				x = i
			}
		}
		if k-x > o.Turn {
			continue
		}
		// Liquidity taken on the run into the extreme: a pool on the far side
		// traded through by the extreme's bar or the two before it.
		side := "ssl"
		if !up {
			side = "bsl"
		}
		swept := false
		for _, p := range res.Pools {
			if p.Side == side && p.TakenAt != 0 && p.TakenAt >= b.t(max(x-2, 0)) && p.TakenAt <= b.t(x) {
				swept = true
				break
			}
		}
		if !swept {
			continue
		}
		// The gap the breaking leg left: formed after the extreme, known by two
		// bars after the break; the one nearest the break.
		var gap *Gap
		limit := b.t(k) + 3*b.d
		for i := range res.Gaps {
			g := &res.Gaps[i]
			if g.Dir != br.Dir || g.Start < b.t(x) || g.Known > limit {
				continue
			}
			gap = g
		}
		if gap == nil {
			continue
		}
		s := Setup{
			Model: "A", Dir: br.Dir, Sweep: b.t(x), Shift: br.At, ShiftPx: br.Price,
			Top: gap.Top, Bottom: gap.Bottom, From: gap.Start,
			Known: max(b.t(k)+b.d, gap.Known),
		}
		buf := o.Buffer * b.atr[k]
		if up {
			s.SweepPx = cs[x].Low
			s.Stop = s.SweepPx - buf
			s.Entry = gap.Top
		} else {
			s.SweepPx = cs[x].High
			s.Stop = s.SweepPx + buf
			s.Entry = gap.Bottom
		}
		switch o.Entry {
		case "ce":
			s.Entry = (gap.Top + gap.Bottom) / 2
		case "close":
			s.Entry = cs[b.at(s.Known)-1].Close
		}
		s.Strong = br.Strong
		if !aim(&s, o, func() (float64, string, bool) { return drawFrom(res.Pools, br.Dir, s.Entry, s.Known) }) {
			continue
		}
		out = append(out, s)
	}
	return out
}

// drawFrom is the nearest pool beyond price in dir that stood untaken at t:
// the liquidity a turn is read to be drawing to.
func drawFrom(pools []Pool, dir Dir, price float64, t int64) (float64, string, bool) {
	best, name, ok := 0.0, "", false
	for _, p := range pools {
		if p.Known > t || (p.TakenAt != 0 && p.TakenAt <= t) {
			continue
		}
		if dir == Up && p.Side == "bsl" && p.Price > price && (!ok || p.Price < best) {
			best, name, ok = p.Price, "BSL", true
		}
		if dir == Down && p.Side == "ssl" && p.Price < price && (!ok || p.Price > best) {
			best, name, ok = p.Price, "SSL", true
		}
	}
	return best, name, ok
}

// aim sets a setup's target by the options and reports whether it offers
// enough: a positive risk and at least MinR of reward over it.
func aim(s *Setup, o SetupOptions, natural func() (float64, string, bool)) bool {
	risk := math.Abs(s.Entry - s.Stop)
	if !(risk > 0) || (s.Dir == Up) != (s.Entry > s.Stop) {
		return false
	}
	sign := 1.0
	if s.Dir == Down {
		sign = -1
	}
	switch o.Aim {
	case "2r":
		s.Target, s.Aim = s.Entry+sign*2*risk, "2R"
	case "3r":
		s.Target, s.Aim = s.Entry+sign*3*risk, "3R"
	default:
		t, name, ok := natural()
		if !ok {
			return false
		}
		s.Target, s.Aim = t, name
	}
	s.R = (s.Target - s.Entry) * sign / risk
	return s.R >= o.MinR
}

// FindSetupsB reads model B: each closed CRT of the setup frame, and the
// first CISD its way during the candle after it. The entry waits for the
// retrace to the level the CISD closed through.
func FindSetupsB(cs []market.Candle, d time.Duration, crt []Range, cisd []CISD, o SetupOptions) []Setup {
	o = o.clamp()
	b := newTape(cs, d)
	out := []Setup{}
	for _, r := range crt {
		if r.State == "forming" {
			continue
		}
		span := FrameDuration(r.Frame)
		if span == 0 {
			continue
		}
		end := r.End + int64(span/time.Second)
		var c *CISD
		for i := range cisd {
			if cisd[i].Dir == r.Dir && cisd[i].At >= r.End && cisd[i].At < end {
				c = &cisd[i]
				break
			}
		}
		if c == nil {
			continue
		}
		k := b.at(c.At)
		if k >= len(cs) {
			continue
		}
		s := Setup{
			Model: "B", Dir: r.Dir, Sweep: r.Mid, SweepPx: r.Sweep, Shift: c.At, ShiftPx: c.Level,
			Top: r.High, Bottom: r.Low, From: r.Start, Known: c.At + b.d, Entry: c.Level,
		}
		if o.Entry == "close" {
			s.Entry = cs[k].Close
		}
		buf := o.Buffer * b.atr[k]
		if r.Dir == Up {
			s.Stop = r.Sweep - buf
		} else {
			s.Stop = r.Sweep + buf
		}
		if !aim(&s, o, func() (float64, string, bool) { return r.Target, "CRT", true }) {
			continue
		}
		out = append(out, s)
	}
	return out
}

// Follow trades each setup on the bars after it was known. Where one bar
// could have done two things, the worse is assumed: the stop before the
// target, the target before a fill.
func Follow(setups []Setup, cs []market.Candle, d time.Duration, o SetupOptions) {
	o = o.clamp()
	b := newTape(cs, d)
	for i := range setups {
		follow1(&setups[i], b, o)
	}
}

func follow1(s *Setup, b tape, o SetupOptions) {
	up := s.Dir == Up
	risk := math.Abs(s.Entry - s.Stop)
	s.State = "pending"
	i := b.at(s.Known)
	n := len(b.cs)
	if o.Entry == "close" {
		// Filled at the completing close: every bar after it counts whole.
		s.Filled = s.Known
		run(s, b, o, i, risk, false)
		return
	}
	filled := -1
	for k := i; k < n && k < i+o.Fill; k++ {
		c := b.cs[k]
		touched := (up && c.Low <= s.Entry) || (!up && c.High >= s.Entry)
		gone := (up && c.High >= s.Target) || (!up && c.Low <= s.Target)
		void := (up && c.Low <= s.Stop) || (!up && c.High >= s.Stop)
		if !touched {
			if gone {
				s.State, s.Closed = "missed", b.t(k)
				return
			}
			continue
		}
		filled = k
		s.Filled = b.t(k)
		if void {
			s.State, s.Closed, s.Result = "lost", b.t(k), -1
			return
		}
		break
	}
	if filled < 0 {
		if i+o.Fill <= n {
			s.State = "expired"
		}
		return
	}
	// The fill bar's range before the touch is unknown, so only a stop counts
	// on it — a target on the same bar may have come before the fill.
	run(s, b, o, filled, risk, true)
}

// run follows a filled trade from bar start to its stop, its target or the
// holding limit.
func run(s *Setup, b tape, o SetupOptions, start int, risk float64, fillBar bool) {
	up := s.Dir == Up
	n := len(b.cs)
	s.State = "open"
	for k := start; k < n; k++ {
		c := b.cs[k]
		stop := (up && c.Low <= s.Stop) || (!up && c.High >= s.Stop)
		hit := (up && c.High >= s.Target) || (!up && c.Low <= s.Target)
		if fillBar && k == start {
			hit = false
		}
		switch {
		case stop:
			s.State, s.Closed, s.Result = "lost", b.t(k), -1
			return
		case hit:
			s.State, s.Closed, s.Result = "won", b.t(k), s.R
			return
		case k-start >= o.Hold:
			s.State, s.Closed = "closed", b.t(k)
			if up {
				s.Result = (c.Close - s.Entry) / risk
			} else {
				s.Result = (s.Entry - c.Close) / risk
			}
			return
		}
	}
}

// TrendAt reads a higher frame's trend as it stood at a moment: the direction
// of its last break known by then — at the close of the candle that made it.
func TrendAt(htf []HTF, res Result) func(t int64) Dir {
	end := map[int64]int64{}
	for _, c := range htf {
		end[c.Time.Unix()] = c.End.Unix()
	}
	type mark struct {
		known int64
		dir   Dir
	}
	var marks []mark
	for _, b := range res.Breaks {
		if e, ok := end[b.At]; ok {
			marks = append(marks, mark{e, b.Dir})
		}
	}
	return func(t int64) Dir {
		i := sort.Search(len(marks), func(i int) bool { return marks[i].known > t })
		if i == 0 {
			return ""
		}
		return marks[i-1].dir
	}
}

// Place tags each setup with the killzone its shift formed in and how it
// stood against the bias at the moment it was known.
func Place(setups []Setup, bias func(t int64) Dir) {
	for i := range setups {
		s := &setups[i]
		s.KZ = Killzone(time.Unix(s.Shift, 0))
		if bias == nil {
			continue
		}
		switch b := bias(s.Known); {
		case b == "":
			s.Align = ""
		case b == s.Dir:
			s.Align = "with"
		default:
			s.Align = "against"
		}
	}
}

// RightHalf says whether a setup's entry sits in the half of the previous
// day's range its direction buys from: below the middle for a long, above it
// for a short. days are closed daily candles, oldest first; the previous day
// is the last one closed by the time the setup was known.
func RightHalf(days []HTF, s Setup) bool {
	i := sort.Search(len(days), func(i int) bool { return days[i].End.Unix() > s.Known }) - 1
	if i < 0 {
		return false
	}
	mid := (days[i].High + days[i].Low) / 2
	return (s.Dir == Up) == (s.Entry < mid)
}

// Qualify keeps the model A formations that pass the filter measured to hold
// up over months of bars (see lab_test.go): formed in a killzone, with the
// bias of their time, entering from the right half of the previous day's
// range. It places them first.
func Qualify(setups []Setup, days []HTF, bias func(int64) Dir) []Setup {
	Place(setups, bias)
	out := []Setup{}
	for _, s := range setups {
		if s.Model == "A" && s.KZ != "" && s.Align == "with" && RightHalf(days, s) {
			out = append(out, s)
		}
	}
	return out
}

// Record is a model's measured history over a stretch of bars.
type Record struct {
	Setups  int     `json:"setups"`
	Filled  int     `json:"filled"`
	Won     int     `json:"won"`
	Lost    int     `json:"lost"`
	Closed  int     `json:"closed"` // held to the limit and closed at market
	SumR    float64 `json:"sumR"`
	AvgR    float64 `json:"avgR"` // per filled trade: the expectancy
	WinRate float64 `json:"winRate"`
	// MaxDD is the deepest run of losses from a peak, in R.
	MaxDD float64 `json:"maxDD"`
}

// Tally sums the setups that have finished.
func Tally(setups []Setup) Record {
	var r Record
	peak, eq := 0.0, 0.0
	sorted := append([]Setup{}, setups...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Closed < sorted[j].Closed })
	for _, s := range sorted {
		r.Setups++
		switch s.State {
		case "won":
			r.Won++
		case "lost":
			r.Lost++
		case "closed":
			r.Closed++
		default:
			continue
		}
		r.Filled++
		r.SumR += s.Result
		eq += s.Result
		peak = max(peak, eq)
		r.MaxDD = max(r.MaxDD, peak-eq)
	}
	if r.Filled > 0 {
		r.AvgR = r.SumR / float64(r.Filled)
		r.WinRate = float64(r.Won) / float64(r.Filled)
	}
	return r
}
