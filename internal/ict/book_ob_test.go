package ict

import (
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"trader/internal/market"
)

// The rule book's missing concepts, as REFERANS.md defines them before the
// measurement: order block (zone, open, mean threshold, with a gap), breaker,
// optimal trade entry, and the week's and day's opening gaps. Measured as
// stage 1's levels; judged on crypto only.
//
//	ICTBOOK=<dir> go test ./internal/ict -run TestBookOB -v -timeout 60m

func bookLevels2(cs []market.Candle, d time.Duration, atr []float64) []level {
	var out []level
	add := func(kind string, born int, lo, hi float64, role int) {
		out = append(out, level{kind, born, lo, hi, role})
	}
	n := len(cs)
	contiguous := func(i int) bool { return cs[i].Time.Sub(cs[i-1].Time) <= d+d/2 }
	upBar := func(i int) bool { return cs[i].Close > cs[i].Open }
	downBar := func(i int) bool { return cs[i].Close < cs[i].Open }

	type sw struct {
		i     int
		price float64
	}
	var lastHi, lastLo *sw // unbroken, for breaks
	var swH, swL []sw      // every confirmed swing, in order
	type pair struct {     // a breaker in waiting: low A then high B (up), or high A then low B (down)
		a, b   sw
		raided bool
	}
	var upPairs, downPairs []pair
	type ote struct {
		on  bool
		ext float64 // the leg's far end (L for up, H for down)
		at  int
	}
	var oteUp, oteDown ote

	// series is the run of candles of one colour ending at end, at most ten.
	series := func(end int, colour func(int) bool) (int, bool) {
		if end < 0 || !colour(end) {
			return 0, false
		}
		s := end
		for s > 0 && end-s < 9 && colour(s-1) {
			s--
		}
		return s, true
	}
	zone := func(s, e int) (float64, float64) {
		lo, hi := math.Inf(1), math.Inf(-1)
		for i := s; i <= e; i++ {
			lo, hi = min(lo, cs[i].Low), max(hi, cs[i].High)
		}
		return lo, hi
	}
	gapIn := func(from, to int, up bool) bool {
		for i := max(from+2, 2); i <= to; i++ {
			if !contiguous(i-1) || !contiguous(i) {
				continue
			}
			a := cs[i-2]
			if up && cs[i].Low > a.High && cs[i].Low-a.High >= 0.1*atr[i] {
				return true
			}
			if !up && cs[i].High < a.Low && a.Low-cs[i].High >= 0.1*atr[i] {
				return true
			}
		}
		return false
	}

	friClose, haveFri := 0.0, false
	dayClose, haveDay := 0.0, false
	prevKey := ""
	for k := 0; k < n; k++ {
		c := cs[k]
		ny := c.Time.In(newYork)
		tod := ny.Hour()*60 + ny.Minute()
		wd := ny.Weekday()
		dayKey := ny.Format("2006-01-02")

		// Opening gaps: the last price before 17:00, the first open from 18:00.
		if tod < 17*60 && wd >= time.Monday && wd <= time.Friday {
			dayClose, haveDay = c.Close, true
			if wd == time.Friday {
				friClose, haveFri = c.Close, true
			}
		}
		if tod >= 18*60 && dayKey != prevKey {
			prevKey = dayKey
			gap := func(kind string, closePx float64) {
				lo, hi := min(closePx, c.Open), max(closePx, c.Open)
				if hi-lo >= 0.1*atr[k] {
					add(kind, k, lo, hi, 0)
				}
			}
			switch {
			case wd == time.Sunday && haveFri:
				gap("NWOG", friClose)
				haveFri = false
			case wd >= time.Monday && wd <= time.Thursday && haveDay:
				gap("NDOG", dayClose)
			}
			haveDay = false
		}

		// Breaker pairs: raided, then broken the other way.
		keepU := upPairs[:0]
		for _, p := range upPairs {
			if c.Low < p.a.price {
				p.raided = true
			}
			if c.Close > p.b.price {
				if p.raided {
					if s, ok := series(lastIndex(p.b.i, upBar), upBar); ok {
						lo, hi := zone(s, lastIndex(p.b.i, upBar))
						add("BREAKER", k, lo, hi, +1)
					}
				}
				continue
			}
			if k-p.b.i < 300 {
				keepU = append(keepU, p)
			}
		}
		upPairs = keepU
		keepD := downPairs[:0]
		for _, p := range downPairs {
			if c.High > p.a.price {
				p.raided = true
			}
			if c.Close < p.b.price {
				if p.raided {
					if s, ok := series(lastIndex(p.b.i, downBar), downBar); ok {
						lo, hi := zone(s, lastIndex(p.b.i, downBar))
						add("BREAKER", k, lo, hi, -1)
					}
				}
				continue
			}
			if k-p.b.i < 300 {
				keepD = append(keepD, p)
			}
		}
		downPairs = keepD

		// Breaks with displacement: the order block, and the leg for the OTE.
		if lastHi != nil && c.Close > lastHi.price {
			lastHi = nil
			m := k
			for i := max(0, k-19); i <= k; i++ {
				if cs[i].Low < cs[m].Low {
					m = i
				}
			}
			displaced := false
			for i := m; i <= k; i++ {
				displaced = displaced || cs[i].Close-cs[i].Open >= atr[i]
			}
			if displaced {
				if e := lastIndexIn(m, m-5, downBar); e >= 0 {
					s, _ := series(e, downBar)
					lo, hi := zone(s, e)
					add("OB", k, lo, hi, +1)
					add("OB-AÇILIŞ", k, cs[s].Open, cs[s].Open, 0)
					mt := (cs[s].Open + cs[e].Close) / 2
					add("OB-MT", k, mt, mt, 0)
					if gapIn(s, k, true) {
						add("OB-FVG", k, lo, hi, +1)
					}
				}
				oteUp = ote{true, cs[m].Low, k}
			}
		}
		if lastLo != nil && c.Close < lastLo.price {
			lastLo = nil
			m := k
			for i := max(0, k-19); i <= k; i++ {
				if cs[i].High > cs[m].High {
					m = i
				}
			}
			displaced := false
			for i := m; i <= k; i++ {
				displaced = displaced || cs[i].Open-cs[i].Close >= atr[i]
			}
			if displaced {
				if e := lastIndexIn(m, m-5, upBar); e >= 0 {
					s, _ := series(e, upBar)
					lo, hi := zone(s, e)
					add("OB", k, lo, hi, -1)
					add("OB-AÇILIŞ", k, cs[s].Open, cs[s].Open, 0)
					mt := (cs[s].Open + cs[e].Close) / 2
					add("OB-MT", k, mt, mt, 0)
					if gapIn(s, k, false) {
						add("OB-FVG", k, lo, hi, -1)
					}
				}
				oteDown = ote{true, cs[m].High, k}
			}
		}
		// A leg that makes a new extreme on its far side is gone.
		if oteUp.on && c.Low < oteUp.ext {
			oteUp.on = false
		}
		if oteDown.on && c.High > oteDown.ext {
			oteDown.on = false
		}

		// Swings confirmed at this close.
		if k >= 2 {
			j := k - 1
			if cs[j].High > cs[j-1].High && cs[j].High >= c.High {
				s := sw{j, cs[j].High}
				lastHi = &s
				if len(swL) > 0 {
					upPairs = append(upPairs, pair{a: swL[len(swL)-1], b: s})
					if len(upPairs) > 5 {
						upPairs = upPairs[1:]
					}
				}
				swH = append(swH, s)
				if oteUp.on && j >= oteUp.at {
					h, l := s.price, oteUp.ext
					add("OTE", k, h-0.79*(h-l), h-0.62*(h-l), +1)
					oteUp.on = false
				}
			}
			if cs[j].Low < cs[j-1].Low && cs[j].Low <= c.Low {
				s := sw{j, cs[j].Low}
				lastLo = &s
				if len(swH) > 0 {
					downPairs = append(downPairs, pair{a: swH[len(swH)-1], b: s})
					if len(downPairs) > 5 {
						downPairs = downPairs[1:]
					}
				}
				swL = append(swL, s)
				if oteDown.on && j >= oteDown.at {
					h, l := oteDown.ext, s.price
					add("OTE", k, l+0.62*(h-l), l+0.79*(h-l), -1)
					oteDown.on = false
				}
			}
		}
	}
	return out
}

