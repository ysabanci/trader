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

	"trader/internal/keylevels"
	"trader/internal/market"
)

// The rule book of REFERANS.md, stage 2: each ICT structure event measured
// for itself. An event is known at a bar's close and says a direction; from
// the next bar on, does price go an ATR that way before an ATR the other way
// (48 bars; a bar doing both counts against)? Five random moments — another
// day at the same time, the same direction — are asked the same.
//
//	ICTBOOK=<dir> go test ./internal/ict -run TestBookEvents -v -timeout 60m

const bookEventBars = 48

type event struct {
	kind string
	at   int // the bar whose close makes it known
	dir  int // +1 up, -1 down
}

// measureEvent is +1 when price went an ATR the event's way first, -1 the
// other way, 0 neither within the bars.
func measureEvent(cs []market.Candle, atr []float64, at, dir int) int {
	ref, u := cs[at].Close, bookK*atr[at]
	for k := at + 1; k < len(cs) && k <= at+bookEventBars; k++ {
		up, down := cs[k].High >= ref+u, cs[k].Low <= ref-u
		with, against := (dir > 0 && up) || (dir < 0 && down), (dir > 0 && down) || (dir < 0 && up)
		if against {
			return -1
		}
		if with {
			return +1
		}
	}
	return 0
}

var sweepFamily = map[string]string{
	"PDH": "Süpürme PDH/PDL", "PDL": "Süpürme PDH/PDL",
	"PWH": "Süpürme PWH/PWL", "PWL": "Süpürme PWH/PWL",
	"ASYA H": "Süpürme Asya", "ASYA L": "Süpürme Asya",
	"LONDRA H": "Süpürme Londra", "LONDRA L": "Süpürme Londra",
	"EQH": "Süpürme EQH/EQL", "EQL": "Süpürme EQH/EQL",
	"STH": "Süpürme STH/STL", "STL": "Süpürme STH/STL",
}

// bookEvents reads every stage-2 event off closed bars of length d. other is
// the paired crypto at the same frame for SMT, nil elsewhere.
func bookEvents(cs []market.Candle, d time.Duration, atr []float64, sym string, other []market.Candle) []event {
	var out []event
	n := len(cs)
	b := tape{cs: cs, d: int64(d / time.Second)}

	// Sweeps: the first bar through a level, closing back on its side.
	for _, lv := range bookLevels(cs, d, atr) {
		fam, ok := sweepFamily[lv.kind]
		if !ok {
			continue
		}
		high := strings.HasSuffix(lv.kind, "H")
		for k := lv.born + 1; k < n && k <= lv.born+2000; k++ {
			if high && cs[k].High > lv.lo {
				if cs[k].Close <= lv.lo {
					out = append(out, event{fam, k, -1})
				}
				break
			}
			if !high && cs[k].Low < lv.lo {
				if cs[k].Close >= lv.lo {
					out = append(out, event{fam, k, +1})
				}
				break
			}
		}
	}

	// ICT22: the raid's break, and the formation.
	o := ICT22Defaults
	o.Frame = 4 * d
	o.Sessions = sym == "PAXGUSDT" || sym == "EURUSDT"
	o.OnBreak = func(s Shift) {
		if s.Disp >= 1 {
			out = append(out, event{"Raid + MSS", b.at(s.At), sign(s.Dir)})
		}
	}
	for _, f := range FindICT22(cs, d, o) {
		if f.Disp >= 1 {
			out = append(out, event{"ICT22 formasyonu", b.at(f.Known) - 1, sign(f.Dir)})
		}
	}

	// Plain structure: 3-candle swings, a close through the latest one; with
	// the trend a BOS, against it an MSS.
	var hi, lo float64
	haveHi, haveLo := false, false
	trend := 0
	for k := 0; k < n; k++ {
		c := cs[k]
		if haveHi && c.Close > hi {
			if trend == +1 {
				out = append(out, event{"BOS", k, +1})
			} else if trend == -1 {
				out = append(out, event{"MSS (raid şartsız)", k, +1})
			}
			trend, haveHi = +1, false
		}
		if haveLo && c.Close < lo {
			if trend == -1 {
				out = append(out, event{"BOS", k, -1})
			} else if trend == +1 {
				out = append(out, event{"MSS (raid şartsız)", k, -1})
			}
			trend, haveLo = -1, false
		}
		if k >= 2 {
			j := k - 1
			if cs[j].High > cs[j-1].High && cs[j].High >= c.High {
				hi, haveHi = cs[j].High, true
			}
			if cs[j].Low < cs[j-1].Low && cs[j].Low <= c.Low {
				lo, haveLo = cs[j].Low, true
			}
		}
		body := c.Close - c.Open
		if atr[k] > 0 && math.Abs(body) >= atr[k] {
			dir := +1
			if body < 0 {
				dir = -1
			}
			out = append(out, event{"Displacement ≥1 ATR", k, dir})
			if math.Abs(body) >= 1.5*atr[k] {
				out = append(out, event{"Displacement ≥1,5 ATR", k, dir})
			}
		}
	}

	// CISD.
	for _, c := range FindCISD(cs) {
		if i := b.at(c.At); i < n && cs[i].Time.Unix() == c.At {
			out = append(out, event{"CISD", i, sign(c.Dir)})
		}
	}

	// CRT on the frame four times this one.
	frame := map[time.Duration]string{15 * time.Minute: "1h", time.Hour: "4h"}[d]
	if frame != "" {
		clock := keylevels.ClockFor("binance:" + sym)
		end := cs[n-1].Time.Add(d)
		for _, r := range FindCRT(Resample(cs, frame, clock, end), frame, cs) {
			if i := b.at(r.End) - 1; i >= 0 && i < n {
				out = append(out, event{"CRT", i, sign(r.Dir)})
			}
		}
	}

	// SMT: this market makes a new 24-bar extreme, the other does not.
	if other != nil {
		ob := tape{cs: other, d: b.d}
		for k := 27; k < n; k++ {
			j := ob.at(cs[k].Time.Unix())
			if j >= len(other) || other[j].Time.Unix() != cs[k].Time.Unix() || j < 27 {
				continue
			}
			newHigh, newLow := true, true
			for i := k - 24; i < k; i++ {
				newHigh = newHigh && cs[k].High > cs[i].High
				newLow = newLow && cs[k].Low < cs[i].Low
			}
			oHigh, oLow, before, beforeL := math.Inf(-1), math.Inf(1), math.Inf(-1), math.Inf(1)
			for i := j - 2; i <= j; i++ {
				oHigh, oLow = max(oHigh, other[i].High), min(oLow, other[i].Low)
			}
			for i := j - 26; i < j-2; i++ {
				before, beforeL = max(before, other[i].High), min(beforeL, other[i].Low)
			}
			if newHigh && oHigh <= before {
				out = append(out, event{"SMT", k, -1})
			}
			if newLow && oLow >= beforeL {
				out = append(out, event{"SMT", k, +1})
			}
		}
	}
	return out
}

