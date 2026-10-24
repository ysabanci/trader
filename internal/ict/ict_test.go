package ict

import (
	"math"
	"math/rand"
	"testing"
	"time"

	"trader/internal/market"
)

var t0 = time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)

const m15 = 15 * time.Minute

// bars builds 15-minute candles from [open, high, low, close] rows.
func bars(rows ...[4]float64) []market.Candle {
	out := make([]market.Candle, len(rows))
	for i, r := range rows {
		out[i] = market.Candle{Time: t0.Add(time.Duration(i) * m15), Open: r[0], High: r[1], Low: r[2], Close: r[3]}
	}
	return out
}

// flat is n quiet candles around p, one point wide.
func flat(n int, p float64) [][4]float64 {
	out := make([][4]float64, n)
	for i := range out {
		out[i] = [4]float64{p, p + 0.5, p - 0.5, p}
	}
	return out
}

func at(i int) int64 { return t0.Add(time.Duration(i) * m15).Unix() }

func rows(parts ...[][4]float64) []market.Candle {
	var all [][4]float64
	for _, p := range parts {
		all = append(all, p...)
	}
	return bars(all...)
}

/* ── fair value gaps ───────────────────────────────────────────────────── */

// A bullish gap at 100.5–104 (candles 20–22), then price returns.
func gapSeries(after ...[4]float64) []market.Candle {
	return rows(flat(20, 100), [][4]float64{
		{100, 100.5, 99.5, 100}, // 20: first candle, high 100.5
		{100, 106, 100, 105.5},  // 21: displacement
		{105.5, 107, 104, 106},  // 22: third candle, low 104
	}, after)
}

func TestBullishGap(t *testing.T) {
	r := Find(gapSeries([4]float64{106, 107, 105, 106}), m15, Defaults)
	if len(r.Gaps) != 1 {
		t.Fatalf("want one gap, got %+v", r.Gaps)
	}
	g := r.Gaps[0]
	if g.Dir != Up || g.Bottom != 100.5 || g.Top != 104 || g.Start != at(20) || g.State != "open" {
		t.Errorf("gap %+v, want up 100.5–104 from candle 20, open", g)
	}
	if g.Known != at(23) {
		t.Errorf("a gap is known when its third candle closes: %d, want %d", g.Known, at(23))
	}
}

func TestGapFilledTouchedInverted(t *testing.T) {
	// Back into the gap (touch), then a wick to its floor that closes inside.
	filled := Find(gapSeries([4]float64{106, 106.5, 103, 105}, [4]float64{105, 105.5, 100.2, 101}), m15, Defaults).Gaps[0]
	if filled.Touched != at(23) || filled.End != at(24) || filled.State != "filled" || filled.Inversion != nil {
		t.Errorf("filled by a wick: %+v", filled)
	}
	// A close below the floor turns it: an IFVG, resistance now.
	inv := Find(gapSeries([4]float64{106, 106, 99, 99.5}, [4]float64{99.5, 102, 99, 101}, [4]float64{101, 104.5, 100, 103}), m15, Defaults).Gaps[0]
	if inv.State != "inverted" || inv.End != at(23) || inv.Inversion == nil || inv.Inversion.At != at(23) {
		t.Fatalf("closed through: %+v", inv)
	}
	if inv.Inversion.End != at(25) {
		t.Errorf("the IFVG ends when price trades back through its top (bar 25): %+v", inv.Inversion)
	}
}

func TestGapMinimumAndOpeningGaps(t *testing.T) {
	// A sliver: ATR is ~1, the gap 0.05.
	tiny := rows(flat(20, 100), [][4]float64{{100, 100.5, 99.5, 100}, {100, 101, 100, 100.8}, {100.8, 101, 100.55, 100.9}})
	if r := Find(tiny, m15, Defaults); len(r.Gaps) != 0 {
		t.Errorf("a gap under 0.1 ATR is noise: %+v", r.Gaps)
	}
	// The same shape across a closed market (a missing bar) is an opening gap.
	cs := gapSeries()
	for i := 21; i < len(cs); i++ {
		cs[i].Time = cs[i].Time.Add(2 * time.Hour)
	}
	if r := Find(cs, m15, Defaults); len(r.Gaps) != 0 {
		t.Errorf("a jump over missing bars is not a fair value gap: %+v", r.Gaps)
	}
	// Daily bars skip weekends as a matter of course.
	if r := Find(cs, 24*time.Hour, Defaults); len(r.Gaps) != 1 {
		t.Errorf("daily bars across a weekend still make gaps: %+v", r.Gaps)
	}
}

/* ── liquidity ─────────────────────────────────────────────────────────── */

