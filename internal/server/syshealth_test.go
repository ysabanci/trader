package server

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"trader/internal/calendar"
	"trader/internal/health"
	"trader/internal/store"
)

type healthReply struct {
	Groups []struct {
		Name   string         `json:"name"`
		Checks []health.Check `json:"checks"`
	} `json:"groups"`
}

func (h healthReply) find(key string) (health.Check, string, bool) {
	for _, g := range h.Groups {
		for _, c := range g.Checks {
			if c.Key == key {
				return c, g.Name, true
			}
		}
	}
	return health.Check{}, "", false
}

func TestAdminHealthShowsEveryPart(t *testing.T) {
	e := newSignupEnv(t)
	board := health.New()
	board.Define("backup", health.GroupServer, "Yerel yedek", 36*time.Hour)
	board.Define(PushHealthKey, health.GroupNotify, "Tarayıcı bildirimi (push)", 0)
	board.Fail("backup", errors.New("disk dolu"))
	board.Off(PushHealthKey, "bildirim anahtarı yok")
	board.Define("news:CoinDesk", health.GroupNews, "CoinDesk", time.Hour)
	board.Warn("news:CoinDesk", "http 429")
	e.srv.SetHealth(board)
	e.srv.SetCalendar(calendar.New(e.st)) // never run: not read yet

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "offsite-err"), []byte("yüklenemedi\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "offsite-ok"), []byte("trader-1.db.zst.age (12M)\n"), 0o644)
	old := time.Now().Add(-2 * time.Hour)
	os.Chtimes(filepath.Join(dir, "offsite-err"), old, old) // an earlier failure, since uploaded
	e.srv.SetOffsite(dir)

	if code, _ := e.register(signupBody("ali.veli", "Ali", "Veli", "ali@example.com", "uzun-ve-guzel-sifre-1"), "203.0.113.7"); code != 202 && code != 200 {
		t.Fatalf("başvuru: %d", code)
	}
	alertID, err := e.st.AddAlert(store.Alert{Owner: LegacyOwner, Symbol: "binance:BTCUSDT", Kind: "price", Cond: "up", Price: 100000, Mode: "once"})
	if err != nil {
		t.Fatal(err)
	}

	w := e.do("GET", "/api/admin/health", reqOpts{cookie: e.admin, https: true})
	if w.Code != 200 {
		t.Fatalf("yönetici okuyamadı: %d %s", w.Code, w.Body.String())
	}
	var got healthReply
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, g := range got.Groups {
		order = append(order, g.Name)
	}
	if want := []string{"Sunucu", "Veri", "Bildirim", "Haberler", "Hesaplar"}; !slices.Equal(order, want) {
		t.Fatalf("gruplar %v, beklenen %v", order, want)
	}

	for key, want := range map[string]struct {
		group string
		state health.State
	}{
		"build":         {"Sunucu", health.OK},
		"errors":        {"Sunucu", health.OK},
		"backup":        {"Sunucu", health.Fail},
		"offsite":       {"Sunucu", health.OK},
		"calendar":      {"Veri", health.Unknown},
		PushHealthKey:   {"Bildirim", health.Off},
		"news:CoinDesk": {"Haberler", health.Warn},
		"registrations": {"Hesaplar", health.Warn},
		"alerts":        {"Hesaplar", health.OK},
	} {
		c, g, ok := got.find(key)
		if !ok || g != want.group || c.State != want.state {
			t.Errorf("%s: %q/%s %+v, beklenen %q/%s", key, g, c.State, c, want.group, want.state)
		}
	}
	if c, _, _ := got.find("offsite"); c.Detail != "trader-1.db.zst.age (12M)" {
		t.Errorf("dış yedek ayrıntısı: %+v", c)
	}
	if c, _, _ := got.find("registrations"); c.Err != "1 başvuru onay bekliyor" {
		t.Errorf("kayıt istekleri: %+v", c)
	}
	if c, _, _ := got.find("alerts"); c.Detail != "1 kurulu" {
		t.Errorf("alarmlar: %+v", c)
	}

	// A fired once-alert is no longer armed, and the page says when it fired.
	e.st.MarkAlertFired(alertID, time.Now().Add(-5*time.Minute), true)
	w = e.do("GET", "/api/admin/health", reqOpts{cookie: e.admin, https: true})
	got = healthReply{}
	json.Unmarshal(w.Body.Bytes(), &got)
	if c, _, _ := got.find("alerts"); c.Detail != "0 kurulu · son tetik 5 dk önce" {
		t.Errorf("tetiklenen alarm: %+v", c)
	}

	// Only the administrator: an account that is no longer one is refused.
	u, _ := e.st.UserByEmail(testEmail)
	e.st.SetRole(u.ID, store.RoleUser)
	if w := e.do("GET", "/api/admin/health", reqOpts{cookie: e.admin, https: true}); w.Code != 403 {
		t.Fatalf("yönetici olmayan okudu: %d", w.Code)
	}
}

