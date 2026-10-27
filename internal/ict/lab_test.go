package ict

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"trader/internal/keylevels"
	"trader/internal/market"
)

// TestLab measures the formation models over long history: the same code the
// chart reads formations with, on months of bars saved as /api/candles JSON
// (<SYMBOL>-<interval>.json, with <SYMBOL>-1h.json for the higher frames).
// It is skipped unless ICTLAB names that directory:
//
//	ICTLAB=/path/to/lab go test ./internal/ict -run TestLab -v
//
// The first two thirds of each series are where rules may be tuned; the last
// third is the check that they were not tuned to noise.
func TestLab(t *testing.T) {
	dir := os.Getenv("ICTLAB")
	if dir == "" {
		t.Skip("ICTLAB yok")
	}
	syms := strings.Fields(envOr("ICTLAB_SYMBOLS", "BTCUSDT ETHUSDT NEARUSDT SOLUSDT PAXGUSDT"))
	ivs := strings.Fields(envOr("ICTLAB_INTERVALS", "5m 15m"))

	type row struct {
		key       string
		all, a, b Record
	}
	pooled := map[string][3][]Setup{}
	var order []string
	for _, iv := range ivs {
		for _, sym := range syms {
			cs, err := loadLab(filepath.Join(dir, sym+"-"+iv+".json"))
			if err != nil || len(cs) == 0 {
				t.Logf("%s %s: %v", sym, iv, err)
				continue
			}
			h1, err := loadLab(filepath.Join(dir, sym+"-1h.json"))
			if err != nil {
				t.Logf("%s 1h: %v", sym, err)
				continue
			}
			m := market.Interval(iv)
			d := m.Duration()
			lad := LadderFor(m)
			clock := keylevels.ClockFor("binance:" + sym)
			at := cs[len(cs)-1].Time.Add(d)
			res := Find(cs, d, Defaults)
			cisd := FindCISD(cs)
			setupHTF := Resample(h1, lad.Setup, clock, at)
			crt := FindCRT(setupHTF, lad.Setup, cs)
			setupRes := FindHTF(setupHTF, lad.Setup, Defaults)
			biasHTF := Resample(h1, lad.Bias, clock, at)
			trend := TrendAt(biasHTF, FindHTF(biasHTF, lad.Bias, Defaults))
			zones := Zones(setupRes, lad.Setup, crt)
			Classify(&res, cisd, nil, cs, d, zones, 0.25*setupRes.ATR, "", true)
			split := cs[len(cs)*2/3].Time.Unix()
			zoneOf := map[int64]string{}
			for _, br := range res.Breaks {
				if br.Tag != nil {
					zoneOf[br.At] = br.Tag.Zone
				}
			}
			days := Resample(h1, "1d", clock, at)
			ctx := labCtx{
				zone: func(s Setup) bool { return zoneOf[s.Shift] != "" },
				// The right half of yesterday's range: longs below its middle,
				// shorts above.
				pd: func(s Setup) bool { return RightHalf(days, s) },
				// The right side of New York's midnight open.
				mo: func(s Setup) bool {
					o := MidnightOpen(cs, time.Unix(s.Known, 0), clock)
					return o != nil && (s.Dir == Up) == (s.Entry < o.Price)
				},
				// Silver Bullet hours, New York: 03, 10 and 14.
				sb: func(s Setup) bool {
					h := time.Unix(s.Shift, 0).In(newYork).Hour()
					return h == 3 || h == 10 || h == 14
				},
			}

			for _, v := range labVariants() {
				var ss []Setup
				if v.model == "A" {
					ss = FindSetupsA(cs, d, res, v.o)
				} else {
					ss = FindSetupsB(cs, d, crt, cisd, v.o)
				}
				if v.mirror {
					for i := range ss {
						s := &ss[i]
						s.Dir = opposite(s.Dir)
						s.Stop, s.Target = 2*s.Entry-s.Stop, 2*s.Entry-s.Target
					}
				}
				Follow(ss, cs, d, v.o)
				Place(ss, trend)
				ss = v.keep(ss, ctx)
				key := fmt.Sprintf("%-3s %-1s %-22s", iv, v.model, v.name)
				var is, oos []Setup
				for _, s := range ss {
					if s.Known < split {
						is = append(is, s)
					} else {
						oos = append(oos, s)
					}
				}
				p, seen := pooled[key]
				if !seen {
					order = append(order, key)
				}
				p[0], p[1], p[2] = append(p[0], ss...), append(p[1], is...), append(p[2], oos...)
				pooled[key] = p
				if os.Getenv("ICTLAB_EACH") != "" {
					all := Tally(ss)
					t.Logf("%-9s %s %s", sym, key, fmtRec(all))
				}
			}
		}
	}
	_ = row{}
	sort.SliceStable(order, func(i, j int) bool { return order[i] < order[j] })
	t.Logf("%-28s | %-48s | %-22s | %-22s", "TÜM SEMBOLLER", "hepsi", "ilk 2/3 (ayar)", "son 1/3 (sınama)")
	for _, k := range order {
		p := pooled[k]
		all, is, oos := Tally(p[0]), Tally(p[1]), Tally(p[2])
		t.Logf("%s | %s | n%4d ort %+.2fR | n%4d ort %+.2fR", k, fmtRec(all), is.Filled, is.AvgR, oos.Filled, oos.AvgR)
	}
}

