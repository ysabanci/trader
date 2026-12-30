package demo

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"trader/internal/keylevels"
	"trader/internal/live"
	"trader/internal/store"
)

const me = "user:1"

var t0 = time.Date(2026, 11, 6, 15, 0, 0, 0, time.UTC)

type rig struct {
	e    *Engine
	st   *store.Store
	told []string
	now  time.Time
}

func newRig(t *testing.T) *rig {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if _, err := st.ResetDemo(me, 10000, t0); err != nil {
		t.Fatal(err)
	}
	r := &rig{st: st, now: t0}
	r.e = New(st, nil, func(context.Context, string) (float64, float64, error) { return 1, 1, nil })
	r.e.now = func() time.Time { return r.now }
	r.e.Tell(func(_, text string) { r.told = append(r.told, text) }, nil)
	return r
}

// at feeds a quote: bid and ask a spread of 10 apart around mid.
func (r *rig) at(mid float64) {
	r.e.OnQuote("binance:BTCUSDT", Quote{Bid: mid - 5, Ask: mid + 5, At: r.now})
}

func (r *rig) balance(t *testing.T) float64 {
	t.Helper()
	a, err := r.st.DemoAccountOf(me)
	if err != nil {
		t.Fatal(err)
	}
	return a.Balance
}

func TestMarketOrderOpensAtTheAskAndStopClosesAtTheBid(t *testing.T) {
	r := newRig(t)
	r.at(75000)
	got, err := r.e.Place(context.Background(), me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 0.1, Stop: 74000, Target: 77000})
	if err != nil {
		t.Fatal(err)
	}
	p := got.(store.DemoPosition)
	if p.Entry != 75005 {
		t.Fatalf("giriş %v, ask 75005 bekleniyordu", p.Entry)
	}
	r.at(74500)
	r.at(73900) // bid 73895: through the stop
	open, _ := r.st.DemoOpen(me)
	if len(open) != 0 {
		t.Fatal("stop kapatmadı")
	}
	hist, _ := r.st.DemoHistory(me, 10)
	if len(hist) != 1 || hist[0].Outcome != store.DemoHitSL || hist[0].Exit != 73895 {
		t.Fatalf("geçmiş: %+v", hist)
	}
	// (73895 − 75005) × 0.1 = −111
	if want := 10000 - 111.0; math.Abs(r.balance(t)-want) > 1e-6 {
		t.Fatalf("bakiye %v, %v bekleniyordu", r.balance(t), want)
	}
	if len(r.told) != 2 || !strings.HasPrefix(r.told[1], "🛑 Demo BTC long SL") || !strings.HasSuffix(r.told[1], "−111.00$") {
		t.Fatalf("mesajlar: %q", r.told)
	}
}

func TestJournalFollowsThePosition(t *testing.T) {
	r := newRig(t)
	r.at(75000)
	if _, err := r.e.Place(context.Background(), me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "short", Type: "market", Lots: 1, Stop: 76000, Target: 74000}); err != nil {
		t.Fatal(err)
	}
	r.at(73990) // ask 73995 ≤ 74000: target
	trades, err := r.st.JournalTrades(me, store.JournalQuery{})
	if err != nil || len(trades) != 1 {
		t.Fatalf("günlük: %v %v", trades, err)
	}
	j := trades[0]
	if j.Source != store.SourceDemo || j.Outcome != "target" || j.ExitPrice != 73995 || j.EntryPrice != 74995 || j.StopPrice != 76000 {
		t.Fatalf("günlük kaydı: %+v", j)
	}
	// The Journal sheet's account, risk and K/Z come with it: (76000 − 74995) × 1 risked, 1000 made.
	if j.Account != "Demo" || j.RiskUSD == nil || *j.RiskUSD != 1005 || j.PnL == nil || *j.PnL != 1000 {
		t.Fatalf("hesap/risk/K/Z: %q %v %v", j.Account, j.RiskUSD, j.PnL)
	}
	if r.balance(t) != 11000 {
		t.Fatalf("bakiye %v", r.balance(t))
	}
}

