package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"trader/internal/mail"
	"trader/internal/store"
)

type fakeMailer struct {
	mu   sync.Mutex
	sent []mail.Message
	fail error
}

func (f *fakeMailer) Enqueue(m mail.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return f.fail
	}
	f.sent = append(f.sent, m)
	return nil
}

func (f *fakeMailer) all() []mail.Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]mail.Message(nil), f.sent...)
}

// tokenIn pulls the token out of the link in a mail.
func tokenIn(t *testing.T, m mail.Message, path string) string {
	t.Helper()
	i := strings.Index(m.Text, "https://trader.example"+path+"?token=")
	if i < 0 {
		t.Fatalf("e-postada %s bağlantısı yok:\n%s", path, m.Text)
	}
	rest := m.Text[i:]
	if j := strings.IndexAny(rest, "\n "); j >= 0 {
		rest = rest[:j]
	}
	u, _ := url.Parse(rest)
	return u.Query().Get("token")
}

type signupEnv struct {
	*authEnv
	mail  *fakeMailer
	admin *http.Cookie
}

func newSignupEnv(t *testing.T) *signupEnv {
	e := newAuthEnv(t)
	u, _ := e.st.UserByEmail(testEmail)
	e.st.SetProfile(u.ID, "yigit", "Yiğit", "Sabancı")
	e.st.SetRole(u.ID, store.RoleAdmin)
	m := &fakeMailer{}
	e.srv.SetMail(m, "https://trader.example")
	_, admin := e.login(reqOpts{https: true})
	return &signupEnv{authEnv: e, mail: m, admin: admin}
}

func signupBody(username, first, last, email, pw string) string {
	b, _ := json.Marshal(map[string]string{"username": username, "firstName": first, "lastName": last, "email": email, "password": pw})
	return string(b)
}

func (e *signupEnv) register(body, ip string) (int, map[string]any) {
	w := e.do("POST", "/api/auth/register", reqOpts{body: body, https: true, xff: ip})
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (e *signupEnv) pending() []store.Registration {
	w := e.do("GET", "/api/admin/registrations", reqOpts{cookie: e.admin, https: true})
	var list []store.Registration
	json.Unmarshal(w.Body.Bytes(), &list)
	return list
}

func TestSignupApproveActivateEndToEnd(t *testing.T) {
	e := newSignupEnv(t)
	code, out := e.register(signupBody("ali.veli", " Ali ", "Veli", "Ali@Example.com", "uzun-ve-guzel-sifre-1"), "203.0.113.1")
	if code != 202 || !strings.Contains(out["message"].(string), "Başvurun alındı") {
		t.Fatalf("başvuru: %d %v", code, out)
	}
	if len(e.mail.all()) != 0 {
		t.Fatal("başvuruda e-posta gönderildi (yalnız onay ve sıfırlamada gitmeli)")
	}
	// Not an account yet: cannot sign in.
	if w, _ := e.login(reqOpts{body: `{"login":"ali.veli","password":"uzun-ve-guzel-sifre-1"}`}); w.Code != 401 {
		t.Fatalf("onaysız başvuruyla giriş yapıldı: %d", w.Code)
	}

	list := e.pending()
	if len(list) != 1 || list[0].Username != "ali.veli" || list[0].FirstName != "Ali" || list[0].Email != "ali@example.com" {
		t.Fatalf("bekleyen listesi: %+v", list)
	}
	me := e.do("GET", "/api/auth/me", reqOpts{cookie: e.admin, https: true})
	if !strings.Contains(me.Body.String(), `"pendingRegistrations":1`) {
		t.Fatalf("yöneticiye bekleyen sayısı gösterilmiyor: %s", me.Body.String())
	}

	w := e.do("POST", "/api/admin/registrations/"+itoa(list[0].ID)+"/approve", reqOpts{cookie: e.admin, https: true, site: "same-origin"})
	wantStatus(t, w, 200)
	msgs := e.mail.all()
	if len(msgs) != 1 || msgs[0].To != "ali@example.com" || !strings.Contains(msgs[0].Subject, "onaylandı") {
		t.Fatalf("onay e-postası: %+v", msgs)
	}
	tok := tokenIn(t, msgs[0], "/activate")

	// The activation page is public; the link itself signs the new user in.
	if pg := e.do("GET", "/activate?token="+tok, reqOpts{https: true}); pg.Code != 200 || pg.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("etkinleştirme sayfası: %d %q", pg.Code, pg.Header().Get("Referrer-Policy"))
	}
	w = e.do("POST", "/api/auth/activate", reqOpts{body: `{"token":"` + tok + `"}`, https: true})
	wantStatus(t, w, 200)
	var cookie *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == cookieSecure && c.Value != "" {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("etkinleştirme oturum açmadı")
	}
	me = e.do("GET", "/api/auth/me", reqOpts{cookie: cookie, https: true})
	if !strings.Contains(me.Body.String(), `"role":"user"`) || !strings.Contains(me.Body.String(), `"username":"ali.veli"`) {
		t.Fatalf("yeni hesap: %s", me.Body.String())
	}
	// Links are single use.
	if w := e.do("POST", "/api/auth/activate", reqOpts{body: `{"token":"` + tok + `"}`, https: true}); w.Code != 400 {
		t.Fatalf("bağlantı ikinci kez kullanıldı: %d", w.Code)
	}
	// Username or address both sign in.
	for _, login := range []string{"ALI.VELI", "ali@example.com"} {
		if w, c := e.login(reqOpts{body: `{"login":"` + login + `","password":"uzun-ve-guzel-sifre-1"}`}); w.Code != 200 || c == nil {
			t.Fatalf("%s ile giriş: %d", login, w.Code)
		}
	}
	// A regular user cannot review requests or approve.
	if w := e.do("GET", "/api/admin/registrations", reqOpts{cookie: cookie, https: true}); w.Code != 403 {
		t.Fatalf("yönetici olmayan başvuruları gördü: %d", w.Code)
	}
	if w := e.do("POST", "/api/admin/registrations/1/approve", reqOpts{cookie: cookie, https: true}); w.Code != 403 {
		t.Fatalf("yönetici olmayan onay verdi: %d", w.Code)
	}
	// The new account's data is its own, not the admin's.
	wl := e.do("GET", "/api/watchlist", reqOpts{cookie: cookie, https: true})
	if wl.Code != 200 {
		t.Fatal("yeni hesap paneli açamadı")
	}
	if list, _ := e.st.Watchlist("user:2"); len(list) == 0 {
		t.Fatal("yeni hesaba başlangıç listesi kurulmadı")
	}
}