// TestNow lists the recent model A formations on fresh bars, qualified or
// not, and what came of them: ICTNOW=<dir> ICTNOW_SYMBOLS="NEARUSDT".
func TestNow(t *testing.T) {
	dir := os.Getenv("ICTNOW")
	if dir == "" {
		t.Skip("ICTNOW yok")
	}
	tr := time.FixedZone("TR", 3*3600)
	for _, sym := range strings.Fields(envOr("ICTNOW_SYMBOLS", "NEARUSDT BTCUSDT")) {
		cs, err1 := loadLab(filepath.Join(dir, sym+"-5m.json"))
		h1, err2 := loadLab(filepath.Join(dir, sym+"-1h.json"))
		if err1 != nil || err2 != nil || len(cs) == 0 {
			t.Logf("%s: %v %v", sym, err1, err2)
			continue
		}
		d := 5 * time.Minute
		clock := keylevels.ClockFor("binance:" + sym)
		// Bars still forming would be read as closed: drop the last one.
		cs = cs[:len(cs)-1]
		at := cs[len(cs)-1].Time.Add(d)
		res := Find(cs, d, Defaults)
		days := Resample(h1, "1d", clock, at)
		trend := TrendAt(days, FindHTF(days, "1d", Defaults))
		ss := FindSetupsA(cs, d, res, SetupDefaults)
		Follow(ss, cs, d, SetupDefaults)
		Place(ss, trend)
		since := at.Add(-72 * time.Hour).Unix()
		t.Logf("== %s 5m · son bar %s · günlük yön şimdi %s", sym, cs[len(cs)-1].Time.In(tr).Format("02.01 15:04"), trend(at.Unix()))
		for _, s := range ss {
			if s.Known < since {
				continue
			}
			q := s.KZ != "" && s.Align == "with" && RightHalf(days, s)
			t.Logf("  %s %-4s kz=%-6s yön=%-7s PD=%-5v KALİFİYE=%-5v giriş %.4g stop %.4g hedef %.4g (%s, %.1fR) → %s %+.2fR",
				time.Unix(s.Known, 0).In(tr).Format("02.01 15:04"), s.Dir, s.KZ, s.Align, RightHalf(days, s), q,
				s.Entry, s.Stop, s.Target, s.Aim, s.R, s.State, s.Result)
		}
	}
}

type labVariant struct {
	model, name string
	o           SetupOptions
	keep        func([]Setup, labCtx) []Setup
	mirror      bool // the same trade the other way: is the read anti-predictive?
}

// labCtx answers the theory's questions about a setup, causally: what the
// HTF zone, yesterday's range, the midnight open and the hour said then.
type labCtx struct {
	zone, pd, mo, sb func(Setup) bool
}