func TestPendingOrdersFillOnTheRightSide(t *testing.T) {
	r := newRig(t)
	r.at(75000)
	ctx := context.Background()
	// A buy limit above the market would fill at once: refused.
	if _, err := r.e.Place(ctx, me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "limit", Lots: 1, Price: 76000}); err == nil {
		t.Fatal("piyasanın üstündeki buy limit kabul edildi")
	}
	lim, err := r.e.Place(ctx, me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "limit", Lots: 1, Price: 74000, Stop: 73000})
	if err != nil {
		t.Fatal(err)
	}
	stp, err := r.e.Place(ctx, me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "short", Type: "stop", Lots: 1, Price: 73500})
	if err != nil {
		t.Fatal(err)
	}
	r.at(74100) // ask 74105: limit not yet
	if open, _ := r.st.DemoOpen(me); len(open) != 0 {
		t.Fatal("limit erken doldu")
	}
	r.at(73990) // ask 73995 ≤ 74000: the limit fills, better than its price
	open, _ := r.st.DemoOpen(me)
	if len(open) != 1 || open[0].Entry != 73995 || open[0].Side != "long" {
		t.Fatalf("açık: %+v", open)
	}
	r.at(73400) // bid 73395: the sell stop fills, and the long's stop at 73000 holds
	open, _ = r.st.DemoOpen(me)
	if len(open) != 2 {
		t.Fatalf("açık: %+v", open)
	}
	pending, _ := r.st.DemoPending(me)
	if len(pending) != 0 {
		t.Fatalf("bekleyen kaldı: %+v", pending)
	}
	_ = stp
	// A filled order can no longer be moved.
	if _, err := r.e.Move(me, lim.(store.DemoOrder).ID, 73000, 0, 0); !errors.Is(err, store.ErrDemoGone) {
		t.Fatalf("dolmuş emir taşındı: %v", err)
	}
}

func TestMovingAPendingOrder(t *testing.T) {
	r := newRig(t)
	r.at(75000)
	ctx := context.Background()
	got, err := r.e.Place(ctx, me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "limit", Lots: 1, Price: 74000})
	if err != nil {
		t.Fatal(err)
	}
	id := got.(store.DemoOrder).ID
	if _, err := r.e.Move(me, id, 75500, 0, 0); err == nil {
		t.Fatal("buy limit piyasanın üstüne taşındı")
	}
	if _, err := r.e.Move(me, id, 74500, 74600, 0); err == nil {
		t.Fatal("SL emir fiyatının üstünde kabul edildi")
	}
	o, err := r.e.Move(me, id, 74500, 74000, 76000)
	if err != nil || o.Price != 74500 {
		t.Fatalf("taşınamadı: %+v %v", o, err)
	}
	r.at(74600) // ask 74605, above the moved limit: it waits
	if open, _ := r.st.DemoOpen(me); len(open) != 0 {
		t.Fatal("erken doldu")
	}
	r.at(74490) // ask 74495 ≤ 74500
	open, _ := r.st.DemoOpen(me)
	if len(open) != 1 || open[0].Stop != 74000 || open[0].Target != 76000 {
		t.Fatalf("taşınan emir doğru dolmadı: %+v", open)
	}
}

func TestLevelsOnTheWrongSideAreRefused(t *testing.T) {
	r := newRig(t)
	r.at(75000)
	ctx := context.Background()
	for _, req := range []OrderRequest{
		{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 1, Stop: 76000},
		{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 1, Target: 74000},
		{Symbol: "binance:BTCUSDT", Side: "short", Type: "market", Lots: 1, Stop: 74000},
		{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 0},
	} {
		if _, err := r.e.Place(ctx, me, req); err == nil {
			t.Fatalf("kabul edildi: %+v", req)
		}
	}
	got, err := r.e.Place(ctx, me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 1})
	if err != nil {
		t.Fatal(err)
	}
	id := got.(store.DemoPosition).ID
	if _, err := r.e.Modify(me, id, 75100, 0); err == nil {
		t.Fatal("fiyatın üstüne SL kabul edildi")
	}
	if _, err := r.e.Modify("user:2", id, 74000, 0); !errors.Is(err, store.ErrDemoGone) {
		t.Fatalf("başkasının pozisyonu değişti: %v", err)
	}
	p, err := r.e.Modify(me, id, 74000, 80000)
	if err != nil || p.Stop != 74000 || p.Target != 80000 {
		t.Fatalf("değiştirilemedi: %+v %v", p, err)
	}
	// The moved stop is the one that triggers; the journal keeps none.
	r.at(73990)
	if open, _ := r.st.DemoOpen(me); len(open) != 0 {
		t.Fatal("taşınan stop çalışmadı")
	}
}

