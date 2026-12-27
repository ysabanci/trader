package server

import (
	"bufio"
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"trader/internal/auth"
	"trader/internal/feed"
	"trader/internal/live"
	"trader/internal/market"
	"trader/internal/store"
)

const (
	testEmail    = "yigit@example.com"
	testPassword = "kalem-bulut-armut-deniz-47"
)

type recorder struct {
	mu   sync.Mutex
	msgs []string
}

func (r *recorder) Notify(s string) { r.mu.Lock(); r.msgs = append(r.msgs, s); r.mu.Unlock() }
func (r *recorder) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.msgs...)
}

type authEnv struct {
	t     *testing.T
	srv   *Server
	h     http.Handler
	st    *store.Store
	clock time.Time
	note  *recorder
}

func newAuthEnv(t *testing.T) *authEnv {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	var web fs.FS = fstest.MapFS{
		"index.html":   &fstest.MapFile{Data: []byte("<h1>panel</h1>")},
		"login.html":   &fstest.MapFile{Data: []byte("<h1>giriş</h1>")},
		"login.js":     &fstest.MapFile{Data: []byte("// login")},
		"style.css":    &fstest.MapFile{Data: []byte("body{}")},
		"themes.css":   &fstest.MapFile{Data: []byte(":root{}")},
		"themeboot.js": &fstest.MapFile{Data: []byte("// theme")},
		"lib/fonts/inter-latin-wght-normal.woff2": &fstest.MapFile{Data: []byte("wOF2")},
		"app.js":        &fstest.MapFile{Data: []byte("// app")},
		"register.html": &fstest.MapFile{Data: []byte("<h1>kayıt</h1>")},
		"forgot.html":   &fstest.MapFile{Data: []byte("<h1>unuttum</h1>")},
		"reset.html":    &fstest.MapFile{Data: []byte("<h1>sıfırla</h1>")},
		"activate.html": &fstest.MapFile{Data: []byte("<h1>etkinleştir</h1>")},
		"manifest.json": &fstest.MapFile{Data: []byte(`{"name":"Terminal"}`)},
		"icon-192.png":  &fstest.MapFile{Data: []byte("\x89PNG")},
		"authpages.js":  &fstest.MapFile{Data: []byte("// pages")},
	}
	providers := []market.Provider{&stubProvider{name: "binance"}}
	srv := New(feed.New(market.NewRegistryWith(providers...), st), st, web, "127.0.0.1:8711")
	note := &recorder{}
	srv.EnableSessions(note)
	e := &authEnv{t: t, srv: srv, st: st, clock: time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC), note: note}
	srv.sessions.now = func() time.Time { return e.clock }
	e.h = srv.Handler()
	// Before the database closes: what a guest who left is still being deleted from.
	t.Cleanup(srv.sessions.tidying.Wait)

	hash, err := auth.HashPassword(context.Background(), testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateUser(testEmail, hash, e.clock); err != nil {
		t.Fatal(err)
	}
	return e
}

// reqOpts shape a request the way nginx would deliver it.
type reqOpts struct {
	body   string
	cookie *http.Cookie
	https  bool   // behind nginx over HTTPS: loopback peer + X-Forwarded-Proto
	xff    string // visitor address as nginx sets it
	remote string // peer address; default loopback
	site   string // Sec-Fetch-Site
	ctype  string
}

