package alerts

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"trader/internal/levels"
	"trader/internal/live"
	"trader/internal/notify"
	"trader/internal/store"
)

type phone struct {
	mu    sync.Mutex
	sent  []string
	kinds []string
}

// Tell stands in for the server's: only the administrator's messages reach
// this phone.
func (p *phone) Tell(owner, kind, text string) bool {
	if owner != admin {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sent = append(p.sent, text)
	p.kinds = append(p.kinds, kind)
	return true
}

func (p *phone) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.sent)
}

const admin = "sahip@example.com"

type rig struct {
	t     *testing.T
	st    *store.Store
	hub   *live.Hub
	ph    *phone
	e     *Engine
	clock time.Time
}

func newRig(t *testing.T) *rig {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	r := &rig{t: t, st: st, hub: live.NewHub(), ph: &phone{}, clock: time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)}
	r.e = New(st, r.hub, r.ph, nil, nil)
	r.e.now = func() time.Time { return r.clock }
	return r
}

func (r *rig) add(a store.Alert) int64 {
	r.t.Helper()
	if a.Owner == "" {
		a.Owner = admin
	}
	id, err := r.st.AddAlert(a)
	if err != nil {
		r.t.Fatal(err)
	}
	r.e.load()
	return id
}

func (r *rig) active(id int64) bool {
	r.t.Helper()
	a, err := r.st.Alert(admin, id)
	if err != nil {
		r.t.Fatal(err)
	}
	return a.Active
}

func (r *rig) prices(sym string, ps ...float64) {
	for _, p := range ps {
		r.e.OnPrice(sym, p)
	}
}

// TestPriceAlertFiresOnceThenDisarms: a once-alert fires on the move through
// its level, is switched off in the same write, and stays quiet afterwards —
// the alert most people set is "tell me when it gets there", not a siren.
func TestPriceAlertFiresOnceThenDisarms(t *testing.T) {
	r := newRig(t)
	id := r.add(store.Alert{Symbol: "yahoo:EURUSD=X", Kind: store.AlertPrice, Price: 1.1250, Cond: store.CondUp})

	r.prices("yahoo:EURUSD=X", 1.1240, 1.1245) // below, approaching
	if r.ph.count() != 0 {
		t.Fatal("seviyeye varmadan tetiklendi")
	}
	r.prices("yahoo:EURUSD=X", 1.1252) // through it
	if r.ph.count() != 1 {
		t.Fatalf("%d bildirim, 1 bekleniyordu", r.ph.count())
	}
	if r.active(id) {
		t.Fatal("bir kezlik alarm tetiklendikten sonra hâlâ kurulu")
	}
	r.prices("yahoo:EURUSD=X", 1.1240, 1.1260)
	if r.ph.count() != 1 {
		t.Fatal("kapanmış alarm yeniden tetiklendi")
	}
	if !strings.Contains(r.ph.sent[0], "EURUSD") || !strings.Contains(r.ph.sent[0], "1.12500") || !strings.Contains(r.ph.sent[0], "yukarı") {
		t.Fatalf("mesaj eksik: %q", r.ph.sent[0])
	}
	// One line of what happened: no clock, no session, no reading of it.
	if want := "🔔 EURUSD 1.12500 yukarı kırıldı"; r.ph.sent[0] != want {
		t.Fatalf("mesaj %q, %q bekleniyordu", r.ph.sent[0], want)
	}
	if r.ph.kinds[0] != notify.KindAlert {
		t.Fatalf("fiyat alarmı %q türüyle gitti", r.ph.kinds[0])
	}
}

// TestFirstPriceIsOnlyAReference: after a restart the first price has nothing
// to be compared with. Firing on it — because it happens to sit above a level
// — would report a cross nobody saw.
func TestFirstPriceIsOnlyAReference(t *testing.T) {
	r := newRig(t)
	r.add(store.Alert{Symbol: "binance:BTCUSDT", Kind: store.AlertPrice, Price: 80000, Cond: store.CondCross})
	r.prices("binance:BTCUSDT", 81000)
	if r.ph.count() != 0 {
		t.Fatal("ilk fiyatla tetiklendi")
	}
}