func TestStaleOrMissingPriceRefusesToDeal(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	if _, err := r.e.Place(ctx, me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 1}); err == nil {
		t.Fatal("fiyatsız emir doldu")
	}
	r.at(75000)
	r.now = r.now.Add(maxQuoteAge + time.Second)
	if _, err := r.e.Place(ctx, me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 1}); err == nil {
		t.Fatal("bayat fiyattan emir doldu")
	}
}

func TestCloseBooksOnceAndResetWaitsForIt(t *testing.T) {
	r := newRig(t)
	r.at(75000)
	ctx := context.Background()
	got, _ := r.e.Place(ctx, me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 1})
	id := got.(store.DemoPosition).ID
	if _, err := r.e.Reset(me, 5000); err == nil {
		t.Fatal("açık pozisyonla sıfırlandı")
	}
	r.at(75100)
	p, err := r.e.Close(me, id, 0)
	if err != nil || p.PnL != 90 { // 75095 − 75005
		t.Fatalf("kapanış: %+v %v", p, err)
	}
	if _, err := r.e.Close(me, id, 0); !errors.Is(err, store.ErrDemoGone) {
		t.Fatalf("ikinci kapanış: %v", err)
	}
	if _, err := r.st.CloseDemoPosition(me, id, 1, store.DemoHitSL, r.now, 0, 0); !errors.Is(err, store.ErrDemoGone) {
		t.Fatalf("kapalı pozisyon yeniden kapandı: %v", err)
	}
	if r.balance(t) != 10090 {
		t.Fatalf("bakiye %v", r.balance(t))
	}
	a, err := r.e.Reset(me, 5000)
	if err != nil || a.Balance != 5000 {
		t.Fatalf("sıfırlama: %+v %v", a, err)
	}
	if h, _ := r.st.DemoHistory(me, 10); len(h) != 0 {
		t.Fatal("geçmiş silinmedi")
	}
	if j, _ := r.st.JournalTrades(me, store.JournalQuery{}); len(j) != 1 {
		t.Fatal("günlük kaydı silindi")
	}
}

func TestLoadPicksUpWhatTheStoreHolds(t *testing.T) {
	r := newRig(t)
	r.at(75000)
	ctx := context.Background()
	if _, err := r.e.Place(ctx, me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 1, Stop: 74000}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.e.Place(ctx, me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "stop", Lots: 1, Price: 76000}); err != nil {
		t.Fatal(err)
	}
	// A restart: a fresh engine over the same store.
	e2 := New(r.st, nil, r.e.value)
	e2.now = r.e.now
	if err := e2.Load(); err != nil {
		t.Fatal(err)
	}
	e2.OnQuote("binance:BTCUSDT", Quote{Bid: 76100, Ask: 76110, At: r.now})
	e2.OnQuote("binance:BTCUSDT", Quote{Bid: 73900, Ask: 73910, At: r.now})
	open, _ := r.st.DemoOpen(me)
	hist, _ := r.st.DemoHistory(me, 10)
	if len(open) != 1 || len(hist) != 1 {
		t.Fatalf("açık %d, kapanan %d", len(open), len(hist))
	}
}

