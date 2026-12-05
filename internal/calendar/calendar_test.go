package calendar

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"trader/internal/store"
)

// week is the export's real shape: windows-1252, GMT dates and clocks, CDATA.
const week = `<?xml version="1.0" encoding="windows-1252"?>
<weeklyevents>
	<event>
		<title>CPI m/m</title>
		<country>USD</country>
		<date><![CDATA[10-19-2026]]></date>
		<time><![CDATA[12:30pm]]></time>
		<impact><![CDATA[High]]></impact>
		<forecast><![CDATA[0.3%]]></forecast>
		<previous><![CDATA[0.4%]]></previous>
		<url><![CDATA[https://www.forexfactory.com/calendar/80-us-cpi-mm]]></url>
	</event>
	<event>
		<title>Core CPI m/m</title>
		<country>USD</country>
		<date><![CDATA[10-19-2026]]></date>
		<time><![CDATA[12:30pm]]></time>
		<impact><![CDATA[High]]></impact>
		<forecast><![CDATA[0.3%]]></forecast>
		<previous />
		<url><![CDATA[javascript:alert(1)]]></url>
	</event>
	<event>
		<title>ECB President Lagarde Speaks</title>
		<country>EUR</country>
		<date><![CDATA[10-20-2026]]></date>
		<time><![CDATA[9:00am]]></time>
		<impact><![CDATA[Medium]]></impact>
		<forecast />
		<previous />
	</event>
	<event>
		<title>ECB President Lagarde Speaks</title>
		<country>EUR</country>
		<date><![CDATA[10-20-2026]]></date>
		<time><![CDATA[3:15pm]]></time>
		<impact><![CDATA[High]]></impact>
		<forecast />
		<previous />
	</event>
	<event>
		<title>Bank Holiday ` + "\x96" + ` Labour Day</title>
		<country>NZD</country>
		<date><![CDATA[10-21-2026]]></date>
		<time><![CDATA[All Day]]></time>
		<impact><![CDATA[Holiday]]></impact>
		<forecast />
		<previous />
	</event>
	<event>
		<title>OPEC-JMMC Meetings</title>
		<country>All</country>
		<date><![CDATA[10-22-2026]]></date>
		<time><![CDATA[Tentative]]></time>
		<impact><![CDATA[Low]]></impact>
		<forecast />
		<previous />
	</event>
</weeklyevents>`

func TestParseReadsTheExport(t *testing.T) {
	evs, err := Parse([]byte(week))
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 6 {
		t.Fatalf("6 olay beklendi, %d", len(evs))
	}
	cpi := evs[0]
	// 12:30pm GMT is 08:30 in New York — the hour US data is released.
	if want := time.Date(2026, 10, 19, 12, 30, 0, 0, time.UTC); !cpi.Time.Equal(want) {
		t.Fatalf("CPI saati %v, beklenen %v", cpi.Time, want)
	}
	if cpi.Impact != store.ImpactHigh || cpi.Currency != "USD" || cpi.Forecast != "0.3%" || cpi.Previous != "0.4%" {
		t.Fatalf("CPI alanları yanlış: %+v", cpi)
	}
	if !strings.HasPrefix(cpi.URL, "https://www.forexfactory.com/") {
		t.Fatalf("bağlantı düştü: %q", cpi.URL)
	}
	if evs[1].URL != "" {
		t.Fatalf("https olmayan bağlantı tutuldu: %q", evs[1].URL)
	}
	if evs[2].Impact != store.ImpactMedium || evs[2].Time.Hour() != 9 {
		t.Fatalf("Lagarde 1: %+v", evs[2])
	}
	// The same speech twice in one day is two events, not one overwriting the other.
	if evs[2].ID == evs[3].ID {
		t.Fatal("aynı gün aynı isimli iki olay aynı kimliği aldı")
	}
	hol := evs[4]
	if !hol.AllDay || hol.Timed() || hol.Impact != store.ImpactHoliday {
		t.Fatalf("tatil gün boyu olmalı: %+v", hol)
	}
	if hol.Title != "Bank Holiday – Labour Day" {
		t.Fatalf("windows-1252 tire çözülmedi: %q", hol.Title)
	}
	if !evs[5].Tentative || evs[5].Currency != "ALL" {
		t.Fatalf("belirsiz saatli olay: %+v", evs[5])
	}
}

