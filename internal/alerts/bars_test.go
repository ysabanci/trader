package alerts

import (
	"context"
	"strings"
	"testing"
	"time"

	"trader/internal/market"
	"trader/internal/store"
)

// fakeBars serves candles by timeframe, as the feed would.
type fakeBars struct {
	by    map[market.Interval][]market.Candle
	reads int
}

func (f *fakeBars) read(_ context.Context, _ string, iv market.Interval, from, to time.Time) ([]market.Candle, error) {
	f.reads++
	var out []market.Candle
	for _, c := range f.by[iv] {
		if !c.Time.Before(from) && !c.Time.After(to) {
			out = append(out, c)
		}
	}
	return out, nil
}

func bar(t time.Time, o, h, l, c float64) market.Candle {
	return market.Candle{Time: t, Open: o, High: h, Low: l, Close: c}
}

// barRig is a rig whose clock runs after the alerts' creation, which the
// store stamps with the real time.
func barRig(t *testing.T) (*rig, *fakeBars, time.Time) {
	r := newRig(t)
	fb := &fakeBars{by: map[market.Interval][]market.Candle{}}
	r.e.bars = fb.read
	base := time.Now().UTC().Truncate(time.Minute).Add(time.Minute) // the first minute after the alerts
	return r, fb, base
}

// TestAWickBetweenSamplesFires: the samples stayed below the level, but a
// one-minute candle reached it between them. The closed candle says so; the
// direction comes from where the candle opened; a candle that began before
// the alert was set is not read.
func TestAWickBetweenSamplesFires(t *testing.T) {
	r, fb, base := barRig(t)
	const sym = "hl:SP500"
	up := r.add(store.Alert{Symbol: sym, Kind: store.AlertPrice, Price: 100, Cond: store.CondUp})
	wrongWay := r.add(store.Alert{Symbol: sym, Kind: store.AlertPrice, Price: 98.95, Cond: store.CondUp})
	down := r.add(store.Alert{Symbol: sym, Kind: store.AlertPrice, Price: 98.95, Cond: store.CondDown})

	fb.by[market.Min1] = []market.Candle{
		bar(base.Add(-time.Minute), 99, 105, 90, 99), // began before the alerts: its range may be older
		bar(base, 99, 100.5, 98.9, 99.2),             // up through 100 and down through 98.95
	}
	r.clock = base.Add(time.Minute + 5*time.Second)
	r.prices(sym, 99.0, 99.2) // the samples never saw either level
	if r.ph.count() != 0 {
		t.Fatalf("örnekler tetiklememeliydi: %v", r.ph.sent)
	}
	r.e.wickDone[sym] = base.Add(-2 * time.Minute) // so the minute the alerts were set in is read too
	r.e.CheckBars(context.Background())
	if r.ph.count() != 2 || r.active(up) || r.active(down) || !r.active(wrongWay) {
		t.Fatalf("2 alarm beklendi (100 yukarı, 98.95 aşağı): %v", r.ph.sent)
	}
	want := "🔔 SP500 100.00 yukarı kırıldı · " + base.In(trTime).Format("15:04") + " mumunda"
	if !strings.HasPrefix(r.ph.sent[0], "🔔 SP500 100") || !strings.Contains(r.ph.sent[0], base.In(trTime).Format("15:04")+" mumunda") {
		t.Fatalf("mesaj %q, %q gibi bekleniyordu", r.ph.sent[0], want)
	}

	// The same minute is not read twice.
	r.e.CheckBars(context.Background())
	if fb.reads != 1 || r.ph.count() != 2 {
		t.Fatalf("aynı dakika yeniden okundu: %d okuma, %v", fb.reads, r.ph.sent)
	}
}

