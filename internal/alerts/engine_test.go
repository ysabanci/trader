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

func (p *phone) Send(kind, text string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sent = append(p.sent, text)
	p.kinds = append(p.kinds, kind)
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
	r.e = New(st, r.hub, r.ph, func(o string) bool { return o == admin }, nil)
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
	if !strings.Contains(r.ph.sent[0], "🕒") || !strings.Contains(r.ph.sent[0], "seans") {
		t.Fatalf("mesajda saat ve seans yok: %q", r.ph.sent[0])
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
	// The message says whose stops went, at which level and from which
	// window, with the price now and the session it happened in.
	for _, want := range []string{"EURUSD 1.12150", "Sell-side likidite alındı", "Asya seansı düşüğü 1.12000",
		"satış stopları", "ölçüldüğü aralık", "tek başına sinyal değil", "🕒"} {
		if !strings.Contains(r.ph.sent[0], want) {
			t.Fatalf("süpürme mesajında %q yok:\n%s", want, r.ph.sent[0])
		}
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