// An event moved within its day keeps its identity; that is what lets a
// re-download update it in place.
func TestIDSurvivesATimeChange(t *testing.T) {
	a, _ := Parse([]byte(week))
	b, _ := Parse([]byte(strings.Replace(week, "12:30pm", "1:30pm", 1)))
	if a[0].ID != b[0].ID {
		t.Fatal("saati değişen olayın kimliği değişti")
	}
	if a[0].Time.Equal(b[0].Time) {
		t.Fatal("yeni saat okunmadı")
	}
}

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// A download is the whole week: an event no longer in it was withdrawn and
// must not linger; events of earlier weeks stay.
func TestReplaceDropsWithdrawnEvents(t *testing.T) {
	st := openStore(t)
	now := time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)
	old := store.CalendarEvent{ID: "old", Time: now.Add(-7 * 24 * time.Hour), Currency: "USD", Title: "NFP", Impact: store.ImpactHigh}
	if err := st.ReplaceCalendar([]store.CalendarEvent{old}, now); err != nil {
		t.Fatal(err)
	}
	evs, _ := Parse([]byte(week))
	if err := st.ReplaceCalendar(evs, now); err != nil {
		t.Fatal(err)
	}
	// Second download: Core CPI withdrawn.
	if err := st.ReplaceCalendar(append([]store.CalendarEvent{evs[0]}, evs[2:]...), now); err != nil {
		t.Fatal(err)
	}
	got, err := st.CalendarEvents(now.Add(-30*24*time.Hour), now.Add(30*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, e := range got {
		titles = append(titles, e.Title)
	}
	joined := strings.Join(titles, "|")
	if strings.Contains(joined, "Core CPI") {
		t.Fatalf("geri çekilen olay kaldı: %s", joined)
	}
	if !strings.Contains(joined, "NFP") {
		t.Fatalf("önceki haftanın olayı silindi: %s", joined)
	}
	if len(got) != 6 {
		t.Fatalf("6 olay beklendi (eski + 5), %d: %s", len(got), joined)
	}
	if !got[1].Time.Equal(evs[0].Time) || got[1].Forecast != "0.3%" {
		t.Fatalf("olay geri okunamadı: %+v", got[1])
	}
}

func TestPrefsMatchAndGroup(t *testing.T) {
	evs, _ := Parse([]byte(week))
	p := DefaultPrefs()
	from := time.Date(2026, 10, 18, 0, 0, 0, 0, time.UTC)
	groups := p.Upcoming(evs, from, from.Add(7*24*time.Hour))
	// Red only: the CPI pair (one moment) and Lagarde's afternoon speech.
	if len(groups) != 2 || len(groups[0].Events) != 2 || groups[1].Events[0].Time.Hour() != 15 {
		t.Fatalf("gruplar yanlış: %+v", groups)
	}
	p.Impact = store.ImpactMedium
	if g := p.Upcoming(evs, from, from.Add(7*24*time.Hour)); len(g) != 3 {
		t.Fatalf("turuncu dahil 3 grup beklendi, %d", len(g))
	}
	p.Currencies = []string{"EUR"}
	if g := p.Upcoming(evs, from, from.Add(7*24*time.Hour)); len(g) != 2 || g[0].Events[0].Currency != "EUR" {
		t.Fatalf("yalnız EUR: %+v", g)
	}
	// Untimed events never count down, whatever their grade.
	for _, g := range p.Upcoming(evs, from, from.Add(7*24*time.Hour)) {
		for _, e := range g.Events {
			if !e.Timed() {
				t.Fatalf("saatsiz olay geri sayıma girdi: %+v", e)
			}
		}
	}
}

func TestPrefsValidate(t *testing.T) {
	p := Prefs{Currencies: []string{" usd", "USD", "eur"}, Impact: "high", LeadMin: 15, WindowMin: 2}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(p.Currencies, ",") != "USD,EUR" {
		t.Fatalf("normalleştirme: %v", p.Currencies)
	}
	for _, bad := range []Prefs{
		{Currencies: []string{"TRY"}, Impact: "high"},
		{Impact: "low"},
		{Impact: "high", LeadMin: -1},
		{Impact: "high", WindowMin: 31},
	} {
		if bad.Validate() == nil {
			t.Fatalf("geçersiz ayar kabul edildi: %+v", bad)
		}
	}
}

type phone struct {
	mu   sync.Mutex
	msgs []string
}

func (p *phone) Tell(_, _, text string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.msgs = append(p.msgs, text)
	return true
}

func (p *phone) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.msgs)
}