// lastIndex is the latest bar at or before i, at most five back, that colour
// says yes to; -1 if none.
func lastIndex(i int, colour func(int) bool) int { return lastIndexIn(i, i-5, colour) }

func lastIndexIn(from, to int, colour func(int) bool) int {
	for i := from; i >= max(to, 0); i-- {
		if colour(i) {
			return i
		}
	}
	return -1
}

func TestBookOB(t *testing.T) {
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
	kinds := []string{"OB", "OB-AÇILIŞ", "OB-MT", "OB-FVG", "BREAKER", "OTE", "NWOG", "NDOG"}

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
			rng := rand.New(rand.NewSource(int64(len(sym))*32452843 + int64(fr.d)))
			slots := map[int][]int{}
			for i, c := range cs {
				if u := c.Time.Unix(); u >= devFrom && u < devTo && i > 300 && i+300 < len(cs) {
					m := c.Time.UTC().Hour()*60 + c.Time.UTC().Minute()
					slots[m] = append(slots[m], i)
				}
			}
			for _, lv := range bookLevels2(cs, fr.d, atr) {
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
				pick := slots[cs[lv.born].Time.UTC().Hour()*60+cs[lv.born].Time.UTC().Minute()]
				for n := 0; n < 5 && len(pick) > 0; n++ {
					j := pick[rng.Intn(len(pick))]
					if j == lv.born || !(atr[j] > 0) {
						continue
					}
					mid := cs[j].Close + dist*atr[j]
					get(ctl, k).add(measureLevel(cs, atr, level{lv.kind, j, mid - half*atr[j], mid + half*atr[j], lv.role}))
				}
			}
		}
	}

	sum := func(m map[key]*bookTally, frame, kind string, ss []string) bookTally {
		var s bookTally
		for _, sym := range ss {
			s = sumTally(s, *get(m, key{frame, kind, sym}))
		}
		return s
	}
	crypto, proxies := []string{"BTCUSDT", "ETHUSDT"}, []string{"PAXGUSDT", "EURUSDT"}
	for _, fr := range frames {
		t.Logf("")
		t.Logf("══ %s — KRİPTO (hüküm): çekim %% (kontrol) z · tepki %% (kontrol) fark z · BTC/ETH aynı yön | PAXG+EUR (bilgi): tepki fark z", fr.name)
		for _, kind := range kinds {
			r, c := sum(real, fr.name, kind, crypto), sum(ctl, fr.name, kind, crypto)
			if r.turned+r.broke == 0 {
				t.Logf("   %-10s olay yok", kind)
				continue
			}
			zd := ztest(r.reached, r.armed, c.reached, c.armed)
			zr := ztest(r.turned, r.turned+r.broke, c.turned, c.turned+c.broke)
			dd, dr := r.draw()-c.draw(), r.react()-c.react()
			same := func(f func(bookTally) float64, diff float64) bool {
				ok := true
				for _, s := range crypto {
					a, b := *get(real, key{fr.name, kind, s}), *get(ctl, key{fr.name, kind, s})
					ok = ok && (f(a) > f(b)) == (diff > 0)
				}
				return ok
			}
			judge := func(diff, z float64, both bool) string {
				switch {
				case diff >= 0.03 && z >= 3 && both:
					return "ÖNEMLİ (tutar)"
				case diff <= -0.03 && z <= -3 && both:
					return "ÖNEMLİ (kırılır)"
				case math.Abs(z) >= 2:
					return "olası"
				}
				return "önemsiz"
			}
			pr, pc := sum(real, fr.name, kind, proxies), sum(ctl, fr.name, kind, proxies)
			pz := ztest(pr.turned, pr.turned+pr.broke, pc.turned, pc.turned+pc.broke)
			t.Logf("   %-10s n %5d · çekim %4.1f%% (%4.1f%%) z %+5.1f %-16s · tepki %4.1f%% (%4.1f%%) %+5.1f z %+5.1f %-16s | PAXG+EUR %+5.1f z %+5.1f",
				kind, r.turned+r.broke, 100*r.draw(), 100*c.draw(), zd, judge(dd, zd, same(bookTally.draw, dd)),
				100*r.react(), 100*c.react(), 100*dr, zr, judge(dr, zr, same(bookTally.react, dr)),
				100*(pr.react()-pc.react()), pz)
		}
	}
}