func labVariants() []labVariant {
	type filt struct {
		n  string
		ok func(Setup, labCtx) bool
	}
	with := func(s Setup) bool { return s.Align == "with" }
	filters := []filt{
		{"hepsi", func(Setup, labCtx) bool { return true }},
		{"kz+yön", func(s Setup, _ labCtx) bool { return s.KZ != "" && with(s) }},
		{"kz+yön+PD", func(s Setup, c labCtx) bool { return s.KZ != "" && with(s) && c.pd(s) }},
		{"kz+yön+PD+00", func(s Setup, c labCtx) bool { return s.KZ != "" && with(s) && c.pd(s) && c.mo(s) }},
		{"kz+yön+PD+bölge", func(s Setup, c labCtx) bool { return s.KZ != "" && with(s) && c.pd(s) && c.zone(s) }},
		{"SB+yön", func(s Setup, c labCtx) bool { return c.sb(s) && with(s) }},
		{"SB+yön+PD", func(s Setup, c labCtx) bool { return c.sb(s) && with(s) && c.pd(s) }},
		{"PD+00", func(s Setup, c labCtx) bool { return c.pd(s) && c.mo(s) }},
	}
	var out []labVariant
	if os.Getenv("ICTLAB_SWEEP") != "" {
		// The candidate, with each rule nudged one way and the other: an edge
		// that is real survives its neighbours; one tuned to noise does not.
		pick := filters[2] // kz+yön+PD
		keep := func(ss []Setup, c labCtx) []Setup {
			return filterSetups(ss, func(s Setup) bool { return pick.ok(s, c) })
		}
		base := SetupDefaults
		add := func(name string, o SetupOptions) {
			out = append(out, labVariant{model: "A", name: name, o: o, keep: keep})
		}
		add("taban", base)
		for _, v := range []int{6, 9, 16, 24} {
			o := base
			o.Turn = v
			add(fmt.Sprintf("Turn=%d", v), o)
		}
		for _, v := range []int{4, 8, 24, 48} {
			o := base
			o.Fill = v
			add(fmt.Sprintf("Fill=%d", v), o)
		}
		for _, v := range []float64{0.01, 0.05, 0.25, 0.5} {
			o := base
			o.Buffer = v
			add(fmt.Sprintf("Buffer=%.2f", v), o)
		}
		for _, v := range []float64{1.5, 2.5, 3} {
			o := base
			o.MinR = v
			add(fmt.Sprintf("MinR=%.1f", v), o)
		}
		for _, v := range []int{48, 192, 288} {
			o := base
			o.Hold = v
			add(fmt.Sprintf("Hold=%d", v), o)
		}
		o := base
		o.Entry = "edge"
		add("Entry=edge", o)
		o = base
		o.Entry = "close"
		add("Entry=close", o)
		return out
	}
	for _, a := range []string{"2r", "liq"} {
		o := SetupDefaults
		o.Aim = a
		if a != "liq" {
			o.MinR = 1
		}
		for _, f := range filters {
			f := f
			keep := func(ss []Setup, c labCtx) []Setup { return filterSetups(ss, func(s Setup) bool { return f.ok(s, c) }) }
			out = append(out,
				labVariant{model: "A", name: "limit " + a + " " + f.n, o: o, keep: keep},
				labVariant{model: "B", name: "limit " + a + " " + f.n, o: o, keep: keep})
		}
	}
	return out
}

func filterSetups(ss []Setup, ok func(Setup) bool) []Setup {
	var out []Setup
	for _, s := range ss {
		if ok(s) {
			out = append(out, s)
		}
	}
	return out
}

func fmtRec(r Record) string {
	return fmt.Sprintf("kur%4d dol%4d isb %3.0f%% ort %+.2fR top %+6.1fR dd %5.1fR", r.Setups, r.Filled, 100*r.WinRate, r.AvgR, r.SumR, r.MaxDD)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func loadLab(path string) ([]market.Candle, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Candles []struct {
			Time                           time.Time
			Open, High, Low, Close, Volume float64
		}
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	out := make([]market.Candle, len(doc.Candles))
	for i, c := range doc.Candles {
		out[i] = market.Candle{Time: c.Time, Open: c.Open, High: c.High, Low: c.Low, Close: c.Close, Volume: c.Volume}
	}
	return out, nil
}