// peak is a swing high of p at the middle of 11 candles around base.
func peak(p, base float64) [][4]float64 {
	out := flat(11, base)
	out[5] = [4]float64{base, p, base - 0.5, base}
	return out
}

func TestSwingHighIsKnownOnlyAfterItsRightSide(t *testing.T) {
	cs := rows(flat(5, 100), peak(110, 100), flat(3, 100))
	// The swing is candle 10; five bars after it close at candle 15.
	early := Find(cs[:15], m15, Defaults)
	if len(early.Pools) != 0 {
		t.Fatalf("a swing high is not known before its fifth right bar closes: %+v", early.Pools)
	}
	r := Find(cs[:16], m15, Defaults)
	var bsl *Pool
	for i := range r.Pools {
		if r.Pools[i].Side == "bsl" {
			bsl = &r.Pools[i]
		}
	}
	if bsl == nil || bsl.Price != 110 || bsl.Points[0] != at(10) || bsl.Known != at(16) || bsl.TakenAt != 0 {
		t.Fatalf("want BSL 110 at candle 10 known at the close of 15: %+v", r.Pools)
	}
}

func bslOf(r Result) []Pool {
	var out []Pool
	for _, p := range r.Pools {
		if p.Side == "bsl" {
			out = append(out, p)
		}
	}
	return out
}

func TestEqualHighsAndSweep(t *testing.T) {
	// A second high 0.05 under the first (ATR ~1, tolerance 0.1): one pool,
	// equal highs, at the first.
	cs := rows(flat(5, 100), peak(110, 100), peak(109.95, 100), [][4]float64{
		{100, 110.5, 99.5, 109}, // takes it and closes back below: a sweep
	})
	bsl := bslOf(Find(cs, m15, Defaults))
	if len(bsl) != 1 || len(bsl[0].Points) != 2 || bsl[0].Price != 110 {
		t.Fatalf("equal highs are one pool: %+v", bsl)
	}
	p := bsl[0]
	if p.TakenAt != at(27) || !p.Swept || p.Reach != 110.5 {
		t.Errorf("swept at candle 27: %+v", p)
	}

	// A second high 0.05 over the first ran the first one's stops, however
	// little: that is a sweep, and it is not taken back when the second high
	// is later confirmed. Rewriting it would be the past changing.
	cs = rows(flat(5, 100), peak(110, 100), peak(110.05, 100))
	bsl = bslOf(Find(cs, m15, Defaults))
	if len(bsl) != 2 || bsl[0].TakenAt != at(21) || !bsl[0].Swept || bsl[1].Price != 110.05 || bsl[1].TakenAt != 0 {
		t.Errorf("a higher high sweeps the first and stands as its own pool: %+v", bsl)
	}

	// Further apart than the tolerance: two pools; a close above is a break.
	cs = rows(flat(5, 100), peak(110, 100), peak(111, 100), [][4]float64{{100, 111.5, 99.5, 111.2}})
	bsl = bslOf(Find(cs, m15, Defaults))
	if len(bsl) != 2 {
		t.Fatalf("highs a point apart are two pools: %+v", bsl)
	}
	if bsl[1].TakenAt != at(27) || bsl[1].Swept {
		t.Errorf("a close above the pool is a break, not a sweep: %+v", bsl[1])
	}
	if bsl[0].TakenAt != at(21) || !bsl[0].Swept {
		t.Errorf("the second, higher peak swept the first on its own bar: %+v", bsl[0])
	}
}

/* ── structure ─────────────────────────────────────────────────────────── */

func TestBOSThenMSS(t *testing.T) {
	cs := rows(
		flat(5, 100),
		peak(105, 100),                        // swing high 105 at candle 10, known at 15
		[][4]float64{{100, 106.5, 99.5, 106}}, // 16: closes above 105 → first break, BOS up
		flat(5, 106),
	)
	// A swing low at 101 (candle 27), known at 32, then a big red close below it.
	dip := flat(11, 106)
	dip[5] = [4]float64{106, 106.5, 101, 106}
	cs = append(cs, bars(dip...)...)
	cs = append(cs, bars([4]float64{106, 106.5, 99, 99.5})...) // 33: closes below 101 → MSS down
	for i := range cs {
		cs[i].Time = t0.Add(time.Duration(i) * m15)
	}
	r := Find(cs, m15, Defaults)
	if len(r.Breaks) != 2 {
		t.Fatalf("want two breaks, got %+v", r.Breaks)
	}
	b0, b1 := r.Breaks[0], r.Breaks[1]
	if b0.Kind != "bos" || b0.Dir != Up || b0.Price != 105 || b0.From != at(10) || b0.At != at(16) {
		t.Errorf("first break: %+v", b0)
	}
	if b1.Kind != "mss" || b1.Dir != Down || b1.Price != 101 || b1.From != at(27) || b1.At != at(33) {
		t.Errorf("a break against the trend is a shift: %+v", b1)
	}
	if !b1.Strong || !b0.Strong {
		t.Errorf("bodies of 6 and 6.5 on an ATR near 1 are displacement: %+v %+v", b0, b1)
	}
	if r.Trend != Down {
		t.Errorf("trend follows the last break: %s", r.Trend)
	}

	// A close a hair over the swing on a small body is a break without
	// displacement.
	cs = rows(flat(5, 100), peak(105, 100), [][4]float64{{104.8, 105.5, 104.5, 105.2}})
	weak := Find(cs, m15, Defaults).Breaks
	if len(weak) != 1 || weak[0].Strong || weak[0].Kind != "bos" {
		t.Errorf("a 0.4 body on an ATR near 1 is no displacement: %+v", weak)
	}
}