func TestRejectSendsNothingAndFreesTheName(t *testing.T) {
	e := newSignupEnv(t)
	e.register(signupBody("istenmeyen", "Ali", "Veli", "x@example.com", "uzun-ve-guzel-sifre-1"), "203.0.113.2")
	id := e.pending()[0].ID
	wantStatus(t, e.do("POST", "/api/admin/registrations/"+itoa(id)+"/reject", reqOpts{cookie: e.admin, https: true}), 204)
	if len(e.mail.all()) != 0 {
		t.Fatal("reddedilene e-posta gitti")
	}
	if code, _ := e.register(signupBody("istenmeyen", "Başka", "Kişi", "y@example.com", "uzun-ve-guzel-sifre-1"), "203.0.113.3"); code != 202 {
		t.Fatalf("reddedilenin adı serbest kalmadı: %d", code)
	}
}

// TestSignupNeverRevealsAnAddress: an address that already has an account is
// answered exactly like a new one, stores nothing and mails nothing.
func TestSignupNeverRevealsAnAddress(t *testing.T) {
	e := newSignupEnv(t)
	c1, o1 := e.register(signupBody("yeni_biri", "Ali", "Veli", testEmail, "uzun-ve-guzel-sifre-1"), "203.0.113.4")
	c2, o2 := e.register(signupBody("baska_biri", "Ali", "Veli", "hic-yok@example.com", "uzun-ve-guzel-sifre-1"), "203.0.113.4")
	if c1 != c2 || o1["message"] != o2["message"] {
		t.Fatalf("kayıtlı adres farklı yanıt aldı: %d %v / %d %v", c1, o1, c2, o2)
	}
	if list := e.pending(); len(list) != 1 || list[0].Username != "baska_biri" {
		t.Fatalf("kayıtlı adres için başvuru saklandı: %+v", list)
	}
	if len(e.mail.all()) != 0 {
		t.Fatal("e-posta gönderildi")
	}
}

