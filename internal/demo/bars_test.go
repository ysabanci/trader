package demo

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"trader/internal/market"
	"trader/internal/store"
)

const btc = "binance:BTCUSDT"

// candles gives the rig a source of one-minute candles, which the test fills.
func (r *rig) candles() *[]market.Candle {
	list := &[]market.Candle{}
	r.e.ReadBars(func(_ context.Context, _ string, _ market.Interval, from, to time.Time) ([]market.Candle, error) {
		var out []market.Candle
		for _, c := range *list {
			if !c.Time.Before(from) && c.Time.Before(to) {
				out = append(out, c)
			}
		}
		return out, nil
	})
	return list
}

// minute adds a candle for the minute the clock is in, moves on to just after
// it and has the engine look.
func (r *rig) minute(list *[]market.Candle, o, h, l, c float64) {
	at := r.now.Truncate(time.Minute)
	*list = append(*list, market.Candle{Time: at, Open: o, High: h, Low: l, Close: c})
	r.now = at.Add(time.Minute + 3*time.Second)
	r.e.CheckBars(context.Background())
}

func (r *rig) place(t *testing.T, o OrderRequest) int64 {
	t.Helper()
	o.Symbol = btc
	got, err := r.e.Place(context.Background(), me, o)
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := got.(store.DemoPosition); ok {
		return p.ID
	}
	return got.(store.DemoOrder).ID
}

func (r *rig) last(t *testing.T) store.DemoPosition {
	t.Helper()
	h, err := r.st.DemoHistory(me, 1)
	if err != nil || len(h) == 0 {
		t.Fatalf("kapanan pozisyon yok (%v)", err)
	}
	return h[0]
}

// A stop is hit by the candle that went through it, though every sample stood
// clear of it: at its own price, or at the candle's open where the market had
// jumped past it.
func TestAWickReachesTheStop(t *testing.T) {
	for _, c := range []struct {
		name, side   string
		stop, target float64
		o, h, l      float64
		outcome      string
		exit         float64
	}{
		{"long stop", "long", 900, 0, 1000, 1004, 880, store.DemoHitSL, 900},
		{"long gap", "long", 900, 0, 870, 1004, 860, store.DemoHitSL, 870},
		{"long target", "long", 900, 1100, 1000, 1120, 990, store.DemoHitTP, 1100},
		{"both: the stop", "long", 900, 1100, 1000, 1120, 880, store.DemoHitSL, 900},
		{"short stop", "short", 1100, 0, 1000, 1130, 990, store.DemoHitSL, 1100},
		{"short target", "short", 1100, 900, 1000, 1010, 880, store.DemoHitTP, 900},
		{"target short of the spread", "long", 900, 1100, 1000, 1105, 990, "", 0},
		{"clear of both", "long", 900, 1100, 1000, 1050, 950, "", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			list := r.candles()
			r.at(1000)
			r.place(t, OrderRequest{Side: c.side, Type: "market", Lots: 1, Stop: c.stop, Target: c.target})
			r.now = r.now.Truncate(time.Minute).Add(time.Minute) // a candle of its own
			r.at(1001)
			r.minute(list, c.o, c.h, c.l, 1001)
			open, _ := r.st.DemoOpen(me)
			if c.outcome == "" {
				if len(open) != 1 {
					t.Fatalf("açık kalmalıydı: %+v", r.last(t))
				}
				return
			}
			if p := r.last(t); len(open) != 0 || p.Outcome != c.outcome || math.Abs(p.Exit-c.exit) > 1e-9 {
				t.Fatalf("%s @ %v, %s @ %v bekleniyordu", p.Outcome, p.Exit, c.outcome, c.exit)
			}
			if msg := r.told[len(r.told)-1]; !strings.Contains(msg, "mumunda") {
				t.Errorf("mesaj hangi mumda olduğunu söylemeli: %q", msg)
			}
		})
	}
}