func TestExcursionsReachTheJournal(t *testing.T) {
	r := newRig(t)
	r.at(75000)
	ctx := context.Background()
	if _, err := r.e.Place(ctx, me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 1, Stop: 74000}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.e.Place(ctx, me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "short", Type: "market", Lots: 1}); err != nil {
		t.Fatal(err)
	}
	r.at(75500) // long's bid 75495 best, short's ask 75505 worst
	r.at(74600) // long's bid 74595 worst, short's ask 74605 best
	r.at(75200)
	open, _ := r.st.DemoOpen(me)
	for _, p := range open {
		if _, err := r.e.Close(me, p.ID, 0); err != nil {
			t.Fatal(err)
		}
	}
	trades, _ := r.st.JournalTrades(me, store.JournalQuery{})
	if len(trades) != 2 {
		t.Fatalf("günlük: %+v", trades)
	}
	for _, j := range trades {
		want := [2]float64{74595, 75495} // long: worst bid, best bid
		if j.Side == "short" {
			want = [2]float64{75505, 74605} // short: worst ask, best ask
		}
		if j.MAEPrice != want[0] || j.MFEPrice != want[1] {
			t.Fatalf("%s MAE/MFE %v/%v, %v bekleniyordu", j.Side, j.MAEPrice, j.MFEPrice, want)
		}
	}
}

func TestFlushKeepsExcursionsOverARestart(t *testing.T) {
	r := newRig(t)
	r.at(75000)
	got, err := r.e.Place(context.Background(), me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 1})
	if err != nil {
		t.Fatal(err)
	}
	id := got.(store.DemoPosition).ID
	r.at(76000) // bid 75995
	r.e.Flush()
	// A restart: a fresh engine over the same store.
	e2 := New(r.st, nil, r.e.value)
	e2.now = r.e.now
	if err := e2.Load(); err != nil {
		t.Fatal(err)
	}
	e2.OnQuote("binance:BTCUSDT", Quote{Bid: 74900, Ask: 74910, At: r.now})
	p, err := e2.Close(me, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	if p.MFE != 75995 || p.MAE != 74900 {
		t.Fatalf("yeniden başlatma sonrası MAE/MFE %v/%v", p.MAE, p.MFE)
	}
}

func TestPartialCloseBooksAtOnceAndTheJournalAverages(t *testing.T) {
	r := newRig(t)
	r.at(75000)
	ctx := context.Background()
	got, err := r.e.Place(ctx, me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 1, Stop: 74005})
	if err != nil {
		t.Fatal(err)
	}
	id := got.(store.DemoPosition).ID
	if _, err := r.e.Close(me, id, -1); err == nil {
		t.Fatal("negatif lot kabul edildi")
	}
	r.at(75100) // bid 75095
	p, err := r.e.Close(me, id, 0.4)
	if err != nil {
		t.Fatal(err)
	}
	// (75095 − 75005) × 0.4 = 36, booked now.
	if math.Abs(p.Lots-0.6) > 1e-9 || p.Realized != 36 || math.Abs(r.balance(t)-10036) > 1e-6 {
		t.Fatalf("kısmi: %+v bakiye %v", p, r.balance(t))
	}
	if open, _ := r.st.DemoOpen(me); len(open) != 1 || math.Abs(open[0].Lots-0.6) > 1e-9 {
		t.Fatalf("açık kalan: %+v", open)
	}
	if j, _ := r.st.JournalTrades(me, store.JournalQuery{}); j[0].Outcome != "open" {
		t.Fatalf("günlük erken kapandı: %+v", j[0])
	}
	r.at(75200)                       // bid 75195: the rest, (75195 − 75005) × 0.6 = 114
	done, err := r.e.Close(me, id, 5) // more than is open closes what is open
	if err != nil {
		t.Fatal(err)
	}
	// Average exit 0.4 × 75095 + 0.6 × 75195 = 75155; 150 in all, as one lot
	// from 75005 to 75155 makes.
	if done.Lots != 1 || math.Abs(done.Exit-75155) > 1e-6 || done.PnL != 150 || math.Abs(r.balance(t)-10150) > 1e-6 {
		t.Fatalf("son kapanış: %+v bakiye %v", done, r.balance(t))
	}
	j, _ := r.st.JournalTrades(me, store.JournalQuery{})
	if math.Abs(j[0].ExitPrice-75155) > 1e-6 || j[0].PnL == nil || *j[0].PnL != 150 || j[0].Lots != 1 {
		t.Fatalf("günlük: %+v", j[0])
	}
}

