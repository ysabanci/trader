package demo

import (
	"math"
	"testing"
	"time"

	"trader/internal/prop"
	"trader/internal/store"
)

// overnight charges a long 7 $ a lot a night and pays a short 2 $.
func (r *rig) overnight() {
	r.e.Overnight(func(p store.DemoPosition) float64 {
		if p.Side == "long" {
			return -7
		}
		return 2
	})
}

// A position pays for each night it stays: in what it is worth now, in the part of it
// that closes and in the rest, and the closed trade says what they came to.
func TestSwapGoesWithTheNights(t *testing.T) {
	r := newRig(t)
	r.overnight()
	r.at(75000)
	p := r.deal(t, OrderRequest{Side: "long", Lots: 2}) // at 75005, on a Friday morning in New York
	q := r.deal(t, OrderRequest{Side: "short", Lots: 1})
	if p.Swap != -7 || q.Swap != 2 {
		t.Fatalf("gecelik %v ve %v", p.Swap, q.Swap)
	}
	if p.Nights(r.now.Add(6*time.Hour)) != 0 || p.Nights(r.now.Add(8*time.Hour)) != 1 {
		t.Fatal("ilk gece 17:00 New York'ta sayılmalı")
	}
	r.now = t0.Add(24 * time.Hour)
	r.at(75000)
	if want := (74995-75005)*2 - 7*2.0; math.Abs(p.PnLAt(74995, r.now)-want) > 1e-9 {
		t.Fatalf("bir gece sonra %v, %v bekleniyordu", p.PnLAt(74995, r.now), want)
	}
	r.now = t0.Add(48 * time.Hour)
	r.at(75000)
	part, err := r.e.Close(me, p.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if part.Realized != -10-14 || part.Swapped != -14 {
		t.Fatalf("yarısı iki gece sonra: alınan %v, swap %v", part.Realized, part.Swapped)
	}
	r.now = t0.Add(72 * time.Hour)
	r.at(75000)
	done, err := r.e.Close(me, p.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if done.Swapped != -14-21 || done.PnL != -20-35 || done.Lots != 2 {
		t.Fatalf("üç gece sonra: swap %v, K/Z %v, lot %v", done.Swapped, done.PnL, done.Lots)
	}
	if done, err = r.e.Close(me, q.ID, 0); err != nil || done.Swapped != 6 || done.PnL != -10+6 {
		t.Fatalf("short üç gecede: swap %v, K/Z %v, %v", done.Swapped, done.PnL, err)
	}
	if got := r.balance(t); math.Abs(got-(10000-55-4)) > 1e-9 {
		t.Fatalf("bakiye %v", got)
	}
	hist, err := r.st.DemoHistory(me, 10)
	if err != nil || len(hist) != 2 || hist[0].Swapped+hist[1].Swapped != -35+6 {
		t.Fatalf("geçmiş: %+v %v", hist, err)
	}
}

// What was open before the nights were charged stays free of them.
func TestAPositionKeepsTheSwapItOpenedWith(t *testing.T) {
	r := newRig(t)
	r.at(75000)
	p := r.deal(t, OrderRequest{Side: "long", Lots: 1})
	r.overnight()
	r.now = t0.Add(72 * time.Hour)
	r.at(75000)
	if p.Swap != 0 || p.PnLAt(75005, r.now) != 0 {
		t.Fatalf("önceden açılan pozisyondan swap kesildi: %+v", p)
	}
	if done, err := r.e.Close(me, p.ID, 0); err != nil || done.Swapped != 0 || done.PnL != -10 {
		t.Fatalf("kapanış: %+v %v", done, err)
	}
}

// The nights count to the firm's limits like any loss.
func TestSwapBreaksALimit(t *testing.T) {
	r := newRig(t)
	r.e.Overnight(func(store.DemoPosition) float64 { return -600 })
	a := r.trial(t, func(p *prop.Profile) { p.DailyLossPct = 0 }) // 10% in all: 1,000 $
	r.at(75000)
	r.deal(t, OrderRequest{Side: "long", Lots: 1})
	r.now = t0.Add(24 * time.Hour)
	r.at(75000)
	if got := r.demo(t, a.ID); got.State != store.DemoRunning {
		t.Fatalf("bir gecede %s", got.State)
	}
	r.now = t0.Add(48 * time.Hour)
	r.at(75000)
	if got := r.demo(t, a.ID); got.State != store.DemoFailed || got.Reason != store.DemoMaxLoss || math.Abs(got.Balance-(10000-10-1200)) > 1e-9 {
		t.Fatalf("iki gece sonra: %s %s, bakiye %v", got.State, got.Reason, got.Balance)
	}
}
