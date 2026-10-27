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

// The rule book of REFERANS.md, stage 1: each ICT level measured for itself.
// A level is born at the close that makes it known, set once price has closed
// half an ATR away (the side it closed on gives its role: resistance from
// below, support from above), and then asked two things: does price come
// back to it within 96 bars (draw), and when it does, does price turn an ATR
// away before going an ATR through (reaction)? Five random levels per level —
// another day at the same time, the same distance from the close it was born
// at — are asked the same.
//
//	ICTBOOK=<dir> go test ./internal/ict -run TestBookLevels -v -timeout 60m

const (
	bookArm   = 0.5 // ATR away before a level is set
	bookDraw  = 96  // bars a set level has to be reached
	bookReact = 48  // bars a reached level has to decide
	bookK     = 1.0 // ATR of turn or of break that decides
)

// level is one level as born: a line (lo == hi) or a zone. role is +1 for a
// zone that is support, -1 resistance, 0 for a line (set by the arming side).
type level struct {
	kind   string
	born   int
	lo, hi float64
	role   int
}

// outcome of one level: armed, reached, and what came of it (+1 turned, -1
// broke, 0 undecided).
type outcome struct {
	armed, reached bool
	out            int
}

func measureLevel(cs []market.Candle, atr []float64, lv level) outcome {
	var o outcome
	n := len(cs)
	role, a := lv.role, -1
	if role == 0 { // a line, or a zone whose role is the side it is set from
		for k := lv.born + 1; k < n && k <= lv.born+bookDraw; k++ {
			u := bookArm * atr[k]
			if cs[k].Close < lv.lo-u {
				role, a = -1, k
				break
			}
			if cs[k].Close > lv.hi+u {
				role, a = +1, k
				break
			}
		}
	} else {
		a = lv.born
	}
	if a < 0 || role == 0 {
		return o
	}
	o.armed = true
	t := -1
	for k := a + 1; k < n && k <= a+bookDraw; k++ {
		if (role < 0 && cs[k].High >= lv.lo) || (role > 0 && cs[k].Low <= lv.hi) {
			t = k
			break
		}
	}
	if t < 0 {
		return o
	}
	o.reached = true
	unit := bookK * atr[t-1]
	for k := t; k < n && k <= t+bookReact; k++ {
		c := cs[k]
		var broke, turned bool
		if role < 0 { // resistance: turn below its near side, break above its far side
			broke, turned = c.High >= lv.hi+unit, c.Low <= lv.lo-unit
		} else {
			broke, turned = c.Low <= lv.lo-unit, c.High >= lv.hi+unit
		}
		if broke {
			o.out = -1
			return o
		}
		if turned && k > t {
			o.out = +1
			return o
		}
	}
	return o
}