func TestWarnerSendsOncePerMoment(t *testing.T) {
	st := openStore(t)
	evs, _ := Parse([]byte(week))
	if err := st.ReplaceCalendar(evs, time.Now()); err != nil {
		t.Fatal(err)
	}
	cpi := evs[0].Time
	tg := &phone{}
	owners := func() []string { return []string{"user:1"} }
	w := NewWarner(st, tg, owners)

	at := func(d time.Duration) { w.now = func() time.Time { return cpi.Add(d) }; w.Check() }
	at(-20 * time.Minute) // before the 15-minute lead: nothing
	if tg.count() != 0 {
		t.Fatalf("uyarı erken gitti: %v", tg.msgs)
	}
	at(-15 * time.Minute)
	if tg.count() != 1 {
		t.Fatalf("15 dk kala tek uyarı beklendi, %d", tg.count())
	}
	msg := tg.msgs[0]
	for _, want := range []string{"15 dk sonra", "15:30 (TR)", "USD · CPI m/m", "USD · Core CPI m/m", "tahmin 0.3%", "15:28–15:32"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("mesajda %q yok:\n%s", want, msg)
		}
	}
	at(-10 * time.Minute)
	// A restart inside the lead time: a new warner reads what was sent.
	w2 := NewWarner(st, tg, owners)
	w2.now = func() time.Time { return cpi.Add(-5 * time.Minute) }
	w2.Check()
	if tg.count() != 1 {
		t.Fatalf("aynı haber için yeniden uyarı: %v", tg.msgs)
	}

	// Telegram off for the account: nothing more.
	p := DefaultPrefs()
	p.Telegram = false
	if err := st.SetPref("user:1", PrefKey, p, time.Now()); err != nil {
		t.Fatal(err)
	}
	lagarde := evs[3].Time
	w.now = func() time.Time { return lagarde.Add(-10 * time.Minute) }
	w.Check()
	if tg.count() != 1 {
		t.Fatalf("Telegram kapalıyken uyarı gitti: %v", tg.msgs)
	}
}

func TestCollectorStoresAndHonoursRetryAfter(t *testing.T) {
	st := openStore(t)
	var mode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode {
		case "limited":
			w.Header().Set("Retry-After", "600")
			w.WriteHeader(http.StatusTooManyRequests)
		case "denied":
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<html><body>Request Denied</body></html>"))
		default:
			w.Write([]byte(week))
		}
	}))
	defer srv.Close()
	c := New(st)
	c.URL = srv.URL
	updates := 0
	c.OnUpdate = func() { updates++ }

	n, err := c.Fetch(context.Background())
	if err != nil || n != 6 || updates != 1 {
		t.Fatalf("indirme: n=%d err=%v güncelleme=%d", n, err, updates)
	}
	if up, _ := c.Status(); up.IsZero() {
		t.Fatal("güncelleme zamanı yok")
	}

	mode = "limited"
	_, err = c.Fetch(context.Background())
	var rl *rateLimited
	if !errors.As(err, &rl) || rl.wait != 10*time.Minute {
		t.Fatalf("Retry-After okunmadı: %v", err)
	}
	if _, msg := c.Status(); msg == "" {
		t.Fatal("hata durumu gösterilmiyor")
	}

	// A denial page served as 200 must not wipe or "refresh" the week.
	mode = "denied"
	if _, err := c.Fetch(context.Background()); err == nil {
		t.Fatal("ret sayfası başarılı sayıldı")
	}
	got, _ := st.CalendarEvents(time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	if len(got) != 6 || updates != 1 {
		t.Fatalf("başarısız indirme veriyi bozdu: %d olay, %d güncelleme", len(got), updates)
	}
}
