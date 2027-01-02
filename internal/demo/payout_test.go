package demo

import (
	"math"
	"strings"
	"testing"
	"time"

	"trader/internal/prop"
	"trader/internal/store"
)

// funded is a 10,000 $ account past its test, 5% a day and 10% in all, that pays as pays says.
func (r *rig) funded(t *testing.T, pays prop.Payout, change func(*prop.Profile)) store.DemoAccount {
	t.Helper()
	a, err := r.e.Start(store.DemoAccount{Owner: me, Name: "Firma 10K · Fonlanmış", Start: 10000, Payout: &pays, Rules: rules(func(p *prop.Profile) {
		p.ProfitTargetPct, p.Phase = 0, prop.FundedPhase
		if change != nil {
			change(p)
		}
	})})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// makes has the account make 1,000 $ in one trade.
func (r *rig) makes(t *testing.T) {
	t.Helper()
	r.at(75000)
	p := r.deal(t, OrderRequest{Side: "long", Lots: 1})
	r.at(76010)
	if _, err := r.e.Close(me, p.ID, 0); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) noPayout(t *testing.T, id int64, amount float64, want string) {
	t.Helper()
	if _, err := r.e.Payout(me, id, amount); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("%v $ ödeme: %v, %q bekleniyordu", amount, err, want)
	}
}

// What is paid out leaves the balance and is no loss: neither what the account has made
// nor the room it has left today changes by it.
func TestAPayoutIsNoLoss(t *testing.T) {
	r := newRig(t)
	test := r.trial(t, nil)
	r.noPayout(t, test.ID, 10, "fonlanmış")
	a := r.funded(t, prop.Payout{SharePct: 80, Ask: prop.Ask{Min: 100}, RefundOn: 1, Refund: 59, RefundCurrency: "EUR"}, nil)
	r.noPayout(t, a.ID, 100, "koşullar") // nothing made yet
	r.makes(t)
	p := r.deal(t, OrderRequest{Side: "long", Lots: 0.01})
	r.noPayout(t, a.ID, 600, "açık pozisyonları kapat")
	if _, err := r.e.Close(me, p.ID, 0); err != nil { // the spread costs 0.10
		t.Fatal(err)
	}
	r.noPayout(t, a.ID, 999.91, "en çok 999.90")
	r.noPayout(t, a.ID, 99.99, "en az 100.00")
	r.noPayout(t, a.ID, math.NaN(), "en çok")
	if _, err := r.e.Payout("user:2", a.ID, 600); err == nil {
		t.Fatal("başkasının hesabından ödeme alındı")
	}

	got, err := r.e.Payout(me, a.ID, 600)
	if err != nil || got.Amount != 600 || got.Paid != 480 || got.Refund != 59 || got.RefundCurrency != "EUR" {
		t.Fatalf("ödeme: %+v (%v)", got, err)
	}
	now := r.demo(t, a.ID)
	if now.State != store.DemoRunning || math.Abs(now.Balance-10399.9) > 1e-9 || now.Taken != 600 || now.Made() != 999.9 {
		t.Fatalf("ödemeden sonra: %+v", now)
	}
	// It may lose today what it could before: from 10,999.90 down to 9,500.
	if _, day, most, ok := r.e.Standing(a.ID); !ok || *day != 8900 || *most != 9000 {
		t.Fatalf("tabanlar: %v %v", *day, *most)
	}

	// A restart finds it so, and the next day begins with what is there.
	e := New(r.st, nil, r.e.value)
	e.now = func() time.Time { return r.now }
	e.Tell(func(_, text string) { r.told = append(r.told, text) }, nil)
	if err := e.Load(); err != nil {
		t.Fatal(err)
	}
	r.e = e
	if _, day, _, ok := e.Standing(a.ID); !ok || *day != 8900 {
		t.Fatalf("yeniden başlayınca günün tabanı: %v", *day)
	}
	r.now = r.now.Add(24 * time.Hour)
	if _, day, _, _ := e.Standing(a.ID); math.Abs(*day-9899.9) > 1e-9 {
		t.Fatalf("ertesi gün taban: %v", *day)
	}
	// The second payout has no fee to bring back, and takes what is left.
	if got, err = e.Payout(me, a.ID, 399.9); err != nil || got.Paid != 319.92 || got.Refund != 0 {
		t.Fatalf("ikinci ödeme: %+v (%v)", got, err)
	}
	r.at(75000)
	r.deal(t, OrderRequest{Side: "long", Lots: 1})
	r.at(74500)
	if now = r.demo(t, a.ID); now.State != store.DemoFailed || now.Reason != store.DemoDailyLoss || now.Made() != 489.9 {
		t.Fatalf("limiti aşan fonlanmış hesap: %+v", now)
	}
	if last := r.told[len(r.told)-1]; last != "⛔ Firma 10K · Fonlanmış kapandı: günlük zarar limiti doldu · +489.90$" {
		t.Fatalf("mesaj: %q", last)
	}
	r.noPayout(t, a.ID, 10, "fonlanmış")
}