// TestDownAlertIgnoresTheUpwardCross: direction matters.
func TestDownAlertIgnoresTheUpwardCross(t *testing.T) {
	r := newRig(t)
	r.add(store.Alert{Symbol: "S", Kind: store.AlertPrice, Price: 100, Cond: store.CondDown})
	r.prices("S", 99, 101)
	if r.ph.count() != 0 {
		t.Fatal("aşağı alarmı yukarı kesişte tetiklendi")
	}
	r.prices("S", 99.5)
	if r.ph.count() != 1 || !strings.Contains(r.ph.sent[0], "aşağı") {
		t.Fatalf("aşağı kesiş bildirilmedi: %v", r.ph.sent)
	}
}

// TestEveryTimeAlertCoolsDown: chop across a level must not flood the phone.
func TestEveryTimeAlertCoolsDown(t *testing.T) {
	r := newRig(t)
	id := r.add(store.Alert{Symbol: "S", Kind: store.AlertPrice, Price: 100, Cond: store.CondCross, Mode: store.ModeEvery})
	r.prices("S", 99, 101, 99, 101, 99) // four crosses within the same minute
	if r.ph.count() != 1 {
		t.Fatalf("%d bildirim, soğuma süresinde 1 bekleniyordu", r.ph.count())
	}
	r.clock = r.clock.Add(61 * time.Second)
	r.prices("S", 101)
	if r.ph.count() != 2 {
		t.Fatalf("soğuma bitince tetiklenmedi: %d", r.ph.count())
	}
	if !r.active(id) {
		t.Fatal("her seferinde alarmı kapanmamalı")
	}
}

// TestLineAlertFollowsTheSlopePastItsEnd: a rising trend line drawn between
// two lows is broken after its second anchor; the alert watches the line
// where it would be now, not where it was drawn to.
func TestLineAlertFollowsTheSlopePastItsEnd(t *testing.T) {
	r := newRig(t)
	t0 := r.clock.Add(-4 * time.Hour).Unix()
	t1 := r.clock.Add(-2 * time.Hour).Unix()
	// 100 → 102 over two hours: at "now", two hours later, the line is at 104.
	r.add(store.Alert{Symbol: "S", Kind: store.AlertLine, Cond: store.CondDown,
		Points: []store.AlertPoint{{Time: t0, Price: 100}, {Time: t1, Price: 102}}})
	r.prices("S", 104.5, 103.9)
	if r.ph.count() != 1 {
		t.Fatalf("uzatılmış çizginin kırılması bildirilmedi: %d", r.ph.count())
	}
	if lv := lineAt([]store.AlertPoint{{Time: t0, Price: 100}, {Time: t1, Price: 102}}, r.clock.Unix()); lv < 103.99 || lv > 104.01 {
		t.Fatalf("çizgi şu an %v, 104 bekleniyordu", lv)
	}
}

// TestZoneAlertFiresOnEntryFromEitherSide: an order block is a band; reaching
// into it from above or below is the event, moving around inside is not.
func TestZoneAlertFiresOnEntryFromEitherSide(t *testing.T) {
	r := newRig(t)
	r.add(store.Alert{Symbol: "S", Kind: store.AlertZone, Mode: store.ModeEvery,
		Points: []store.AlertPoint{{Time: 1, Price: 105}, {Time: 2, Price: 100}}})
	r.prices("S", 110, 104) // from above, into the band
	if r.ph.count() != 1 {
		t.Fatalf("yukarıdan girişte %d bildirim", r.ph.count())
	}
	r.prices("S", 103, 101) // still inside
	if r.ph.count() != 1 {
		t.Fatal("bölge içinde gezinmek tetikledi")
	}
	r.clock = r.clock.Add(2 * time.Minute)
	r.prices("S", 95, 100.5) // out below, back in
	if r.ph.count() != 2 {
		t.Fatalf("aşağıdan girişte bildirim yok: %d", r.ph.count())
	}
}

