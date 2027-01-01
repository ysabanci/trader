package store

import (
	"errors"
	"strings"
	"testing"
	"time"

	"trader/internal/journal"
	"trader/internal/prop"
)

func ftmo() *prop.Profile {
	return &prop.Profile{Name: "FTMO 2-Step 100K · Faz 1", Firm: "FTMO", Program: "2-Step", Phase: "Faz 1", InitialBalance: 100000, Currency: "USD",
		ProfitTargetPct: 10, DailyLossPct: 5, MaxLossPct: 10, MaxLossMode: prop.Static, ResetZone: "Europe/Prague", MinTradingDays: 4}
}

// Demos run side by side, each with a balance, trades and an end of its own;
// the one picked last is the one before its owner.
func TestDemosSideBySide(t *testing.T) {
	s := open(t)
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	free, err := s.ResetDemo("user:1", 50000, now)
	if err != nil {
		t.Fatal(err)
	}
	ruled, err := s.StartDemo(DemoAccount{Owner: "user:1", Name: ftmo().Name, Start: 100000, Rules: ftmo(), Price: 540, PriceCurrency: "EUR"}, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.StartDemo(DemoAccount{Owner: "user:1", Name: ftmo().Name, Start: 100000, Rules: ftmo()}, now.Add(2*time.Minute))
	if err != nil || again.Name != ftmo().Name+" #2" {
		t.Fatalf("ikinci deneme %q (%v)", again.Name, err)
	}
	if got, _ := s.DemoAccountOf("user:1"); got.ID != again.ID {
		t.Fatalf("önde %d, son başlayan %d bekleniyordu", got.ID, again.ID)
	}
	if err := s.PickDemo("user:1", ruled.ID, now.Add(3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	got, err := s.DemoAccountOf("user:1")
	if err != nil || got.ID != ruled.ID || got.Rules == nil || got.Rules.DailyLossPct != 5 || got.Price != 540 || got.Balance != 100000 ||
		got.Picked.UnixMilli() != now.Add(3*time.Minute).UnixMilli() {
		t.Fatalf("seçilen demo: %+v (%v)", got, err)
	}
	if err := s.PickDemo("user:2", ruled.ID, now); !errors.Is(err, ErrNoDemo) {
		t.Fatalf("başkasının demosu seçilebildi: %v", err)
	}

	// A trade moves the balance of its own demo and no other.
	p, err := s.OpenDemoPosition(DemoPosition{Owner: "user:1", DemoID: ruled.ID, Symbol: "X", Side: "long", Lots: 1, Entry: 100, EntryTime: now, Contract: 1, Rate: 1}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.EndDemo(ruled.ID, DemoFailed, DemoDailyLoss, now); err == nil {
		t.Fatal("açık pozisyonu olan demo bitirilebildi")
	}
	if _, err := s.CloseDemoPosition("user:1", p.ID, 350, DemoClosed, now.Add(time.Hour), 0, 0); err != nil {
		t.Fatal(err)
	}
	balances := map[int64]float64{}
	list, _ := s.Demos("user:1")
	for _, a := range list {
		balances[a.ID] = a.Balance
	}
	if balances[ruled.ID] != 100250 || balances[free.ID] != 50000 || balances[again.ID] != 100000 {
		t.Fatalf("bakiyeler %v", balances)
	}
	if trades, _ := s.JournalTrades("user:1", JournalQuery{}); len(trades) != 1 || trades[0].Account != ruled.Name {
		t.Fatalf("Journal'da hesap adı: %+v", trades)
	}

	// An ended demo takes nothing more, its orders go, and what it did stays.
	if _, err := s.AddDemoOrder(DemoOrder{Owner: "user:1", DemoID: ruled.ID, Symbol: "X", Side: "long", Type: DemoLimit, Lots: 1, Price: 90, Created: now}); err != nil {
		t.Fatal(err)
	}
	ended, err := s.EndDemo(ruled.ID, DemoFailed, DemoDailyLoss, now.Add(2*time.Hour))
	if err != nil || ended.State != DemoFailed || ended.Reason != DemoDailyLoss || ended.Ended == nil {
		t.Fatalf("biten demo: %+v (%v)", ended, err)
	}
	if _, err := s.EndDemo(ruled.ID, DemoPassed, "", now); err == nil {
		t.Fatal("biten demo ikinci kez bitirilebildi")
	}
	if pending, _ := s.DemoPending("user:1"); len(pending) != 0 {
		t.Fatalf("emirleri duruyor: %+v", pending)
	}
	if _, err := s.AddDemoOrder(DemoOrder{Owner: "user:1", DemoID: ruled.ID, Symbol: "X", Side: "long", Type: DemoLimit, Lots: 1, Price: 90, Created: now}); !errors.Is(err, ErrDemoOver) {
		t.Fatalf("biten demo emir aldı: %v", err)
	}
	if done, _ := s.DemoTradesOf(ruled.ID); len(done) != 1 {
		t.Fatalf("biten demonun işlemleri: %+v", done)
	}

	// Starting the free demo over leaves the evaluations alone. The old one goes
	// if nothing was traded in it, and is kept as left otherwise.
	second, err := s.ResetDemo("user:1", 25000, now.Add(4*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Demo("user:1", free.ID); !errors.Is(err, ErrNoDemo) {
		t.Fatalf("işlemsiz serbest demo duruyor: %v", err)
	}
	if other, _ := s.Demo("user:1", again.ID); other.State != DemoRunning {
		t.Fatalf("yandaki deneme %q", other.State)
	}
	q, err := s.OpenDemoPosition(DemoPosition{Owner: "user:1", DemoID: second.ID, Symbol: "X", Side: "long", Lots: 1, Entry: 100, EntryTime: now, Contract: 1, Rate: 1}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResetDemo("user:1", 25000, now); err == nil {
		t.Fatal("açık pozisyonu olan serbest demo sıfırlandı")
	}
	if _, err := s.CloseDemoPosition("user:1", q.ID, 90, DemoClosed, now, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResetDemo("user:1", 25000, now.Add(5*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if old, _ := s.Demo("user:1", second.ID); old.State != DemoLeft || old.Balance != 24990 {
		t.Fatalf("işlemli serbest demo: %+v", old)
	}

	// A number is never given twice while its trades are there.
	third, err := s.StartDemo(DemoAccount{Owner: "user:1", Name: ftmo().Name, Start: 100000, Rules: ftmo()}, now)
	if err != nil || third.Name != ftmo().Name+" #3" {
		t.Fatalf("üçüncü deneme %q (%v)", third.Name, err)
	}
	if _, err := s.EndDemo(again.ID, DemoLeft, "", now); err != nil { // #2, never traded in
		t.Fatal(err)
	}
	// Nor is one that came free, while a later one is there: the newest has the highest.
	if next, err := s.StartDemo(DemoAccount{Owner: "user:1", Name: ftmo().Name, Start: 100000, Rules: ftmo()}, now); err != nil || next.Name != ftmo().Name+" #4" {
		t.Fatalf("boşalan numaradan sonra: %q (%v)", next.Name, err)
	}
}

// A demo that has ended can be deleted, and then nothing has it any more: not the
// statistics, not the Journal, and no sum. What is not its stays.
func TestAnEndedDemoCanBeDeleted(t *testing.T) {
	s := open(t)
	const own = "user:1"
	now := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	start := func(owner string) DemoAccount {
		t.Helper()
		a, err := s.StartDemo(DemoAccount{Owner: owner, Name: "FTMO", Start: 100000, Rules: ftmo()}, now)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	trade := func(a DemoAccount, price float64) DemoPosition {
		t.Helper()
		p, err := s.OpenDemoPosition(DemoPosition{Owner: a.Owner, DemoID: a.ID, Symbol: "X", Side: "long", Lots: 1, Entry: 100, EntryTime: now, Contract: 1, Rate: 1}, 0)
		if err != nil {
			t.Fatal(err)
		}
		if p, err = s.CloseDemoPosition(a.Owner, p.ID, price, DemoClosed, now.Add(time.Hour), 0, 0); err != nil {
			t.Fatal(err)
		}
		return p
	}
	junk, kept, other := start(own), start(own), start("user:2")
	lost := trade(junk, 1)
	trade(junk, 90)
	trade(kept, 130)
	trade(other, 120)
	if _, err := s.SaveJournalTrade(own, journal.Trade{Symbol: "Y", Side: "long", EntryTime: now, EntryPrice: 5, Account: "Kişisel"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddDemoOrder(DemoOrder{Owner: own, DemoID: junk.ID, Symbol: "X", Side: "long", Type: "limit", Lots: 1, Price: 50, Created: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.DropDemo(own, junk.ID); err == nil {
		t.Fatal("süren demo silindi")
	}
	if _, err := s.EndDemo(junk.ID, DemoFailed, DemoMaxLoss, now); err != nil {
		t.Fatal(err)
	}
	// Its worst trade is out of the Journal already; its money goes with the demo.
	if err := s.DeleteJournalTrade(own, lost.JournalID); err != nil {
		t.Fatal(err)
	}
	if err := s.DropDemo("user:2", junk.ID); !errors.Is(err, ErrNoDemo) {
		t.Fatalf("başkasının demosu: %v", err)
	}
	if err := s.DropDemo(own, junk.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Demo(own, junk.ID); !errors.Is(err, ErrNoDemo) {
		t.Fatalf("silinen demo duruyor: %v", err)
	}
	counts, err := s.DemoTradeCounts(own)
	if err != nil || len(counts) != 1 || counts[kept.ID] != 1 {
		t.Fatalf("kalan işlemler: %v (%v)", counts, err)
	}
	var orders int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM demo_orders WHERE demo_id=?`, junk.ID).Scan(&orders); err != nil || orders != 0 {
		t.Fatalf("emirleri: %d (%v)", orders, err)
	}
	all, err := s.BookTrades(own)
	made := map[string]float64{}
	for _, x := range all {
		if made[x.Account] += 0; x.PnL != nil {
			made[x.Account] += *x.PnL
		}
	}
	if err != nil || len(all) != 2 || len(made) != 2 || made["FTMO #2"] != 30 {
		t.Fatalf("Journal: %v (%v)", made, err)
	}
	if theirs, err := s.BookTrades("user:2"); err != nil || len(theirs) != 1 {
		t.Fatalf("başkasının Journal'ı: %+v (%v)", theirs, err)
	}
	if a := start(own); a.Name != "FTMO #3" {
		t.Fatalf("silmeden sonra başlayan: %q", a.Name)
	}
}

// What was put at risk is the first stop's, however the stop is moved after; a
// stop given only once the trade was ahead put nothing at risk.
func TestRiskIsTheFirstStops(t *testing.T) {
	s := open(t)
	now := time.Now()
	a, err := s.ResetDemo("user:1", 10000, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		side        string
		open, later []float64 // the stop it opens with, and the ones after
		risk        float64
		ok          bool
	}{
		{"long", []float64{98}, []float64{100, 101}, 4, true},
		{"long", []float64{0}, []float64{97, 100}, 6, true},
		{"short", []float64{103}, []float64{100}, 6, true},
		{"long", []float64{0}, []float64{101}, 0, false},
		{"long", []float64{0}, nil, 0, false},
	} {
		p, err := s.OpenDemoPosition(DemoPosition{Owner: "user:1", DemoID: a.ID, Symbol: "X", Side: c.side, Lots: 2, Entry: 100, EntryTime: now, Stop: c.open[0], Contract: 1, Rate: 1}, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, stop := range c.later {
			if err := s.SetDemoLevels("user:1", p.ID, stop, 0, now); err != nil {
				t.Fatal(err)
			}
		}
		done, err := s.CloseDemoPosition("user:1", p.ID, 100, DemoClosed, now, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := done.Risk(); got != c.risk || ok != c.ok {
			t.Errorf("%s %v → %v: risk %v %v, %v %v bekleniyordu", c.side, c.open, c.later, got, ok, c.risk, c.ok)
		}
	}
}

func TestDemosAreBounded(t *testing.T) {
	s := open(t)
	now := time.Now()
	for i := range MaxDemos {
		if _, err := s.StartDemo(DemoAccount{Owner: "user:1", Start: 1000}, now); err != nil {
			t.Fatalf("%d. demo: %v", i+1, err)
		}
	}
	if _, err := s.StartDemo(DemoAccount{Owner: "user:1", Start: 1000}, now); err == nil || !strings.Contains(err.Error(), "en fazla") {
		t.Fatalf("sınır: %v", err)
	}
	if _, err := s.StartDemo(DemoAccount{Owner: "user:2", Start: 1000}, now); err != nil {
		t.Fatalf("sınır başkasını tuttu: %v", err)
	}
}

// The one demo account each had before becomes their first demo, with its
// orders and positions, its balance and the commission it had chosen: from the
// live schema as it was, and once.
func TestTheOldDemoAccountBecomesADemo(t *testing.T) {
	path := loadShape(t, "25-d878c5d.sql",
		`INSERT INTO demo_accounts (owner, start_balance, balance, created, fees) VALUES ('user:1', 100000, 101500, 1766000000000, 'none'), ('user:2', 5000, 4000, 1766000000000, '')`,
		`INSERT INTO demo_positions (owner, symbol, side, lots, entry, entry_ts, outcome, pnl) VALUES ('user:1', 'X', 'long', 1, 100, 1766000100000, 'open', 0), ('user:1', 'X', 'long', 1, 100, 1766000000000, 'manual', 1500)`,
		`INSERT INTO demo_orders (owner, symbol, side, type, lots, price, created) VALUES ('user:2', 'X', 'long', 'limit', 1, 90, 1766000100000)`)
	for range 2 {
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		list, err := s.Demos("user:1")
		if err != nil || len(list) != 1 {
			t.Fatalf("%d demo (%v)", len(list), err)
		}
		a, err := s.DemoAccountOf("user:1")
		if err != nil || a.Balance != 101500 || a.Start != 100000 || a.Fees != DemoNoFees || a.Rules != nil || a.State != DemoRunning || a.Name != DemoName {
			t.Fatalf("taşınan demo: %+v (%v)", a, err)
		}
		if open, _ := s.DemoOpen("user:1"); len(open) != 1 || open[0].DemoID != a.ID {
			t.Fatalf("pozisyonu: %+v", open)
		}
		if done, _ := s.DemoHistory("user:1", 10); len(done) != 1 || done[0].PnL != 1500 {
			t.Fatalf("geçmişi: %+v", done)
		}
		b, _ := s.DemoAccountOf("user:2")
		if pending, _ := s.DemoPending("user:2"); len(pending) != 1 || pending[0].DemoID != b.ID || b.ID == a.ID {
			t.Fatalf("emri: %+v", pending)
		}
		s.Close()
	}
}