/* ── nothing from the future ───────────────────────────────────────────── */

// walk is a reproducible random series with volatility clusters.
func walk(n int, seed int64) []market.Candle {
	rng := rand.New(rand.NewSource(seed))
	out := make([]market.Candle, n)
	p, vol := 100.0, 1.0
	for i := range out {
		if rng.Intn(40) == 0 {
			vol = 0.3 + rng.Float64()*2
		}
		o := p
		c := o + rng.NormFloat64()*vol
		h := math.Max(o, c) + rng.Float64()*vol
		l := math.Min(o, c) - rng.Float64()*vol
		out[i] = market.Candle{Time: t0.Add(time.Duration(i) * m15), Open: o, High: h, Low: l, Close: c}
		p = c
	}
	return out
}

// Reading a series up to bar k must agree with reading all of it about
// everything that had happened by bar k: nothing found at k is withdrawn or
// moved later, and nothing later is visible at k. This is replay's guarantee.
func TestNoRepaint(t *testing.T) {
	for seed := int64(1); seed <= 4; seed++ {
		cs := walk(700, seed)
		full := Find(cs, m15, Defaults)
		gapKey := func(g Gap) [2]int64 { return [2]int64{g.Start, int64(len(g.Dir))} }
		fullGaps := map[[2]int64]Gap{}
		for _, g := range full.Gaps {
			fullGaps[gapKey(g)] = g
		}
		for k := 30; k <= len(cs); k += 37 {
			part := Find(cs[:k], m15, Defaults)
			cut := cs[k-1].Time.Unix()
			for _, g := range part.Gaps {
				f, ok := fullGaps[gapKey(g)]
				if !ok || f.Top != g.Top || f.Bottom != g.Bottom || f.Known != g.Known {
					t.Fatalf("seed %d k %d: gap %+v changed or vanished later (%+v)", seed, k, g, f)
				}
				if g.End != 0 && (f.End != g.End || f.State != g.State) {
					t.Fatalf("seed %d k %d: a gap's end was rewritten: %+v vs %+v", seed, k, g, f)
				}
				if g.End == 0 && f.End != 0 && f.End <= cut {
					t.Fatalf("seed %d k %d: the full read ends a gap at %d, the cut at %d did not see it", seed, k, f.End, cut)
				}
			}
			if len(part.Breaks) > len(full.Breaks) {
				t.Fatalf("seed %d k %d: more breaks in the part than the whole", seed, k)
			}
			for i, b := range part.Breaks {
				if full.Breaks[i] != b {
					t.Fatalf("seed %d k %d: break %d rewritten: %+v vs %+v", seed, k, i, b, full.Breaks[i])
				}
				if b.At > cut {
					t.Fatalf("seed %d k %d: a break after the cut: %+v", seed, k, b)
				}
			}
			for _, p := range part.Pools {
				if p.Known > cs[k-1].Time.Add(m15).Unix() || (p.TakenAt != 0 && p.TakenAt > cut) {
					t.Fatalf("seed %d k %d: pool from the future: %+v", seed, k, p)
				}
			}
		}
		if len(full.Gaps) == 0 || len(full.Pools) == 0 || len(full.Breaks) == 0 {
			t.Fatalf("seed %d: the walk should produce every kind of object", seed)
		}
	}
}

func TestClamp(t *testing.T) {
	o := Options{Swing: 99, EqualATR: -1, MinGapATR: math.NaN(), DisplaceATR: 10}.Clamp()
	if o.Swing != 20 || o.EqualATR != Defaults.EqualATR || o.MinGapATR != Defaults.MinGapATR || o.DisplaceATR != 3 {
		t.Errorf("clamped %+v", o)
	}
	if (Options{}).Clamp() != Defaults {
		t.Errorf("zero options are the defaults")
	}
}
