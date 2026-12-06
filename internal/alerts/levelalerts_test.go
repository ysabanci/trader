package alerts

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"trader/internal/levels"
	"trader/internal/market"
	"trader/internal/store"
)

// fakeLevels is the detector's reading, changed by the test as the day turns.
type fakeLevels struct {
	mu sync.Mutex
	ls []levels.Level
}

func (f *fakeLevels) set(ls ...levels.Level) {
	f.mu.Lock()
	f.ls = ls
	f.mu.Unlock()
}

func (f *fakeLevels) read(context.Context, string) ([]levels.Level, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]levels.Level(nil), f.ls...), nil
}

func levelRig(t *testing.T) (*rig, *fakeLevels, *fakeBars, time.Time) {
	r, fb, base := barRig(t)
	fl := &fakeLevels{}
	r.e.sweeps = fl.read
	return r, fl, fb, base
}

// TestALevelAlertFollowsTheLevel: a touch alert on PDH fires when the price
// reaches the day's PDH, once for that level, and again for the next day's.
func TestALevelAlertFollowsTheLevel(t *testing.T) {
	r, fl, _, base := levelRig(t)
	const sym = "binance:BTCUSDT"
	id := r.add(store.Alert{Symbol: sym, Kind: store.AlertLevel, Level: "pdh", Mode: store.ModeEvery})
	fl.set(levels.Level{Kind: levels.PrevDayHigh, Price: 100, From: base.Add(-time.Hour)})
	r.clock = base
	r.e.CheckSweeps(context.Background())

	r.prices(sym, 99, 100.5)
	if r.ph.count() != 1 || !r.active(id) {
		t.Fatalf("PDH'ye dokununca bir bildirim beklendi: %v", r.ph.sent)
	}
	if want := "🔔 BTC PDH 100.00 yukarı kırıldı"; !strings.HasPrefix(r.ph.sent[0], "🔔 BTC PDH 100") || !strings.Contains(r.ph.sent[0], "yukarı kırıldı") {
		t.Fatalf("mesaj %q, %q gibi bekleniyordu", r.ph.sent[0], want)
	}
	r.clock = base.Add(5 * time.Minute)
	r.prices(sym, 99, 100.7)
	if r.ph.count() != 1 {
		t.Fatalf("aynı PDH ikinci kez bildirildi: %v", r.ph.sent)
	}

	// The next day: a new PDH, a new alert.
	next := base.Add(24 * time.Hour)
	fl.set(levels.Level{Kind: levels.PrevDayHigh, Price: 110, From: next})
	r.clock = next.Add(time.Minute)
	r.e.CheckSweeps(context.Background())
	r.prices(sym, 109, 110.1)
	if r.ph.count() != 2 || !strings.Contains(r.ph.sent[1], "110") {
		t.Fatalf("ertesi günün PDH'si bildirilmedi: %v", r.ph.sent)
	}
}

// TestALevelTouchedBetweenSamples: a one-minute candle that reached the
// level fires it as it does a price alert.
func TestALevelTouchedBetweenSamples(t *testing.T) {
	r, fl, fb, base := levelRig(t)
	const sym = "hl:SP500"
	r.add(store.Alert{Symbol: sym, Kind: store.AlertLevel, Level: "asia_low", Mode: store.ModeEvery})
	fl.set(levels.Level{Kind: levels.AsiaLow, Price: 50, From: base.Add(-time.Hour)})
	r.clock = base.Add(time.Minute + 5*time.Second)
	r.e.CheckSweeps(context.Background())
	fb.by[market.Min1] = []market.Candle{bar(base, 51, 51.2, 49.8, 50.6)}
	r.e.CheckBars(context.Background())
	if r.ph.count() != 1 || !strings.Contains(r.ph.sent[0], "Asya düşüğü") || !strings.Contains(r.ph.sent[0], "aşağı kırıldı") {
		t.Fatalf("mumdaki dokunma: %v", r.ph.sent)
	}
}

