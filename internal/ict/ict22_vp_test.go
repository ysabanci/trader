package ict

import (
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"trader/internal/market"
)

// TestICT22VP is the pre-registered volume profile test of REFERANS.md: ICT22
// on 5m and 15m bars of BTC and ETH, its core against the previous New York
// day's profile read four ways (S6–S9) and one combination (S10), and the
// 15m core against the 5m one (S0).
//
//	ICT22VP=<dir> go test ./internal/ict -run TestICT22VP -v -timeout 60m
//
// <dir> holds <SYM>-5m-*.json chunks; 15m bars are built from them.
func TestICT22VP(t *testing.T) {
	dir := os.Getenv("ICT22VP")
	if dir == "" {
		t.Skip("ICT22VP yok")
	}
	devFrom := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	devTo := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	cut := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
	syms := []string{"BTCUSDT", "ETHUSDT"}
	frames := []struct {
		name   string
		d, htf time.Duration
	}{{"5m", 5 * time.Minute, 15 * time.Minute}, {"15m", 15 * time.Minute, time.Hour}}

	type key struct{ frame, variant string }
	got := map[key]map[string][]trade22{}
	ctl := map[key]map[string][]trade22{}
	variants := []string{"çekirdek", "S6 değer PD", "S7 VA dışı raid", "S8 hacimli disp", "S9 POC hedefi", "S10 S6+S7+S8"}

	for _, sym := range syms {
		all, err := loadChunks(filepath.Join(dir, sym+"-5m-*.json"))
		if err != nil {
			t.Fatalf("%s: %v", sym, err)
		}
		end := sort.Search(len(all), func(i int) bool { return !all[i].Time.Before(cut) })
		five := all[:end]
		profiles := dayProfiles(five)
		for _, fr := range frames {
			cs := five
			if fr.d == 15*time.Minute {
				cs = aggregate(five, fr.d)
			}
			o := ICT22Defaults
			o.Frame = fr.htf
			o.MinR = 1e-9 // every candidate; the variants apply their own target and R
			found := FindICT22(cs, fr.d, o)
			control := newControl22(cs, fr.d, devFrom, devTo, int64(len(sym))*7919+int64(fr.d))
			for _, v := range variants {
				var ss []Setup
				for _, f := range found {
					if f.Known < devFrom || f.Known >= devTo {
						continue
					}
					if s, ok := vpVariant(v, f, profiles); ok {
						ss = append(ss, s)
					}
				}
				Follow(ss, cs, fr.d, SetupDefaults)
				k := key{fr.name, v}
				if got[k] == nil {
					got[k], ctl[k] = map[string][]trade22{}, map[string][]trade22{}
				}
				got[k][sym] = trades22(ss, 0.0007)
				cc := control.make(ss, 5)
				Follow(cc, cs, fr.d, SetupDefaults)
				ctl[k][sym] = trades22(cc, 0.0007)
			}
		}
		t.Logf("%s: %d gün profili", sym, len(profiles))
	}

	t.Logf("Her satır: işlem · isabet · ortalama R brüt / maliyetli · t · kontrol (maliyetli) · kontrol farkı t · toplam R")
	pooled := func(k key) ([]trade22, []trade22) {
		var p, c []trade22
		for _, s := range syms {
			p, c = append(p, got[k][s]...), append(c, ctl[k][s]...)
		}
		return p, c
	}
	for _, fr := range frames {
		for _, v := range variants {
			k := key{fr.name, v}
			t.Logf("══ %s · %s", fr.name, v)
			for _, s := range syms {
				t.Logf("   %-9s %s", s, line22(got[k][s], ctl[k][s]))
			}
			p, c := pooled(k)
			t.Logf("   %-9s %s", "İKİSİ", line22(p, c))
			t.Logf("   %-9s %s", "", checks22(got[k], syms, p, c, 2))
		}
	}

	t.Logf("")
	t.Logf("K1 — fark = varyant − karşılaştırılan, maliyetli ort R, iki varlık birlikte")
	k1 := func(name string, a, b key) {
		pa, _ := pooled(a)
		pb, _ := pooled(b)
		pos, both := 0, 0
		for _, s := range syms {
			if len(got[a][s]) > 0 && len(got[b][s]) > 0 {
				both++
				if mean22(got[b][s]) > mean22(got[a][s]) {
					pos++
				}
			}
		}
		diff := mean22(pb) - mean22(pa)
		se := math.Sqrt(var22(pa)/float64(max(len(pa), 1)) + var22(pb)/float64(max(len(pb), 1)))
		verdict := "fark yok"
		if math.Abs(diff) >= se && both == 2 && (pos == 2 || pos == 0) {
			if diff > 0 {
				verdict = "VARYANT daha iyi"
			} else {
				verdict = "karşılaştırılan daha iyi"
			}
		}
		t.Logf("   %-28s fark %+.3fR · 1 SH %.3f · varlıklarda iyi %d/%d · %s", name, diff, se, pos, both, verdict)
	}
	k1("S0 15m çekirdek − 5m çekirdek", key{"5m", "çekirdek"}, key{"15m", "çekirdek"})
	for _, fr := range frames {
		for _, v := range variants[1:] {
			k1(fr.name+" "+v, key{fr.name, "çekirdek"}, key{fr.name, v})
		}
	}
}

