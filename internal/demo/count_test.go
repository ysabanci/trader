package demo

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"trader/internal/prop"
	"trader/internal/store"
)

// past writes a trade into the free demo as it was made: held from entry to
// exit on X, and at worst at mae. A zero exit leaves it open.
func (r *rig) past(t *testing.T, side string, lots, entry, exit, mae float64, from time.Time, held time.Duration) store.DemoPosition {
	t.Helper()
	a, err := r.st.FreeDemo(me)
	if err != nil {
		t.Fatal(err)
	}
	p, err := r.st.OpenDemoPosition(store.DemoPosition{Owner: me, DemoID: a.ID, Symbol: "binance:BTCUSDT", Side: side, Lots: lots, Entry: entry,
		EntryTime: from, Contract: 1, Rate: 1, MAE: mae, MFE: entry}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if exit > 0 {
		if p, err = r.st.CloseDemoPosition(me, p.ID, exit, store.DemoClosed, from.Add(held), mae, entry); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func turbo(size float64) store.DemoAccount {
	return store.DemoAccount{Owner: me, Name: "Turbo", Start: size, Price: 20, PriceCurrency: "USD",
		Rules: &prop.Profile{Name: "Turbo", Firm: "Firma", Program: "Turbo", Phase: "Değerlendirme", InitialBalance: size, Currency: "USD",
			ProfitTargetPct: 9, DailyLossPct: 3, DailyOfDayStart: true, MaxLossPct: 3, MaxLossMode: prop.Static, ResetZone: "UTC", ResetMinute: 30}}
}

func (r *rig) start(t *testing.T, balance float64) {
	t.Helper()
	if _, err := r.st.ResetDemo(me, balance, t0.Add(-240*time.Hour)); err != nil {
		t.Fatal(err)
	}
}

func (r *rig) count(t *testing.T, like store.DemoAccount) []store.DemoAccount {
	t.Helper()
	if err := r.e.Load(); err != nil {
		t.Fatal(err)
	}
	got, err := r.e.Count(me, like)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// The trades of a free demo become the evaluations they would have been: the
// one whose profit makes the target passes there, and what was opened after it
// is another's, which goes on.
func TestCountingAFreeDemo(t *testing.T) {
	r := newRig(t)
	r.start(t, 5000)
	day := t0.Add(-72 * time.Hour)
	r.past(t, "long", 0.005, 44739, 44720, 44720, day, time.Minute)
	r.past(t, "long", 0.01, 44719, 44722, 44718, day.Add(2*time.Minute), time.Minute)
	win := r.past(t, "long", 0.1, 44722.93, 49321.84, 44495.91, day.Add(5*time.Minute), 26*time.Hour)
	open := r.past(t, "short", 0.1, 47084, 0, 47150, t0.Add(-time.Minute), 0)
	if _, err := r.st.AddDemoOrder(store.DemoOrder{Owner: me, DemoID: open.DemoID, Symbol: "binance:BTCUSDT", Side: "long", Type: store.DemoLimit, Lots: 0.01, Price: 100, Created: t0}); err != nil {
		t.Fatal(err)
	}
	before, _ := r.st.FreeDemo(me)

	got := r.count(t, turbo(5000))
	if len(got) != 2 {
		t.Fatalf("%d deneme: %+v", len(got), got)
	}
	one, two := r.demo(t, got[0].ID), r.demo(t, got[1].ID)
	if one.Name != "Turbo" || one.State != store.DemoPassed || !one.Ended.Equal(*win.ExitTime) || math.Abs(one.Balance-before.Balance) > 0.001 || one.Price != 20 || one.ID != before.ID {
		t.Fatalf("geçen: %+v", one)
	}
	if two.Name != "Turbo #2" || two.State != store.DemoRunning || two.Balance != 5000 || !two.Created.Equal(open.EntryTime) {
		t.Fatalf("süren: %+v", two)
	}
	if a, _ := r.st.DemoAccountOf(me); a.ID != two.ID {
		t.Fatalf("önde %q", a.Name)
	}
	if _, err := r.st.FreeDemo(me); err == nil {
		t.Fatal("serbest demo duruyor")
	}
	if n, _ := r.st.DemoTradesOf(one.ID); len(n) != 3 {
		t.Fatalf("ilk denemede %d işlem", len(n))
	}
	if pending, _ := r.st.DemoPending(me); len(pending) != 1 || pending[0].DemoID != two.ID {
		t.Fatalf("bekleyen emir: %+v", pending)
	}
	names := map[string]int{}
	list, _ := r.st.JournalTrades(me, store.JournalQuery{})
	for _, x := range list {
		names[x.Account]++
	}
	if names["Turbo"] != 3 || names["Turbo #2"] != 1 || len(names) != 2 {
		t.Fatalf("Journal hesapları %v", names)
	}

	// The one that goes on is judged from here like any other.
	r.at(48600) // ask 48,605: −152.1 on the short, and the limit is 150
	if end := r.demo(t, two.ID); end.State != store.DemoFailed {
		t.Fatalf("süren deneme yargılanmıyor: %+v", end)
	}
	if first := r.demo(t, one.ID); first.State != store.DemoPassed || first.Balance != one.Balance {
		t.Fatalf("geçen deneme değişti: %+v", first)
	}
}

// What a lone trade stood at counts though it closed well; of several open
// together only what they came to does, and a loss is held to its own day.
func TestCountingJudgesWhatIsKnown(t *testing.T) {
	day := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name   string
		trades func(*rig, *testing.T)
		states string
		reason string
	}{
		{"tek işlem dipte limiti geçmiş", func(r *rig, t *testing.T) {
			r.past(t, "long", 1, 1000, 1010, 840, day, time.Hour) // −160 on 150
		}, "failed", store.DemoMaxLoss},
		{"birlikte açık iki işlemin dibi bilinmez", func(r *rig, t *testing.T) {
			r.past(t, "long", 1, 1000, 1010, 840, day, time.Hour)
			r.past(t, "short", 1, 1000, 990, 1010, day.Add(time.Minute), 30*time.Minute)
		}, "open", ""},
		{"aynı günün iki zararı", func(r *rig, t *testing.T) {
			r.past(t, "long", 1, 1000, 1140, 1000, day.Add(-24*time.Hour), time.Hour) // 5,140: the day may lose 154.2
			r.past(t, "long", 1, 1000, 920, 920, day, time.Hour)
			r.past(t, "long", 1, 1000, 920, 920, day.Add(2*time.Hour), time.Hour)
		}, "failed", store.DemoDailyLoss},
		{"ayrı günlerin zararı", func(r *rig, t *testing.T) {
			r.past(t, "long", 1, 1000, 1140, 1000, day.Add(-24*time.Hour), time.Hour)
			r.past(t, "long", 1, 1000, 920, 920, day, time.Hour)
			r.past(t, "long", 1, 1000, 920, 920, day.Add(24*time.Hour), time.Hour)
		}, "open", ""},
		{"kalan, geçen ve süren", func(r *rig, t *testing.T) {
			r.past(t, "long", 1, 1000, 800, 800, day, time.Hour)
			r.past(t, "long", 1, 1000, 1500, 1000, day.Add(2*time.Hour), time.Hour)
			r.past(t, "long", 1, 1000, 1010, 1000, day.Add(4*time.Hour), time.Hour)
		}, "failed passed open", store.DemoMaxLoss},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			r.start(t, 5000)
			c.trades(r, t)
			got := r.count(t, turbo(5000))
			var states []string
			made := 0.0
			for _, a := range got {
				states = append(states, a.State)
				made += a.Balance - a.Start
			}
			if s := strings.Join(states, " "); s != c.states || got[0].Reason != c.reason {
				t.Fatalf("%s (%s), %s (%s) bekleniyordu", s, got[0].Reason, c.states, c.reason)
			}
			trades, _ := r.st.DemoTrades(me)
			for _, x := range trades {
				made -= x.PnL
			}
			if math.Abs(made) > 0.001 {
				t.Fatalf("bakiyeler işlemleri tutmuyor: %.4f", made)
			}
		})
	}
}

func TestCountingRefuses(t *testing.T) {
	r := newRig(t) // a free demo of 10,000 with nothing in it
	refuse := func(like store.DemoAccount, want string) {
		t.Helper()
		if _, err := r.e.Count(me, like); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v, %q bekleniyordu", err, want)
		}
	}
	refuse(turbo(5000), "aynı boyutu seç")
	refuse(turbo(10000), "işlem yok")
	if _, err := r.e.Count("user:9", turbo(10000)); err == nil {
		t.Error("başkasının adına sayıldı")
	}
	r.at(75000)
	if _, err := r.e.Place(context.Background(), me, OrderRequest{Symbol: "binance:BTCUSDT", Side: "long", Type: "market", Lots: 0.01}); err != nil {
		t.Fatal(err)
	}
	if got, err := r.e.Count(me, turbo(10000)); err != nil || len(got) != 1 || got[0].State != store.DemoRunning {
		t.Fatalf("tek açık işlem: %+v (%v)", got, err)
	}
	if open, _ := r.st.DemoOpen(me); len(open) != 1 {
		t.Fatalf("pozisyon kayboldu: %+v", open)
	}
}
