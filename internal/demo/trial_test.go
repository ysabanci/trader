package demo

import (
	"context"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"trader/internal/market"
	"trader/internal/prop"
	"trader/internal/store"
)

// rules is a 10,000 $ evaluation: 5% a day, 10% in all, 10% to make.
func rules(change func(*prop.Profile)) *prop.Profile {
	p := prop.Profile{Name: "Firma 10K · Faz 1", Firm: "Firma", Program: "2 aşama", Phase: "Faz 1", InitialBalance: 10000, Currency: "USD",
		ProfitTargetPct: 10, DailyLossPct: 5, MaxLossPct: 10, MaxLossMode: prop.Static, ResetZone: "UTC"}
	if change != nil {
		change(&p)
	}
	return &p
}

func (r *rig) trial(t *testing.T, change func(*prop.Profile)) store.DemoAccount {
	t.Helper()
	a, err := r.e.Start(store.DemoAccount{Owner: me, Name: "Firma 10K · Faz 1", Start: 10000, Rules: rules(change)})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (r *rig) deal(t *testing.T, o OrderRequest) store.DemoPosition {
	t.Helper()
	if o.Symbol == "" {
		o.Symbol = "binance:BTCUSDT"
	}
	o.Type = "market"
	got, err := r.e.Place(context.Background(), me, o)
	if err != nil {
		t.Fatal(err)
	}
	return got.(store.DemoPosition)
}

func (r *rig) refused(t *testing.T, want string) {
	t.Helper()
	_, err := r.e.Place(context.Background(), me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 0.01})
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("işlem reddi %v, %q bekleniyordu", err, want)
	}
}

func (r *rig) demo(t *testing.T, id int64) store.DemoAccount {
	t.Helper()
	a, err := r.st.Demo(me, id)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// A demo that goes through its day's limit has failed: what is open closes at
// that price, the orders go, no trade is taken, and the last message says so.
func TestTrialFailsOnTheDaysLimit(t *testing.T) {
	r := newRig(t)
	a := r.trial(t, nil)
	r.at(75000)
	r.deal(t, OrderRequest{Side: "long", Lots: 1}) // at 75005
	if _, err := r.e.Place(context.Background(), me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "limit", Lots: 1, Price: 70000}); err != nil {
		t.Fatal(err)
	}
	r.at(74520) // −490: 98% of the 500 $
	if got := r.demo(t, a.ID); got.State != store.DemoRunning {
		t.Fatalf("erken bitti: %+v", got)
	}
	r.at(74500) // bid 74495: −510
	got := r.demo(t, a.ID)
	if got.State != store.DemoFailed || got.Reason != store.DemoDailyLoss || got.Balance != 9490 || got.Ended == nil || got.WorstDay != 1 {
		t.Fatalf("biten demo: %+v", got)
	}
	if open, _ := r.st.DemoOpen(me); len(open) != 0 {
		t.Fatalf("açık kaldı: %+v", open)
	}
	if pending, _ := r.st.DemoPending(me); len(pending) != 0 {
		t.Fatalf("emir kaldı: %+v", pending)
	}
	if last := r.told[len(r.told)-1]; last != "⛔ Firma 10K · Faz 1 kaldı: günlük zarar limiti doldu · −510.00$" {
		t.Fatalf("mesaj %q", last)
	}
	r.refused(t, "yeni demo başlat")
	r.at(60000) // and nothing more happens to it
	if again := r.demo(t, a.ID); again.Balance != 9490 {
		t.Fatalf("bitmiş demonun bakiyesi oynadı: %v", again.Balance)
	}
}

// The phase is passed once the profit is booked with nothing left open, and
// not before its trading days are done.
func TestTrialPassesWithTheTargetAndTheDays(t *testing.T) {
	r := newRig(t)
	a := r.trial(t, func(p *prop.Profile) { p.MinTradingDays = 2 })
	r.at(75000)
	p := r.deal(t, OrderRequest{Side: "long", Lots: 1})
	r.at(76010) // bid 76005: +1,000 on paper
	if got := r.demo(t, a.ID); got.State != store.DemoRunning {
		t.Fatalf("açık pozisyonla geçti: %+v", got)
	}
	if _, err := r.e.Close(me, p.ID, 0); err != nil {
		t.Fatal(err)
	}
	if got := r.demo(t, a.ID); got.State != store.DemoRunning || got.Balance != 11000 {
		t.Fatalf("tek işlem günüyle bitti: %+v", got)
	}
	r.now = r.now.Add(24 * time.Hour)
	r.at(76010)
	q := r.deal(t, OrderRequest{Side: "long", Lots: 0.01}) // the second day; it costs the spread
	r.at(76030)
	if _, err := r.e.Close(me, q.ID, 0); err != nil {
		t.Fatal(err)
	}
	got := r.demo(t, a.ID)
	if got.State != store.DemoPassed || got.Reason != "" {
		t.Fatalf("geçmedi: %+v", got)
	}
	if last := r.told[len(r.told)-1]; last != "🏁 Firma 10K · Faz 1 geçti: +1000.10$ · 2 işlem günü" {
		t.Fatalf("mesaj %q", last)
	}
	r.refused(t, "hedefini geçti")
}