func TestSignupValidationAndUsernameClash(t *testing.T) {
	e := newSignupEnv(t)
	cases := map[string]string{
		signupBody("a", "Ali", "Veli", "a@example.com", "uzun-ve-guzel-sifre-1"):       "username",
		signupBody("admin", "Ali", "Veli", "a@example.com", "uzun-ve-guzel-sifre-1"):   "username",
		signupBody("ali", "A", "Veli", "a@example.com", "uzun-ve-guzel-sifre-1"):       "firstName",
		signupBody("ali", "Ali", "<b>V</b>", "a@example.com", "uzun-ve-guzel-sifre-1"): "lastName",
		signupBody("ali", "Ali", "Veli", "adres-degil", "uzun-ve-guzel-sifre-1"):       "email",
		signupBody("ali", "Ali", "Veli", "a@example.com", "kisa"):                      "password",
		signupBody("ali", "Ali", "Veli", "a@example.com", "password1234"):              "password",
	}
	for body, field := range cases {
		code, out := e.register(body, "203.0.113.5")
		if code != 400 || out["field"] != field {
			t.Errorf("%s: %d %v (alan %s bekleniyordu)", body, code, out, field)
		}
	}
	e.register(signupBody("Ayni_Ad", "Ali", "Veli", "a@example.com", "uzun-ve-guzel-sifre-1"), "203.0.113.6")
	if code, out := e.register(signupBody("ayni_ad", "Veli", "Ali", "b@example.com", "uzun-ve-guzel-sifre-1"), "203.0.113.7"); code != 409 || out["field"] != "username" {
		t.Fatalf("alınmış ad: %d %v", code, out)
	}
	if code, _ := e.register(signupBody("yigit", "Ali", "Veli", "c@example.com", "uzun-ve-guzel-sifre-1"), "203.0.113.8"); code != 409 {
		t.Fatalf("hesaba ait ad kabul edildi: %d", code)
	}
}

func TestSignupHoneypotAndLimits(t *testing.T) {
	e := newSignupEnv(t)
	bot := `{"username":"bot1","firstName":"Bot","lastName":"Bot","email":"bot@example.com","password":"uzun-ve-guzel-sifre-1","website":"http://spam"}`
	if code, _ := e.register(bot, "198.51.100.10"); code != 202 {
		t.Fatalf("tuzak alanı dolu istek farklı yanıt aldı: %d", code)
	}
	if len(e.pending()) != 0 {
		t.Fatal("tuzak alanı dolu başvuru saklandı")
	}
	for i := 0; i < 5; i++ {
		e.register(signupBody("kisi"+itoa(int64(i)), "Ali", "Veli", "k"+itoa(int64(i))+"@example.com", "uzun-ve-guzel-sifre-1"), "198.51.100.11")
	}
	if code, _ := e.register(signupBody("kisi9", "Ali", "Veli", "k9@example.com", "uzun-ve-guzel-sifre-1"), "198.51.100.11"); code != 429 {
		t.Fatalf("IP başına kayıt sınırı işlemedi: %d", code)
	}
	// One address cannot fill the review list.
	for i := 0; i < 5; i++ {
		e.register(signupBody("ayni"+itoa(int64(i)), "Ali", "Veli", "hedef@example.com", "uzun-ve-guzel-sifre-1"), "198.51.100."+itoa(int64(20+i)))
	}
	n := 0
	for _, r := range e.pending() {
		if r.Email == "hedef@example.com" {
			n++
		}
	}
	if n != maxPendingPerEmail {
		t.Fatalf("aynı adresten %d başvuru saklandı, sınır %d", n, maxPendingPerEmail)
	}
}

func TestApproveKeepsRequestWhenMailCannotGo(t *testing.T) {
	e := newSignupEnv(t)
	e.register(signupBody("bekleyen", "Ali", "Veli", "b@example.com", "uzun-ve-guzel-sifre-1"), "203.0.113.9")
	id := e.pending()[0].ID
	e.mail.fail = mail.ErrCapReached
	if w := e.do("POST", "/api/admin/registrations/"+itoa(id)+"/approve", reqOpts{cookie: e.admin, https: true}); w.Code != 503 {
		t.Fatalf("e-posta gidemezken onay: %d", w.Code)
	}
	if len(e.pending()) != 1 {
		t.Fatal("e-posta gidemediği hâlde başvuru bekleyenlerden çıktı")
	}
	// No mail configured at all: refused with a message that says so, and the
	// request still waits.
	e.srv.mailer = nil
	w := e.do("POST", "/api/admin/registrations/"+itoa(id)+"/approve", reqOpts{cookie: e.admin, https: true})
	if w.Code != 503 || !strings.Contains(w.Body.String(), "yapılandırılmamış") || len(e.pending()) != 1 {
		t.Fatalf("e-posta yokken onay: %d %s", w.Code, w.Body.String())
	}
}

