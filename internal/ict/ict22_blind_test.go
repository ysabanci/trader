package ict

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"trader/internal/market"
)

// TestICT22Blind is the pre-registered blind test of REFERANS.md: every ICT22
// formation known in the development years, each read blind (FindICT22 sees
// only the bars closed by then), traded by model A's rules, net of cost, set
// against a control group, and the questions S1–S5 decided by K1 and K2.
//
//	ICT22BLIND=<dir> go test ./internal/ict -run TestICT22Blind -v -timeout 120m
//
// <dir> holds <SYM>-5m-*.json chunks (and <SYM>-1h.json for the old model A
// baseline, read when ICT22BLIND_OLD=1). ICT22BLIND_SYMBOLS picks symbols,
// ICT22BLIND_CSV appends every trade to a file. The series is cut on
// 2024-01-03: the years after are locked.
func TestICT22Blind(t *testing.T) {
	dir := os.Getenv("ICT22BLIND")
	if dir == "" {
		t.Skip("ICT22BLIND yok")
	}
	devFrom := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	devTo := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	cut := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
	d := 5 * time.Minute

	variants := []variant22{
		{"çekirdek", "edge", func(f Found22) bool { return f.Disp >= 1 }},
		{"S1 CE", "ce", func(f Found22) bool { return f.Disp >= 1 }},
		{"S2 disp1.5", "edge", func(f Found22) bool { return f.Disp >= 1.5 }},
		{"S3 KZ forex", "edge", func(f Found22) bool { return f.Disp >= 1 && f.FxKZ != "" }},
		{"S3 KZ eski", "edge", func(f Found22) bool { return f.Disp >= 1 && f.KZ != "" }},
		{"S4 PD", "edge", func(f Found22) bool { return f.Disp >= 1 && f.PD }},
		{"S5 tam", "edge", func(f Found22) bool { return f.Disp >= 1 && f.FxKZ != "" && f.PD }},
	}
	syms := strings.Fields(envOr("ICT22BLIND_SYMBOLS", "BTCUSDT ETHUSDT PAXGUSDT EURUSDT"))
	byVariant := map[string]map[string][]trade22{} // variant -> symbol -> trades
	controls := map[string]map[string][]trade22{}
	for _, v := range variants {
		byVariant[v.name], controls[v.name] = map[string][]trade22{}, map[string][]trade22{}
	}
	var old map[string][]trade22
	if os.Getenv("ICT22BLIND_OLD") == "1" {
		old = map[string][]trade22{}
		byVariant["taban eski A"], controls["taban eski A"] = old, map[string][]trade22{}
	}

	for _, sym := range syms {
		all, err := loadChunks(filepath.Join(dir, sym+"-5m-*.json"))
		if err != nil {
			t.Logf("%s: %v", sym, err)
			continue
		}
		end := sort.Search(len(all), func(i int) bool { return !all[i].Time.Before(cut) })
		cs := all[:end]
		if len(cs) < 10000 {
			t.Logf("%s: %d bar, atlandı", sym, len(cs))
			continue
		}
		cost := 0.0007
		if sym == "PAXGUSDT" || sym == "EURUSDT" {
			cost = 0.0002
		}
		forex := sym == "PAXGUSDT" || sym == "EURUSDT"
		start := time.Now()
		ctl := newControl22(cs, d, devFrom, devTo, int64(len(sym))*7919)
		for _, entry := range []string{"edge", "ce"} {
			o := ICT22Defaults
			o.Entry, o.Sessions = entry, forex
			found := FindICT22(cs, d, o)
			for _, v := range variants {
				if v.entry != entry {
					continue
				}
				var ss []Setup
				for _, f := range found {
					if f.Known >= devFrom && f.Known < devTo && v.keep(f) {
						ss = append(ss, f.Setup)
					}
				}
				so := SetupDefaults
				so.Entry = entry
				Follow(ss, cs, d, so)
				byVariant[v.name][sym] = trades22(ss, cost)
				cs2 := ctl.make(ss, 5)
				Follow(cs2, cs, d, so)
				controls[v.name][sym] = trades22(cs2, cost)
				writeCSV22(sym, v.name, ss, cost)
			}
		}
		if old != nil {
			from := sort.Search(len(cs), func(i int) bool { return cs[i].Time.Unix() >= devFrom })
			var ss []Setup
			for _, s := range oldA(cs, from) {
				if s.Known >= devFrom && s.Known < devTo {
					ss = append(ss, s)
				}
			}
			Follow(ss, cs, d, SetupDefaults)
			old[sym] = trades22(ss, cost)
			cs2 := ctl.make(ss, 5)
			Follow(cs2, cs, d, SetupDefaults)
			controls["taban eski A"][sym] = trades22(cs2, cost)
		}
		t.Logf("%s: %d bar (%s → %s) okundu, %s", sym, len(cs), cs[0].Time.Format("2006-01-02"), cs[len(cs)-1].Time.Format("2006-01-02"), time.Since(start).Round(time.Second))
	}

	names := make([]string, 0, len(byVariant))
	for _, v := range variants {
		names = append(names, v.name)
	}
	if old != nil {
		names = append(names, "taban eski A")
	}
	t.Logf("")
	t.Logf("Her satır: işlem sayısı · isabet · ortalama R brüt / maliyetli · t · kontrol (maliyetli) · kontrol farkı t · toplam R")
	for _, name := range names {
		t.Logf("══ %s", name)
		var pool, cpool []trade22
		for _, sym := range syms {
			tr, ct := byVariant[name][sym], controls[name][sym]
			pool, cpool = append(pool, tr...), append(cpool, ct...)
			t.Logf("   %-9s %s", sym, line22(tr, ct))
		}
		t.Logf("   %-9s %s", "HEPSİ", line22(pool, cpool))
		t.Logf("   %-9s %s", "", checks22(byVariant[name], syms, pool, cpool, 3))
	}

	// K1: each question against the core, on the four symbols together.
	t.Logf("")
	t.Logf("K1 — çekirdeğe karşı (fark = varyant − çekirdek, maliyetli ort R)")
	for _, name := range names[1:] {
		a, b := byVariant["çekirdek"], byVariant[name]
		var pa, pb []trade22
		same, pos := 0, 0
		for _, sym := range syms {
			pa, pb = append(pa, a[sym]...), append(pb, b[sym]...)
			if len(a[sym]) > 0 && len(b[sym]) > 0 {
				diff := mean22(b[sym]) - mean22(a[sym])
				same++
				if diff > 0 {
					pos++
				}
			}
		}
		diff := mean22(pb) - mean22(pa)
		se := math.Sqrt(var22(pa)/float64(max(len(pa), 1)) + var22(pb)/float64(max(len(pb), 1)))
		verdict := "fark yok → ICT referansı kalır"
		if math.Abs(diff) >= se && ((diff > 0 && pos >= 3) || (diff < 0 && same-pos >= 3)) {
			if diff > 0 {
				verdict = "VARYANT daha iyi"
			} else {
				verdict = "çekirdek daha iyi"
			}
		}
		t.Logf("   %-14s fark %+.3fR · 1 SH %.3f · varlıklarda artı %d/%d · %s", name, diff, se, pos, same, verdict)
	}
}