// TestASweepLevelAlertWaitsForTheSweep: a sweep alert fires when the
// detector reports the level swept after the alert was set, not for a sweep
// from before it, and not on a touch.
func TestASweepLevelAlertWaitsForTheSweep(t *testing.T) {
	r, fl, _, base := levelRig(t)
	const sym = "yahoo:EURUSD=X"
	before := base.Add(-30 * time.Minute)
	r.add(store.Alert{Symbol: sym, Kind: store.AlertLevel, Level: "london_high", Cond: store.CondSweep, Mode: store.ModeEvery})
	once := r.add(store.Alert{Symbol: sym, Kind: store.AlertLevel, Level: "pwl", Cond: store.CondSweep})
	fl.set(
		levels.Level{Kind: levels.LondonHigh, Price: 1.1, From: base.Add(-2 * time.Hour), Swept: &before},
		levels.Level{Kind: levels.PrevWeekLow, Price: 1.05, From: base.Add(-48 * time.Hour)},
	)
	r.clock = base
	r.e.CheckSweeps(context.Background())
	r.prices(sym, 1.099, 1.101)
	if r.ph.count() != 0 {
		t.Fatalf("eski süpürme ya da dokunma bildirildi: %v", r.ph.sent)
	}
	swept := base.Add(15 * time.Minute)
	fl.set(
		levels.Level{Kind: levels.LondonHigh, Price: 1.1, From: base.Add(-2 * time.Hour), Swept: &before},
		levels.Level{Kind: levels.PrevWeekLow, Price: 1.05, From: base.Add(-48 * time.Hour), Swept: &swept},
	)
	r.clock = swept.Add(time.Minute)
	r.e.CheckSweeps(context.Background())
	r.e.CheckSweeps(context.Background())
	if r.ph.count() != 1 || !strings.Contains(r.ph.sent[0], "💧 EURUSD PWL") || r.active(once) {
		t.Fatalf("PWL süpürmesi bir kez bekleniyordu: %v", r.ph.sent)
	}
}

// TestTheSweepSwitchIgnoresLondon: the older switch names PDH/PDL, Asia and
// the week; the London range the detector now also reads does not join it.
func TestTheSweepSwitchIgnoresLondon(t *testing.T) {
	r, fl, _, base := levelRig(t)
	const sym = "binance:ETHUSDT"
	r.add(store.Alert{Symbol: sym, Kind: store.AlertSweep, Mode: store.ModeEvery})
	fl.set(levels.Level{Kind: levels.LondonLow, Price: 10, From: base.Add(-time.Hour)})
	r.clock = base
	r.e.CheckSweeps(context.Background()) // primes
	at := base.Add(time.Minute)
	fl.set(levels.Level{Kind: levels.LondonLow, Price: 10, From: base.Add(-time.Hour), Swept: &at})
	r.e.CheckSweeps(context.Background())
	if r.ph.count() != 0 {
		t.Fatalf("Londra süpürmesi eski kutuya düştü: %v", r.ph.sent)
	}
}

func TestLevelAlertsAreValidated(t *testing.T) {
	bad := []store.Alert{
		{Symbol: "x", Kind: store.AlertLevel, Level: "ny_high"},
		{Symbol: "x", Kind: store.AlertLevel, Level: "dopen", Cond: store.CondSweep},
		{Symbol: "x", Kind: store.AlertLevel, Level: "pdh", Cond: store.CondUp},
	}
	for _, a := range bad {
		if a.Validate() == nil {
			t.Fatalf("kabul edilmemeliydi: %+v", a)
		}
	}
	a := store.Alert{Symbol: "x", Kind: store.AlertLevel, Level: "dopen", Price: 5, Close: "15m"}
	if err := a.Validate(); err != nil || a.Cond != store.CondCross || a.Price != 0 || a.Close != "" {
		t.Fatalf("varsayılanlar: %v %+v", err, a)
	}
}