func TestForgotAndResetPassword(t *testing.T) {
	e := newSignupEnv(t)
	_, other := e.login(reqOpts{https: true}) // a second session that the reset must end

	known := e.do("POST", "/api/auth/forgot", reqOpts{body: `{"email":"` + testEmail + `"}`, https: true, xff: "203.0.113.20"})
	unknown := e.do("POST", "/api/auth/forgot", reqOpts{body: `{"email":"kimse@example.com"}`, https: true, xff: "203.0.113.20"})
	if known.Code != 200 || known.Body.String() != unknown.Body.String() {
		t.Fatalf("kayıtlı/kayıtsız adres farklı yanıt: %s / %s", known.Body.String(), unknown.Body.String())
	}
	msgs := e.mail.all()
	if len(msgs) != 1 || msgs[0].To != testEmail {
		t.Fatalf("sıfırlama e-postası: %+v", msgs)
	}
	tok := tokenIn(t, msgs[0], "/reset")

	// A second request within a minute sends nothing more.
	e.do("POST", "/api/auth/forgot", reqOpts{body: `{"email":"` + testEmail + `"}`, https: true, xff: "203.0.113.21"})
	if len(e.mail.all()) != 1 {
		t.Fatal("bir dakika içinde ikinci e-posta gitti")
	}

	// A refused password does not spend the link.
	w := e.do("POST", "/api/auth/reset", reqOpts{body: `{"token":"` + tok + `","password":"kisa"}`, https: true})
	if w.Code != 400 || !strings.Contains(w.Body.String(), `"field":"password"`) {
		t.Fatalf("zayıf şifre: %d %s", w.Code, w.Body.String())
	}
	w = e.do("POST", "/api/auth/reset", reqOpts{body: `{"token":"` + tok + `","password":"yepyeni-uzun-sifre-9"}`, https: true})
	wantStatus(t, w, 200)

	for name, c := range map[string]*http.Cookie{"yönetici": e.admin, "diğer": other} {
		if w := e.do("GET", "/api/auth/me", reqOpts{cookie: c, https: true}); w.Code != 401 {
			t.Fatalf("sıfırlamadan sonra %s oturumu açık kaldı", name)
		}
	}
	if w, _ := e.login(reqOpts{https: true}); w.Code != 401 {
		t.Fatal("eski şifre hâlâ çalışıyor")
	}
	if w, _ := e.login(reqOpts{https: true, body: `{"login":"yigit","password":"yepyeni-uzun-sifre-9"}`}); w.Code != 200 {
		t.Fatal("yeni şifre çalışmıyor")
	}
	if w := e.do("POST", "/api/auth/reset", reqOpts{body: `{"token":"` + tok + `","password":"baska-uzun-sifre-99"}`, https: true}); w.Code != 400 {
		t.Fatalf("sıfırlama bağlantısı ikinci kez kullanıldı: %d", w.Code)
	}
}

// TestLinksUseConfiguredURL: the address in a mailed link comes from
// configuration. A forged Host header on the request that triggers a reset
// must not decide where the victim's link points.
func TestLinksUseConfiguredURL(t *testing.T) {
	e := newSignupEnv(t)
	r := e.do("POST", "/api/auth/forgot", reqOpts{body: `{"email":"` + testEmail + `"}`, https: true})
	wantStatus(t, r, 200)
	for _, m := range e.mail.all() {
		if !strings.Contains(m.Text, "https://trader.example/reset?token=") || strings.Contains(m.Text, "127.0.0.1") {
			t.Fatalf("bağlantı yapılandırılmış adresi kullanmıyor:\n%s", m.Text)
		}
	}
}

// TestNoThrottleBypassThroughUsername: guessing through the username and the
// address of one account shares one allowance.
func TestNoThrottleBypassThroughUsername(t *testing.T) {
	e := newSignupEnv(t)
	for i := 0; i < 3; i++ {
		e.login(reqOpts{body: `{"login":"yigit","password":"yanlis-sifre-uzun-12"}`, xff: "198.51.100.40"})
		e.login(reqOpts{body: `{"login":"` + testEmail + `","password":"yanlis-sifre-uzun-12"}`, xff: "198.51.100.41"})
	}
	if w, _ := e.login(reqOpts{body: `{"login":"yigit","password":"yanlis-sifre-uzun-12"}`, xff: "198.51.100.42"}); w.Code != 429 {
		t.Fatalf("ad ve e-posta ayrı deneme hakkı veriyor: %d", w.Code)
	}
}

func TestPublicPagesRedirectWhenSignedIn(t *testing.T) {
	e := newSignupEnv(t)
	for _, p := range []string{"/register", "/forgot"} {
		if w := e.do("GET", p, reqOpts{cookie: e.admin, https: true}); w.Code != 302 {
			t.Fatalf("%s girişliyken: %d", p, w.Code)
		}
		if w := e.do("GET", p, reqOpts{https: true}); w.Code != 200 {
			t.Fatalf("%s girişsiz: %d", p, w.Code)
		}
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