// What a payout does to a floor that trails is each firm's own.
func TestAPayoutMovesTheFloor(t *testing.T) {
	for _, c := range []struct {
		floor       string
		most, after float64 // what can be taken, and the floor once it is
	}{
		{"", 500, 10500}, {prop.FloorStart, 900, 10100}, {prop.FloorDown, 1000, 9500}, {prop.FloorReset, 1000, 9500},
	} {
		r := newRig(t)
		a := r.funded(t, prop.Payout{SharePct: 100, Floor: c.floor, FloorAt: 10100}, func(p *prop.Profile) {
			p.MaxLossMode, p.DailyLossPct, p.MaxLossPct = prop.TrailingLive, 0, 5
		})
		r.makes(t)
		if _, _, most, _ := r.e.Standing(a.ID); *most != 10500 {
			t.Fatalf("%q: ödemeden önce taban %v", c.floor, *most)
		}
		r.noPayout(t, a.ID, c.most+0.01, "en çok")
		if _, err := r.e.Payout(me, a.ID, c.most); err != nil {
			t.Fatalf("%q: %v", c.floor, err)
		}
		if _, _, most, ok := r.e.Standing(a.ID); !ok || *most != c.after {
			t.Fatalf("%q: taban %v, %v bekleniyordu", c.floor, *most, c.after)
		}
		r.at(76010)
		if now := r.demo(t, a.ID); now.State != store.DemoRunning {
			t.Fatalf("%q: ödeme hesabı kapattı: %+v", c.floor, now)
		}
	}
}

// Whatever a firm's rules are, a payout of all they let go leaves an account that stands.
func TestNoFirmsPayoutEndsTheAccount(t *testing.T) {
	now := time.Date(2027, 1, 4, 12, 0, 0, 0, time.UTC)
	for _, p := range prop.Presets() {
		for _, s := range p.Sizes {
			rules, pays := p.At(len(p.Phases)-1, s.InitialBalance), prop.PayoutOf(p.Firm, p.Program, s.InitialBalance)
			a := store.DemoAccount{Start: s.InitialBalance, Balance: s.InitialBalance * 1.2, Peak: s.InitialBalance * 1.2, Rules: &rules, Payout: &pays, Created: now}
			var trades []store.DemoPosition
			for i := range 40 { // as much each day
				in := now.AddDate(0, 0, i)
				out := in.Add(time.Hour)
				trades = append(trades, store.DemoPosition{EntryTime: in, ExitTime: &out, PnL: s.InitialBalance * 0.005})
			}
			due, err := Due(a, trades, nil, now.AddDate(0, 0, 40))
			if err != nil || len(due.Missing) > 0 || due.Most <= 0 {
				t.Errorf("%s: %+v (%v)", rules.Name, due, err)
				continue
			}
			moveFloor(&a, due.Most)
			if left := a.Balance - due.Most; a.Floor() > left+0.005 || left < a.Start-0.005 {
				t.Errorf("%s: %v kaldı, taban %v", rules.Name, left, a.Floor())
			}
		}
	}
}
