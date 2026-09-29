package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"trader/internal/store"
)

func profileBody(username, first, last string) string {
	b, _ := json.Marshal(map[string]string{"username": username, "firstName": first, "lastName": last})
	return string(b)
}

func sessionCookie(w interface{ Result() *http.Response }) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if (c.Name == cookieSecure || c.Name == cookiePlain) && c.Value != "" {
			return c
		}
	}
	return nil
}

func TestProfileUpdate(t *testing.T) {
	e := newAuthEnv(t)
	_, c := e.login(reqOpts{https: true})
	w := e.do("POST", "/api/auth/profile", reqOpts{cookie: c, https: true, body: profileBody("Yigit.S", " Yiğit ", "Sabancı")})
	wantStatus(t, w, 200)
	me := e.do("GET", "/api/auth/me", reqOpts{cookie: c, https: true}).Body.String()
	if !strings.Contains(me, `"username":"yigit.s"`) || !strings.Contains(me, `"firstName":"Yiğit"`) {
		t.Fatalf("profil kaydedilmedi: %s", me)
	}
	// Saving again with the same name is not a clash with oneself.
	wantStatus(t, e.do("POST", "/api/auth/profile", reqOpts{cookie: c, https: true, body: profileBody("yigit.s", "Yiğit", "Sabancı")}), 200)

	// Someone else's name, a name held by a pending request, a reserved name.
	other, _ := e.st.CreateUser("b@example.com", "h", e.clock)
	e.st.SetProfile(other.ID, "baskasi", "", "")
	e.st.CreateRegistration(store.Registration{Username: "bekleyen", FirstName: "A", LastName: "B", Email: "x@example.com", PasswordHash: "h"}, e.clock)
	for name, want := range map[string]int{"baskasi": 409, "BEKLEYEN": 409, "admin": 400, "a": 400} {
		w := e.do("POST", "/api/auth/profile", reqOpts{cookie: c, https: true, body: profileBody(name, "Yiğit", "Sabancı")})
		if w.Code != want || !strings.Contains(w.Body.String(), `"field":"username"`) {
			t.Errorf("%s: %d %s (beklenen %d)", name, w.Code, w.Body.String(), want)
		}
	}
	if w := e.do("POST", "/api/auth/profile", reqOpts{cookie: c, https: true, body: profileBody("yigit.s", "<b>", "Sabancı")}); w.Code != 400 {
		t.Fatalf("geçersiz ad kabul edildi: %d", w.Code)
	}
	if w := e.do("POST", "/api/auth/profile", reqOpts{https: true, body: profileBody("yigit.s", "Yiğit", "Sabancı")}); w.Code != 401 {
		t.Fatalf("oturumsuz profil değişti: %d", w.Code)
	}
	if w := e.do("POST", "/api/auth/profile", reqOpts{cookie: c, https: true, site: "cross-site", body: profileBody("kotu", "Yiğit", "Sabancı")}); w.Code != 403 {
		t.Fatalf("başka siteden profil değişti: %d", w.Code)
	}
}