func TestOffsiteCheck(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	s := &Server{offsiteDir: dir}
	at := func(name string, when time.Time, body string) {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(body), 0o644)
		os.Chtimes(p, when, when)
	}

	if c := s.offsiteCheck(now); c.State != health.Off {
		t.Fatalf("no result yet: %+v", c)
	}
	at("offsite-ok", now.Add(-3*time.Hour), "a (1M)")
	if c := s.offsiteCheck(now); c.State != health.OK || c.Detail != "a (1M)" {
		t.Fatalf("an upload: %+v", c)
	}
	at("offsite-err", now.Add(-time.Hour), "Object Storage'a ulaşılamadı")
	if c := s.offsiteCheck(now); c.State != health.Fail || c.Err != "Object Storage'a ulaşılamadı" {
		t.Fatalf("a failure after the upload: %+v", c)
	}
	at("offsite-ok", now.Add(-40*time.Hour), "a (1M)")
	at("offsite-err", now.Add(-41*time.Hour), "eski")
	if c := s.offsiteCheck(now); c.State != health.Fail || c.Err != "son yükleme 40 sa önce" {
		t.Fatalf("a missed day: %+v", c)
	}
}

func TestServerErrorsCountTheLastDay(t *testing.T) {
	var e serverErrors
	now := time.Date(2026, 12, 10, 12, 30, 0, 0, time.UTC)
	if c := e.check(now); c.State != health.OK {
		t.Fatalf("none: %+v", c)
	}
	e.add(now.Add(-25*time.Hour), "GET /api/a")
	e.add(now.Add(-2*time.Hour), "GET /api/b")
	e.add(now.Add(-time.Minute), "POST /api/c")
	if c := e.check(now); c.State != health.Warn || c.Err != "son 24 saatte 2 · en son POST /api/c" {
		t.Fatalf("two within the day: %+v", c)
	}
	if c := e.check(now.Add(25 * time.Hour)); c.State != health.OK {
		t.Fatalf("a day later: %+v", c)
	}
}

func TestCalendarCheck(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		updated time.Time
		err     string
		state   health.State
		msg     string
	}{
		{time.Time{}, "", health.Unknown, ""},
		{time.Time{}, "http 503", health.Fail, "http 503"},
		{now.Add(-time.Hour), "", health.OK, ""},
		{now.Add(-time.Hour), "http 429", health.Warn, "http 429"},
		{now.Add(-7 * time.Hour), "http 429", health.Fail, "http 429 · son okuma 7 sa önce"},
		{now.Add(-7 * time.Hour), "", health.Fail, "son okuma 7 sa önce"},
	} {
		c := calendarCheck(func() (time.Time, string) { return tc.updated, tc.err }, now)
		if c.State != tc.state || c.Err != tc.msg {
			t.Errorf("updated %v err %q: %s %q, want %s %q", tc.updated, tc.err, c.State, c.Err, tc.state, tc.msg)
		}
	}
}
