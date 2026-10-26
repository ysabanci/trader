package ict

import (
	"math"
	"sort"
	"time"

	"trader/internal/journal"
	"trader/internal/keylevels"
	"trader/internal/market"
)

// The reading standard: what each rung of the ladder contributes. The bias
// frame says which way (its trend, its dealing range and where price sits in
// it); the setup frame says where (its gaps, its liquidity, its candle
// ranges); the chart says when — and an entry object on the chart only
// matters if it formed in a killzone, at one of the setup frame's zones.

/* ── direction ──────────────────────────────────────────────────────────── */

// Dealing is the range price is being dealt in on a frame. Its middle,
// equilibrium, splits premium from discount: longs are looked for below it,
// shorts above it.
type Dealing struct {
	High   float64 `json:"high"`
	HighAt int64   `json:"highAt"`
	Low    float64 `json:"low"`
	LowAt  int64   `json:"lowAt"`
	EQ     float64 `json:"eq"`
}

// DealingRange is the frame's latest swing high and swing low, each pushed out
// to any candle since that went beyond it — the forming one included, so the
// range is the one price is in now. Nil until both swings exist.
func DealingRange(res Result, cs []market.Candle) *Dealing {
	if res.High == nil || res.Low == nil {
		return nil
	}
	d := &Dealing{High: res.High.Price, HighAt: res.High.At, Low: res.Low.Price, LowAt: res.Low.At}
	for _, c := range cs {
		t := c.Time.Unix()
		if t > res.High.At && c.High > d.High {
			d.High, d.HighAt = c.High, t
		}
		if t > res.Low.At && c.Low < d.Low {
			d.Low, d.LowAt = c.Low, t
		}
	}
	d.EQ = (d.High + d.Low) / 2
	return d
}

// Position is where price sits in the range: 0 at its low, 1 at its high.
func (d *Dealing) Position(price float64) float64 {
	if d == nil || d.High <= d.Low {
		return 0.5
	}
	return (price - d.Low) / (d.High - d.Low)
}

// Open is a reference opening price and the bar it was taken from.
type Open struct {
	Price float64 `json:"price"`
	At    int64   `json:"at"`
}

// MidnightOpen is the price New York midnight opened at, on the latest day
// that traded by at: the open ICT reads a day's premium and discount from,
// and the one a bullish day's Judas swing dips under before the move. cs is
// an intraday series of an hour or finer, oldest first. A weekend the
// market's clock keeps shut has no midnight, even where a token trades it.
func MidnightOpen(cs []market.Candle, at time.Time, clock keylevels.Clock) *Open {
	ny := at.In(newYork)
	day := time.Date(ny.Year(), ny.Month(), ny.Day(), 0, 0, 0, 0, newYork)
	for range 5 {
		i := sort.Search(len(cs), func(i int) bool { return !cs[i].Time.Before(day) })
		if i < len(cs) && cs[i].Time.Before(day.Add(time.Hour)) && !cs[i].Time.After(at) && !clock.Closed(cs[i].Time) {
			return &Open{cs[i].Open, cs[i].Time.Unix()}
		}
		day = day.AddDate(0, 0, -1)
	}
	return nil
}

// IPDA is one of the interbank price delivery lookbacks: the high and the low
// of the last 20, 40 or 60 trading days, which ICT reads the draw on
// liquidity from.
type IPDA struct {
	Days   int     `json:"days"`
	High   float64 `json:"high"`
	HighAt int64   `json:"highAt"`
	Low    float64 `json:"low"`
	LowAt  int64   `json:"lowAt"`
	// HighTaken and LowTaken say whether price has traded beyond the high or
	// the low today, since the lookback was read: the liquidity there is gone.
	HighTaken bool `json:"highTaken,omitempty"`
	LowTaken  bool `json:"lowTaken,omitempty"`
}

// Lookbacks reads closed daily candles, oldest first; today, still forming,
// is not one of them. A lookback longer than the history is left out.
func Lookbacks(days []HTF) []IPDA {
	out := []IPDA{}
	for _, n := range []int{20, 40, 60} {
		if len(days) < n {
			break
		}
		w := days[len(days)-n:]
		l := IPDA{Days: n, High: w[0].High, HighAt: w[0].Time.Unix(), Low: w[0].Low, LowAt: w[0].Time.Unix()}
		for _, c := range w[1:] {
			if c.High > l.High {
				l.High, l.HighAt = c.High, c.Time.Unix()
			}
			if c.Low < l.Low {
				l.Low, l.LowAt = c.Low, c.Time.Unix()
			}
		}
		out = append(out, l)
	}
	return out
}

