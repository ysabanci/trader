package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
		{"POST", "/api/admin/prop-rules/mark", `{"firm":"FTMO","kind":"rules","print":"x"}`},
		{"DELETE", "/api/admin/prop-rules/mark?firm=FTMO&kind=rules", ""},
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
	if list.Code != 200 || strings.Count(list.Body.String(), `"programs":`) != len(prop.Firms()) {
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
	for _, private := range []string{"edited", "report", "error", "pages", "facts", "mark"} {
		if _, ok := presets[0][private]; ok {
			t.Errorf("üyeye yönetici alanı gidiyor: %s", private)
		}
	}
	if s := e.do("GET", "/api/admin/health", reqOpts{cookie: e.admin, https: true}).Body.String(); !strings.Contains(s, `"key":"prop-rules"`) {
		t.Error("Sistem sayfasında satır yok")
	}
}

// What the administrator finds by hand is kept beside the value it was found of.
func TestTheAdministratorMarksWhatTheyLookedAt(t *testing.T) {
	e := newSignupEnv(t)
	w, err := propwatch.New(e.st)
	if err != nil {
		t.Fatal(err)
	}
	e.srv.SetPropWatch(w)
	fact := func() (f propwatch.Fact) {
		t.Helper()
		var got struct{ Firms []propwatch.Status }
		if err := json.Unmarshal(e.do("GET", "/api/admin/prop-rules", reqOpts{cookie: e.admin, https: true}).Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		for _, s := range got.Firms {
			for _, x := range s.Facts {
				if s.Firm == "Atlas Funded" && x.Kind == "costs" {
					f = x
				}
			}
		}
		return f
	}
	mark := func(firm, kind, seen, note string) int {
		body, _ := json.Marshal(map[string]string{"firm": firm, "kind": kind, "print": seen, "note": note})
		return e.do("POST", "/api/admin/prop-rules/mark", reqOpts{cookie: e.admin, https: true, site: "same-origin", body: string(body)}).Code
	}
	f := fact()
	if f.State != prop.Partly || f.Mark != nil || f.Why == "" || len(f.Pages) == 0 {
		t.Fatalf("ilk hali: %+v", f)
	}
	for _, c := range []struct {
		firm, kind, seen, note string
		want                   int
	}{
		{"Atlas Funded", "costs", "eski", "", http.StatusConflict},
		{"Atlas Funded", "yok", f.Print, "", http.StatusBadRequest},
		{"Yok", "costs", f.Print, "", http.StatusBadRequest},
		{"Atlas Funded", "costs", f.Print, strings.Repeat("ü", 501), http.StatusBadRequest},
	} {
		if got := mark(c.firm, c.kind, c.seen, c.note); got != c.want {
			t.Errorf("%s %s %q: %d, istenen %d", c.firm, c.kind, c.seen, got, c.want)
		}
	}
	if fact().Mark != nil {
		t.Fatal("geri çevrilen işaret kondu")
	}
	wantStatus(t, &httptest.ResponseRecorder{Code: mark("Atlas Funded", "costs", f.Print, " Lot başına 7 $ ")}, 200)
	if m := fact().Mark; m == nil || m.Note != "Lot başına 7 $" || m.At.IsZero() {
		t.Fatalf("not: %+v", m)
	}
	if got := e.do("DELETE", "/api/admin/prop-rules/mark?firm=Atlas+Funded&kind=costs", reqOpts{cookie: e.admin, https: true, site: "same-origin"}); got.Code != http.StatusNoContent || fact().Mark != nil {
		t.Fatalf("geri alma: %d %+v", got.Code, fact().Mark)
	}
}