// A balance built up from cents that comes out a hair under the target is on
// it all the same.
func TestTargetForgivesAHair(t *testing.T) {
	p := rules(nil)
	b := 10000.0
	for range 10 {
		b += 33.33
	}
	b += 666.70
	if !p.TargetMet(b) || p.TargetMet(10999.99) || !p.TargetMet(11000) {
		t.Fatalf("hedef: %.12f", b)
	}
}

// A loss taken by the first price of a new day belongs to that day, whose limit
// hangs from what the demo held before it.
func TestTheDayOpensBeforeItsFirstClose(t *testing.T) {
	r := newRig(t)
	a := r.trial(t, nil)
	r.at(75000)
	r.deal(t, OrderRequest{Side: "long", Lots: 1, Stop: 74900}) // stop −105
	r.now = r.now.Add(12 * time.Hour)                           // past midnight
	r.at(74605)                                                 // bid 74600: −405 through the stop
	got, day, _, ok := r.e.Standing(a.ID)
	if !ok || got.DayStart != 10000 || got.Balance != 9595 || *day != 9500 {
		t.Fatalf("yeni gün: başlangıç %v, bakiye %v, taban %v", got.DayStart, got.Balance, *day)
	}
	r.deal(t, OrderRequest{Side: "long", Lots: 1}) // at 74610
	r.at(74500)                                    // −115 on 9,595: 9,480
	if end := r.demo(t, a.ID); end.State != store.DemoFailed || end.Reason != store.DemoDailyLoss {
		t.Fatalf("günün iki zararı birlikte limiti aşmadı: %+v", end)
	}
}

// Where the firm goes by the better of the two, the day's limit hangs from the
// equity the day began with.
func TestTheDayCanOpenFromTheEquity(t *testing.T) {
	r := newRig(t)
	a, err := r.e.Start(store.DemoAccount{Owner: me, Name: "F", Start: 10000, Rules: rules(nil), DayHigher: true})
	if err != nil {
		t.Fatal(err)
	}
	r.at(75000)
	r.deal(t, OrderRequest{Side: "long", Lots: 1})
	r.at(75410) // bid 75405: +400
	r.now = r.now.Add(12 * time.Hour)
	r.at(75310) // the day opens with the 400 it had, not the 300 this price leaves
	if got, day, _, _ := r.e.Standing(a.ID); got.DayStart != 10400 || *day != 9900 {
		t.Fatalf("gün başı %v, taban %v", got.DayStart, *day)
	}
}

// A firm that only stops the day closes what is open and takes trades again
// with the next one.
func TestTrialPausesForTheDay(t *testing.T) {
	r := newRig(t)
	a := r.trial(t, func(p *prop.Profile) { p.DailyPauses = true })
	r.at(75000)
	r.deal(t, OrderRequest{Side: "long", Lots: 1})
	r.at(74400)
	if got := r.demo(t, a.ID); got.State != store.DemoRunning || got.Balance != 9390 {
		t.Fatalf("duran demo: %+v", got)
	}
	if last := r.told[len(r.told)-1]; !strings.HasPrefix(last, "⏸ Firma 10K · Faz 1 bugünlük durdu") {
		t.Fatalf("mesaj %q", last)
	}
	r.refused(t, "07.11 03:00 itibarıyla")
	r.now = time.Date(2026, 11, 7, 0, 0, 1, 0, time.UTC)
	r.at(74400)
	r.deal(t, OrderRequest{Side: "long", Lots: 0.1})
	if got, _, _, _ := r.e.Standing(a.ID); got.DayStart != 9390 || got.Paused != "" {
		t.Fatalf("yeni gün: %+v", got)
	}
}