// TestASampleAndItsCandleFireOnce: an every-time alert a sample fired inside
// a minute is not fired again when that minute's candle is read.
func TestASampleAndItsCandleFireOnce(t *testing.T) {
	r, fb, base := barRig(t)
	const sym = "binance:BTCUSDT"
	id := r.add(store.Alert{Symbol: sym, Kind: store.AlertPrice, Price: 100, Cond: store.CondCross, Mode: store.ModeEvery})
	r.clock = base.Add(2 * time.Second)
	r.prices(sym, 99, 100.2)
	if r.ph.count() != 1 {
		t.Fatalf("örnek tetiklemeliydi: %v", r.ph.sent)
	}
	fb.by[market.Min1] = []market.Candle{bar(base, 99, 100.4, 98.8, 100.1)}
	r.clock = base.Add(time.Minute + 70*time.Second) // past the cooldown, too
	r.e.wickDone[sym] = base.Add(-time.Minute)
	r.e.CheckBars(context.Background())
	if r.ph.count() != 1 || !r.active(id) {
		t.Fatalf("aynı hareket iki kez bildirildi: %v", r.ph.sent)
	}
}

// TestACloseAlertWaitsForTheClose: an alert set on a candle close ignores
// the samples, fires once when a candle of its timeframe closes beyond the
// level after the one before closed short of it, and does not count a close
// from before the alert existed.
func TestACloseAlertWaitsForTheClose(t *testing.T) {
	r, fb, base := barRig(t)
	const sym = "yahoo:EURUSD=X"
	id := r.add(store.Alert{Symbol: sym, Kind: store.AlertPrice, Price: 1.1, Cond: store.CondUp, Close: "15m"})
	zone := r.add(store.Alert{Symbol: sym, Kind: store.AlertZone, Points: []store.AlertPoint{{Price: 1.099}, {Price: 1.1005}}, Close: "15m"})

	q := base.Truncate(15 * time.Minute)
	fb.by[market.Min15] = []market.Candle{
		bar(q.Add(-30*time.Minute), 1.098, 1.102, 1.097, 1.1010), // closed before the alert: above
		bar(q.Add(-15*time.Minute), 1.1010, 1.1012, 1.0970, 1.0980),
	}
	r.clock = q.Add(5 * time.Second)
	r.prices(sym, 1.098, 1.1003) // a sample through the level is not a close
	r.e.CheckBars(context.Background())
	if r.ph.count() != 0 {
		t.Fatalf("kapanıştan önce ya da alarmdan önceki kapanışla tetiklendi: %v", r.ph.sent)
	}

	// The candle forming when the alert was set closes above the level and
	// inside the zone.
	fb.by[market.Min15] = append(fb.by[market.Min15], bar(q, 1.0980, 1.1004, 1.0975, 1.1002))
	r.clock = q.Add(15*time.Minute + 3*time.Second)
	r.e.CheckBars(context.Background())
	if r.ph.count() != 2 || r.active(id) || r.active(zone) {
		t.Fatalf("kapanışta iki alarm beklendi: %v", r.ph.sent)
	}
	if !strings.Contains(r.ph.sent[0], "yukarı kırıldı · 15 dk kapanış 1.10020") {
		t.Fatalf("mesaj: %q", r.ph.sent[0])
	}
	if !strings.Contains(r.ph.sent[1], "bölgesine girdi · 15 dk kapanış") {
		t.Fatalf("bölge mesajı: %q", r.ph.sent[1])
	}
	// Asked again before the next candle can have closed: nothing is read.
	reads := fb.reads
	r.clock = r.clock.Add(time.Minute)
	r.e.CheckBars(context.Background())
	if fb.reads != reads {
		t.Fatalf("sonraki kapanıştan önce yeniden okundu")
	}
}