// Everything open in the demo goes at its price now. A market that is shut keeps
// its own, and says so.
func TestCloseAll(t *testing.T) {
	r := newRig(t)
	const eur = "yahoo:EURUSD=X"
	r.at(75000)
	r.e.OnQuote(eur, Quote{Bid: 1.1, Ask: 1.1, At: r.now})
	for _, o := range []OrderRequest{
		{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 0.1},
		{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 0.2},
		{Symbol: eur, Side: "short", Type: "market", Lots: 1},
	} {
		if _, err := r.e.Place(context.Background(), me, o); err != nil {
			t.Fatal(err)
		}
	}
	a, err := r.st.DemoAccountOf(me)
	if err != nil {
		t.Fatal(err)
	}
	r.at(75100)
	r.e.OnQuote(eur, Quote{Bid: 1.1, Ask: 1.1, At: r.now, Closed: true})
	if done, left, _, err := r.e.CloseAll("user:2", a.ID); err != nil || len(done)+len(left) != 0 {
		t.Fatalf("başkasının demosu: %v %v %v", done, left, err)
	}
	done, left, booked, err := r.e.CloseAll(me, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	// (75095 − 75005) × 0.3 = 27
	if len(done) != 2 || math.Abs(booked-27) > 1e-6 || math.Abs(r.balance(t)-10027) > 1e-6 {
		t.Fatalf("kapanan %d, deftere %v, bakiye %v", len(done), booked, r.balance(t))
	}
	if len(left) != 1 || left[0].Symbol != eur {
		t.Fatalf("açık kalan: %+v", left)
	}
	if open, _ := r.st.DemoOpen(me); len(open) != 1 || open[0].Symbol != eur {
		t.Fatalf("depoda açık: %+v", open)
	}
}

func TestStopAfterAPartialCloseTakesTheRest(t *testing.T) {
	r := newRig(t)
	r.at(75000)
	got, err := r.e.Place(context.Background(), me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "short", Type: "market", Lots: 2, Stop: 76000})
	if err != nil {
		t.Fatal(err)
	}
	id := got.(store.DemoPosition).ID
	r.at(74000) // ask 74005: one lot off at +990
	if _, err := r.e.Close(me, id, 1); err != nil {
		t.Fatal(err)
	}
	r.at(76000) // ask 76005 through the stop: −1010 on the other lot
	hist, _ := r.st.DemoHistory(me, 10)
	if len(hist) != 1 || hist[0].Lots != 2 || hist[0].PnL != -20 || hist[0].Outcome != store.DemoHitSL {
		t.Fatalf("geçmiş: %+v", hist)
	}
	if math.Abs(r.balance(t)-9980) > 1e-6 {
		t.Fatalf("bakiye %v", r.balance(t))
	}
}

// TestForgetDropsOneOwner: a deleted account's orders and positions leave
// memory too; another's on the same symbol stay and still work.
func TestForgetDropsOneOwner(t *testing.T) {
	r := newRig(t)
	const other = "user:2"
	if _, err := r.st.ResetDemo(other, 10000, t0); err != nil {
		t.Fatal(err)
	}
	r.at(75000)
	for _, who := range []string{me, other} {
		for _, o := range []OrderRequest{
			{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 0.1, Stop: 74000, Target: 77000},
			{Symbol: "binance:BTCUSDT", Side: "long", Type: "limit", Price: 73000, Lots: 0.1, Stop: 72000, Target: 76000},
		} {
			if _, err := r.e.Place(context.Background(), who, o); err != nil {
				t.Fatal(err)
			}
		}
	}
	r.e.Forget(me)
	if n := len(r.e.open["binance:BTCUSDT"]); n != 1 || r.e.open["binance:BTCUSDT"][0].Owner != other {
		t.Fatalf("açık pozisyonlar: %+v", r.e.open)
	}
	if n := len(r.e.orders["binance:BTCUSDT"]); n != 1 || r.e.orders["binance:BTCUSDT"][0].Owner != other {
		t.Fatalf("bekleyen emirler: %+v", r.e.orders)
	}
	r.at(77100)
	if a, _ := r.st.DemoAccountOf(other); a.Balance <= 10000 {
		t.Fatalf("öteki hesabın TP'si işlemedi: %v", a.Balance)
	}
}

