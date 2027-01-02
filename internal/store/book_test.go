package store

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	"trader/internal/journal"
	"trader/internal/prop"
)

// The Journal's sums and the demo's balance are the same money, whatever has been done
// to the trades: closed, closed in part, or deleted from the Journal.
func TestTheJournalAddsUpToTheDemo(t *testing.T) {
	s := open(t)
	const own = "user:1"
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	a, err := s.StartDemo(DemoAccount{Owner: own, Name: "FTMO", Start: 100000, Rules: ftmo()}, now)
	if err != nil {
		t.Fatal(err)
	}
	// books is what the Journal says the demo made, and how many trades it shows for it.
	books := func(what string, trades int, gone ...string) []journal.Trade {
		t.Helper()
		all, err := s.BookTrades(own)
		if err != nil {
			t.Fatal(err)
		}
		d, err := s.Demo(own, a.ID)
		if err != nil {
			t.Fatal(err)
		}
		made, n, kinds := 0.0, 0, []journal.Trade{}
		for _, x := range all {
			if x.Account != a.Name || x.Source != SourceDemo {
				t.Fatalf("%s: başka hesapta %+v", what, x)
			}
			if x.PnL != nil {
				made += *x.PnL
			}
			if x.Gone == "" {
				n++
			} else {
				kinds = append(kinds, x)
			}
		}
		if math.Abs(a.Start+made-d.Balance) > 0.001 || n != trades || len(kinds) != len(gone) {
			t.Fatalf("%s: Journal %.2f, demo %.2f; %d işlem, %+v", what, a.Start+made, d.Balance, n, kinds)
		}
		for i, want := range gone {
			if kinds[i].Gone != want {
				t.Fatalf("%s: %q, %q bekleniyordu", what, kinds[i].Gone, want)
			}
		}
		return kinds
	}
	take := func(lots float64) DemoPosition {
		t.Helper()
		p, err := s.OpenDemoPosition(DemoPosition{Owner: own, DemoID: a.ID, Symbol: "X", Side: "long", Lots: lots, Entry: 100, EntryTime: now, Contract: 1, Rate: 1}, 0)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	shut := func(p DemoPosition, price float64, at time.Time) {
		t.Helper()
		if _, err := s.CloseDemoPosition(own, p.ID, price, DemoClosed, at, 0, 0); err != nil {
			t.Fatal(err)
		}
	}
	one, two, three := take(1), take(2), take(4)
	books("üçü açık", 3)
	shut(one, 90, now.Add(time.Hour))
	books("biri kapandı", 3)

	// Half of the third: its money is on the balance, its trade still open.
	at := now.Add(26 * time.Hour)
	if _, err := s.PartCloseDemoPosition(own, three.ID, 2, 150, at); err != nil {
		t.Fatal(err)
	}
	if part := books("kısmi kapanış", 3, journal.GonePart)[0]; !part.End().Equal(at) || *part.PnL != 100 || part.Outcome != DemoOpen {
		t.Fatalf("alınan kısım: %+v", part)
	}
	shut(three, 160, at.Add(time.Hour))
	books("kalanı da kapandı", 3)

	// Deleted there, a trade leaves its money behind.
	if err := s.DeleteJournalTrade(own, one.JournalID); err != nil {
		t.Fatal(err)
	}
	if cut := books("silinen işlem", 2, journal.GoneDeleted)[0]; !cut.End().Equal(now.Add(time.Hour)) || *cut.PnL != -10 {
		t.Fatalf("silinen: %+v", cut)
	}
	shut(two, 100, now.Add(2*time.Hour))
	for _, p := range []DemoPosition{two, three} {
		if err := s.DeleteJournalTrade(own, p.JournalID); err != nil {
			t.Fatal(err)
		}
	}
	books("süren demonun hepsi silindi", 0, journal.GoneDeleted, journal.GoneDeleted, journal.GoneDeleted)

	// One that has ended, with nothing of it kept, is out of the Journal.
	if _, err := s.EndDemo(a.ID, DemoLeft, "", at); err != nil {
		t.Fatal(err)
	}
	if all, err := s.BookTrades(own); err != nil || len(all) != 0 {
		t.Fatalf("biten ve boşaltılan demo Journal'da: %+v (%v)", all, err)
	}
	if other, err := s.BookTrades("user:2"); err != nil || len(other) != 0 {
		t.Fatalf("başkasının defteri: %+v (%v)", other, err)
	}
}

// Each demo has a name of its own, and no account kept by hand shares it: the Journal
// tells their trades, and so their balances, apart by it.
func TestDemosAndHandKeptAccountsHaveNamesOfTheirOwn(t *testing.T) {
	s := open(t)
	const own = "user:1"
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	hand := func(account, book string) journal.Trade {
		t.Helper()
		got, err := s.SaveJournalTrade(own, journal.Trade{Symbol: "X", Side: "long", EntryTime: now, EntryPrice: 100, Account: account, Book: book})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	hand("FTMO", "") // before any demo has the name
	first, err := s.ResetDemo(own, 10000, now)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.OpenDemoPosition(DemoPosition{Owner: own, DemoID: first.ID, Symbol: "X", Side: "long", Lots: 1, Entry: 100, EntryTime: now, Contract: 1, Rate: 1}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CloseDemoPosition(own, p.ID, 90, DemoClosed, now, 0, 0); err != nil {
		t.Fatal(err)
	}
	second, err := s.ResetDemo(own, 50000, now)
	if err != nil || first.Name != DemoName || second.Name != DemoName+" #2" {
		t.Fatalf("serbest demolar %q ve %q (%v)", first.Name, second.Name, err)
	}
	ruled, err := s.StartDemo(DemoAccount{Owner: own, Name: "FTMO", Start: 100000, Rules: ftmo()}, now)
	if err != nil || ruled.Name != "FTMO #2" {
		t.Fatalf("elle tutulan hesabın adını alan demo: %q (%v)", ruled.Name, err)
	}

	saved := hand("Demo", "")
	if saved.Account != "Demo (Journal)" {
		t.Fatalf("elle yazılan işlem %q hesabında", saved.Account)
	}
	saved.Note = "yeniden"
	if again, err := s.SaveJournalTrade(own, saved); err != nil || again.Account != "Demo (Journal)" {
		t.Fatalf("ikinci kayıtta %q (%v)", again.Account, err)
	}
	if bt := hand("Demo", journal.BookBacktest); bt.Account != "Demo" {
		t.Fatalf("backtest hesabı %q oldu", bt.Account)
	}
	if free := hand("Kişisel", ""); free.Account != "Kişisel" {
		t.Fatalf("başka ad değişti: %q", free.Account)
	}
	if err := s.ImportJournalTrades(own, []journal.Trade{{Symbol: "Y", Side: "short", EntryTime: now, EntryPrice: 5, Account: "Demo #2"}}); err != nil {
		t.Fatal(err)
	}
	// The demo's own trade keeps its account when only its notes are changed.
	kept, err := s.JournalTrade(own, p.JournalID)
	if err != nil {
		t.Fatal(err)
	}
	kept.Note = "not"
	if got, err := s.SaveJournalTrade(own, kept); err != nil || got.Account != DemoName {
		t.Fatalf("demo işlemi %q hesabına geçti (%v)", got.Account, err)
	}
	names := map[string]int{}
	all, _ := s.BookTrades(own)
	for _, x := range all {
		names[x.Account]++
	}
	if names["Demo"] != 2 || names["Demo (Journal)"] != 1 || names["Demo #2 (Journal)"] != 1 || names["FTMO"] != 1 || names["Kişisel"] != 1 {
		t.Fatalf("hesaplar: %v", names)
	}
}

// Names shared before they were kept apart are parted once.
func TestSharedNamesAreParted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	const own = "user:1"
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	var ids []int64
	for i := range 2 {
		a, err := s.ResetDemo(own, 10000, now)
		if err != nil {
			t.Fatal(err)
		}
		p, err := s.OpenDemoPosition(DemoPosition{Owner: own, DemoID: a.ID, Symbol: "X", Side: "long", Lots: 2, Entry: 100, EntryTime: now, Contract: 1, Rate: 1}, 0)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			_, err = s.CloseDemoPosition(own, p.ID, 90, DemoClosed, now, 0, 0)
		} else {
			_, err = s.PartCloseDemoPosition(own, p.ID, 1, 130, now.Add(time.Hour))
		}
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.JournalID)
	}
	hand, err := s.SaveJournalTrade(own, journal.Trade{Symbol: "Y", Side: "long", EntryTime: now, EntryPrice: 5, Account: "Elle"})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{ // as it was
		`UPDATE demos SET name='Demo'`, `UPDATE journal_trades SET account='Demo'`,
		`UPDATE demo_positions SET parted=0`, `DELETE FROM migrations WHERE name='demo-names'`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	demos, err := s.Demos(own)
	if err != nil || len(demos) != 2 || demos[1].Name != "Demo" || demos[0].Name != "Demo #2" {
		t.Fatalf("demolar: %+v (%v)", demos, err)
	}
	for id, want := range map[int64]string{ids[0]: "Demo", ids[1]: "Demo #2", hand.ID: "Demo (Journal)"} {
		if got, err := s.JournalTrade(own, id); err != nil || got.Account != want {
			t.Errorf("%d. işlem %q hesabında, %q bekleniyordu (%v)", id, got.Account, want, err)
		}
	}
	all, err := s.BookTrades(own)
	if err != nil {
		t.Fatal(err)
	}
	if part := all[len(all)-1]; part.Gone != journal.GonePart || part.Account != "Demo #2" || !part.End().Equal(now) {
		t.Errorf("eskiden alınmış kısım: %+v", part)
	}
}

// A payout is in the Journal's book as money that left the account, under its demo's
// name, and goes with the demo when that is deleted.
func TestAPayoutIsInTheBook(t *testing.T) {
	s := open(t)
	const own = "user:1"
	now := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	a, err := s.StartDemo(DemoAccount{Owner: own, Name: "FTMO", Start: 100000, Rules: ftmo(), Payout: &prop.Payout{SharePct: 80, Ask: prop.Ask{Days: 14}, Note: "not"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Demo(own, a.ID); err != nil || got.Payout == nil || got.Payout.SharePct != 80 || got.Payout.Days != 14 || got.Payout.Note != "not" {
		t.Fatalf("ödeme kuralı: %+v (%v)", got.Payout, err)
	}
	a.FloorAt, a.Peak = 100100, 104000
	after, p, err := s.PayDemo(a, DemoPayout{At: now.Add(time.Hour), Amount: 250.5, Paid: 200.4, Refund: 99, RefundCurrency: "EUR"})
	if err != nil || p.ID == 0 || after.Balance != 99749.5 || after.Taken != 250.5 || after.DayTaken != 250.5 {
		t.Fatalf("ödeme: %+v %+v (%v)", after, p, err)
	}
	if got, _ := s.Demo(own, a.ID); got.Balance != 99749.5 || got.Taken != 250.5 || got.Made() != 0 || got.Floor() != 100100 || got.Peak != 104000 {
		t.Fatalf("ödemeden sonra: %+v", got)
	}
	if list, err := s.DemoPayouts(own); err != nil || len(list[a.ID]) != 1 || list[a.ID][0] != p {
		t.Fatalf("ödemeler: %+v (%v)", list, err)
	}
	all, err := s.BookTrades(own)
	if err != nil || len(all) != 1 || all[0].Gone != journal.GonePayout || all[0].Account != "FTMO" || all[0].PnL != nil || all[0].Taken != 250.5 || all[0].Open() || !all[0].End().Equal(p.At) {
		t.Fatalf("Journal: %+v (%v)", all, err)
	}
	if _, err := s.EndDemo(a.ID, DemoFailed, DemoMaxLoss, now); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.PayDemo(a, DemoPayout{At: now, Amount: 1}); err == nil {
		t.Fatal("biten hesaptan ödeme alındı")
	}
	if err := s.DropDemo(own, a.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.DemoPayouts(own); len(list) != 0 {
		t.Fatalf("silinen hesabın ödemeleri kaldı: %+v", list)
	}
}
