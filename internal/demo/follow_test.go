package demo

import (
	"math"
	"testing"
	"time"

	"trader/internal/store"
)

func (r *rig) follow(t *testing.T, id int64, trail, even bool) store.DemoPosition {
	t.Helper()
	p, err := r.e.Follow(me, id, trail, even)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// held is a position as the engine holds it.
func (r *rig) held(t *testing.T, id int64) store.DemoPosition {
	t.Helper()
	p, ok := r.e.find(me, id)
	if !ok {
		t.Fatalf("pozisyon %d açık değil: %+v", id, r.last(t))
	}
	return p
}

// A stop told to follow stays as far behind the best price as it stood when it was
// told, comes no closer when the price turns, and closes where the price meets it.
func TestAStopFollowsThePrice(t *testing.T) {
	for _, c := range []struct {
		side                    string
		stop, best, back, meets float64 // stop, then mids
		at, exit                float64
	}{
		{"long", 900, 1100, 1050, 1003, 1000, 998},
		{"short", 1100, 900, 950, 996, 1000, 1001},
	} {
		t.Run(c.side, func(t *testing.T) {
			r := newRig(t)
			r.at(1000) // 995 / 1005
			id := r.place(t, OrderRequest{Side: c.side, Type: "market", Lots: 1, Stop: c.stop})
			if p := r.follow(t, id, true, false); p.Trail != 95 || p.Stop != c.stop {
				t.Fatalf("uzaklık %v, stop %v", p.Trail, p.Stop)
			}
			r.at(c.best)
			r.at(c.back)
			if p := r.held(t, id); p.Stop != c.at || p.Trail != 95 {
				t.Fatalf("stop %v (uzaklık %v), %v bekleniyordu", p.Stop, p.Trail, c.at)
			}
			r.at(c.meets)
			if p := r.last(t); p.ID != id || p.Outcome != store.DemoHitSL || p.Exit != c.exit || p.Stop != c.at {
				t.Fatalf("%s @ %v, stop %v", p.Outcome, p.Exit, p.Stop)
			}
		})
	}
}

// At one R the stop goes to where the trade loses nothing, the commission in it. It
// does so once, and never back from where it has already been taken.
func TestAStopGoesToBreakevenAtOneR(t *testing.T) {
	r := newRig(t)
	r.e.Charge(func(string, int64, string, float64) float64 { return 2 })
	r.at(1000)
	id := r.place(t, OrderRequest{Side: "long", Type: "market", Lots: 1, Stop: 905}) // 100 under its entry, 1005
	if p := r.follow(t, id, false, true); p.EvenAt != 1105 {
		t.Fatalf("1R %v, 1105 bekleniyordu", p.EvenAt)
	}
	r.at(1109.9)
	if p := r.held(t, id); p.Stop != 905 || p.EvenAt != 1105 {
		t.Fatalf("1R'den önce stop %v", p.Stop)
	}
	r.at(1110)
	if p := r.held(t, id); p.Stop != 1007 || p.EvenAt != 0 {
		t.Fatalf("1R'de stop %v (%v kaldı), 1007 bekleniyordu", p.Stop, p.EvenAt)
	}
	if _, err := r.e.Follow(me, id, false, true); err == nil {
		t.Error("başabaştaki stop yeniden başabaşa ayarlanmamalıydı")
	}
	r.at(1012)
	if p := r.last(t); p.Outcome != store.DemoHitSL || p.Exit != 1007 || math.Abs(p.PnL) > 1e-9 {
		t.Fatalf("%s @ %v, %v", p.Outcome, p.Exit, p.PnL)
	}

	id = r.place(t, OrderRequest{Side: "short", Type: "market", Lots: 1, Stop: 1107}) // enters at 1007
	r.follow(t, id, true, true)
	r.at(800) // the ask is 805: the trail has the stop at 895, ahead of breakeven
	if p := r.held(t, id); p.Stop != 895 || p.EvenAt != 0 || p.Trail != 90 {
		t.Fatalf("takip başabaştan ileride: stop %v, uzaklık %v, %v", p.Stop, p.Trail, p.EvenAt)
	}
}

func TestWhatAStopNeedsToFollow(t *testing.T) {
	r := newRig(t)
	r.at(1000)
	id := r.place(t, OrderRequest{Side: "long", Type: "market", Lots: 1})
	for _, c := range [][2]bool{{true, false}, {false, true}} {
		if _, err := r.e.Follow(me, id, c[0], c[1]); err == nil {
			t.Errorf("stopsuz pozisyon takip etmemeliydi: %v", c)
		}
	}
	// Its first stop came once it was ahead: there is no R to measure.
	r.at(1200)
	if _, err := r.e.Modify(me, id, 1100, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := r.e.Follow(me, id, false, true); err == nil {
		t.Error("ilk stop'u kârda olan pozisyonun 1R'si yok")
	}
	if p := r.follow(t, id, true, false); p.Trail != 95 {
		t.Fatalf("uzaklık %v", p.Trail)
	}
	if _, err := r.e.Follow("user:2", id, true, false); err == nil {
		t.Error("başkasının pozisyonu")
	}
	if p := r.follow(t, id, false, false); p.Trail != 0 || p.Stop != 1100 {
		t.Fatalf("kapatınca uzaklık %v, stop %v", p.Trail, p.Stop)
	}
	r.at(1400)
	if p := r.held(t, id); p.Stop != 1100 {
		t.Fatalf("kapalı takip stop'u taşıdı: %v", p.Stop)
	}
}

// Moved by hand the stop goes on from the distance it is given; the target moves
// without it, and a part closed leaves it be. Removed, nothing moves it any more.
func TestLevelsOfAFollowingStop(t *testing.T) {
	r := newRig(t)
	r.at(1000)
	id := r.place(t, OrderRequest{Side: "long", Type: "market", Lots: 1, Stop: 900})
	r.follow(t, id, true, true)
	r.at(1050) // bid 1045: the stop at 950
	target := 2000.0
	if p, err := r.e.Levels(me, id, nil, &target); err != nil || p.Stop != 950 || p.Trail != 95 || p.Target != 2000 || p.EvenAt != 1110 {
		t.Fatalf("hedef taşınınca: %+v %v", p, err)
	}
	stop := 1000.0
	if p, err := r.e.Levels(me, id, &stop, nil); err != nil || p.Trail != 45 || p.Target != 2000 {
		t.Fatalf("elle taşınınca uzaklık: %+v %v", p, err)
	}
	if _, err := r.e.Close(me, id, 0.4); err != nil {
		t.Fatal(err)
	}
	r.at(1100) // bid 1095
	if p := r.held(t, id); p.Stop != 1050 || p.Trail != 45 || math.Abs(p.Lots-0.6) > 1e-9 {
		t.Fatalf("yarısı kapandıktan sonra: %+v", p)
	}
	if p, err := r.e.Modify(me, id, 0, 2000); err != nil || p.Trail != 0 || p.EvenAt != 0 {
		t.Fatalf("stop silinince: %+v %v", p, err)
	}
	open, _ := r.st.DemoOpen(me)
	if len(open) != 1 || open[0].Stop != 0 || open[0].Trail != 0 || open[0].EvenAt != 0 || open[0].Target != 2000 {
		t.Fatalf("depoda: %+v", open)
	}
}

// A restart finds the stop where the last flush left it, and it goes on from there.
func TestAFollowingStopOverARestart(t *testing.T) {
	r := newRig(t)
	r.at(1000)
	id := r.place(t, OrderRequest{Side: "long", Type: "market", Lots: 1, Stop: 900})
	r.follow(t, id, true, true)
	r.at(1080) // bid 1075: the stop at 980, short of one R
	r.e.Flush()
	open, _ := r.st.DemoOpen(me)
	if len(open) != 1 || open[0].Stop != 980 || open[0].Trail != 95 || open[0].EvenAt != 1110 {
		t.Fatalf("depoda: %+v", open)
	}
	e2 := New(r.st, nil, r.e.value)
	e2.now = r.e.now
	if err := e2.Load(); err != nil {
		t.Fatal(err)
	}
	r.e = e2
	r.at(1200) // bid 1195
	if p := r.held(t, id); p.Stop != 1100 || p.EvenAt != 0 {
		t.Fatalf("yeniden başladıktan sonra stop %v", p.Stop)
	}
	r.at(1100)
	if p := r.last(t); p.Outcome != store.DemoHitSL || p.Exit != 1095 {
		t.Fatalf("%s @ %v", p.Outcome, p.Exit)
	}
}

// An owner's change is newer than what a flush had read before it.
func TestAFlushDoesNotUndoAChange(t *testing.T) {
	r := newRig(t)
	r.at(1000)
	id := r.place(t, OrderRequest{Side: "long", Type: "market", Lots: 1, Stop: 900})
	r.follow(t, id, true, false)
	r.now = r.now.Add(time.Second)
	r.at(1100)
	late := r.held(t, id) // what a flush on its way would write
	r.now = r.now.Add(time.Second)
	if _, err := r.e.Modify(me, id, 950, 0); err != nil {
		t.Fatal(err)
	}
	if err := r.st.SetDemoStop(late); err != nil {
		t.Fatal(err)
	}
	if open, _ := r.st.DemoOpen(me); len(open) != 1 || open[0].Stop != 950 {
		t.Fatalf("depoda: %+v", open)
	}
}

// The candles between samples. The low of the minute in which the stop moved may be
// from before it did; the next minute's is not.
func TestCandlesAndAFollowingStop(t *testing.T) {
	start := func(t *testing.T) (*rig, int64, func(o, h, l, c float64)) {
		r := newRig(t)
		list := r.candles()
		r.at(1000)
		id := r.place(t, OrderRequest{Side: "long", Type: "market", Lots: 1, Stop: 900})
		r.follow(t, id, true, false)
		r.minute(list, 1000, 1000, 1000, 1000) // the minute it was opened in
		return r, id, func(o, h, l, c float64) { r.minute(list, o, h, l, c) }
	}
	open := func(r *rig) bool { ps, _ := r.st.DemoOpen(me); return len(ps) == 1 }

	t.Run("the minute it moved in", func(t *testing.T) {
		r, id, minute := start(t)
		r.now = r.now.Add(30 * time.Second)
		r.at(1100)                    // bid 1095: the stop at 1000
		minute(1000, 1100, 950, 1100) // 950 was the open's, under the stop of the end
		if !open(r) || r.held(t, id).Stop != 1000 {
			t.Fatalf("dakikanın başındaki dip yeni stop'u vurmamalıydı: %+v", r.last(t))
		}
		minute(1100, 1100, 990, 1090)
		if open(r) {
			t.Fatal("sonraki dakikanın dibi stop'u vurmalıydı")
		}
		if p := r.last(t); p.Outcome != store.DemoHitSL || p.Exit != 1000 {
			t.Fatalf("%s @ %v", p.Outcome, p.Exit)
		}
	})
	t.Run("a high no sample saw", func(t *testing.T) {
		r, id, minute := start(t)
		minute(1000, 1200, 995, 1190) // 1200 less the spread: the stop at 1095
		if !open(r) || r.held(t, id).Stop != 1095 {
			t.Fatalf("stop mumun tepesini izlemeliydi")
		}
		minute(1190, 1195, 1090, 1100)
		if p := r.last(t); open(r) || p.Exit != 1095 || p.Outcome != store.DemoHitSL {
			t.Fatalf("%s @ %v", p.Outcome, p.Exit)
		}
	})
	t.Run("up and back in one candle", func(t *testing.T) {
		r, _, minute := start(t)
		minute(1000, 1200, 995, 1010) // it ended under where its own high had put the stop
		if p := r.last(t); open(r) || p.Exit != 1095 || p.Outcome != store.DemoHitSL || p.MFE != 1190 {
			t.Fatalf("%s @ %v, en iyi %v", p.Outcome, p.Exit, p.MFE)
		}
	})
	t.Run("the stop as it stood comes first", func(t *testing.T) {
		r, _, minute := start(t)
		minute(1000, 1200, 890, 1190)
		if p := r.last(t); open(r) || p.Exit != 900 {
			t.Fatalf("%s @ %v", p.Outcome, p.Exit)
		}
	})
	t.Run("a short", func(t *testing.T) {
		r := newRig(t)
		list := r.candles()
		r.at(1000)
		id := r.place(t, OrderRequest{Side: "short", Type: "market", Lots: 1, Stop: 1100})
		r.follow(t, id, true, false)
		r.minute(list, 1000, 1000, 1000, 1000)
		r.minute(list, 1000, 1005, 800, 820) // 800 and the spread: the stop at 905
		if !open(r) || r.held(t, id).Stop != 905 {
			t.Fatalf("short stop'u %v", r.held(t, id).Stop)
		}
		r.minute(list, 820, 910, 815, 900)
		if p := r.last(t); open(r) || p.Exit != 905 {
			t.Fatalf("%s @ %v", p.Outcome, p.Exit)
		}
	})
}

// Breakeven covers the nights the position was held over, as it does the commission.
func TestBreakevenCountsTheNights(t *testing.T) {
	opened := time.Date(2026, 11, 2, 15, 0, 0, 0, time.UTC) // a Monday
	p := store.DemoPosition{Symbol: "binance:BTCUSDT", Side: "long", Lots: 0.5, Entry: 75000, Contract: 1, Rate: 1, Fee: 30, Swap: -20, EntryTime: opened}
	for days, want := range []float64{75030, 75050, 75070} {
		at := opened.AddDate(0, 0, days)
		if got := p.EvenPrice(at); got != want {
			t.Fatalf("%d gece sonra başabaş %v, %v bekleniyordu", days, got, want)
		}
		if made := p.PnLAt(p.EvenPrice(at), at); made > 0.005 || made < -0.005 {
			t.Fatalf("%d gece sonra başabaşta %v kaldı", days, made)
		}
	}
	p.Side = "short"
	if got := p.EvenPrice(opened.AddDate(0, 0, 1)); got != 74950 {
		t.Fatalf("short'ta başabaş %v", got)
	}
}