func sign(d Dir) int {
	if d == Up {
		return +1
	}
	return -1
}

func TestBookEvents(t *testing.T) {
	dir := os.Getenv("ICTBOOK")
	if dir == "" {
		t.Skip("ICTBOOK yok")
	}
	devFrom := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	devTo := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	cut := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
	syms := []string{"BTCUSDT", "ETHUSDT", "PAXGUSDT", "EURUSDT"}
	pair := map[string]string{"BTCUSDT": "ETHUSDT", "ETHUSDT": "BTCUSDT"}
	frames := []struct {
		name string
		d    time.Duration
	}{{"15m", 15 * time.Minute}, {"1h", time.Hour}}
	kinds := []string{"Süpürme PDH/PDL", "Süpürme PWH/PWL", "Süpürme Asya", "Süpürme Londra", "Süpürme EQH/EQL", "Süpürme STH/STL",
		"Raid + MSS", "ICT22 formasyonu", "BOS", "MSS (raid şartsız)", "Displacement ≥1 ATR", "Displacement ≥1,5 ATR", "CISD", "CRT", "SMT"}

	type key struct{ frame, kind, sym string }
	type tally struct{ with, against, none int }
	real, ctl := map[key]*tally{}, map[key]*tally{}
	get := func(m map[key]*tally, k key) *tally {
		if m[k] == nil {
			m[k] = &tally{}
		}
		return m[k]
	}
	count := func(x *tally, r int) {
		switch r {
		case +1:
			x.with++
		case -1:
			x.against++
		default:
			x.none++
		}
	}
	five := map[string][]market.Candle{}
	for _, sym := range syms {
		all, err := loadChunks(filepath.Join(dir, sym+"-5m-*.json"))
		if err != nil {
			t.Fatalf("%s: %v", sym, err)
		}
		five[sym] = all[:sort.Search(len(all), func(i int) bool { return !all[i].Time.Before(cut) })]
	}
	for _, fr := range frames {
		series := map[string][]market.Candle{}
		for _, sym := range syms {
			series[sym] = aggregate(five[sym], fr.d)
		}
		for _, sym := range syms {
			cs := series[sym]
			atr := atrSeries(cs)
			rng := rand.New(rand.NewSource(int64(len(sym))*7349 + int64(fr.d)))
			slots := map[int][]int{}
			for i, c := range cs {
				if u := c.Time.Unix(); u >= devFrom && u < devTo && i > 300 && i+300 < len(cs) {
					m := c.Time.UTC().Hour()*60 + c.Time.UTC().Minute()
					slots[m] = append(slots[m], i)
				}
			}
			var other []market.Candle
			if p, ok := pair[sym]; ok {
				other = series[p]
			}
			for _, ev := range bookEvents(cs, fr.d, atr, sym, other) {
				if u := cs[ev.at].Time.Unix(); u < devFrom || u >= devTo || ev.at+bookEventBars >= len(cs) || !(atr[ev.at] > 0) {
					continue
				}
				k := key{fr.name, ev.kind, sym}
				count(get(real, k), measureEvent(cs, atr, ev.at, ev.dir))
				m := cs[ev.at].Time.UTC().Hour()*60 + cs[ev.at].Time.UTC().Minute()
				pick := slots[m]
				for n := 0; n < 5 && len(pick) > 0; n++ {
					j := pick[rng.Intn(len(pick))]
					if j != ev.at && atr[j] > 0 {
						count(get(ctl, k), measureEvent(cs, atr, j, ev.dir))
					}
				}
			}
		}
	}

	rate := func(x tally) float64 { return ratio(x.with, x.with+x.against) }
	sum := func(m map[key]*tally, frame, kind string, ss []string) tally {
		var s tally
		for _, sym := range ss {
			x := get(m, key{frame, kind, sym})
			s.with, s.against, s.none = s.with+x.with, s.against+x.against, s.none+x.none
		}
		return s
	}
	for _, fr := range frames {
		t.Logf("")
		t.Logf("══ %s — söylenen yöne 1 ATR önce: olay sayısı · gerçek %% (kontrol %%) fark z · varlıklarda aynı yön · hüküm | sınıf dökümü (keşif)", fr.name)
		for _, kind := range kinds {
			ss := syms
			if kind == "SMT" {
				ss = []string{"BTCUSDT", "ETHUSDT"}
			}
			r, c := sum(real, fr.name, kind, ss), sum(ctl, fr.name, kind, ss)
			if r.with+r.against == 0 {
				t.Logf("   %-22s olay yok", kind)
				continue
			}
			z := ztest(r.with, r.with+r.against, c.with, c.with+c.against)
			diff := rate(r) - rate(c)
			agree := 0
			for _, sym := range ss {
				a, b := *get(real, key{fr.name, kind, sym}), *get(ctl, key{fr.name, kind, sym})
				if (rate(a) > rate(b)) == (diff > 0) {
					agree++
				}
			}
			need := 3
			if len(ss) == 2 {
				need = 2
			}
			verdict := "önemsiz"
			switch {
			case diff >= 0.03 && z >= 3 && agree >= need:
				verdict = "ÖNEMLİ"
			case diff <= -0.03 && z <= -3 && agree >= need:
				verdict = "TERS"
			case math.Abs(z) >= 2:
				verdict = "olası"
			}
			var parts []string
			for _, g := range [][]string{{"BTCUSDT", "ETHUSDT"}, {"PAXGUSDT", "EURUSDT"}} {
				if kind == "SMT" && g[0] == "PAXGUSDT" {
					continue
				}
				gr, gc := sum(real, fr.name, kind, g), sum(ctl, fr.name, kind, g)
				gz := ztest(gr.with, gr.with+gr.against, gc.with, gc.with+gc.against)
				parts = append(parts, fmt.Sprintf("%s %4.1f/%4.1f z%+5.1f", map[string]string{"BTCUSDT": "kripto", "PAXGUSDT": "PAXG+EUR"}[g[0]], 100*rate(gr), 100*rate(gc), gz))
			}
			t.Logf("   %-22s %6d · %4.1f%% (%4.1f%%) %+5.1f z %+5.1f · %d/%d · %-7s | %s",
				kind, r.with+r.against, 100*rate(r), 100*rate(c), 100*diff, z, agree, len(ss), verdict, strings.Join(parts, " · "))
		}
	}
}