// A lot pays its firm to be opened and closed. The position is down by that
// much from the start, and the balance, the journal and a part closed early
// all have it taken off.
func TestCommission(t *testing.T) {
	r := newRig(t)
	r.e.Charge(func(owner string, _ int64, symbol string, value float64) float64 {
		if owner != me || symbol != "binance:BTCUSDT" {
			t.Errorf("asked for %s %s", owner, symbol)
		}
		return 2 + value*0.01 // $2 a lot and 1% of what it is worth
	})
	r.at(100)
	got, err := r.e.Place(context.Background(), me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 4})
	if err != nil {
		t.Fatal(err)
	}
	p := got.(store.DemoPosition)
	if want := 2 + p.Entry*0.01; math.Abs(p.Fee-want) > 1e-9 {
		t.Fatalf("fee a lot %v, want %v", p.Fee, want)
	}
	if want := -4 * p.Fee; math.Abs(p.PnLAt(p.Entry, r.now)-want) > 1e-9 {
		t.Errorf("at its entry it makes %v, want %v", p.PnLAt(p.Entry, r.now), want)
	}
	r.at(200)
	part, err := r.e.Close(me, p.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	exit := part.ClosedSum
	if want := exit - p.Entry - p.Fee; math.Abs(part.Realized-want) > 0.005 {
		t.Errorf("one lot of four made %v, want %v", part.Realized, want)
	}
	done, err := r.e.Close(me, p.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := 4 * (exit - p.Entry - p.Fee)
	if math.Abs(done.PnL-want) > 0.02 || done.Fee != p.Fee {
		t.Errorf("made %v at fee %v, want %v at %v", done.PnL, done.Fee, want, p.Fee)
	}
	a, _ := r.st.DemoAccountOf(me)
	if math.Abs(a.Balance-10000-want) > 0.02 {
		t.Errorf("balance %v, want %v", a.Balance, 10000+want)
	}
	trades, _ := r.st.JournalTrades(me, store.JournalQuery{})
	if len(trades) != 1 || trades[0].PnL == nil || math.Abs(*trades[0].PnL-done.PnL) > 0.005 {
		t.Errorf("the journal says %+v", trades)
	}
	// An order that fills later pays too.
	if _, err := r.e.Place(context.Background(), me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "limit", Lots: 1, Price: 150}); err != nil {
		t.Fatal(err)
	}
	r.at(140)
	open, _ := r.st.DemoOpen(me)
	if len(open) != 1 || !(open[0].Fee > 2) {
		t.Errorf("the filled order: %+v", open)
	}
}

