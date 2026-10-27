package ict

import (
	"math"
	"math/rand"
	"reflect"
	"testing"
	"time"

	"trader/internal/market"
)

// TestICT22ReadsTheModel: a day rising from 90 to 110, then the next day a
// dip to 103.5 (a short-term low), a run through yesterday's high, a close
// back below the dip in a big bar, and a gap left behind. That is one short:
// entry at the gap's near side, stop above the run, target yesterday's low.
func TestICT22ReadsTheModel(t *testing.T) {
	d := 5 * time.Minute
	day1 := time.Date(2024, 3, 5, 0, 0, 0, 0, newYork)
	var cs []market.Candle
	bar := func(at time.Time, o, h, l, c float64) {
		cs = append(cs, market.Candle{Time: at.UTC(), Open: o, High: h, Low: l, Close: c})
	}
	for i := 0; i < 288; i++ { // a steady rise: no swing, PDL 90, PDH 110
		p := 90 + 20*float64(i)/287
		bar(day1.Add(time.Duration(i)*d), p, p+0.03, p-0.03, p)
	}
	cs[0].Low, cs[287].High = 90, 110
	day2 := day1.Add(24 * time.Hour)
	at := func(i int) time.Time { return day2.Add(time.Duration(i) * d) }
	for i := 0; i < 30; i++ {
		bar(at(i), 105, 105.5, 104.5, 105)
	}
	bar(at(30), 105, 105.5, 103.5, 105)     // the short-term low
	bar(at(31), 105, 107, 104.8, 106.8)     // the run
	bar(at(32), 106.8, 110.5, 106.5, 110.2) // through yesterday's high
	bar(at(33), 110.2, 111, 109, 109.5)     // the extreme
	bar(at(34), 109.5, 109.6, 102, 102.5)   // the break, displaced
	bar(at(35), 102.5, 105, 101, 104)       // the third candle: gap 105–109
	for i := 36; i < 60; i++ {
		bar(at(i), 104, 104.5, 103.5, 104)
	}

	got := FindICT22(cs, d, ICT22Defaults)
	if len(got) != 1 {
		t.Fatalf("%d formasyon, 1 bekleniyordu: %+v", len(got), got)
	}
	f := got[0]
	known := at(35).Add(d).Unix()
	if f.Dir != Down || f.Took != "PDH" || f.SweepPx != 111 || f.ShiftPx != 103.5 || f.Known != known {
		t.Fatalf("okuma: %+v", f)
	}
	if f.Entry != 105 || f.Top != 109 || f.Target != 90 || f.Aim != "PDL" || !(f.Stop > 111) {
		t.Fatalf("emir: giriş %v üst %v hedef %v (%s) stop %v", f.Entry, f.Top, f.Target, f.Aim, f.Stop)
	}
	// The day so far runs 101–111: the edge at 105 is below its middle, not
	// in premium; the gap's middle at 107 is.
	if !(f.Disp > 3) || f.FxKZ != "Londra" || f.PD {
		t.Fatalf("süzgeç alanları: disp %.2f kz %q pd %v", f.Disp, f.FxKZ, f.PD)
	}
	o := ICT22Defaults
	o.Entry = "ce"
	if ce := FindICT22(cs, d, o); len(ce) != 1 || ce[0].Entry != 107 || !(ce[0].R > f.R) || !ce[0].PD {
		t.Fatalf("CE girişi: %+v", ce)
	}
}

// TestICT22IsBlind: read up to any bar, the series gives exactly the
// formations the whole series knew by that bar's close — nothing read later
// changes or adds an earlier one.
func TestICT22IsBlind(t *testing.T) {
	d := 5 * time.Minute
	rng := rand.New(rand.NewSource(7))
	start := time.Date(2023, 1, 2, 0, 0, 0, 0, time.UTC)
	cs := make([]market.Candle, 30000)
	p, vol := 100.0, 0.15
	for i := range cs {
		vol = math.Max(0.05, math.Min(0.6, vol*math.Exp(0.1*rng.NormFloat64())))
		o := p
		p *= math.Exp(vol / 100 * rng.NormFloat64() * 3)
		hi := math.Max(o, p) * (1 + vol/100*math.Abs(rng.NormFloat64()))
		lo := math.Min(o, p) * (1 - vol/100*math.Abs(rng.NormFloat64()))
		cs[i] = market.Candle{Time: start.Add(time.Duration(i) * d), Open: o, High: hi, Low: lo, Close: p, Volume: vol * (1 + 3*rng.Float64())}
	}
	for _, opts := range []ICT22Options{ICT22Defaults,
		{Turn: 12, GapAfter: 2, MinGap: 0.1, Buffer: 0.1, MinR: 2, Entry: "ce", Sessions: true},
		{Turn: 12, GapAfter: 2, MinGap: 0.1, Buffer: 0.1, MinR: 2, Entry: "edge", Frame: time.Hour}} {
		full := FindICT22(cs, d, opts)
		if len(full) < 20 {
			t.Fatalf("sınamaya yetecek formasyon yok: %d", len(full))
		}
		for _, cut := range []int{5000, 12345, 20000, 29999} {
			end := cs[cut-1].Time.Add(d).Unix()
			var want []Found22
			for _, f := range full {
				if f.Known <= end {
					want = append(want, f)
				}
			}
			got := FindICT22(cs[:cut], d, opts)
			if len(got) == 0 && len(want) == 0 {
				continue
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%d. barda kesilen seri farklı: %d / %d formasyon", cut, len(got), len(want))
			}
		}
	}
}
