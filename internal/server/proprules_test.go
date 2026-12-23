package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"trader/internal/prop"
	"trader/internal/propwatch"
)

// member signs a new account up, approves it and returns its session.
func (e *signupEnv) member(t *testing.T) *http.Cookie {
	t.Helper()
	e.register(signupBody("uye.kisi", "Üye", "Kişi", "uye@example.com", "uzun-ve-guzel-sifre-1"), "203.0.113.40")
	wantStatus(t, e.do("POST", "/api/admin/registrations/"+itoa(e.pending()[0].ID)+"/approve", reqOpts{cookie: e.admin, https: true, site: "same-origin"}), 200)
	w := e.do("POST", "/api/auth/activate", reqOpts{body: `{"token":"` + tokenIn(t, e.mail.all()[0], "/activate") + `"}`, https: true})
	wantStatus(t, w, 200)
	for _, c := range w.Result().Cookies() {
		if c.Name == cookieSecure && c.Value != "" {
			return c
		}
	}
	t.Fatal("yeni üyenin oturumu açılmadı")
	return nil
}

// The rules are an administrator's to see and to change. Anybody else — a
// member, the sample account, nobody at all — is turned away from every path,
// and what they send changes nothing.
func TestPropRulesAreTheAdministratorsAlone(t *testing.T) {
	e := newSignupEnv(t)
	w, err := propwatch.New(e.st)
	if err != nil {
		t.Fatal(err)
	}
	e.srv.SetPropWatch(w)
	member := e.member(t)
	e.srv.guestReady.Store(true)
	_, guest := e.guest("198.51.100.7")

	spoiled := prop.Presets()[0]
	spoiled.Sizes = []prop.Size{{InitialBalance: 1000, Fee: 1, DailyLossPct: 99, MaxLossPct: 99}}
	body, _ := json.Marshal(spoiled)
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/api/admin/prop-rules", ""},
		{"POST", "/api/admin/prop-rules/check", `{"firm":"FTMO"}`},
		{"POST", "/api/admin/prop-rules/confirm", `{"firm":"Breakout"}`},
		{"PUT", "/api/admin/prop-rules/program", string(body)},
		{"DELETE", "/api/admin/prop-rules/program?firm=FTMO&program=2-Step", ""},
	} {
		for who, cookie := range map[string]*http.Cookie{"üye": member, "misafir": guest, "kimse": nil} {
			got := e.do(c.method, c.path, reqOpts{cookie: cookie, https: true, site: "same-origin", body: c.body}).Code
			if want := map[bool]int{true: http.StatusUnauthorized, false: http.StatusForbidden}[cookie == nil]; got != want {
				t.Errorf("%s %s, %s: %d, istenen %d", c.method, c.path, who, got, want)
			}
		}
	}
	if got := w.Presets()[0]; len(got.Sizes) != len(prop.Presets()[0].Sizes) {
		t.Fatalf("yetkisiz istek programı değiştirdi: %+v", got.Sizes)
	}

	// The administrator sees every firm and puts a programme right; members
	// are offered it at once, without the administrator's side of it.
	list := e.do("GET", "/api/admin/prop-rules", reqOpts{cookie: e.admin, https: true})
	if list.Code != 200 || strings.Count(list.Body.String(), `"state":`) != len(prop.Firms()) {
		t.Fatalf("yönetici listesi: %d %.200s", list.Code, list.Body)
	}
	if got := e.do("PUT", "/api/admin/prop-rules/program", reqOpts{cookie: e.admin, https: true, site: "same-origin", body: string(body)}); got.Code != http.StatusBadRequest && got.Code != 200 {
		t.Fatalf("düzeltme: %d %s", got.Code, got.Body)
	}
	fixed := prop.Presets()[0]
	fixed.Sizes[0].Fee = 95
	body, _ = json.Marshal(fixed)
	wantStatus(t, e.do("PUT", "/api/admin/prop-rules/program", reqOpts{cookie: e.admin, https: true, site: "same-origin", body: string(body)}), 200)
	offered := e.do("GET", "/api/prop/presets", reqOpts{cookie: member, https: true})
	var presets []map[string]any
	if err := json.Unmarshal(offered.Body.Bytes(), &presets); err != nil {
		t.Fatal(err)
	}
	if fee := presets[0]["sizes"].([]any)[0].(map[string]any)["fee"]; fee != 95.0 {
		t.Fatalf("üyeye eski ücret geldi: %v", fee)
	}
	for _, private := range []string{"edited", "report", "error", "pages"} {
		if _, ok := presets[0][private]; ok {
			t.Errorf("üyeye yönetici alanı gidiyor: %s", private)
		}
	}
	if s := e.do("GET", "/api/admin/health", reqOpts{cookie: e.admin, https: true}).Body.String(); !strings.Contains(s, `"key":"prop-rules"`) {
		t.Error("Sistem sayfasında satır yok")
	}
}