func TestChangePassword(t *testing.T) {
	e := newAuthEnv(t)
	_, here := e.login(reqOpts{https: true})
	_, phone := e.login(reqOpts{https: true})
	pw := func(c *http.Cookie, cur, next string) *jsonResp {
		b, _ := json.Marshal(map[string]string{"current": cur, "password": next})
		w := e.do("POST", "/api/auth/password", reqOpts{cookie: c, https: true, body: string(b)})
		return &jsonResp{code: w.Code, body: w.Body.String(), cookie: sessionCookie(w)}
	}

	if r := pw(here, "yanlis-sifre-uzun-1", "yeni-uzun-cumle-sifre-9"); r.code != 400 || !strings.Contains(r.body, `"field":"current"`) {
		t.Fatalf("yanlış mevcut şifre: %d %s", r.code, r.body)
	}
	if r := pw(here, testPassword, testPassword); r.code != 400 {
		t.Fatalf("aynı şifre kabul edildi: %d", r.code)
	}
	if r := pw(here, testPassword, "password1234"); r.code != 400 || !strings.Contains(r.body, `"field":"password"`) {
		t.Fatalf("yaygın şifre: %d %s", r.code, r.body)
	}
	r := pw(here, testPassword, "yeni-uzun-cumle-sifre-9")
	if r.code != 200 || r.cookie == nil {
		t.Fatalf("şifre değişimi: %d %s", r.code, r.body)
	}
	// This browser stays in on its new cookie; the other device is out.
	if w := e.do("GET", "/api/auth/me", reqOpts{cookie: r.cookie, https: true}); w.Code != 200 {
		t.Fatal("şifreyi değiştiren tarayıcı atıldı")
	}
	for name, c := range map[string]*http.Cookie{"eski çerez": here, "telefon": phone} {
		if w := e.do("GET", "/api/auth/me", reqOpts{cookie: c, https: true}); w.Code != 401 {
			t.Fatalf("%s açık kaldı", name)
		}
	}
	if w, _ := e.login(reqOpts{https: true}); w.Code != 401 {
		t.Fatal("eski şifreyle giriş yapıldı")
	}
	if w, _ := e.login(reqOpts{https: true, body: loginBody(testEmail, "yeni-uzun-cumle-sifre-9")}); w.Code != 200 {
		t.Fatal("yeni şifreyle giriş yapılamadı")
	}
}

// TestChangePasswordIsThrottled: a borrowed session must not become a way to
// guess the current password at full speed.
func TestChangePasswordIsThrottled(t *testing.T) {
	e := newAuthEnv(t)
	_, c := e.login(reqOpts{https: true})
	var last int
	for i := 0; i < 8; i++ {
		b, _ := json.Marshal(map[string]string{"current": "tahmin-" + string(rune('a'+i)) + "-uzun-12", "password": "yeni-uzun-cumle-sifre-9"})
		last = e.do("POST", "/api/auth/password", reqOpts{cookie: c, https: true, body: string(b)}).Code
	}
	if last != 429 {
		t.Fatalf("mevcut şifre tahmini yavaşlatılmadı: %d", last)
	}
	// The same throttle guards sign-in: guessing here slows guessing there.
	if w, _ := e.login(reqOpts{https: true}); w.Code != 429 {
		t.Fatalf("şifre değişimindeki yanlışlar giriş sınırına sayılmadı: %d", w.Code)
	}
	e.clock = e.clock.Add(16 * time.Minute)
	if w, _ := e.login(reqOpts{https: true}); w.Code != 200 {
		t.Fatal("bekleme sonrası giriş yapılamadı")
	}
}

func TestLogoutOthersKeepsThisDevice(t *testing.T) {
	e := newAuthEnv(t)
	_, here := e.login(reqOpts{https: true})
	_, a := e.login(reqOpts{https: true})
	_, b := e.login(reqOpts{https: true})

	list := e.do("GET", "/api/auth/sessions", reqOpts{cookie: here, https: true}).Body.String()
	if strings.Count(list, `"current":true`) != 1 || !strings.Contains(list, `"device"`) {
		t.Fatalf("oturum listesi: %s", list)
	}
	w := e.do("POST", "/api/auth/logout-others", reqOpts{cookie: here, https: true, body: "{}"})
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"ended":2`) {
		t.Fatalf("diğer cihazlardan çıkış: %d %s", w.Code, w.Body.String())
	}
	if w := e.do("GET", "/api/auth/me", reqOpts{cookie: here, https: true}); w.Code != 200 {
		t.Fatal("bu cihaz da atıldı")
	}
	for _, c := range []*http.Cookie{a, b} {
		if w := e.do("GET", "/api/auth/me", reqOpts{cookie: c, https: true}); w.Code != 401 {
			t.Fatal("diğer cihaz açık kaldı")
		}
	}
}

type jsonResp struct {
	code   int
	body   string
	cookie *http.Cookie
}