// Draw is a level price may be drawn to: liquidity resting beyond it.
type Draw struct {
	Price float64 `json:"price"`
	Label string  `json:"label"`
	// Side is bsl for a high, with buy stops above it — what a bullish bias
	// draws to — and ssl for a low.
	Side string `json:"side"`
	At   int64  `json:"at,omitempty"` // where the level was made
	// From is when the level began to stand: a bar trading beyond it since
	// has taken it. Zero for a level that is an extreme by construction.
	From int64 `json:"-"`
}

// Untaken drops the levels a bar since their From has traded beyond.
func Untaken(levels []Draw, series ...[]market.Candle) []Draw {
	out := []Draw{}
	for _, l := range levels {
		taken := false
		for _, cs := range series {
			i := sort.Search(len(cs), func(i int) bool { return cs[i].Time.Unix() >= l.From })
			for _, c := range cs[i:] {
				if (l.Side == "bsl" && c.High > l.Price) || (l.Side == "ssl" && c.Low < l.Price) {
					taken = true
					break
				}
			}
		}
		if l.From == 0 || !taken {
			out = append(out, l)
		}
	}
	return out
}

// PoolDraws are a reading's liquidity still untaken, named with its frame.
func PoolDraws(res Result, frame string) []Draw {
	var out []Draw
	for _, p := range res.Pools {
		if p.TakenAt != 0 {
			continue
		}
		name := "BSL"
		if p.Side == "ssl" {
			name = "SSL"
		}
		if len(p.Points) > 1 {
			name = map[string]string{"bsl": "EQH", "ssl": "EQL"}[p.Side]
		}
		out = append(out, Draw{Price: p.Price, Label: frame + " " + name, Side: p.Side, At: p.Points[len(p.Points)-1], From: p.Known})
	}
	return out
}

// Nearest returns the levels beyond price in dir, nearest first and at most
// n of them: highs above price for a bullish bias, lows below it for a
// bearish one. A level within tol of a nearer one is the same liquidity and
// folds into it, its name joined to the nearer one's.
func Nearest(dir Dir, price float64, levels []Draw, tol float64, n int) []Draw {
	var ahead []Draw
	for _, l := range levels {
		if (dir == Up && l.Side == "bsl" && l.Price > price) || (dir == Down && l.Side == "ssl" && l.Price < price) {
			ahead = append(ahead, l)
		}
	}
	sort.SliceStable(ahead, func(i, j int) bool {
		return math.Abs(ahead[i].Price-price) < math.Abs(ahead[j].Price-price)
	})
	out := []Draw{}
	for _, l := range ahead {
		if k := len(out) - 1; k >= 0 && math.Abs(l.Price-out[k].Price) <= tol {
			out[k].Label += " · " + l.Label
			continue
		}
		if len(out) == n {
			break
		}
		out = append(out, l)
	}
	return out
}

/* ── entries ────────────────────────────────────────────────────────────── */

// Tag places an entry-timeframe object in the reading above it: the
// killzone it formed in, the setup-timeframe zone it formed at, and whether
// it points with the bias or against it. The strict view shows only what
// formed in a killzone and at a zone.
type Tag struct {
	KZ    string `json:"kz,omitempty"`
	Zone  string `json:"zone,omitempty"`
	Align string `json:"align,omitempty"` // with | against; empty without a bias
}

// Killzone names the killzone t falls in, empty outside them. New York's
// lunch is a session in the journal and the table but no killzone: it is the
// hour ICT says to stay out of.
func Killzone(t time.Time) string {
	switch s := journal.SessionAt(t); s {
	case "Asya", "Londra", "NY AM", "NY PM":
		return s
	}
	return ""
}

// Zone is a setup-timeframe area an entry is looked for at, standing from
// From — the close that made it known, never earlier — to To, zero while it
// still stands.
type Zone struct {
	Label  string  `json:"label"`
	Top    float64 `json:"top"`
	Bottom float64 `json:"bottom"`
	From   int64   `json:"from"`
	To     int64   `json:"to,omitempty"`
}