type variant22 struct {
	name  string
	entry string
	keep  func(Found22) bool
}

// trade22 is a filled trade's result net of cost, with its year.
type trade22 struct {
	gross, net float64
	year       int
}

func trades22(ss []Setup, cost float64) []trade22 {
	var out []trade22
	for _, s := range ss {
		switch s.State {
		case "won", "lost", "closed":
		default:
			continue
		}
		c := cost * s.Entry / math.Abs(s.Entry-s.Stop)
		out = append(out, trade22{s.Result, s.Result - c, time.Unix(s.Known, 0).UTC().Year()})
	}
	return out
}

func mean22(ts []trade22) float64 {
	if len(ts) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range ts {
		s += x.net
	}
	return s / float64(len(ts))
}

func var22(ts []trade22) float64 {
	if len(ts) < 2 {
		return 0
	}
	m, s := mean22(ts), 0.0
	for _, x := range ts {
		s += (x.net - m) * (x.net - m)
	}
	return s / float64(len(ts)-1)
}

func tstat22(ts []trade22) float64 {
	if len(ts) < 2 || var22(ts) == 0 {
		return 0
	}
	return mean22(ts) / math.Sqrt(var22(ts)/float64(len(ts)))
}

func line22(tr, ct []trade22) string {
	if len(tr) == 0 {
		return "işlem yok"
	}
	won, gross, sum := 0, 0.0, 0.0
	for _, x := range tr {
		if x.gross > 0 {
			won++
		}
		gross += x.gross
		sum += x.net
	}
	dt := 0.0
	if len(ct) > 1 {
		dt = (mean22(tr) - mean22(ct)) / math.Sqrt(var22(tr)/float64(len(tr))+var22(ct)/float64(len(ct)))
	}
	low := ""
	if len(tr) < 100 {
		low = " (düşük güç)"
	}
	return fmt.Sprintf("%4d işlem · %%%4.1f · %+.3f / %+.3fR · t %+.2f · kontrol %+.3fR · fark t %+.2f · toplam %+7.1fR%s",
		len(tr), 100*float64(won)/float64(len(tr)), gross/float64(len(tr)), mean22(tr), tstat22(tr), mean22(ct), dt, sum, low)
}

