package ict

import (
	"math"
	"math/rand"
	"reflect"
	"testing"
	"time"

	"trader/internal/market"
)

// ohlc builds 5-minute bars from (open, high, low, close) rows.
func ohlc(rows ...[4]float64) []market.Candle {
	at := time.Date(2024, 3, 6, 12, 0, 0, 0, time.UTC)
	cs := make([]market.Candle, len(rows))
	for i, r := range rows {
		cs[i] = market.Candle{Time: at.Add(time.Duration(i) * 5 * time.Minute), Open: r[0], High: r[1], Low: r[2], Close: r[3]}
	}
	return cs
}

// TestShiftIsTheModelsBreak: the 2022 model's day (TestICT22ReadsTheModel)
// has two shifts. The dip to 103.5 runs the 15-minute low of 104.5 the day
// opened with, and the rally closes over yesterday's last swing high: up.
// Then the run through yesterday's high and the close back under 103.5:
// down.
func TestShiftIsTheModelsBreak(t *testing.T) {
	d := 5 * time.Minute
	day1 := time.Date(2024, 3, 5, 0, 0, 0, 0, newYork)
	var cs []market.Candle
	bar := func(at time.Time, o, h, l, c float64) {
		cs = append(cs, market.Candle{Time: at.UTC(), Open: o, High: h, Low: l, Close: c})
	}
	for i := 0; i < 288; i++ {
		p := 90 + 20*float64(i)/287
		bar(day1.Add(time.Duration(i)*d), p, p+0.03, p-0.03, p)
	}
	cs[0].Low, cs[287].High = 90, 110
	at := func(i int) time.Time { return day1.Add(24*time.Hour + time.Duration(i)*d) }
	for i := 0; i < 30; i++ {
		bar(at(i), 105, 105.5, 104.5, 105)
	}
	bar(at(30), 105, 105.5, 103.5, 105)
	bar(at(31), 105, 107, 104.8, 106.8)
	bar(at(32), 106.8, 110.5, 106.5, 110.2)
	bar(at(33), 110.2, 111, 109, 109.5)
	bar(at(34), 109.5, 109.6, 102, 102.5)
	bar(at(35), 102.5, 105, 101, 104)
	got := FindShifts(cs, d, false)
	want := []Shift{
		{Dir: Up, Level: 110, From: cs[287].Time.Unix(), At: at(32).Unix(), Took: "htf", Sweep: at(30).Unix(), SweepPx: 103.5},
		{Dir: Down, Level: 103.5, From: at(30).Unix(), At: at(34).Unix(), Took: "PDH", Sweep: at(33).Unix(), SweepPx: 111},
	}
	if len(got) != 2 || !(got[0].Disp >= 1) || !(got[1].Disp > 3) {
		t.Fatalf("kaymalar: %+v", got)
	}
	got[0].Disp, got[1].Disp = 0, 0
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("kaymalar %+v, beklenen %+v", got, want)
	}
}

// TestLiquidityNamesEqualAndIntermediate: swing highs of 103, 105 and
// 104.98. 105 and 104.98 are equal highs (a second high over the first would
// have run it instead); 105 between 103 and 104.98 is an intermediate high. A
// bar through 105 that closes back under sweeps both.
func TestLiquidityNamesEqualAndIntermediate(t *testing.T) {
	cs := ohlc(
		[4]float64{99.5, 100, 99, 99.5},
		[4]float64{102, 103, 101, 102}, // swing high 103
		[4]float64{101.5, 102, 101, 101.5},
		[4]float64{103, 105, 101.5, 103}, // swing high 105
		[4]float64{102.5, 103, 102, 102.5},
		[4]float64{101.5, 102, 101, 101.5},
		[4]float64{103.5, 104.98, 102, 103.5}, // swing high 104.98
		[4]float64{103.5, 104, 103, 103.5},
		[4]float64{104, 105.5, 103.5, 104.9}, // through 105, back under
	)
	got := FindLiquidity(cs, 5*time.Minute)
	var eqh, ith *Liquidity
	for i := range got {
		switch got[i].Kind {
		case "EQH":
			eqh = &got[i]
		case "ITH":
			ith = &got[i]
		}
	}
	known := cs[7].Time.Add(5 * time.Minute).Unix()
	if eqh == nil || eqh.Price != 105 || !reflect.DeepEqual(eqh.Points, []int64{cs[3].Time.Unix(), cs[6].Time.Unix()}) || eqh.Known != known {
		t.Fatalf("EQH: %+v", eqh)
	}
	if ith == nil || ith.Price != 105 || ith.Known != known {
		t.Fatalf("ITH: %+v", ith)
	}
	for _, l := range []*Liquidity{eqh, ith} {
		if l.TakenAt != cs[8].Time.Unix() || !l.Swept || l.Reach != 105.5 {
			t.Fatalf("süpürme: %+v", l)
		}
	}
}

