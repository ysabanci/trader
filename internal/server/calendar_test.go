package server

import (
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"trader/internal/feed"
	"trader/internal/market"
	"trader/internal/notify"
	"trader/internal/store"
)

func TestCalendarPrefsRoundTrip(t *testing.T) {
	h := newServer(t)

	w, got := do(t, h, "GET", "/api/calendar", "")
	wantStatus(t, w, http.StatusOK)
	prefs := got["prefs"].(map[string]any)
	if fmt.Sprint(prefs["currencies"]) != "[USD EUR GBP]" || prefs["impact"] != "high" || prefs["leadMin"] != 15.0 {
		t.Fatalf("varsayılan ayarlar yanlış: %v", prefs)
	}
	if evs := got["events"].([]any); len(evs) != 0 {
		t.Fatalf("boş takvimde %d olay", len(evs))
	}
	if got["telegram"] != false || got["source"] != "ForexFactory" {
		t.Fatalf("yanıt: %v", got)
	}

	for _, bad := range []string{
		`{"currencies":["TRY"],"impact":"high"}`,
		`{"currencies":[],"impact":"low"}`,
		`{"impact":"high","leadMin":999}`,
	} {
		w, _ := do(t, h, "POST", "/api/calendar/prefs", bad)
		wantStatus(t, w, http.StatusBadRequest)
	}

	w, _ = do(t, h, "POST", "/api/calendar/prefs",
		`{"currencies":["usd","JPY"],"impact":"medium","leadMin":5,"windowMin":5,"telegram":false,"chartLines":true}`)
	wantStatus(t, w, http.StatusOK)
	_, got = do(t, h, "GET", "/api/calendar", "")
	prefs = got["prefs"].(map[string]any)
	if fmt.Sprint(prefs["currencies"]) != "[USD JPY]" || prefs["impact"] != "medium" || prefs["windowMin"] != 5.0 || prefs["telegram"] != false {
		t.Fatalf("kaydedilen ayar geri okunmadı: %v", prefs)
	}
}

func TestCalendarListsStoredEvents(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "cal.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Now().UTC()
	evs := []store.CalendarEvent{
		{ID: "a", Time: now.Add(2 * time.Hour), Currency: "USD", Title: "CPI m/m", Impact: store.ImpactHigh},
		{ID: "b", Time: now.Add(-30 * 24 * time.Hour), Currency: "USD", Title: "eski", Impact: store.ImpactHigh},
	}
	if err := st.ReplaceCalendar(evs, now); err != nil {
		t.Fatal(err)
	}
	var web fs.FS = fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("x")}}
	srv := New(feed.New(market.NewRegistryWith(&stubProvider{name: "binance"}), st), st, web, "127.0.0.1:8711")
	srv.SetSoleOwner("local")
	w, got := do(t, srv.Handler(), "GET", "/api/calendar", "")
	wantStatus(t, w, http.StatusOK)
	list := got["events"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["title"] != "CPI m/m" {
		t.Fatalf("yalnız yakın olay beklendi: %v", list)
	}
	if _, ok := got["updated"]; !ok {
		t.Fatal("güncelleme zamanı yok")
	}
}

// Rows are filed under "user:<id>". Looking that up as an e-mail address found
// nobody, so the administrator's alerts never reached Telegram. Another
// account's reach a phone only through a chat it linked itself.
func TestTelegramOwnerReadsTheOwnerKey(t *testing.T) {
	e := newAuthEnv(t)
	e.srv.tg = notify.New("tok", "1", "", "http://127.0.0.1:0")
	admin, err := e.st.UserByEmail(testEmail)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.SetRole(admin.ID, store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	other, err := e.st.CreateUser("diger@example.com", "x", e.clock)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.SetRole(other.ID, store.RoleUser); err != nil {
		t.Fatal(err)
	}
	if !e.srv.TelegramReaches(admin.Owner()) {
		t.Fatal("yönetici hesabı Telegram'a yazamıyor")
	}
	if e.srv.TelegramReaches(other.Owner()) {
		t.Fatal("sohbet bağlamamış hesabın mesajı bir yere gidiyor")
	}
	for _, bogus := range []string{"", "local", testEmail, "user:", "user:x"} {
		if e.srv.TelegramReaches(bogus) {
			t.Fatalf("%q ulaşılabilir sayıldı", bogus)
		}
	}
	if got := e.srv.TelegramOwners(); len(got) != 1 || got[0] != admin.Owner() {
		t.Fatalf("Telegram sahipleri: %v", got)
	}
	if err := e.st.LinkTelegram(other.Owner(), "555", "@diger", e.clock); err != nil {
		t.Fatal(err)
	}
	if !e.srv.TelegramReaches(other.Owner()) {
		t.Fatal("bağlanan hesap ulaşılamaz sayıldı")
	}
	if got := e.srv.TelegramOwners(); len(got) != 2 || got[1] != other.Owner() {
		t.Fatalf("bağlanan hesap sahipler arasında değil: %v", got)
	}
}