// TestZoneExitAlertFiresOnLeaving: TradingView's "exiting channel". Moving
// about inside or coming in is quiet; leaving by either edge fires.
func TestZoneExitAlertFiresOnLeaving(t *testing.T) {
	r := newRig(t)
	r.add(store.Alert{Symbol: "S", Kind: store.AlertZone, Cond: store.CondExit, Mode: store.ModeEvery,
		Points: []store.AlertPoint{{Time: 1, Price: 105}, {Time: 2, Price: 100}}})
	r.prices("S", 110, 104, 101) // comes in, moves inside
	if r.ph.count() != 0 {
		t.Fatalf("girişte ya da içeride tetiklendi: %v", r.ph.sent)
	}
	r.prices("S", 99) // out below
	if r.ph.count() != 1 || !strings.Contains(r.ph.sent[0], "100.000–105.000 bölgesinden çıktı") {
		t.Fatalf("aşağıdan çıkış: %v", r.ph.sent)
	}
	r.clock = r.clock.Add(2 * time.Minute)
	r.prices("S", 102, 106) // back in, out above
	if r.ph.count() != 2 {
		t.Fatalf("yukarıdan çıkışta bildirim yok: %v", r.ph.sent)
	}
}

// TestZoneConditionIsKept: a zone takes enter or exit; anything else is read
// as enter, as before exit could be chosen.
func TestZoneConditionIsKept(t *testing.T) {
	r := newRig(t)
	pts := []store.AlertPoint{{Time: 1, Price: 105}, {Time: 2, Price: 100}}
	exit := r.add(store.Alert{Symbol: "S", Kind: store.AlertZone, Cond: store.CondExit, Points: pts})
	other := r.add(store.Alert{Symbol: "S", Kind: store.AlertZone, Cond: store.CondCross, Points: pts})
	for id, want := range map[int64]string{exit: store.CondExit, other: store.CondEnter} {
		a, err := r.st.Alert(admin, id)
		if err != nil || a.Cond != want {
			t.Fatalf("alarm %d koşulu %q, %q bekleniyordu (%v)", id, a.Cond, want, err)
		}
	}
	cond := store.CondExit
	if _, err := r.st.UpdateAlert(admin, other, store.AlertPatch{Cond: &cond}); err != nil {
		t.Fatal(err)
	}
	if a, _ := r.st.Alert(admin, other); a.Cond != store.CondExit {
		t.Fatalf("düzenlenince koşul %q", a.Cond)
	}
}

// TestPriceAlertMovesWhenItsLineIsDragged: the level a price alert waits for
// is changed in place, and the engine watches the new one; an alert on a
// drawing refuses, as the drawing carries its level.
func TestPriceAlertMovesWhenItsLineIsDragged(t *testing.T) {
	r := newRig(t)
	id := r.add(store.Alert{Symbol: "S", Kind: store.AlertPrice, Price: 100, Cond: store.CondCross})
	to := 120.0
	a, err := r.st.UpdateAlert(admin, id, store.AlertPatch{Price: &to})
	if err != nil || a.Price != 120 {
		t.Fatalf("fiyat değişmedi: %v %v", a.Price, err)
	}
	r.e.load()
	r.prices("S", 99, 101) // through the old level
	if r.ph.count() != 0 {
		t.Fatalf("eski seviyede tetiklendi: %v", r.ph.sent)
	}
	r.prices("S", 121)
	if r.ph.count() != 1 || r.active(id) {
		t.Fatalf("yeni seviyede tetiklenmedi: %v", r.ph.sent)
	}

	zero := 0.0
	if _, err := r.st.UpdateAlert(admin, id, store.AlertPatch{Price: &zero}); err == nil {
		t.Fatal("sıfır fiyat kabul edildi")
	}
	drawn := r.add(store.Alert{Symbol: "S", Kind: store.AlertPrice, Price: 100, Cond: store.CondCross, DrawingID: "d1", Tool: "horizontal"})
	if _, err := r.st.UpdateAlert(admin, drawn, store.AlertPatch{Price: &to}); err == nil {
		t.Fatal("çizime bağlı alarmın fiyatı elle değişti")
	}
}