// vpVariant applies one of the pre-registered variants to a formation,
// returning the trade it becomes, or false.
func vpVariant(v string, f Found22, profiles map[string]profile22) (Setup, bool) {
	s := f.Setup
	short := s.Dir == Down
	prevAt := func(at int64) (profile22, bool) {
		ny := time.Unix(at, 0).In(newYork)
		p, ok := profiles[ny.AddDate(0, 0, -1).Format("2006-01-02")]
		return p, ok
	}
	byKnown, okK := prevAt(s.Known)
	bySweep, okS := prevAt(s.Sweep)
	valuePD := okK && ((short && s.Entry > byKnown.poc) || (!short && s.Entry < byKnown.poc))
	outside := okS && ((short && s.SweepPx > bySweep.vah) || (!short && s.SweepPx < bySweep.val))
	disp, heavy, pool := f.Disp >= 1, f.Vol >= 2, s.R >= 2
	switch v {
	case "çekirdek":
		return s, disp && pool
	case "S6 değer PD":
		return s, disp && pool && valuePD
	case "S7 VA dışı raid":
		return s, disp && pool && outside
	case "S8 hacimli disp":
		return s, heavy && pool
	case "S9 POC hedefi":
		if !disp || !okK || (short && !(byKnown.poc < s.Entry)) || (!short && !(byKnown.poc > s.Entry)) {
			return s, false
		}
		s.Target, s.Aim = byKnown.poc, "POC"
		s.R = math.Abs(s.Target-s.Entry) / math.Abs(s.Entry-s.Stop)
		return s, s.R >= 2
	case "S10 S6+S7+S8":
		return s, heavy && pool && valuePD && outside
	}
	return s, false
}

// profile22 is a day's volume profile: its point of control and the value
// area around it.
type profile22 struct{ poc, vah, val float64 }

// dayProfiles builds each New York day's profile from its bars: bins 0.05% of
// the day's first open wide, each bar's volume spread evenly over the bins
// its range covers, the value area grown from the point of control toward
// the heavier neighbour until it holds 70% of the volume.
func dayProfiles(cs []market.Candle) map[string]profile22 {
	out := map[string]profile22{}
	i := 0
	for i < len(cs) {
		day := cs[i].Time.In(newYork).Format("2006-01-02")
		j := i
		for j < len(cs) && cs[j].Time.In(newYork).Format("2006-01-02") == day {
			j++
		}
		w := cs[i].Open * 0.0005
		if w > 0 {
			bins := map[int]float64{}
			lo, hi := math.MaxInt, math.MinInt
			total := 0.0
			for _, c := range cs[i:j] {
				a, b := int(math.Floor(c.Low/w)), int(math.Floor(c.High/w))
				share := c.Volume / float64(b-a+1)
				for x := a; x <= b; x++ {
					bins[x] += share
				}
				lo, hi = min(lo, a), max(hi, b)
				total += c.Volume
			}
			if total > 0 {
				poc := lo
				for x := lo; x <= hi; x++ {
					if bins[x] > bins[poc] {
						poc = x
					}
				}
				in, a, b := bins[poc], poc, poc
				for in < 0.7*total && (a > lo || b < hi) {
					up, down := -1.0, -1.0
					if b < hi {
						up = bins[b+1]
					}
					if a > lo {
						down = bins[a-1]
					}
					if up >= down {
						b++
						in += up
					} else {
						a--
						in += down
					}
				}
				out[day] = profile22{poc: (float64(poc) + 0.5) * w, vah: float64(b+1) * w, val: float64(a) * w}
			}
		}
		i = j
	}
	return out
}

// aggregate builds bars of length d from shorter ones, each at its bucket's
// start: open first, close last, high and low the extremes, volume the sum.
func aggregate(cs []market.Candle, d time.Duration) []market.Candle {
	q := int64(d / time.Second)
	var out []market.Candle
	for _, c := range cs {
		start := c.Time.Unix() / q * q
		if n := len(out); n > 0 && out[n-1].Time.Unix() == start {
			b := &out[n-1]
			b.High, b.Low = max(b.High, c.High), min(b.Low, c.Low)
			b.Close, b.Volume = c.Close, b.Volume+c.Volume
			continue
		}
		out = append(out, market.Candle{Time: time.Unix(start, 0).UTC(), Open: c.Open, High: c.High, Low: c.Low, Close: c.Close, Volume: c.Volume})
	}
	return out
}

// TestDayProfile: 50 at 100.00, 30 a bin above, 20 a bin below. The point of
// control is the middle bin, and 70% is reached by adding the heavier
// neighbour, the one above.
func TestDayProfile(t *testing.T) {
	at := time.Date(2023, 5, 2, 9, 0, 0, 0, newYork)
	cs := []market.Candle{
		{Time: at, Open: 100, High: 100.01, Low: 100.01, Close: 100.01, Volume: 50},
		{Time: at.Add(5 * time.Minute), Open: 100.06, High: 100.06, Low: 100.06, Close: 100.06, Volume: 30},
		{Time: at.Add(10 * time.Minute), Open: 99.96, High: 99.96, Low: 99.96, Close: 99.96, Volume: 20},
	}
	p := dayProfiles(cs)["2023-05-02"]
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	if !near(p.poc, 100.025) || !near(p.val, 100) || !near(p.vah, 100.1) {
		t.Fatalf("profil: %+v", p)
	}
}