func (e *authEnv) do(method, path string, o reqOpts) *httptest.ResponseRecorder {
	var r *http.Request
	if o.body != "" {
		r = httptest.NewRequest(method, path, strings.NewReader(o.body))
		ct := o.ctype
		if ct == "" {
			ct = "application/json"
		}
		r.Header.Set("Content-Type", ct)
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	r.Host = "127.0.0.1:8711"
	r.RemoteAddr = "127.0.0.1:40000"
	if o.remote != "" {
		r.RemoteAddr = o.remote
	}
	if o.https {
		r.Header.Set("X-Forwarded-Proto", "https")
	}
	if o.xff != "" {
		r.Header.Set("X-Forwarded-For", o.xff)
	}
	if o.site != "" {
		r.Header.Set("Sec-Fetch-Site", o.site)
	}
	if o.cookie != nil {
		r.AddCookie(o.cookie)
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func loginBody(email, pw string) string {
	return `{"email":"` + email + `","password":"` + pw + `"}`
}

func (e *authEnv) login(o reqOpts) (*httptest.ResponseRecorder, *http.Cookie) {
	if o.body == "" {
		o.body = loginBody(testEmail, testPassword)
	}
	w := e.do("POST", "/api/auth/login", o)
	for _, c := range w.Result().Cookies() {
		if (c.Name == cookieSecure || c.Name == cookiePlain) && c.Value != "" {
			return w, c
		}
	}
	return w, nil
}

func TestNothingIsServedWithoutASession(t *testing.T) {
	e := newAuthEnv(t)
	for path, want := range map[string]int{
		"/api/watchlist":     401,
		"/api/journal":       401,
		"/api/live":          401,
		"/api/auth/me":       401,
		"/app.js":            401,
		"/index.html":        302,
		"/":                  302,
		"/login":             200,
		"/login.js":          200,
		"/style.css":         200,
		"/themes.css":        200,
		"/themeboot.js":      200,
		"/manifest.json":     200, // "add to home screen" sends no cookie
		"/icon-192.png":      200,
		"/api/health":        200,
		"/api/health?deep=1": 200,
	} {
		w := e.do("GET", path, reqOpts{})
		if w.Code != want {
			t.Errorf("%s: %d, beklenen %d", path, w.Code, want)
		}
		if want == 302 && w.Header().Get("Location") != "/login" {
			t.Errorf("%s: /login yerine %q", path, w.Header().Get("Location"))
		}
	}
	if w := e.do("DELETE", "/api/trades/1", reqOpts{}); w.Code != 401 {
		t.Errorf("oturumsuz silme: %d", w.Code)
	}
}

func TestLoginSetsAHardenedCookie(t *testing.T) {
	e := newAuthEnv(t)
	w, c := e.login(reqOpts{https: true, xff: "203.0.113.7"})
	wantStatus(t, w, 200)
	if c == nil {
		t.Fatal("oturum çerezi yok")
	}
	if c.Name != "__Host-session" || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" {
		t.Fatalf("çerez sertleştirilmemiş: %+v", c)
	}
	if strings.Contains(w.Body.String(), c.Value) {
		t.Fatal("oturum anahtarı yanıt gövdesinde de dönüyor")
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("giriş yanıtı önbelleğe alınabilir: %q", cc)
	}
	// The stored row is the hash, never the token.
	if _, _, err := e.st.SessionUser(c.Value, e.clock, time.Hour); err == nil {
		t.Fatal("veritabanında düz anahtar duruyor")
	}
	if len(e.note.all()) != 1 || !strings.Contains(e.note.all()[0], "203.0.113.7") {
		t.Fatalf("giriş bildirimi yok ya da IP eksik: %v", e.note.all())
	}
}

func TestPlainHTTPUsesUnprefixedCookie(t *testing.T) {
	e := newAuthEnv(t)
	_, c := e.login(reqOpts{})
	if c == nil || c.Name != "trader_session" || c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("yerel çerez: %+v", c)
	}
}

func TestSessionOpensThePanel(t *testing.T) {
	e := newAuthEnv(t)
	_, c := e.login(reqOpts{https: true})
	for _, p := range []string{"/", "/app.js", "/api/watchlist", "/api/auth/me"} {
		if w := e.do("GET", p, reqOpts{cookie: c, https: true}); w.Code != 200 {
			t.Errorf("%s oturumla açılmadı: %d", p, w.Code)
		}
	}
	w := e.do("GET", "/api/auth/me", reqOpts{cookie: c, https: true})
	if !strings.Contains(w.Body.String(), testEmail) {
		t.Fatalf("me: %s", w.Body.String())
	}
	// Signed in, the sign-in page sends you on.
	if w := e.do("GET", "/login", reqOpts{cookie: c, https: true}); w.Code != 302 || w.Header().Get("Location") != "/" {
		t.Fatalf("girişliyken /login: %d %s", w.Code, w.Header().Get("Location"))
	}
	// Data lands under the account, not under "local".
	if list, _ := e.st.Watchlist("user:1"); len(list) == 0 {
		t.Fatal("hesaba başlangıç izleme listesi kurulmadı")
	}
	if list, _ := e.st.Watchlist("local"); len(list) != 0 {
		t.Fatal("veri local sahibine yazıldı")
	}
}

// TestFailuresAreIndistinguishable: an unknown address and a wrong password
// must give the same status and the same body.
func TestFailuresAreIndistinguishable(t *testing.T) {
	e := newAuthEnv(t)
	a := e.do("POST", "/api/auth/login", reqOpts{body: loginBody(testEmail, "yanlis-sifre-uzun-12")})
	b := e.do("POST", "/api/auth/login", reqOpts{body: loginBody("kimse@example.com", "yanlis-sifre-uzun-12")})
	c := e.do("POST", "/api/auth/login", reqOpts{body: `{"email":`})
	if a.Code != 401 || b.Code != 401 {
		t.Fatalf("durumlar: yanlış şifre %d, olmayan hesap %d", a.Code, b.Code)
	}
	if a.Body.String() != b.Body.String() {
		t.Fatalf("gövdeler farklı:\n%s\n%s", a.Body.String(), b.Body.String())
	}
	if !strings.Contains(c.Body.String(), failedLogin) {
		t.Fatalf("bozuk istek farklı ipucu veriyor: %s", c.Body.String())
	}
	if len(a.Result().Cookies()) != 0 {
		t.Fatal("başarısız girişte çerez verildi")
	}
	// Only the failure against the real account is written down; made-up
	// addresses are counted, not stored.
	ev, _ := e.st.AuthEvents(10)
	if len(ev) != 1 || ev[0].Email != testEmail || ev[0].Kind != "login_fail" {
		t.Fatalf("giriş günlüğü: %+v", ev)
	}
}

// TestUnknownAccountTakesAsLong is the timing half of the uniform failure: a
// login for an address with no account must still pay for a full hash, or
// the response time alone says which addresses exist.
func TestUnknownAccountTakesAsLong(t *testing.T) {
	e := newAuthEnv(t)
	fastest := func(email string) time.Duration {
		best := time.Hour
		for i := 0; i < 4; i++ {
			s := time.Now()
			e.do("POST", "/api/auth/login", reqOpts{body: loginBody(email, "yanlis-sifre-uzun-12"), xff: "198.51.100." + string(rune('1'+i))})
			if d := time.Since(s); d < best {
				best = d
			}
			e.clock = e.clock.Add(time.Hour) // keep the throttle out of the measurement
		}
		return best
	}
	known, unknown := fastest(testEmail), fastest("kimse@example.com")
	if r := float64(unknown) / float64(known); r < 0.6 {
		t.Fatalf("olmayan hesap belirgin şekilde hızlı: %v / %v", unknown, known)
	}
}

func TestThrottleSlowsButNeverLocksOut(t *testing.T) {
	e := newAuthEnv(t)
	wrong := reqOpts{body: loginBody(testEmail, "yanlis-sifre-uzun-12"), xff: "198.51.100.1"}
	for i := 0; i < 6; i++ {
		e.do("POST", "/api/auth/login", wrong)
	}
	// Even the right password waits now — from any address.
	w, _ := e.login(reqOpts{xff: "198.51.100.99"})
	if w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatalf("yavaşlatma yok: %d %q", w.Code, w.Header().Get("Retry-After"))
	}
	// An unknown address throttled the same way looks the same.
	for i := 0; i < 6; i++ {
		e.do("POST", "/api/auth/login", reqOpts{body: loginBody("kimse@example.com", "x-yanlis-sifre-1"), xff: "198.51.100.2"})
	}
	u := e.do("POST", "/api/auth/login", reqOpts{body: loginBody("kimse@example.com", "x-yanlis-sifre-1"), xff: "198.51.100.98"})
	if u.Code != 429 {
		t.Fatalf("olmayan hesap farklı davranıyor: %d", u.Code)
	}
	// Never a lockout: once the wait has passed the owner gets in, and the
	// counter resets.
	e.clock = e.clock.Add(16 * time.Minute)
	if w, c := e.login(reqOpts{xff: "198.51.100.99"}); w.Code != 200 || c == nil {
		t.Fatalf("bekleme bitince giriş yapılamadı: %d %s", w.Code, w.Body.String())
	}
	if n := e.srv.sessions.byAccount.Failures("acct:u1"); n != 0 {
		t.Fatalf("başarı sayacı sıfırlamadı: %d", n)
	}
}

