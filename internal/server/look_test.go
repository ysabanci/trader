package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"trader/internal/chartimg"
	"trader/internal/live"
)

// The look chosen on one device is worn on the others: the account keeps it,
// its open pages hear of it, and a device that signs in gets it with the answer.
func TestLookIsTheAccounts(t *testing.T) {
	e := newAuthEnv(t)
	first, mac := e.login(reqOpts{https: true})
	if !strings.Contains(first.Body.String(), `"look":null`) {
		t.Fatalf("hiç seçilmemişken giriş: %s", first.Body)
	}
	u, err := e.st.UserByEmail(testEmail)
	if err != nil {
		t.Fatal(err)
	}
	e.srv.hub = live.NewHub()
	sub := e.srv.hub.SubscribeFor(u.Owner())
	defer sub.Close()

	w := e.do("POST", "/api/look", reqOpts{cookie: mac, https: true, body: `{"theme":"gece","auto":"1","light":"krem","dark":"gece","rise":"blue"}`})
	var kept look
	if err := json.Unmarshal(w.Body.Bytes(), &kept); w.Code != 200 || err != nil || kept.At == 0 {
		t.Fatalf("kaydedilemedi: %d %s", w.Code, w.Body)
	}
	want := look{Theme: "gece", Auto: "1", Light: "krem", Dark: "gece", Rise: "blue", At: kept.At}
	if kept != want {
		t.Fatalf("dönen: %+v", kept)
	}
	select {
	case ev := <-sub.C:
		if ev.Type != "look" || ev.Data != any(want) {
			t.Fatalf("öteki sayfaya giden: %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("öteki sayfa duymadı")
	}

	// Another device signs in, in English too: a theme's name is not a word to
	// translate ("gece" is a theme here, not a night).
	var in struct{ Look *look }
	second, phone := e.login(reqOpts{https: true, xff: "203.0.113.9"})
	if err := json.Unmarshal(second.Body.Bytes(), &in); err != nil || in.Look == nil || *in.Look != want {
		t.Fatalf("girişte gelen: %s", second.Body)
	}
	in.Look = nil
	r := httptest.NewRequest("GET", "/api/auth/me", nil)
	r.Host, r.RemoteAddr = "127.0.0.1:8711", "127.0.0.1:40000"
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("X-Lang", "en")
	r.AddCookie(phone)
	me := httptest.NewRecorder()
	e.h.ServeHTTP(me, r)
	if err := json.Unmarshal(me.Body.Bytes(), &in); err != nil || in.Look == nil || *in.Look != want {
		t.Fatalf("oturumda gelen: %s", me.Body)
	}
}

// What a choice is called goes into the page's attributes: it is a short word
// and nothing else.
func TestLookTakesOnlyWords(t *testing.T) {
	e := newAuthEnv(t)
	_, c := e.login(reqOpts{https: true})
	for _, body := range []string{
		`{"theme":"x\" onload=\"y"}`, `{"theme":"Gece"}`, `{"rise":"` + strings.Repeat("a", 25) + `"}`, `[]`,
	} {
		if w := e.do("POST", "/api/look", reqOpts{cookie: c, https: true, body: body}); w.Code != 400 {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	u, err := e.st.UserByEmail(testEmail)
	if err != nil {
		t.Fatal(err)
	}
	if got := e.srv.lookOf(u.Owner()); got != nil {
		t.Errorf("reddedilen kaydedildi: %+v", got)
	}
}

// A chart the bot sends wears what the account's pages do.
func TestBotChartWearsTheAccountsLook(t *testing.T) {
	e := newAuthEnv(t)
	css, err := os.ReadFile("../../web/themes.css")
	if err != nil {
		t.Fatal(err)
	}
	e.srv.web = fstest.MapFS{"themes.css": &fstest.MapFile{Data: css}}
	u, err := e.st.UserByEmail(testEmail)
	if err != nil {
		t.Fatal(err)
	}
	if e.srv.chartTheme("") != nil || e.srv.chartTheme(u.Owner()) != nil {
		t.Fatal("seçilmemiş görünüm varsayılan değil")
	}
	_, c := e.login(reqOpts{https: true})
	e.do("POST", "/api/look", reqOpts{cookie: c, https: true, body: `{"theme":"kagit","rise":"blue","candle":"hollow"}`})
	want := chartimg.Themes(css)["kagit/blue"]
	want.Hollow = true
	if got := e.srv.chartTheme(u.Owner()); got == nil || *got != want {
		t.Fatalf("%+v, beklenen %+v", got, want)
	}
	e.do("POST", "/api/look", reqOpts{cookie: c, https: true, body: `{"theme":"baska"}`})
	if e.srv.chartTheme(u.Owner()) != nil {
		t.Error("bilinmeyen tema varsayılana dönmedi")
	}
}