// Zones lists what a setup reading offers, most specific first: each candle
// range's sweep while its read is open, the gaps and their inversions while
// they stand, and the liquidity until a candle of the frame after the one
// that took it — the run on the stops is where the entry is looked for.
func Zones(setup Result, frame string, crt []Range) []Zone {
	d := int64(frames[frame] / time.Second)
	var out []Zone
	for _, r := range crt {
		if r.State == "forming" {
			continue
		}
		z := Zone{Label: r.Frame + " CRT", From: r.End, To: r.At}
		if r.Dir == Down {
			z.Bottom, z.Top = r.High, r.Sweep
		} else {
			z.Bottom, z.Top = r.Sweep, r.Low
		}
		out = append(out, z)
	}
	for _, g := range setup.Gaps {
		z := Zone{Label: frame + " FVG", Top: g.Top, Bottom: g.Bottom, From: g.Known}
		if g.End != 0 {
			z.To = g.End + d
		}
		out = append(out, z)
		if inv := g.Inversion; inv != nil {
			z := Zone{Label: frame + " IFVG", Top: g.Top, Bottom: g.Bottom, From: inv.At + d}
			if inv.End != 0 {
				z.To = inv.End + d
			}
			out = append(out, z)
		}
	}
	for _, p := range setup.Pools {
		name := map[string]string{"bsl": " BSL", "ssl": " SSL"}[p.Side]
		if len(p.Points) > 1 {
			name = map[string]string{"bsl": " EQH", "ssl": " EQL"}[p.Side]
		}
		z := Zone{Label: frame + name, Top: p.Price, Bottom: p.Price, From: p.Known}
		if p.TakenAt != 0 {
			z.To = p.TakenAt + 2*d
		}
		out = append(out, z)
	}
	return out
}

// zoneAt names the first zone standing at t that the span [lo, hi] reaches,
// within tol.
func zoneAt(zones []Zone, t int64, lo, hi, tol float64) string {
	for _, z := range zones {
		if t < z.From || (z.To != 0 && t > z.To) {
			continue
		}
		if hi+tol >= z.Bottom && lo-tol <= z.Top {
			return z.Label
		}
	}
	return ""
}

// Classify tags the chart's entry objects: its gaps and inversions, its
// sweeps, its breaks, its CISDs and its SMT. cs are the chart's candles of
// length d; tol is how near a zone an object may form and still be at it;
// kz says whether killzones apply at all — a four-hour bar spans most of
// them. Each object is placed by what was known when it formed.
func Classify(res *Result, cisd []CISD, smt []Divergence, cs []market.Candle, d time.Duration, zones []Zone, tol float64, bias Dir, kz bool) {
	ds := int64(d / time.Second)
	tag := func(formed, known int64, lo, hi float64, dir Dir) *Tag {
		t := &Tag{Zone: zoneAt(zones, known, min(lo, hi), max(lo, hi), tol)}
		if kz {
			t.KZ = Killzone(time.Unix(formed, 0))
		}
		if bias != "" {
			t.Align = "against"
			if dir == bias {
				t.Align = "with"
			}
		}
		return t
	}
	for i := range res.Gaps {
		g := &res.Gaps[i]
		g.Tag = tag(g.Known-ds, g.Known, g.Bottom, g.Top, g.Dir)
		if inv := g.Inversion; inv != nil {
			inv.Tag = tag(inv.At, inv.At+ds, g.Bottom, g.Top, opposite(g.Dir))
		}
	}
	for i := range res.Pools {
		p := &res.Pools[i]
		if !p.Swept {
			continue
		}
		dir := Up
		if p.Side == "bsl" {
			dir = Down
		}
		p.Tag = tag(p.TakenAt, p.TakenAt+ds, p.Price, p.Reach, dir)
	}
	index := func(t int64) int {
		return sort.Search(len(cs), func(i int) bool { return cs[i].Time.Unix() >= t })
	}
	for i := range res.Breaks {
		b := &res.Breaks[i]
		// Placed at the turn it came from: the low an up break rose from.
		from, to := index(b.From), index(b.At)
		turn := b.Price
		for k := from; k <= to && k < len(cs); k++ {
			if b.Dir == Up {
				turn = min(turn, cs[k].Low)
			} else {
				turn = max(turn, cs[k].High)
			}
		}
		b.Tag = tag(b.At, b.At+ds, turn, turn, b.Dir)
	}
	for i := range cisd {
		c := &cisd[i]
		c.Tag = tag(c.At, c.At+ds, c.Extreme, c.Extreme, c.Dir)
	}
	for i := range smt {
		s := &smt[i]
		s.Tag = tag(s.To, s.Known, s.PriceTo, s.PriceTo, s.Dir)
	}
}

func opposite(d Dir) Dir {
	if d == Up {
		return Down
	}
	return Up
}