// checks22 is K2: positive and t ≥ 2, beating the control by t ≥ 2,
// positive on at least need of the symbols, no year above half the profit,
// still positive without the five biggest wins.
func checks22(bySym map[string][]trade22, syms []string, pool, cpool []trade22, need int) string {
	if len(pool) < 2 {
		return "K2: veri yok"
	}
	plus := 0
	for _, s := range syms {
		if len(bySym[s]) > 0 && mean22(bySym[s]) > 0 {
			plus++
		}
	}
	years := map[int]float64{}
	total := 0.0
	for _, x := range pool {
		years[x.year] += x.net
		total += x.net
	}
	topYear := 0.0
	var ys []string
	var keys []int
	for y := range years {
		keys = append(keys, y)
	}
	sort.Ints(keys)
	for _, y := range keys {
		topYear = max(topYear, years[y])
		ys = append(ys, fmt.Sprintf("%d %+.1f", y, years[y]))
	}
	nets := make([]float64, len(pool))
	for i, x := range pool {
		nets[i] = x.net
	}
	sort.Float64s(nets)
	rest := nets[:max(0, len(nets)-5)]
	restMean := 0.0
	for _, v := range rest {
		restMean += v
	}
	if len(rest) > 0 {
		restMean /= float64(len(rest))
	}
	dt := (mean22(pool) - mean22(cpool)) / math.Sqrt(var22(pool)/float64(len(pool))+var22(cpool)/float64(max(len(cpool), 1)))
	ok := func(b bool) string {
		if b {
			return "✓"
		}
		return "✗"
	}
	k := []bool{mean22(pool) > 0 && tstat22(pool) >= 2, dt >= 2, plus >= need, total > 0 && topYear <= total/2, restMean > 0}
	pass := k[0] && k[1] && k[2] && k[3] && k[4]
	return fmt.Sprintf("K2 %s: artı&t≥2 %s · kontrolü yener %s · ≥%d/%d varlık artı (%d) %s · tek yıl ≤ yarı %s · ilk 5 kazanç çıkınca artı (%+.3f) %s · yıllar: %s",
		map[bool]string{true: "GEÇTİ", false: "geçmedi"}[pass], ok(k[0]), ok(k[1]), need, len(syms), plus, ok(k[2]), ok(k[3]), restMean, ok(k[4]), strings.Join(ys, ", "))
}

// control22 makes the control trades: for each formation, trades on random
// other days of the development years at the same time of day, the same
// direction, with entry, stop and target at the same distances from the
// close in ATR.
type control22 struct {
	cs    []market.Candle
	d     int64
	atr   []float64
	slots map[int][]int // minute of the UTC day -> development bars at it
	rng   *rand.Rand
}

func newControl22(cs []market.Candle, d time.Duration, from, to, seed int64) *control22 {
	c := &control22{cs: cs, d: int64(d / time.Second), atr: atrSeries(cs), slots: map[int][]int{}, rng: rand.New(rand.NewSource(seed))}
	for i, x := range cs {
		u := x.Time.Unix()
		if u < from || u >= to || i < 300 || i+300 >= len(cs) {
			continue
		}
		m := x.Time.UTC().Hour()*60 + x.Time.UTC().Minute()
		c.slots[m] = append(c.slots[m], i)
	}
	return c
}

func (c *control22) make(ss []Setup, per int) []Setup {
	b := tape{cs: c.cs, d: c.d}
	var out []Setup
	for _, s := range ss {
		m := b.at(s.Known) - 1
		if m < 0 || m >= len(c.cs) || !(c.atr[m] > 0) {
			continue
		}
		ref, unit := c.cs[m].Close, c.atr[m]
		slot := c.cs[m].Time.UTC().Hour()*60 + c.cs[m].Time.UTC().Minute()
		pick := c.slots[slot]
		if len(pick) == 0 {
			continue
		}
		for range per {
			r := pick[c.rng.Intn(len(pick))]
			if r == m || !(c.atr[r] > 0) {
				continue
			}
			at, u := c.cs[r].Close, c.atr[r]
			x := Setup{Model: "kontrol", Dir: s.Dir, Known: c.cs[r].Time.Unix() + c.d, R: s.R,
				Entry:  at + (s.Entry-ref)/unit*u,
				Stop:   at + (s.Stop-ref)/unit*u,
				Target: at + (s.Target-ref)/unit*u}
			out = append(out, x)
		}
	}
	return out
}

// oldA is model A as the chart found it before ICT22, unfiltered, read live
// (LiveSetups) from bar from on.
func oldA(cs []market.Candle, from int) []Setup {
	return LiveSetups(cs, 5*time.Minute, max(from, LiveWindow), LiveContext{}, false, false)
}

func writeCSV22(sym, variant string, ss []Setup, cost float64) {
	path := os.Getenv("ICT22BLIND_CSV")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	for _, s := range ss {
		net := s.Result - cost*s.Entry/math.Abs(s.Entry-s.Stop)
		fmt.Fprintf(f, "%s,%s,%s,%s,%.6g,%.6g,%.6g,%.2f,%s,%.3f,%.3f\n", sym, variant, time.Unix(s.Known, 0).UTC().Format("2006-01-02 15:04"),
			s.Dir, s.Entry, s.Stop, s.Target, s.R, s.State, s.Result, net)
	}
}