// TestOrderBlockAndOTE: three down candles into a low of 98, then a candle of
// four points closing above the 104 swing high — a displaced break. The order
// block is the down run: open 103.5, mean threshold 101. The leg tops at 107,
// and 62–79% back into 98–107 is the optimal trade entry.
func TestOrderBlockAndOTE(t *testing.T) {
	cs := ohlc(
		[4]float64{100, 101, 99, 100},
		[4]float64{100.5, 103, 100, 102.5},
		[4]float64{102.5, 104, 102, 103.5}, // swing high 104
		[4]float64{103.5, 103.5, 101, 101.5},
		[4]float64{101.5, 102, 100, 100.5},
		[4]float64{100.5, 101, 98, 98.5}, // the low
		[4]float64{98.5, 102, 98.5, 101.8},
		[4]float64{101.8, 106, 101.5, 105.8}, // the break
		[4]float64{105.8, 107, 105, 106.5},   // the leg's top
		[4]float64{106.5, 106.5, 104, 104.5},
	)
	obs, otes := FindOrderBlocks(cs, 5*time.Minute)
	want := OrderBlock{Dir: Up, Top: 103.5, Bottom: 98, Open: 103.5, MT: 101, From: cs[3].Time.Unix(), Known: cs[7].Time.Add(5 * time.Minute).Unix()}
	if len(obs) != 1 || obs[0] != want {
		t.Fatalf("order block: %+v", obs)
	}
	if len(otes) != 1 {
		t.Fatalf("OTE: %+v", otes)
	}
	o := otes[0]
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	if o.Dir != Up || !near(o.Top, 107-0.62*9) || !near(o.Bottom, 107-0.79*9) || o.Known != cs[9].Time.Add(5*time.Minute).Unix() {
		t.Fatalf("OTE: %+v", o)
	}
}

// TestReadingIsBlind: read up to any bar, each finder gives what the whole
// series knew by then — the later fate of an object (taken, broken, ended,
// more equal swings) aside.
func TestReadingIsBlind(t *testing.T) {
	d := 5 * time.Minute
	rng := rand.New(rand.NewSource(11))
	start := time.Date(2023, 6, 5, 0, 0, 0, 0, time.UTC)
	cs := make([]market.Candle, 20000)
	p, vol := 100.0, 0.15
	for i := range cs {
		vol = math.Max(0.05, math.Min(0.6, vol*math.Exp(0.1*rng.NormFloat64())))
		o := p
		p *= math.Exp(vol / 100 * rng.NormFloat64() * 3)
		hi := math.Max(o, p) * (1 + vol/100*math.Abs(rng.NormFloat64()))
		lo := math.Min(o, p) * (1 - vol/100*math.Abs(rng.NormFloat64()))
		cs[i] = market.Candle{Time: start.Add(time.Duration(i) * d), Open: o, High: hi, Low: lo, Close: p}
	}
	fullS := FindShifts(cs, d, false)
	fullL := FindLiquidity(cs, d)
	fullO, fullT := FindOrderBlocks(cs, d)
	if len(fullS) < 20 || len(fullL) < 50 || len(fullO) < 50 || len(fullT) < 20 {
		t.Fatalf("sınamaya yetecek nesne yok: %d %d %d %d", len(fullS), len(fullL), len(fullO), len(fullT))
	}
	for _, cut := range []int{3000, 9999, 15000} {
		end := cs[cut-1].Time.Add(d).Unix()
		var ws []Shift
		for _, s := range fullS {
			if s.At+int64(d/time.Second) <= end {
				ws = append(ws, s)
			}
		}
		if gs := FindShifts(cs[:cut], d, false); !reflect.DeepEqual(gs, ws) {
			t.Fatalf("%d: kaymalar farklı (%d / %d)", cut, len(gs), len(ws))
		}
		type lkey struct {
			kind  string
			first int64
			known int64
		}
		seen := map[lkey]bool{}
		for _, l := range FindLiquidity(cs[:cut], d) {
			seen[lkey{l.Kind, l.Points[0], l.Known}] = true
		}
		for _, l := range fullL {
			if l.Known <= end && !seen[lkey{l.Kind, l.Points[0], l.Known}] {
				t.Fatalf("%d: %s %v kesilen seride yok", cut, l.Kind, l.Points)
			}
		}
		gotO, gotT := FindOrderBlocks(cs[:cut], d)
		n := 0
		for _, o := range fullO {
			if o.Known > end {
				continue
			}
			g := gotO[n]
			if o.Broken > end {
				o.Broken = 0
			}
			if g != o {
				t.Fatalf("%d: order block farklı: %+v / %+v", cut, g, o)
			}
			n++
		}
		if n != len(gotO) {
			t.Fatalf("%d: order block sayısı %d / %d", cut, len(gotO), n)
		}
		n = 0
		for _, o := range fullT {
			if o.Known > end {
				continue
			}
			g := gotT[n]
			if o.End > end {
				o.End = 0
			}
			if g != o {
				t.Fatalf("%d: OTE farklı: %+v / %+v", cut, g, o)
			}
			n++
		}
		if n != len(gotT) {
			t.Fatalf("%d: OTE sayısı %d / %d", cut, len(gotT), n)
		}
	}
}