// TestExpiredAlertIsDisarmedAndNeverFires.
func TestExpiredAlertIsDisarmedAndNeverFires(t *testing.T) {
	r := newRig(t)
	exp := r.clock.Add(time.Hour)
	id := r.add(store.Alert{Symbol: "S", Kind: store.AlertPrice, Price: 100, Cond: store.CondUp, Expires: &exp})
	ch, cancel := r.hub.Subscribe()
	defer cancel()
	r.clock = r.clock.Add(2 * time.Hour)
	r.prices("S", 99, 101)
	if r.ph.count() != 0 {
		t.Fatal("süresi dolmuş alarm tetiklendi")
	}
	r.e.Expire()
	if r.active(id) {
		t.Fatal("süresi dolan alarm kapatılmadı")
	}
	select {
	case ev := <-ch:
		if ev.Type != "alerts" || ev.Owner != admin {
			t.Fatalf("beklenmeyen olay %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("liste yenileme olayı yayınlanmadı")
	}
}

// TestTelegramOnlyCarriesTheAdministratorsAlerts: the chat is one person's.
// Another account's alert reaches that account's page, never the chat.
func TestTelegramOnlyCarriesTheAdministratorsAlerts(t *testing.T) {
	r := newRig(t)
	r.add(store.Alert{Owner: "misafir@example.com", Symbol: "S", Kind: store.AlertPrice, Price: 100, Cond: store.CondUp})
	ch, cancel := r.hub.Subscribe()
	defer cancel()
	r.prices("S", 99, 101)
	if r.ph.count() != 0 {
		t.Fatal("başka hesabın alarmı yöneticinin Telegram'ına gitti")
	}
	select {
	case ev := <-ch:
		if ev.Type != "alert" || ev.Owner != "misafir@example.com" {
			t.Fatalf("olay sahibine adreslenmedi: %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("sayfaya alarm olayı gitmedi")
	}
}

// TestSweepAlertDoesNotReportOldSweeps: the first reading only learns what is
// already swept; a level swept after the alert was set is the news.
func TestSweepAlertDoesNotReportOldSweeps(t *testing.T) {
	r := newRig(t)
	old := r.clock.Add(-3 * time.Hour)
	reading := []levels.Level{
		{Kind: levels.PrevDayHigh, Label: "PDH", Price: 1.13, From: r.clock.Add(-10 * time.Hour), Swept: &old},
		{Kind: levels.AsiaLow, Label: "Asya L", Price: 1.12, From: r.clock.Add(-6 * time.Hour),
			WindowStart: r.clock.Add(-10 * time.Hour), WindowEnd: r.clock.Add(-6 * time.Hour)},
	}
	r.e.sweeps = func(context.Context, string) ([]levels.Level, error) { return reading, nil }
	r.add(store.Alert{Symbol: "yahoo:EURUSD=X", Kind: store.AlertSweep, Mode: store.ModeEvery})

	r.e.CheckSweeps(context.Background())
	if r.ph.count() != 0 {
		t.Fatalf("eski süpürme haber olarak gönderildi: %v", r.ph.sent)
	}
	now := r.clock
	reading[1].Swept = &now
	r.prices("yahoo:EURUSD=X", 1.1210, 1.1215)
	r.e.CheckSweeps(context.Background())
	if r.ph.count() != 1 {
		t.Fatalf("yeni süpürme bildirilmedi: %v", r.ph.sent)
	}
	// The message says which level was swept, at what price — nothing more.
	if want := "💧 EURUSD Asya düşüğü 1.12000 süpürüldü"; r.ph.sent[0] != want {
		t.Fatalf("süpürme mesajı %q, %q bekleniyordu", r.ph.sent[0], want)
	}
	if r.ph.kinds[0] != notify.KindSweep {
		t.Fatalf("süpürme %q türüyle gitti", r.ph.kinds[0])
	}
	r.e.CheckSweeps(context.Background())
	if r.ph.count() != 1 {
		t.Fatal("aynı süpürme ikinci kez bildirildi")
	}
}

// TestFromDrawingReadsBothDataShapes: the panel stores a drawing's data as a
// JSON string holding the JSON; older rows and tests hold the object itself.
func TestFromDrawingReadsBothDataShapes(t *testing.T) {
	obj := `{"points":[{"time":1700000000,"price":1.1},{"time":1700003600,"price":1.2}],"style":{}}`
	wrapped, _ := json.Marshal(obj)
	for _, data := range []json.RawMessage{json.RawMessage(obj), json.RawMessage(wrapped)} {
		kind, _, pts, ok := FromDrawing("trend", data)
		if !ok || kind != store.AlertLine || len(pts) != 2 || pts[1].Price != 1.2 {
			t.Fatalf("trend okunamadı: %v %v %v", kind, pts, ok)
		}
		kind, price, _, ok := FromDrawing("horizontal", data)
		if !ok || kind != store.AlertPrice || price != 1.1 {
			t.Fatalf("yatay çizgi okunamadı: %v %v", kind, price)
		}
		if kind, _, _, ok := FromDrawing("fvg", data); !ok || kind != store.AlertZone {
			t.Fatal("FVG bölge olarak okunamadı")
		}
		if _, _, _, ok := FromDrawing("fibRetracement", data); ok {
			t.Fatal("alarm taşımayan araç kabul edildi")
		}
	}
}

// A price that moves over the weekend is the perpetual's: an alert on gold waits
// for the market, and is told on Monday of a level the open went over.
func TestTheWeekendFiresNoAlert(t *testing.T) {
	const gold = "binancef:XAUUSDT"
	weekend := func(price float64) live.Quote {
		return live.Quote{Symbol: gold, Price: price, Closed: true, Market: 3640}
	}
	r := newRig(t)
	id := r.add(store.Alert{Symbol: gold, Kind: store.AlertPrice, Price: 3650, Cond: store.CondUp})
	r.e.OnQuote(live.Quote{Symbol: gold, Price: 3640})
	r.e.OnQuote(weekend(3655))
	r.e.OnQuote(weekend(3645))
	r.e.OnQuote(weekend(3660))
	if r.ph.count() != 0 || !r.active(id) {
		t.Fatalf("hafta sonu çaldı: %d", r.ph.count())
	}
	r.e.OnQuote(live.Quote{Symbol: gold, Price: 3652})
	if r.ph.count() != 1 {
		t.Fatalf("açılışın aştığı seviye: %d bildirim", r.ph.count())
	}

	// The same for a process that was started over the weekend.
	r = newRig(t)
	r.add(store.Alert{Symbol: gold, Kind: store.AlertPrice, Price: 3650, Cond: store.CondUp})
	r.e.OnQuote(weekend(3655))
	r.e.OnQuote(live.Quote{Symbol: gold, Price: 3652})
	if r.ph.count() != 1 {
		t.Fatalf("hafta sonu açılan sunucuda: %d bildirim", r.ph.count())
	}
}

// A new alert measures its first move from a price it has seen, not from the one
// the symbol stood at when somebody last had it open.
func TestANewAlertForgetsAnOldPrice(t *testing.T) {
	const sym = "binance:DOGEUSDT"
	r := newRig(t)
	r.prices(sym, 0.10)
	r.add(store.Alert{Symbol: sym, Kind: store.AlertPrice, Price: 0.15, Cond: store.CondUp})
	r.prices(sym, 0.20)
	if r.ph.count() != 0 {
		t.Fatal("eski fiyattan ölçülüp hemen çaldı")
	}
	r.prices(sym, 0.14, 0.16)
	if r.ph.count() != 1 {
		t.Fatalf("%d bildirim, 1 bekleniyordu", r.ph.count())
	}
}