// Over the weekend gold's perpetual trades on while its market is shut: no stop,
// target or order is reached by it, nothing is dealt, and what is open is worth
// what it was on Friday. Monday's first price finds it all as it was left, and
// closes what it jumped over.
func TestTheWeekendMovesNothing(t *testing.T) {
	const gold = "binancef:XAUUSDT"
	r := newRig(t)
	quote := func(mid float64) { r.e.OnQuote(gold, Quote{Bid: mid - 1, Ask: mid + 1, At: r.now}) }
	weekend := func(price float64) {
		r.now = r.now.Add(12 * time.Hour)
		q, ok := quoteOf(live.Quote{Symbol: gold, Price: price, Closed: true, Market: 3640, Received: r.now})
		if !ok || !q.Closed {
			t.Fatalf("hafta sonu fiyatı: %+v %v", q, ok)
		}
		r.e.OnQuote(gold, q)
	}
	ctx := context.Background()
	quote(3640)
	got, err := r.e.Place(ctx, me, OrderRequest{Symbol: gold, Side: "long", Type: "market", Lots: 1, Stop: 3620, Target: 3660})
	if err != nil {
		t.Fatal(err)
	}
	long := got.(store.DemoPosition)
	if _, err := r.e.Place(ctx, me, OrderRequest{Symbol: gold, Side: "long", Type: "limit", Lots: 1, Price: 3630}); err != nil {
		t.Fatal(err)
	}

	weekend(3600) // through the stop and the limit
	weekend(3700) // through the target
	open, _ := r.st.DemoOpen(me)
	pending, _ := r.st.DemoPending(me)
	if len(open) != 1 || open[0].Stop != 3620 || len(pending) != 1 {
		t.Fatalf("hafta sonu bir şey oldu: %d pozisyon, %d emir", len(open), len(pending))
	}
	if q, ok := r.e.Quote(gold); !ok || q.closeAt("long") != 3640 {
		t.Errorf("değeri cumanın kapanışı değil: %+v %v", q, ok)
	}
	if _, err := r.e.Place(ctx, me, OrderRequest{Symbol: gold, Side: "short", Type: "market", Lots: 1}); !errors.Is(err, errShut) {
		t.Errorf("piyasa emri: %v", err)
	}
	if _, err := r.e.Close(me, long.ID, 0); !errors.Is(err, errShut) {
		t.Errorf("kapatma: %v", err)
	}
	// What waits for Monday can be prepared and changed.
	if _, err := r.e.Place(ctx, me, OrderRequest{Symbol: gold, Side: "short", Type: "limit", Lots: 1, Price: 3650}); err != nil {
		t.Errorf("limit emri: %v", err)
	}
	if got, err := r.e.Place(ctx, me, OrderRequest{Symbol: gold, Side: "long", Type: "limit", Lots: 1, Price: 3640}); err != nil {
		t.Errorf("kapanış fiyatından limit: %v", err)
	} else if err := r.e.Cancel(me, got.(store.DemoOrder).ID); err != nil {
		t.Error(err)
	}
	if _, err := r.e.Place(ctx, me, OrderRequest{Symbol: gold, Side: "long", Type: "limit", Lots: 1, Price: 3641}); err == nil {
		t.Error("piyasanın üstünde alış limiti kabul edildi")
	}
	if _, err := r.e.Modify(me, long.ID, 3625, 3670); err != nil {
		t.Errorf("stop taşıma: %v", err)
	}

	r.now = r.now.Add(24 * time.Hour)
	quote(3610) // the open jumps the stop: closed where it stands
	open, _ = r.st.DemoOpen(me)
	for _, p := range open {
		if p.ID == long.ID {
			t.Fatal("açılışın atladığı stop kapanmadı")
		}
	}
	hist, _ := r.st.DemoHistory(me, 5)
	i := slices.IndexFunc(hist, func(p store.DemoPosition) bool { return p.ID == long.ID })
	if i < 0 || hist[i].Outcome != store.DemoHitSL || hist[i].Exit != 3609 {
		t.Fatalf("açılışta kapanan: %+v", hist)
	}
}

// On a holiday the answer says the date the market opens on; over a weekend it
// is Sunday, as always.
func TestAHolidaySaysWhenItOpens(t *testing.T) {
	const gold = "binancef:XAUUSDT"
	r := newRig(t)
	r.e.OnQuote(gold, Quote{Bid: 3639, Ask: 3641, At: r.now})
	ctx := context.Background()
	got, err := r.e.Place(ctx, me, OrderRequest{Symbol: gold, Side: "long", Type: "market", Lots: 1})
	if err != nil {
		t.Fatal(err)
	}
	opens, _ := keylevels.BrokerOpens(time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC))
	q, ok := quoteOf(live.Quote{Symbol: gold, Price: 3700, Closed: true, Opens: opens, Market: 3640, Received: r.now})
	if !ok {
		t.Fatalf("a closed market's quote: %+v", q)
	}
	r.e.OnQuote(gold, q)
	const want = "piyasa kapalı; 27.12.2026 günü 17:00'de (New York) açılır"
	if _, err := r.e.Place(ctx, me, OrderRequest{Symbol: gold, Side: "short", Type: "market", Lots: 1}); err == nil || err.Error() != want {
		t.Errorf("a market order: %v", err)
	}
	if _, err := r.e.Close(me, got.(store.DemoPosition).ID, 0); err == nil || err.Error() != want {
		t.Errorf("closing: %v", err)
	}
	if err := (Quote{Closed: true}).shut(); !errors.Is(err, errShut) {
		t.Errorf("a weekend: %v", err)
	}
}