// TestForwardedForIsNotTrustedFromOutside: only nginx on loopback may name the
// visitor's address. A client reaching the port directly cannot rotate
// X-Forwarded-For to dodge the per-address throttle.
func TestForwardedForIsNotTrustedFromOutside(t *testing.T) {
	e := newAuthEnv(t)
	for i := 0; i < 11; i++ {
		e.do("POST", "/api/auth/login", reqOpts{
			body:   loginBody("hedef"+string(rune('a'+i))+"@example.com", "yanlis-sifre-uzun-1"),
			remote: "192.0.2.50:5555", xff: "10.0.0." + string(rune('1'+i%9)),
		})
	}
	w := e.do("POST", "/api/auth/login", reqOpts{body: loginBody("baska@example.com", "yanlis-sifre-uzun-1"),
		remote: "192.0.2.50:5555", xff: "10.9.9.9"})
	if w.Code != 429 {
		t.Fatalf("sahte X-Forwarded-For ile IP sınırı atlatıldı: %d", w.Code)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "192.0.2.50:5555"
	r.Header.Set("X-Forwarded-For", "10.9.9.9")
	r.Header.Set("X-Forwarded-Proto", "https")
	if clientIP(r) != "192.0.2.50" || secureRequest(r) {
		t.Fatal("dışarıdan gelen başlıklara güvenildi")
	}
}

func TestCrossSiteAndPlainTextLoginRefused(t *testing.T) {
	e := newAuthEnv(t)
	if w, c := e.login(reqOpts{site: "cross-site"}); w.Code != 403 || c != nil {
		t.Fatalf("başka siteden giriş (login CSRF) kabul edildi: %d", w.Code)
	}
	if w, c := e.login(reqOpts{ctype: "text/plain"}); w.Code != 400 || c != nil {
		t.Fatalf("text/plain giriş kabul edildi: %d", w.Code)
	}
	if w, c := e.login(reqOpts{site: "same-origin", https: true}); w.Code != 200 || c == nil {
		t.Fatalf("kendi sayfasından giriş reddedildi: %d", w.Code)
	}
}

func TestLogoutEndsTheSessionOnTheServer(t *testing.T) {
	e := newAuthEnv(t)
	_, c := e.login(reqOpts{https: true})
	w := e.do("POST", "/api/auth/logout", reqOpts{cookie: c, https: true})
	wantStatus(t, w, 204)
	cleared := false
	for _, k := range w.Result().Cookies() {
		if k.Name == cookieSecure && k.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Fatal("çerez silinmedi")
	}
	// The old cookie, replayed, is dead — not merely forgotten by the browser.
	if w := e.do("GET", "/api/watchlist", reqOpts{cookie: c, https: true}); w.Code != 401 {
		t.Fatalf("çıkıştan sonra eski çerez hâlâ geçerli: %d", w.Code)
	}
}

func TestLogoutAllEndsEverySession(t *testing.T) {
	e := newAuthEnv(t)
	_, mac := e.login(reqOpts{https: true})
	_, phone := e.login(reqOpts{https: true})
	w := e.do("GET", "/api/auth/sessions", reqOpts{cookie: mac, https: true})
	if strings.Count(w.Body.String(), `"current"`) != 2 || strings.Count(w.Body.String(), `"current":true`) != 1 {
		t.Fatalf("oturum listesi: %s", w.Body.String())
	}
	wantStatus(t, e.do("POST", "/api/auth/logout-all", reqOpts{cookie: mac, https: true}), 200)
	for name, c := range map[string]*http.Cookie{"mac": mac, "telefon": phone} {
		if w := e.do("GET", "/api/watchlist", reqOpts{cookie: c, https: true}); w.Code != 401 {
			t.Fatalf("%s oturumu açık kaldı: %d", name, w.Code)
		}
	}
}

func TestIdleAndAbsoluteExpiry(t *testing.T) {
	e := newAuthEnv(t)
	_, c := e.login(reqOpts{})
	// Used every 20 hours, the session lives — until the seventh day.
	for h := 20; h < 7*24; h += 20 {
		e.clock = e.clock.Add(20 * time.Hour)
		if w := e.do("GET", "/api/auth/me", reqOpts{cookie: c}); w.Code != 200 {
			t.Fatalf("%d. saatte aktif oturum düştü", h)
		}
	}
	e.clock = e.clock.Add(24 * time.Hour)
	if w := e.do("GET", "/api/auth/me", reqOpts{cookie: c}); w.Code != 401 {
		t.Fatal("7 günlük üst sınır işlemedi")
	}

	_, c2 := e.login(reqOpts{})
	e.clock = e.clock.Add(24*time.Hour + time.Minute)
	if w := e.do("GET", "/api/auth/me", reqOpts{cookie: c2}); w.Code != 401 {
		t.Fatal("24 saat hareketsiz oturum düşmedi")
	}
}

func TestForgedAndOversizedCookiesRefused(t *testing.T) {
	e := newAuthEnv(t)
	for _, v := range []string{"yok", strings.Repeat("A", 43), strings.Repeat("x", 5000)} {
		c := &http.Cookie{Name: cookieSecure, Value: v}
		if w := e.do("GET", "/api/watchlist", reqOpts{cookie: c, https: true}); w.Code != 401 {
			t.Fatalf("uydurma çerez kabul edildi: %d", w.Code)
		}
	}
}

// TestStreamEndsWhenSessionEnds: an open event stream must not outlive
// "sign out everywhere".
func TestStreamEndsWhenSessionEnds(t *testing.T) {
	old := streamRecheck
	streamRecheck = 50 * time.Millisecond
	defer func() { streamRecheck = old }()

	e := newAuthEnv(t)
	hub := live.NewHub()
	defer hub.Close()
	e.srv.Attach(hub, nil, nil)
	e.h = e.srv.Handler()
	_, c := e.login(reqOpts{https: true})

	ts := httptest.NewServer(e.h)
	defer ts.Close()
	req, _ := http.NewRequest("GET", ts.URL+"/api/live", nil)
	req.Host = "127.0.0.1:8711"
	req.Header.Set("X-Forwarded-Proto", "https")
	req.AddCookie(c)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("akış açılmadı: %v %v", err, resp)
	}
	defer resp.Body.Close()
	rd := bufio.NewReader(resp.Body)
	if line, _ := rd.ReadString('\n'); !strings.HasPrefix(line, "data:") {
		t.Fatalf("ilk olay gelmedi: %q", line)
	}

	e.st.DeleteUserSessions(1)
	done := make(chan struct{})
	go func() {
		for {
			if _, err := rd.ReadString('\n'); err != nil {
				close(done)
				return
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("oturum kapandı ama akış açık kaldı")
	}
}

func TestUnconfiguredServerRefusesEverything(t *testing.T) {
	st, _ := store.Open(filepath.Join(t.TempDir(), "x.db"))
	defer st.Close()
	web := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("x")}}
	h := New(feed.New(market.NewRegistryWith(&stubProvider{name: "binance"}), st), st, web, "127.0.0.1:8711").Handler()
	r := httptest.NewRequest("GET", "/api/watchlist", nil)
	r.Host = "127.0.0.1:8711"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("kimliksiz yapılandırılmış sunucu veri verdi: %d", w.Code)
	}
}

func TestFailureDigest(t *testing.T) {
	e := newAuthEnv(t)
	for i := 0; i < 4; i++ {
		e.do("POST", "/api/auth/login", reqOpts{body: loginBody(testEmail, "yanlis-sifre-uzun-1"), xff: "198.51.100.3"})
	}
	e.srv.sessions.flushDigest()
	if len(e.note.all()) != 0 {
		t.Fatal("birkaç yanlış denemede de bildirim gönderildi")
	}
	for i := 0; i < 5; i++ {
		e.do("POST", "/api/auth/login", reqOpts{body: loginBody("x"+string(rune('a'+i))+"@example.com", "yanlis-sifre-uzun-1"), xff: "198.51.100." + string(rune('4'+i))})
	}
	e.srv.sessions.flushDigest()
	msgs := e.note.all()
	if len(msgs) != 1 || !strings.Contains(msgs[0], "5 başarısız") {
		t.Fatalf("özet bildirimi: %v", msgs)
	}
}
