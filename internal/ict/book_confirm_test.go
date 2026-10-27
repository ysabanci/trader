package ict

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"trader/internal/market"
)

// TestBookConfirm is the one look at the locked years REFERANS.md allows: the
// two crypto rules found in 2020–2023, with the same code and settings, on
// 2024 to the end of the data.
//
//	R1 — liquidity breaks: PDH, PDL, ITH, ITL, EQH, EQL together turn at
//	     least 3 points less often than random levels, z ≤ −2, on BTC and ETH.
//	R2 — displacement continues: a body of 1.5 ATR goes its way more often
//	     than random moments, z ≥ 2, on BTC and ETH.
//
//	ICTBOOK=<dir> ICTBOOK_LOCKED=1 go test ./internal/ict -run TestBookConfirm -v
func TestBookConfirm(t *testing.T) {
	dir := os.Getenv("ICTBOOK")
	if dir == "" || os.Getenv("ICTBOOK_LOCKED") != "1" {
		t.Skip("ICTBOOK ve ICTBOOK_LOCKED=1 gerekli")
	}
	from := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	syms := []string{"BTCUSDT", "ETHUSDT"}
	liquidity := map[string]bool{"PDH": true, "PDL": true, "ITH": true, "ITL": true, "EQH": true, "EQL": true}
	frames := []struct {
		name string
		d    time.Duration
	}{{"15m", 15 * time.Minute}, {"1h", time.Hour}}

	five := map[string][]market.Candle{}
	for _, sym := range syms {
		cs, err := loadChunks(filepath.Join(dir, sym+"-5m-*.json"))
		if err != nil {
			t.Fatalf("%s: %v", sym, err)
		}
		five[sym] = cs
		t.Logf("%s: %s → %s", sym, cs[0].Time.Format("2006-01-02"), cs[len(cs)-1].Time.Format("2006-01-02"))
	}
	passes := map[string]int{}
	for _, fr := range frames {
		series := map[string][]market.Candle{}
		for _, sym := range syms {
			series[sym] = aggregate(five[sym], fr.d)
		}
		var r1, c1 bookTally
		var e1, ec1, e15, ec15 struct{ with, against int }
		sameR1, sameR2 := 0, 0
		for _, sym := range syms {
			cs := series[sym]
			atr := atrSeries(cs)
			to := cs[len(cs)-300].Time.Unix()
			rng := rand.New(rand.NewSource(int64(len(sym))*15485863 + int64(fr.d)))
			slots := map[int][]int{}
			for i, c := range cs {
				if u := c.Time.Unix(); u >= from && u < to {
					m := c.Time.UTC().Hour()*60 + c.Time.UTC().Minute()
					slots[m] = append(slots[m], i)
				}
			}
			var lr, lc bookTally
			for _, lv := range bookLevels(cs, fr.d, atr) {
				if u := cs[lv.born].Time.Unix(); !liquidity[lv.kind] || u < from || u >= to {
					continue
				}
				lr.add(measureLevel(cs, atr, lv))
				ref, unit := cs[lv.born].Close, atr[lv.born]
				if !(unit > 0) {
					continue
				}
				dist := ((lv.lo+lv.hi)/2 - ref) / unit
				pick := slots[cs[lv.born].Time.UTC().Hour()*60+cs[lv.born].Time.UTC().Minute()]
				for n := 0; n < 5 && len(pick) > 0; n++ {
					j := pick[rng.Intn(len(pick))]
					if j != lv.born && atr[j] > 0 {
						mid := cs[j].Close + dist*atr[j]
						lc.add(measureLevel(cs, atr, level{lv.kind, j, mid, mid, 0}))
					}
				}
			}
			if lr.react() < lc.react() {
				sameR1++
			}
			r1 = sumTally(r1, lr)
			c1 = sumTally(c1, lc)

			var dr, dc, dr1, dc1 struct{ with, against int }
			for _, ev := range bookEvents(cs, fr.d, atr, sym, nil) {
				if ev.kind != "Displacement ≥1,5 ATR" && ev.kind != "Displacement ≥1 ATR" {
					continue
				}
				if u := cs[ev.at].Time.Unix(); u < from || u >= to || !(atr[ev.at] > 0) {
					continue
				}
				big := ev.kind == "Displacement ≥1,5 ATR"
				tally := func(x *struct{ with, against int }, r int) {
					if r > 0 {
						x.with++
					} else if r < 0 {
						x.against++
					}
				}
				if big {
					tally(&dr, measureEvent(cs, atr, ev.at, ev.dir))
				} else {
					tally(&dr1, measureEvent(cs, atr, ev.at, ev.dir))
				}
				pick := slots[cs[ev.at].Time.UTC().Hour()*60+cs[ev.at].Time.UTC().Minute()]
				for n := 0; n < 5 && len(pick) > 0; n++ {
					j := pick[rng.Intn(len(pick))]
					if j != ev.at && atr[j] > 0 {
						if big {
							tally(&dc, measureEvent(cs, atr, j, ev.dir))
						} else {
							tally(&dc1, measureEvent(cs, atr, j, ev.dir))
						}
					}
				}
			}
			if ratio(dr.with, dr.with+dr.against) > ratio(dc.with, dc.with+dc.against) {
				sameR2++
			}
			e15.with, e15.against, ec15.with, ec15.against = e15.with+dr.with, e15.against+dr.against, ec15.with+dc.with, ec15.against+dc.against
			e1.with, e1.against, ec1.with, ec1.against = e1.with+dr1.with, e1.against+dr1.against, ec1.with+dc1.with, ec1.against+dc1.against
			t.Logf("   %s %s: R1 tepki %.1f%% (kontrol %.1f%%, n %d) · R2 ≥1,5 ATR %.1f%% (kontrol %.1f%%, n %d)", fr.name, sym,
				100*lr.react(), 100*lc.react(), lr.turned+lr.broke,
				100*ratio(dr.with, dr.with+dr.against), 100*ratio(dc.with, dc.with+dc.against), dr.with+dr.against)
		}
		z1 := ztest(r1.turned, r1.turned+r1.broke, c1.turned, c1.turned+c1.broke)
		d1 := r1.react() - c1.react()
		ok1 := d1 <= -0.03 && z1 <= -2 && sameR1 == 2
		rate := func(x struct{ with, against int }) float64 { return ratio(x.with, x.with+x.against) }
		z2 := ztest(e15.with, e15.with+e15.against, ec15.with, ec15.with+ec15.against)
		d2 := rate(e15) - rate(ec15)
		ok2 := d2 > 0 && z2 >= 2 && sameR2 == 2
		z21 := ztest(e1.with, e1.with+e1.against, ec1.with, ec1.with+ec1.against)
		if ok1 {
			passes["R1"]++
		}
		if ok2 {
			passes["R2"]++
		}
		t.Logf("══ %s R1 likidite = kırılma: tepki %.1f%% vs %.1f%% = %+.1f puan, z %+.1f, iki varlıkta düşük %d/2 → %v", fr.name,
			100*r1.react(), 100*c1.react(), 100*d1, z1, sameR1, map[bool]string{true: "GEÇTİ", false: "geçmedi"}[ok1])
		t.Logf("══ %s R2 displacement ≥1,5 = devam: %.1f%% vs %.1f%% = %+.1f puan, z %+.1f, iki varlıkta yüksek %d/2 → %v (bilgi: ≥1 ATR %.1f%% vs %.1f%%, z %+.1f)", fr.name,
			100*rate(e15), 100*rate(ec15), 100*d2, z2, sameR2, map[bool]string{true: "GEÇTİ", false: "geçmedi"}[ok2], 100*rate(e1), 100*rate(ec1), z21)
	}
	for _, rule := range []string{"R1", "R2"} {
		v := map[int]string{2: "DOĞRULANDI", 1: "KISMEN", 0: "REDDEDİLDİ"}[passes[rule]]
		t.Logf("HÜKÜM %s: %s (%d/2 periyot)", rule, v, passes[rule])
	}
}

func sumTally(a, b bookTally) bookTally {
	return bookTally{a.armed + b.armed, a.reached + b.reached, a.turned + b.turned, a.broke + b.broke}
}