// bookLevels reads every level of the rule book off closed bars of length d,
// each born at the bar whose close made it known.
func bookLevels(cs []market.Candle, d time.Duration, atr []float64) []level {
	var out []level
	add := func(kind string, born int, lo, hi float64, role int) {
		out = append(out, level{kind, born, lo, hi, role})
	}
	contiguous := func(i int) bool { return cs[i].Time.Sub(cs[i-1].Time) <= d+d/2 }
	var day, week, asia, london range22
	dayKey, weekKey := "", 0
	inAsia, inLondon := false, false
	type sw struct {
		i     int
		price float64
	}
	var sths, stls []sw   // confirmed swings, in order
	var openH, openL []sw // swings not yet traded through
	type gap struct {
		lo, hi float64
		bull   bool
		born   int
	}
	var gaps []gap
	for k := 0; k < len(cs); k++ {
		c := cs[k]
		ny := c.Time.In(newYork)
		tod := ny.Hour()*60 + ny.Minute()
		// Boundaries: what closed before this bar opened is known at the
		// previous close.
		if key := ny.Format("2006-01-02"); key != dayKey {
			if day.ok && k > 0 {
				add("PDH", k-1, day.high, day.high, 0)
				add("PDL", k-1, day.low, day.low, 0)
			}
			if k > 0 {
				add("MOPEN", k, c.Open, c.Open, 0)
			}
			dayKey, day = key, range22{}
		}
		if y, w := ny.ISOWeek(); weekKey != y*100+w {
			if week.ok && k > 0 {
				add("PWH", k-1, week.high, week.high, 0)
				add("PWL", k-1, week.low, week.low, 0)
			}
			weekKey, week = y*100+w, range22{}
		}
		nowAsia, nowLondon := tod >= 20*60, tod >= 2*60 && tod < 5*60
		if inAsia && !nowAsia && asia.ok {
			add("ASYA H", k-1, asia.high, asia.high, 0)
			add("ASYA L", k-1, asia.low, asia.low, 0)
		}
		if inLondon && !nowLondon && london.ok {
			add("LONDRA H", k-1, london.high, london.high, 0)
			add("LONDRA L", k-1, london.low, london.low, 0)
		}
		if nowAsia && !inAsia {
			asia = range22{}
		}
		if nowLondon && !inLondon {
			london = range22{}
		}
		inAsia, inLondon = nowAsia, nowLondon
		day.add(c)
		week.add(c)
		if inAsia {
			asia.add(c)
		}
		if inLondon {
			london.add(c)
		}

		// Swings traded through by this bar are no longer untaken.
		keepH := openH[:0]
		for _, s := range openH {
			if c.High <= s.price {
				keepH = append(keepH, s)
			}
		}
		openH = keepH
		keepL := openL[:0]
		for _, s := range openL {
			if c.Low >= s.price {
				keepL = append(keepL, s)
			}
		}
		openL = keepL

		// Gaps: inverted when a close goes through the far side, dead when a
		// bar trades through without closing beyond.
		keepG := gaps[:0]
		for _, g := range gaps {
			if g.bull && c.Low <= g.lo {
				if c.Close < g.lo {
					add("IFVG", k, g.lo, g.hi, -1)
				}
				continue
			}
			if !g.bull && c.High >= g.hi {
				if c.Close > g.hi {
					add("IFVG", k, g.lo, g.hi, +1)
				}
				continue
			}
			if k-g.born < 500 {
				keepG = append(keepG, g)
			}
		}
		gaps = keepG

		// A gap whose third candle is this one.
		if k >= 2 && contiguous(k-1) && contiguous(k) {
			a := cs[k-2]
			least := 0.1 * atr[k]
			strong := math.Abs(cs[k-1].Close-cs[k-1].Open) >= atr[k-1]
			if c.Low > a.High && c.Low-a.High >= least {
				add("FVG", k, a.High, c.Low, +1)
				if strong {
					add("FVG-D", k, a.High, c.Low, +1)
				}
				mid := (a.High + c.Low) / 2
				add("CE", k, mid, mid, 0)
				gaps = append(gaps, gap{a.High, c.Low, true, k})
			} else if c.High < a.Low && a.Low-c.High >= least {
				add("FVG", k, c.High, a.Low, -1)
				if strong {
					add("FVG-D", k, c.High, a.Low, -1)
				}
				mid := (c.High + a.Low) / 2
				add("CE", k, mid, mid, 0)
				gaps = append(gaps, gap{c.High, a.Low, false, k})
			}
		}

		// A swing whose confirming bar is this one.
		if k >= 2 {
			j := k - 1
			if cs[j].High > cs[j-1].High && cs[j].High >= c.High {
				p := cs[j].High
				add("STH", k, p, p, 0)
				for i := len(openH) - 1; i >= 0; i-- {
					if math.Abs(openH[i].price-p) <= 0.1*atr[k] {
						q := max(p, openH[i].price)
						add("EQH", k, q, q, 0)
						break
					}
				}
				sths = append(sths, sw{j, p})
				openH = append(openH, sw{j, p})
				if n := len(sths); n >= 3 && sths[n-2].price > sths[n-3].price && sths[n-2].price > sths[n-1].price {
					add("ITH", k, sths[n-2].price, sths[n-2].price, 0)
				}
			}
			if cs[j].Low < cs[j-1].Low && cs[j].Low <= c.Low {
				p := cs[j].Low
				add("STL", k, p, p, 0)
				for i := len(openL) - 1; i >= 0; i-- {
					if math.Abs(openL[i].price-p) <= 0.1*atr[k] {
						q := min(p, openL[i].price)
						add("EQL", k, q, q, 0)
						break
					}
				}
				stls = append(stls, sw{j, p})
				openL = append(openL, sw{j, p})
				if n := len(stls); n >= 3 && stls[n-2].price < stls[n-3].price && stls[n-2].price < stls[n-1].price {
					add("ITL", k, stls[n-2].price, stls[n-2].price, 0)
				}
			}
		}
	}
	return out
}