// A trailing floor follows the best equity, and a restart keeps it.
func TestTrailingFloorFollowsAndSurvivesARestart(t *testing.T) {
	r := newRig(t)
	a := r.trial(t, func(p *prop.Profile) { p.MaxLossMode, p.DailyLossPct, p.MaxLossPct = prop.TrailingLive, 0, 5 })
	r.at(75000)
	r.deal(t, OrderRequest{Side: "long", Lots: 1})
	r.at(75610) // +600: the floor is at 10,100
	r.e.Flush()

	e := New(r.st, nil, r.e.value)
	e.now = func() time.Time { return r.now }
	if err := e.Load(); err != nil {
		t.Fatal(err)
	}
	if _, day, most, ok := e.Standing(a.ID); !ok || day != nil || *most != 10100 {
		t.Fatalf("yeniden başlayınca taban: %v %v", day, most)
	}
	e.OnQuote("binance:BTCUSDT", Quote{Bid: 75106, Ask: 75116, At: r.now}) // +101
	if got := r.demo(t, a.ID); got.State != store.DemoRunning {
		t.Fatalf("tabanın üstünde bitti: %+v", got)
	}
	e.OnQuote("binance:BTCUSDT", Quote{Bid: 75104, Ask: 75114, At: r.now}) // +99
	if got := r.demo(t, a.ID); got.State != store.DemoFailed || got.Reason != store.DemoMaxLoss || got.Balance != 10099 {
		t.Fatalf("izleyen tabanın altında: %+v", got)
	}
}

// A run that stopped between a close and its verdict has it given by the next.
func TestAVerdictLeftOpenIsGivenAtTheStart(t *testing.T) {
	r := newRig(t)
	a := r.trial(t, nil)
	r.at(75000)
	p := r.deal(t, OrderRequest{Side: "long", Lots: 1})
	if _, err := r.st.CloseDemoPosition(me, p.ID, 76100, store.DemoClosed, r.now, 0, 0); err != nil { // booked, and then nothing
		t.Fatal(err)
	}
	e := New(r.st, nil, r.e.value)
	e.now = func() time.Time { return r.now }
	if err := e.Load(); err != nil {
		t.Fatal(err)
	}
	e.review()
	if got := r.demo(t, a.ID); got.State != store.DemoPassed || got.Balance != 11095 {
		t.Fatalf("yarım kalan geçiş: %+v", got)
	}
}

// Demos side by side answer each for its own: one failing leaves the other's
// trades alone, and the profit of one does not hold the other up.
func TestTrialsDoNotShareAFate(t *testing.T) {
	r := newRig(t)
	one, two := r.trial(t, nil), r.trial(t, nil)
	r.at(75000)
	r.deal(t, OrderRequest{Demo: one.ID, Side: "long", Lots: 1})
	r.deal(t, OrderRequest{Demo: two.ID, Side: "short", Lots: 1})
	r.at(74400)
	if a, b := r.demo(t, one.ID), r.demo(t, two.ID); a.State != store.DemoFailed || b.State != store.DemoRunning || b.Balance != 10000 {
		t.Fatalf("%+v\n%+v", a, b)
	}
	open, _ := r.st.DemoOpen(me)
	if len(open) != 1 || open[0].DemoID != two.ID {
		t.Fatalf("açık: %+v", open)
	}
	if got, _ := r.st.JournalTrades(me, store.JournalQuery{}); len(got) != 2 || got[0].Account == got[1].Account {
		t.Fatalf("Journal hesapları ayrılmadı: %+v", got)
	}
}

// A wick no sample saw breaks a limit, at the price where the floor was met.
func TestAWickFailsATrial(t *testing.T) {
	r := newRig(t)
	a := r.trial(t, nil)
	r.at(75000)
	r.deal(t, OrderRequest{Side: "short", Lots: 1}) // at 74995
	r.now = r.now.Add(2 * time.Minute)
	r.e.onBar("binance:BTCUSDT", market.Candle{Time: t0.Add(time.Minute), Open: 75000, High: 75800, Low: 74990, Close: 75010})
	got := r.demo(t, a.ID)
	if got.State != store.DemoFailed || math.Abs(got.Balance-9500) > 0.01 {
		t.Fatalf("fitil: %+v", got)
	}
	if hist, _ := r.st.DemoTradesOf(a.ID); len(hist) != 1 || math.Abs(hist[0].Exit-75495) > 1e-6 {
		t.Fatalf("çıkış: %+v", hist)
	}
	if last := r.told[len(r.told)-1]; !strings.HasSuffix(last, "18:01 mumunda") {
		t.Fatalf("mesaj %q", last)
	}
}