// TestZoneExitByWickAndByClose: an exit alert fires on a minute candle that
// opened inside and reached past an edge, and its close version on a candle
// that closed outside after one that closed inside.
func TestZoneExitByWickAndByClose(t *testing.T) {
	r, fb, base := barRig(t)
	const sym = "hl:SP500"
	pts := []store.AlertPoint{{Price: 100}, {Price: 105}}
	wick := r.add(store.Alert{Symbol: sym, Kind: store.AlertZone, Cond: store.CondExit, Points: pts})
	outside := r.add(store.Alert{Symbol: sym, Kind: store.AlertZone, Cond: store.CondExit, Points: pts, Close: "15m"})

	fb.by[market.Min1] = []market.Candle{
		bar(base, 106, 107, 104, 104.5),                    // opened outside: coming in is no exit
		bar(base.Add(time.Minute), 104.5, 105.4, 103, 104), // opened inside, a wick above 105
	}
	r.clock = base.Add(2*time.Minute + 5*time.Second)
	r.e.wickDone[sym] = base.Add(-time.Minute)
	r.e.CheckBars(context.Background())
	if r.ph.count() != 1 || r.active(wick) || !strings.Contains(r.ph.sent[0], "bölgesinden çıktı") {
		t.Fatalf("fitille çıkış: %v", r.ph.sent)
	}

	// The quarter is taken from where the clock stands, not from base: a base
	// in a quarter's last minutes would set the clock back. And a minute on,
	// as the engine waits that long after the first look found no quarter
	// bars before it reads them again.
	q := r.clock.Add(time.Minute).Truncate(15 * time.Minute)
	fb.by[market.Min15] = []market.Candle{
		bar(q.Add(-15*time.Minute), 101, 104, 100.5, 103), // closed inside
		bar(q, 103, 104, 98, 99),                          // closed below
	}
	r.clock = q.Add(15*time.Minute + 3*time.Second)
	r.e.CheckBars(context.Background())
	if r.ph.count() != 2 || r.active(outside) || !strings.Contains(r.ph.sent[1], "bölgesinden çıktı · 15 dk kapanış") {
		t.Fatalf("kapanışla çıkış: %v", r.ph.sent)
	}
}

// TestACloseAlertOnALine compares each close with the line where it stood
// at that close.
func TestACloseAlertOnALine(t *testing.T) {
	r, fb, base := barRig(t)
	const sym = "binance:ETHUSDT"
	h := base.Truncate(time.Hour).Add(time.Hour)
	// Rising one a minute: 100 at h-1h, 160 at h, 220 at h+1h.
	pts := []store.AlertPoint{{Time: h.Add(-time.Hour).Unix(), Price: 100}, {Time: h.Unix(), Price: 160}}
	r.add(store.Alert{Symbol: sym, Kind: store.AlertLine, Points: pts, Cond: store.CondUp, Close: "1h"})
	fb.by[market.Hour1] = []market.Candle{
		bar(h.Add(-time.Hour), 150, 165, 140, 155), // closes at h below the line (160)
		bar(h, 155, 230, 150, 200),                 // closes at h+1h below the line (220), above 160
	}
	r.clock = h.Add(time.Hour + 5*time.Second)
	r.e.CheckBars(context.Background())
	if r.ph.count() != 0 {
		t.Fatalf("kapanış o anki çizginin altındaydı: %v", r.ph.sent)
	}
	fb.by[market.Hour1] = append(fb.by[market.Hour1], bar(h.Add(time.Hour), 200, 290, 195, 285)) // above 280
	r.clock = h.Add(2*time.Hour + 5*time.Second)
	r.e.CheckBars(context.Background())
	if r.ph.count() != 1 || !strings.Contains(r.ph.sent[0], "1 saatlik kapanış") {
		t.Fatalf("çizgi kapanış alarmı: %v", r.ph.sent)
	}
}

// TestCloseFramesAreValidated: an unknown timeframe is refused, and a sweep
// alert takes none.
func TestCloseFramesAreValidated(t *testing.T) {
	a := store.Alert{Symbol: "x", Kind: store.AlertPrice, Price: 1, Cond: store.CondUp, Close: "2h"}
	if a.Validate() == nil {
		t.Fatal("bilinmeyen periyot kabul edildi")
	}
	s := store.Alert{Symbol: "x", Kind: store.AlertSweep, Close: "15m"}
	if err := s.Validate(); err != nil || s.Close != "" {
		t.Fatalf("süpürme alarmı: %v %q", err, s.Close)
	}
}