// tally of one kind on one series: armed, reached, turned, broke — for the
// levels and for their controls.
type bookTally struct{ armed, reached, turned, broke int }

func (b *bookTally) add(o outcome) {
	if !o.armed {
		return
	}
	b.armed++
	if !o.reached {
		return
	}
	b.reached++
	switch o.out {
	case +1:
		b.turned++
	case -1:
		b.broke++
	}
}

func (b bookTally) draw() float64  { return ratio(b.reached, b.armed) }
func (b bookTally) react() float64 { return ratio(b.turned, b.turned+b.broke) }
func ratio(a, b int) float64 {
	if b == 0 {
		return math.NaN()
	}
	return float64(a) / float64(b)
}

// ztest is the two-proportion z of x1/n1 against x2/n2.
func ztest(x1, n1, x2, n2 int) float64 {
	if n1 == 0 || n2 == 0 {
		return 0
	}
	p1, p2 := float64(x1)/float64(n1), float64(x2)/float64(n2)
	p := float64(x1+x2) / float64(n1+n2)
	se := math.Sqrt(p * (1 - p) * (1/float64(n1) + 1/float64(n2)))
	if se == 0 {
		return 0
	}
	return (p1 - p2) / se
}

func TestBookLevels(t *testing.T) {
	dir := os.Getenv("ICTBOOK")
	if dir == "" {
		t.Skip("ICTBOOK yok")
	}
	devFrom := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	devTo := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	cut := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
	syms := []string{"BTCUSDT", "ETHUSDT", "PAXGUSDT", "EURUSDT"}
	frames := []struct {
		name string
		d    time.Duration
	}{{"15m", 15 * time.Minute}, {"1h", time.Hour}}
	kinds := []string{"PDH", "PDL", "PWH", "PWL", "ASYA H", "ASYA L", "LONDRA H", "LONDRA L", "STH", "STL", "ITH", "ITL", "EQH", "EQL", "MOPEN", "FVG", "FVG-D", "CE", "IFVG"}

	type key struct{ frame, kind, sym string }
	real, ctl := map[key]*bookTally{}, map[key]*bookTally{}
	get := func(m map[key]*bookTally, k key) *bookTally {
		if m[k] == nil {
			m[k] = &bookTally{}
		}
		return m[k]
	}
	for _, sym := range syms {
		all, err := loadChunks(filepath.Join(dir, sym+"-5m-*.json"))
		if err != nil {
			t.Fatalf("%s: %v", sym, err)
		}
		end := sort.Search(len(all), func(i int) bool { return !all[i].Time.Before(cut) })
		for _, fr := range frames {
			cs := aggregate(all[:end], fr.d)
			atr := atrSeries(cs)
			rng := rand.New(rand.NewSource(int64(len(sym))*104729 + int64(fr.d)))
			slots := map[int][]int{}
			for i, c := range cs {
				u := c.Time.Unix()
				if u >= devFrom && u < devTo && i > 300 && i+300 < len(cs) {
					m := c.Time.UTC().Hour()*60 + c.Time.UTC().Minute()
					slots[m] = append(slots[m], i)
				}
			}
			for _, lv := range bookLevels(cs, fr.d, atr) {
				if u := cs[lv.born].Time.Unix(); u < devFrom || u >= devTo || lv.born+bookDraw*2+bookReact >= len(cs) {
					continue
				}
				k := key{fr.name, lv.kind, sym}
				get(real, k).add(measureLevel(cs, atr, lv))
				ref, unit := cs[lv.born].Close, atr[lv.born]
				if !(unit > 0) {
					continue
				}
				dist := ((lv.lo+lv.hi)/2 - ref) / unit
				half := (lv.hi - lv.lo) / 2 / unit
				m := cs[lv.born].Time.UTC().Hour()*60 + cs[lv.born].Time.UTC().Minute()
				pick := slots[m]
				for n := 0; n < 5 && len(pick) > 0; n++ {
					j := pick[rng.Intn(len(pick))]
					if j == lv.born || !(atr[j] > 0) {
						continue
					}
					mid := cs[j].Close + dist*atr[j]
					fake := level{lv.kind, j, mid - half*atr[j], mid + half*atr[j], lv.role}
					get(ctl, k).add(measureLevel(cs, atr, fake))
				}
			}
		}
		t.Logf("%s okundu", sym)
	}

	verdict := func(diff, z float64, agree int) string {
		switch {
		case diff >= 0.03 && z >= 3 && agree >= 3:
			return "ÖNEMLİ"
		case diff <= -0.03 && z <= -3 && agree >= 3:
			return "TERS (kontrolden az)"
		case math.Abs(z) >= 2:
			return "olası"
		}
		return "önemsiz"
	}
	for _, fr := range frames {
		t.Logf("")
		t.Logf("══ %s — çekim: kurulan · değen %% (kontrol %%) z | tepki: değen · dönüş %% (kontrol %%) z · varlıklarda aynı yön", fr.name)
		for _, kind := range kinds {
			var r, c bookTally
			agreeD, agreeR := 0, 0
			var per []string
			for _, sym := range syms {
				a, b := get(real, key{fr.name, kind, sym}), get(ctl, key{fr.name, kind, sym})
				r.armed, r.reached, r.turned, r.broke = r.armed+a.armed, r.reached+a.reached, r.turned+a.turned, r.broke+a.broke
				c.armed, c.reached, c.turned, c.broke = c.armed+b.armed, c.reached+b.reached, c.turned+b.turned, c.broke+b.broke
				if a.draw() > b.draw() {
					agreeD++
				}
				if a.react() > b.react() {
					agreeR++
				}
				per = append(per, fmt.Sprintf("%s %.0f/%.0f", sym[:3], 100*a.react(), 100*b.react()))
			}
			zd := ztest(r.reached, r.armed, c.reached, c.armed)
			zr := ztest(r.turned, r.turned+r.broke, c.turned, c.turned+c.broke)
			dd, dr := r.draw()-c.draw(), r.react()-c.react()
			ad, ar := agreeD, agreeR
			if dd < 0 {
				ad = len(syms) - agreeD
			}
			if dr < 0 {
				ar = len(syms) - agreeR
			}
			t.Logf("   %-9s çekim %6d · %4.1f%% (%4.1f%%) z %+5.1f %-8s | tepki %6d · %4.1f%% (%4.1f%%) z %+5.1f %d/4 %-8s | %s",
				kind, r.armed, 100*r.draw(), 100*c.draw(), zd, verdict(dd, zd, ad),
				r.turned+r.broke, 100*r.react(), 100*c.react(), zr, ar, verdict(dr, zr, ar), strings.Join(per, " "))
		}
	}

	// Not pre-registered: the same read by market kind, since crypto and the
	// two Binance proxies for gold and the euro answered opposite ways.
	groups := []struct {
		name string
		syms []string
	}{{"kripto", []string{"BTCUSDT", "ETHUSDT"}}, {"PAXG+EUR", []string{"PAXGUSDT", "EURUSDT"}}}
	for _, fr := range frames {
		t.Logf("")
		t.Logf("══ KEŞİF %s — varlık sınıfına göre: çekim fark (z) · tepki fark (z), puan", fr.name)
		for _, kind := range kinds {
			var parts []string
			for _, g := range groups {
				var r, c bookTally
				for _, sym := range g.syms {
					a, b := get(real, key{fr.name, kind, sym}), get(ctl, key{fr.name, kind, sym})
					r.armed, r.reached, r.turned, r.broke = r.armed+a.armed, r.reached+a.reached, r.turned+a.turned, r.broke+a.broke
					c.armed, c.reached, c.turned, c.broke = c.armed+b.armed, c.reached+b.reached, c.turned+b.turned, c.broke+b.broke
				}
				zd := ztest(r.reached, r.armed, c.reached, c.armed)
				zr := ztest(r.turned, r.turned+r.broke, c.turned, c.turned+c.broke)
				parts = append(parts, fmt.Sprintf("%s: çekim %+5.1f (z %+5.1f) · tepki %4.1f%% vs %4.1f%% = %+5.1f (z %+5.1f, n %d)",
					g.name, 100*(r.draw()-c.draw()), zd, 100*r.react(), 100*c.react(), 100*(r.react()-c.react()), zr, r.turned+r.broke))
			}
			t.Logf("   %-9s %s", kind, strings.Join(parts, " | "))
		}
	}
}
