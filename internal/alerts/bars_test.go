package alerts

import (
	"context"
	"errors"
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

// TestTwoClosesAtOnce: the source was a candle late, so one look finds two new
// closes. The first of them crossed the level and the second stayed beyond it;
// comparing the last two alone would never see the crossing.
func TestTwoClosesAtOnce(t *testing.T) {
	r, fb, base := barRig(t)
	const sym = "hl:SP500"
	id := r.add(store.Alert{Symbol: sym, Kind: store.AlertPrice, Price: 100, Cond: store.CondUp, Close: "1m"})
	fb.by[market.Min1] = []market.Candle{bar(base, 99, 99.5, 98, 99), bar(base.Add(time.Minute), 99, 99.5, 98, 99)}
	r.clock = base.Add(2*time.Minute + 5*time.Second)
	r.e.CheckBars(context.Background())
	r.clock = base.Add(3*time.Minute + 5*time.Second)
	r.e.CheckBars(context.Background()) // nothing new from the source yet
	if r.ph.count() != 0 {
		t.Fatalf("henüz geçiş yok: %v", r.ph.sent)
	}
	fb.by[market.Min1] = append(fb.by[market.Min1],
		bar(base.Add(2*time.Minute), 99, 101.5, 99, 101), bar(base.Add(3*time.Minute), 101, 102, 100.5, 101.5))
	r.clock = base.Add(4*time.Minute + 6*time.Second)
	r.e.CheckBars(context.Background())
	if r.ph.count() != 1 || r.active(id) || !strings.Contains(r.ph.sent[0], "1 dk kapanış 101") {
		t.Fatalf("aradaki kapanış bir kez çalmalıydı: %v", r.ph.sent)
	}
}

// TestARestartLooksBackToTheLastRun: a level touched, and another closed
// beyond, while the server was away. The new run reads on from where the last
// one stopped, and does not tell again what that one told.
func TestARestartLooksBackToTheLastRun(t *testing.T) {
	r, fb, base := barRig(t)
	const sym = "hl:SP500"
	touch := r.add(store.Alert{Symbol: sym, Kind: store.AlertPrice, Price: 100, Cond: store.CondUp})
	closed := r.add(store.Alert{Symbol: sym, Kind: store.AlertPrice, Price: 97, Cond: store.CondDown, Close: "5m"})
	every := r.add(store.Alert{Symbol: sym, Kind: store.AlertPrice, Price: 95, Cond: store.CondDown, Mode: store.ModeEvery})
	five := base.Truncate(5 * time.Minute).Add(5 * time.Minute)

	fb.by[market.Min1] = []market.Candle{bar(five, 96, 96, 94.8, 96)} // told by the first run
	fb.by[market.Min5] = []market.Candle{bar(five.Add(-10*time.Minute), 98, 98, 98, 98), bar(five.Add(-5*time.Minute), 98, 98, 98, 98)}
	r.clock = five.Add(time.Minute + 5*time.Second)
	r.e.CheckBars(context.Background())
	if r.ph.count() != 1 {
		t.Fatalf("ilk çalışma 95'i bildirmeliydi: %v", r.ph.sent)
	}

	// Away for eighteen minutes: 100 is touched in the third, and a five-minute
	// candle closes under 97 while another follows it there.
	next := New(r.st, r.e.hub, r.e.tg, nil, fb.read)
	next.now = r.e.now
	next.away = next.lastLook()
	if !next.away.Equal(r.clock) {
		t.Fatalf("son bakış %v, %v bekleniyordu", next.away, r.clock)
	}
	next.load()
	fb.by[market.Min1] = append(fb.by[market.Min1],
		bar(five.Add(3*time.Minute), 99, 100.4, 98, 98.5), bar(five.Add(19*time.Minute), 96, 96.2, 95.9, 96))
	fb.by[market.Min5] = append(fb.by[market.Min5], bar(five, 98, 98, 98, 98),
		bar(five.Add(5*time.Minute), 98, 98, 96, 96.5), bar(five.Add(10*time.Minute), 96.5, 96.8, 96, 96.2))
	r.clock = five.Add(20*time.Minute + 5*time.Second)
	next.CheckBars(context.Background())
	if r.active(touch) || r.active(closed) || !r.active(every) || r.ph.count() != 3 {
		t.Fatalf("aradaki temas ve kapanış birer kez bildirilmeliydi: %v", r.ph.sent)
	}
	all := strings.Join(r.ph.sent[1:], "\n")
	at := func(d time.Duration) string { return five.Add(d).In(trTime).Format("15:04") }
	if !strings.Contains(all, at(3*time.Minute)+" mumunda") || !strings.Contains(all, "("+at(10*time.Minute)+")") {
		t.Fatalf("saatleri yazmalıydı: %q", all)
	}
}

// TestAFailedReadKeepsTheMark: while a source does not answer, the mark a
// restart would go by stays where the candles were last read.
func TestAFailedReadKeepsTheMark(t *testing.T) {
	r, fb, base := barRig(t)
	r.add(store.Alert{Symbol: "hl:SP500", Kind: store.AlertPrice, Price: 100, Cond: store.CondUp})
	r.clock = base.Add(time.Minute + 5*time.Second)
	r.e.CheckBars(context.Background())
	read := r.e.lastLook()
	r.e.bars = func(context.Context, string, market.Interval, time.Time, time.Time) ([]market.Candle, error) {
		return nil, errors.New("kaynak yanıt vermiyor")
	}
	r.clock = base.Add(9 * time.Minute)
	r.e.CheckBars(context.Background())
	if got := r.e.lastLook(); read.IsZero() || !got.Equal(read) {
		t.Fatalf("işaret %v → %v, yerinde kalmalıydı", read, got)
	}
	r.e.bars = fb.read
	r.clock = base.Add(10 * time.Minute)
	r.e.CheckBars(context.Background())
	if got := r.e.lastLook(); !got.Equal(r.clock) {
		t.Fatalf("okuma düzelince işaret %v, %v bekleniyordu", got, r.clock)
	}
}