// What a candle cannot tell is not held against a demo: another symbol was
// open, the balance or a trailing peak moved since it began, or it is from the
// day before.
func TestAWickIsNotAGuess(t *testing.T) {
	deep := func(at time.Time) market.Candle {
		return market.Candle{Time: at, Open: 75000, High: 75010, Low: 73000, Close: 75000}
	}
	t.Run("başka sembol", func(t *testing.T) {
		r := newRig(t)
		a := r.trial(t, nil)
		r.at(75000)
		r.e.OnQuote("binance:ETHUSDT", Quote{Bid: 3000, Ask: 3001, At: r.now})
		r.deal(t, OrderRequest{Side: "long", Lots: 1})
		r.deal(t, OrderRequest{Symbol: "binance:ETHUSDT", Side: "long", Lots: 1})
		r.now = r.now.Add(2 * time.Minute)
		r.e.onBar("binance:BTCUSDT", deep(t0.Add(time.Minute)))
		if got := r.demo(t, a.ID); got.State != store.DemoRunning {
			t.Fatalf("tahminle kaldı: %+v", got)
		}
	})
	t.Run("zirve sonradan yükseldi", func(t *testing.T) {
		r := newRig(t)
		a := r.trial(t, func(p *prop.Profile) { p.MaxLossMode, p.DailyLossPct, p.MaxLossPct = prop.TrailingLive, 0, 5 })
		r.at(75000)
		r.deal(t, OrderRequest{Side: "long", Lots: 1})
		r.now = t0.Add(time.Minute + 50*time.Second)
		r.at(75610) // the floor climbs to 10,100 late in the minute
		r.now = t0.Add(2 * time.Minute)
		r.e.onBar("binance:BTCUSDT", market.Candle{Time: t0.Add(time.Minute), Open: 75000, High: 75615, Low: 74990, Close: 75610})
		if got := r.demo(t, a.ID); got.State != store.DemoRunning {
			t.Fatalf("mumun başındaki fiyat sonraki tabana vuruldu: %+v", got)
		}
	})
	t.Run("dünün mumu", func(t *testing.T) {
		r := newRig(t)
		a := r.trial(t, nil)
		r.at(75000)
		r.deal(t, OrderRequest{Side: "long", Lots: 1})
		r.now = time.Date(2026, 11, 7, 0, 0, 1, 0, time.UTC)
		r.at(75000)
		r.e.onBar("binance:BTCUSDT", deep(time.Date(2026, 11, 6, 23, 59, 0, 0, time.UTC)))
		if got := r.demo(t, a.ID); got.State != store.DemoRunning {
			t.Fatalf("dünün mumu bugünün limitine vuruldu: %+v", got)
		}
	})
}

// Closes, prices and the page's reads arrive together; none of them may see a
// demo between a position gone and its result booked. ETH stands 600 down while
// BTC's 200 is taken: with the 200 the demo is 100 above its floor, and without
// it 100 below.
func TestTrialIsNeverJudgedHalfway(t *testing.T) {
	r := newRig(t)
	a := r.trial(t, func(p *prop.Profile) { p.ProfitTargetPct = 0 })
	var mu sync.Mutex
	eth := 3000.0
	quote := func() { r.e.OnQuote("binance:ETHUSDT", Quote{Bid: eth, Ask: eth, At: t0}) }
	setETH := func(v float64) {
		mu.Lock()
		defer mu.Unlock()
		eth = v
		quote()
	}
	r.at(75000)
	setETH(3000)
	r.deal(t, OrderRequest{Symbol: "binance:ETHUSDT", Side: "long", Lots: 1})
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
				mu.Lock()
				quote()
				mu.Unlock()
				r.e.Standing(a.ID)
			}
		}
	}()
	round := func(side string, to float64) {
		r.at(75000)
		p := r.deal(t, OrderRequest{Side: side, Lots: 1})
		r.at(to)
		if side == "long" {
			setETH(2400)
		}
		if _, err := r.e.Close(me, p.ID, 0); err != nil {
			t.Fatal(err)
		}
		setETH(3000)
	}
	for range 40 {
		round("long", 75210)  // in at 75005, out at 75205
		round("short", 75190) // in at 74995, out at 75195
	}
	close(stop)
	<-done
	if got := r.demo(t, a.ID); got.State != store.DemoRunning || got.Balance != 10000 {
		t.Fatalf("yarım hesapla yargılandı: %+v", got)
	}
}