// The candle a trade was opened in, or its stop moved in, began before that:
// its low is no news about the new level.
func TestACandleFromBeforeTheChangeIsNotRead(t *testing.T) {
	r := newRig(t)
	list := r.candles()
	r.now = r.now.Add(5 * time.Second)
	r.at(1000)
	id := r.place(t, OrderRequest{Side: "long", Type: "market", Lots: 1, Stop: 900})
	r.now = r.now.Add(20 * time.Second)
	r.minute(list, 1000, 1000, 800, 1000) // the minute it was opened in
	if open, _ := r.st.DemoOpen(me); len(open) != 1 {
		t.Fatal("açıldığı dakikanın mumu okunmamalıydı")
	}
	r.at(1000)
	r.now = r.now.Add(20 * time.Second)
	if _, err := r.e.Modify(me, id, 950, 0); err != nil {
		t.Fatal(err)
	}
	r.minute(list, 1000, 1000, 940, 1000) // 940 may be from before the stop was there
	if open, _ := r.st.DemoOpen(me); len(open) != 1 {
		t.Fatal("stop'un taşındığı dakikanın mumu okunmamalıydı")
	}
	r.minute(list, 1000, 1000, 940, 1000)
	if p := r.last(t); p.Outcome != store.DemoHitSL || p.Exit != 950 {
		t.Fatalf("sonraki mum: %s @ %v", p.Outcome, p.Exit)
	}
}

// A pending order fills on the candle that reached it; a limit has the spread
// (10 here) to cover beyond the last trade.
func TestAWickFillsAnOrder(t *testing.T) {
	r := newRig(t)
	list := r.candles()
	r.at(1000)
	r.place(t, OrderRequest{Side: "long", Type: store.DemoLimit, Lots: 1, Price: 900})
	r.place(t, OrderRequest{Side: "short", Type: store.DemoStop, Lots: 1, Price: 895})
	r.now = r.now.Truncate(time.Minute).Add(time.Minute)
	r.at(1000)
	r.minute(list, 1000, 1000, 896, 1000)
	if open, _ := r.st.DemoOpen(me); len(open) != 0 {
		t.Fatalf("896'daki işlem 900'lük alış limitine spread kadar uzak: %+v", open)
	}
	r.minute(list, 1000, 1000, 889, 1000)
	open, _ := r.st.DemoOpen(me)
	if len(open) != 2 || open[0].Entry+open[1].Entry != 900+895 {
		t.Fatalf("iki emir de kendi fiyatından dolmalıydı: %+v", open)
	}
}

// What the market did while nothing ran is done first when a run begins: the
// stop closes at its level, not at the price of the first quote after it.
func TestARunBeginsWithTheCandlesItMissed(t *testing.T) {
	r := newRig(t)
	list := r.candles()
	r.at(1000)
	r.place(t, OrderRequest{Side: "long", Type: "market", Lots: 1, Stop: 900})
	r.now = r.now.Truncate(time.Minute).Add(time.Minute)
	r.at(1000)
	r.minute(list, 1000, 1000, 990, 1000)
	at := r.now.Truncate(time.Minute)

	next := New(r.st, nil, r.e.value)
	next.now, next.bars = r.e.now, r.e.bars
	if err := next.Load(); err != nil {
		t.Fatal(err)
	}
	next.away = next.lastLook()
	*list = append(*list, market.Candle{Time: at.Add(2 * time.Minute), Open: 990, High: 990, Low: 850, Close: 860},
		market.Candle{Time: at.Add(9 * time.Minute), Open: 860, High: 861, Low: 700, Close: 700})
	r.now = at.Add(10*time.Minute + 4*time.Second)
	next.CheckBars(context.Background())
	if p := r.last(t); p.Outcome != store.DemoHitSL || p.Exit != 900 {
		t.Fatalf("%s @ %v, stop @ 900 bekleniyordu", p.Outcome, p.Exit)
	}
}
