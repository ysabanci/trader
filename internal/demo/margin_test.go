package demo

import (
	"context"
	"strings"
	"testing"

	"trader/internal/store"
)

// lent is a rig whose 10,000 $ demo deals at 1:10: a bitcoin at 75,000 ties up 7,500 $.
func lent(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	r.e.Lend(func(store.DemoAccount) func(string) float64 { return func(string) float64 { return 10 } })
	r.at(75000)
	return r
}

func (r *rig) tooMany(t *testing.T, o OrderRequest, want string) {
	t.Helper()
	o.Symbol = btc
	if _, err := r.e.Place(context.Background(), me, o); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("%v lot %s: %v, %q bekleniyordu", o.Lots, o.Type, err, want)
	}
}

func (r *rig) waiting(t *testing.T, o OrderRequest) store.DemoOrder {
	t.Helper()
	o.Symbol = btc
	got, err := r.e.Place(context.Background(), me, o)
	if err != nil {
		t.Fatal(err)
	}
	return got.(store.DemoOrder)
}

// A demo opens what it has the margin for and says how much that is; nothing is left of an
// order it turned down.
func TestNoMoreLotsThanTheMarginCarries(t *testing.T) {
	r := lent(t)
	r.tooMany(t, OrderRequest{Side: "long", Type: "market", Lots: 50},
		"teminat yetmiyor: 50 lot 1:10 kaldıraçla 375,025 $ ister, boşta 10,000 $ var; en çok 1.33 lot açılabilir")
	r.tooMany(t, OrderRequest{Side: "short", Type: "market", Lots: 1.34}, "en çok 1.33 lot")
	if open, _ := r.st.DemoOpen(me); len(open) != 0 || len(r.told) != 0 {
		t.Fatalf("reddedilen emirden kalan: %+v %v", open, r.told)
	}
	p := r.deal(t, OrderRequest{Side: "long", Lots: 1.33})
	if got := MarginOf(p, 10); got != 75005*1.33/10 {
		t.Fatalf("teminat %v", got)
	}
	// What is left is less than a hundredth of a lot asks for.
	r.tooMany(t, OrderRequest{Side: "long", Type: "market", Lots: 0.01}, "boşta 11 $ var; en çok 0 lot")
	// Closing asks for none, and gives it back.
	if _, err := r.e.Close(me, p.ID, 1); err != nil {
		t.Fatal(err)
	}
	r.deal(t, OrderRequest{Side: "long", Lots: 0.9})
}

// What is open counts at the price now: a gain leaves room for more, a loss takes it.
func TestMarginGoesByWhatTheDemoIsWorth(t *testing.T) {
	r := lent(t)
	r.deal(t, OrderRequest{Side: "long", Lots: 1}) // ties up 7,500.5
	r.at(77005)                                    // 77,000 to close at: 1,995 ahead
	r.tooMany(t, OrderRequest{Side: "long", Type: "market", Lots: 0.59}, "boşta 4,494 $ var; en çok 0.58 lot")
	r.at(73005) // 2,005 behind
	r.tooMany(t, OrderRequest{Side: "long", Type: "market", Lots: 0.1}, "boşta 494 $ var; en çok 0.06 lot")
	r.at(70005) // 5,005 behind: less than nothing is left, which is nothing
	r.tooMany(t, OrderRequest{Side: "short", Type: "market", Lots: 0.01}, "boşta 0 $ var; en çok 0 lot")
}

// An order that waits is held to all the demo is worth, and to what is free as its price
// comes: the margin may have been given back by then, or it is cancelled and said so.
func TestAWaitingOrderIsAskedAgainAsItFills(t *testing.T) {
	r := lent(t)
	p := r.deal(t, OrderRequest{Side: "long", Lots: 1})
	r.tooMany(t, OrderRequest{Side: "long", Type: "limit", Lots: 1.4, Price: 74000}, "hesapta 9,990 $ var; en çok 1.35 lot")
	r.waiting(t, OrderRequest{Side: "long", Type: "limit", Lots: 1, Price: 74000})
	later := r.waiting(t, OrderRequest{Side: "long", Type: "limit", Lots: 1, Price: 73000})
	r.told = nil
	r.at(73990)
	open, _ := r.st.DemoOpen(me)
	pending, _ := r.st.DemoPending(me)
	if len(open) != 1 || len(pending) != 1 || pending[0].ID != later.ID || len(r.told) != 1 || r.told[0] != "⚠️ Demo BTC long 1 limit emri iptal: teminat yetmedi" {
		t.Fatalf("açık %+v\nbekleyen %+v\n%v", open, pending, r.told)
	}
	r.at(73980) // it is not tried again
	if len(r.told) != 1 {
		t.Fatalf("yine denendi: %v", r.told)
	}
	if _, err := r.e.Close(me, p.ID, 0); err != nil {
		t.Fatal(err)
	}
	r.at(72990)
	if open, _ = r.st.DemoOpen(me); len(open) != 1 || open[0].Entry != 72995 {
		t.Fatalf("yer açılınca dolmadı: %+v %v", open, r.told)
	}
}

// Orders that fill at one price share the margin there is, and each demo has its own.
func TestOneDemosMarginIsNotAnothers(t *testing.T) {
	r := lent(t)
	for range 2 {
		r.waiting(t, OrderRequest{Side: "long", Type: "limit", Lots: 0.9, Price: 74000})
	}
	r.at(73990)
	if open, _ := r.st.DemoOpen(me); len(open) != 1 {
		t.Fatalf("ikisi birden doldu: %+v", open)
	}
	r.trial(t, nil)
	r.deal(t, OrderRequest{Side: "short", Lots: 1.3})
	r.tooMany(t, OrderRequest{Side: "short", Type: "market", Lots: 0.1}, "boşta 368 $ var; en çok 0.04 lot")
}

// The leverage is asked for by the demo and the symbol; where there is none, so is no margin.
func TestWhoseLeverage(t *testing.T) {
	r := newRig(t)
	r.at(75000)
	free, err := r.st.DemoAccountOf(me)
	if err != nil {
		t.Fatal(err)
	}
	r.e.Lend(func(a store.DemoAccount) func(string) float64 {
		return func(symbol string) float64 {
			if symbol != btc || a.ID == free.ID {
				return 0
			}
			return 2
		}
	})
	r.deal(t, OrderRequest{Side: "long", Lots: 1000})
	r.trial(t, nil)
	r.tooMany(t, OrderRequest{Side: "long", Type: "market", Lots: 1}, "1:2 kaldıraçla 37,503 $ ister, boşta 10,000 $ var; en çok 0.26 lot")
}
