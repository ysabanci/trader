package demo

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	p, err := r.e.Close(me, id)
	if err != nil || p.PnL != 90 { // 75095 − 75005
		t.Fatalf("kapanış: %+v %v", p, err)
	}
	if _, err := r.e.Close(me, id); !errors.Is(err, store.ErrDemoGone) {
		t.Fatalf("ikinci kapanış: %v", err)
	}
	if _, err := r.st.CloseDemoPosition(me, id, 1, store.DemoHitSL, r.now); !errors.Is(err, store.ErrDemoGone) {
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
