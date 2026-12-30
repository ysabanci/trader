package server

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"trader/internal/auth"
	"trader/internal/demo"
	"trader/internal/feed"
	"trader/internal/market"
	"trader/internal/prop"
	"trader/internal/store"
)

// guest lets a visitor in, to an account of their own; sample to the shared one.
func (e *authEnv) guest(ip string) (int, *http.Cookie)  { return e.letIn(ip, "{}") }
func (e *authEnv) sample(ip string) (int, *http.Cookie) { return e.letIn(ip, `{"sample":true}`) }

func (e *authEnv) letIn(ip, body string) (int, *http.Cookie) {
	e.t.Helper()
	w := e.do("POST", "/api/auth/guest", reqOpts{body: body, https: true, xff: ip})
	for _, c := range w.Result().Cookies() {
		if c.Value != "" {
			return w.Code, c
		}
	}
	return w.Code, nil
}

// guestEnv is an environment that lets visitors in, the sample built.
func guestEnv(t *testing.T) *authEnv {
	e := newAuthEnv(t)
	e.srv.guestsOn.Store(true)
	e.srv.guestReady.Store(true)
	return e
}

func code(body string) string {
	var v struct{ Code string }
	json.Unmarshal([]byte(body), &v)
	return v.Code
}

var routePattern = regexp.MustCompile(`HandleFunc\("([A-Z]+) (/api/[^"]*)"`)

// routes are the API's endpoints as the package's source registers them, so
// one added later is checked without anyone remembering to.
func routes(t *testing.T) [][2]string {
	t.Helper()
	files, _ := filepath.Glob("*.go")
	var out [][2]string
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range routePattern.FindAllStringSubmatch(string(src), -1) {
			out = append(out, [2]string{m[1], m[2]})
		}
	}
	if len(out) < 80 {
		t.Fatalf("yalnız %d uç bulundu", len(out))
	}
	return out
}

// A guest reads what is listed and changes what is listed for an account of
// their own, nothing in the sample: every other endpoint answers with the
// guest's refusal before its handler runs.
func TestGuestIsRefusedEverythingNotListed(t *testing.T) {
	e := guestEnv(t)
	_, own := e.guest("198.51.100.7")
	_, sample := e.sample("198.51.100.8")
	known := map[string]bool{}
	for _, rt := range routes(t) {
		method, path := rt[0], rt[1]
		known[method+" "+path] = true
		if publicPaths[path] || (method == "GET" && hasKey(guestReads, path)) || (method == "POST" && guestPosts[path]) {
			continue
		}
		for name, c := range map[string]*http.Cookie{"ziyaretçi": own, "örnek hesap": sample} {
			if name == "ziyaretçi" && guestWrites[method+" "+path] {
				continue
			}
			e.srv.reqLimits = newLimiter()
			w := e.do(method, strings.ReplaceAll(path, "{id}", "1"), reqOpts{cookie: c, https: true, body: "{}"})
			if w.Code != http.StatusForbidden || code(w.Body.String()) != CodeGuest {
				t.Errorf("%s %s açık (%s): %d %s", method, path, name, w.Code, w.Body)
			}
		}
	}
	for p := range guestReads {
		if !known["GET "+p] {
			t.Errorf("guestReads'te olmayan uç: %s", p)
		}
	}
	for p := range guestPosts {
		if !known["POST "+p] {
			t.Errorf("guestPosts'ta olmayan uç: %s", p)
		}
	}
	for p := range guestWrites {
		if !known[p] {
			t.Errorf("guestWrites'ta olmayan uç: %s", p)
		}
	}
}

func hasKey(m map[string]bool, k string) bool { _, ok := m[k]; return ok }

// The sample shows the sample's rows, never an account's.
func TestGuestSeesOnlyTheSample(t *testing.T) {
	e := guestEnv(t)
	users, _ := e.st.Users()
	if err := e.st.AddWatch(users[0].Owner(), "binance:PEPEUSDT"); err != nil {
		t.Fatal(err)
	}
	if err := e.st.AddWatch(guestOwner, "binance:BTCUSDT"); err != nil {
		t.Fatal(err)
	}
	_, c := e.sample("198.51.100.7")
	w := e.do("GET", "/api/watchlist", reqOpts{cookie: c, https: true})
	if w.Code != 200 || strings.Contains(w.Body.String(), "PEPE") || !strings.Contains(w.Body.String(), "BTCUSDT") {
		t.Fatalf("izleme listesi: %d %s", w.Code, w.Body)
	}
	if w := e.do("GET", "/api/auth/me", reqOpts{cookie: c, https: true}); w.Code != 200 || !strings.Contains(w.Body.String(), `"sample":true`) || strings.Contains(w.Body.String(), testEmail) {
		t.Fatalf("me: %d %s", w.Code, w.Body)
	}
	if w := e.do("GET", "/api/admin/health", reqOpts{cookie: c, https: true}); w.Code != http.StatusForbidden {
		t.Fatalf("yönetici sayfası misafire %d verdi", w.Code)
	}
}

// A visitor's account is empty as a new one is, takes what they do, is seen by
// nobody else and is gone when they are.
func TestAGuestHasAnAccountOfTheirOwn(t *testing.T) {
	e := guestEnv(t)
	if _, err := e.st.SaveProp(guestOwner, prop.Presets()[0].At(0, prop.Presets()[0].Sizes[0].InitialBalance)); err != nil {
		t.Fatal(err)
	}
	_, one := e.guest("198.51.100.7")
	_, two := e.guest("198.51.100.8")
	ask := func(c *http.Cookie, method, path, body string) (int, string) {
		t.Helper()
		w := e.do(method, path, reqOpts{cookie: c, https: true, body: body})
		return w.Code, w.Body.String()
	}
	for _, p := range []string{"/api/prop/profiles", "/api/journal", "/api/alerts"} {
		if st, body := ask(one, "GET", p, ""); st != 200 || strings.Contains(body, `"id"`) {
			t.Errorf("%s boş değil: %d %.200s", p, st, body)
		}
	}
	if st, body := ask(one, "GET", "/api/watchlist", ""); st != 200 || !strings.Contains(body, "BTCUSDT") {
		t.Fatalf("başlangıç listesi yok: %d %.200s", st, body)
	}
	if st, body := ask(one, "GET", "/api/auth/me", ""); st != 200 || !strings.Contains(body, `"sample":false`) || !strings.Contains(body, `"created"`) {
		t.Fatalf("me: %d %s", st, body)
	}

	trade := `{"symbol":"binance:BTCUSDT","side":"long","entryTime":"2026-09-28T10:00:00Z","entryPrice":100,"stopPrice":90,"note":"benim işlemim"}`
	if st, body := ask(one, "POST", "/api/journal", trade); st != 200 {
		t.Fatalf("işlem kaydedilmedi: %d %s", st, body)
	}
	if st, body := ask(one, "GET", "/api/journal", ""); st != 200 || !strings.Contains(body, "benim işlemim") {
		t.Fatalf("kendi işlemi: %d %s", st, body)
	}
	_, sample := e.sample("198.51.100.9")
	for name, c := range map[string]*http.Cookie{"başka ziyaretçi": two, "örnek hesap": sample} {
		if _, body := ask(c, "GET", "/api/journal", ""); strings.Contains(body, "benim işlemim") {
			t.Errorf("%s işlemi gördü", name)
		}
	}
	if st, body := ask(sample, "POST", "/api/journal", trade); st != 403 || code(body) != CodeGuest {
		t.Errorf("örnek hesap değişti: %d %s", st, body)
	}

	// Only the list's symbols, however they are named, and only so much of it.
	for _, x := range [][2]string{
		{"/api/watchlist", `{"symbol":"binance:PEPEUSDT"}`}, {"/api/alerts", `{"symbol":"binance:PEPEUSDT","kind":"price","cond":"up","price":1}`},
		{"/api/journal", strings.Replace(trade, "BTCUSDT", "PEPEUSDT", 1)},
		{"/api/watchlist", `{"symbol":"binance:PEPEUSDT"} x`}, {"/api/watchlist", `{"symbol":"binance:BTCUSDT","SYMBOL":"binance:PEPEUSDT"}`},
	} {
		if st, body := ask(one, "POST", x[0], x[1]); st != 403 || !strings.Contains(body, "izleme listesindeki") {
			t.Errorf("%s listede olmayan sembolü aldı: %d %s", x[0], st, body)
		}
	}
	if st, _ := ask(one, "POST", "/api/journal", `{"note":"`+strings.Repeat("a", maxGuestBody)+`"}`); st != http.StatusRequestEntityTooLarge {
		t.Errorf("uzun kayıt: %d", st)
	}
	own := e.srv.sessions.guests.ownerOf(auth.HashToken(one.Value))
	if own == guestOwner || !strings.HasPrefix(own, guestPrefix) {
		t.Fatalf("ziyaretçinin sahibi %q", own)
	}
	for n, _ := e.st.OwnerRows(own); n < guestRows; n++ {
		if err := e.st.SetPref(own, fmt.Sprintf("dolgu%d", n), 1, e.clock); err != nil {
			t.Fatal(err)
		}
	}
	if st, body := ask(one, "POST", "/api/journal", trade); st != 403 || !strings.Contains(body, "yer kalmadı") {
		t.Errorf("sınır tutmadı: %d %s", st, body)
	}
	if st, body := ask(one, "DELETE", "/api/journal/1", ""); st == 403 {
		t.Errorf("dolu hesapta silinemiyor: %s", body)
	}

	// Gone with the guest: signed out, or away too long.
	if st, _ := ask(one, "POST", "/api/auth/logout", "{}"); st != 204 {
		t.Fatalf("çıkış: %d", st)
	}
	e.srv.forgetGuests()
	if n, err := e.st.OwnerRows(own); err != nil || n != 0 {
		t.Fatalf("giden ziyaretçinin %d kaydı duruyor (%v)", n, err)
	}
	away := e.srv.sessions.guests.ownerOf(auth.HashToken(two.Value))
	e.clock = e.clock.Add(guestIdle + time.Minute)
	e.srv.forgetGuests()
	if n, _ := e.st.OwnerRows(away); n != 0 {
		t.Fatalf("dönmeyen ziyaretçinin %d kaydı duruyor", n)
	}
	if st, _ := ask(two, "GET", "/api/auth/me", ""); st != 401 {
		t.Fatalf("süresi dolan oturum açık: %d", st)
	}
}

// Whatever a visitor left when the service stopped goes as it starts again, and
// nobody else's.
// A guest's demo does all that a demo does: a new action of it is a guest's too, and
// one forgotten in the list would say an account is needed for it.
func TestAGuestTakesEveryActionOfTheDemo(t *testing.T) {
	n := 0
	for _, file := range []string{"demo.go", "demotrials.go"} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`HandleFunc\("((?:POST|PUT|PATCH|DELETE) /api/demo[^"]*)"`).FindAllSubmatch(src, -1) {
			n++
			if !guestWrites[string(m[1])] {
				t.Errorf("%s ziyaretçinin listesinde yok", m[1])
			}
		}
	}
	if n < 12 {
		t.Fatalf("yalnız %d adres okundu", n)
	}
}

func TestClearGuestsLeavesAccountsAlone(t *testing.T) {
	e := guestEnv(t)
	for _, own := range []string{"guest:abc", "guest", "user:1"} {
		if err := e.st.AddWatch(own, "binance:BTCUSDT"); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.st.ClearGuests(); err != nil {
		t.Fatal(err)
	}
	for own, want := range map[string]int{"guest:abc": 0, "guest": 1, "user:1": 1} {
		if n, err := e.st.OwnerRows(own); err != nil || n != want {
			t.Errorf("%s: %d kayıt, %d bekleniyordu (%v)", own, n, want, err)
		}
	}
}

// Prices come only for the sample's symbols, and only so far back: nothing a
// visitor names is downloaded and kept.
func TestGuestPricesAreBounded(t *testing.T) {
	e := guestEnv(t)
	_, c := e.guest("198.51.100.7")
	get := func(path string) (int, string) {
		w := e.do("GET", path, reqOpts{cookie: c, https: true})
		return w.Code, w.Body.String()
	}
	if st, body := get("/api/candles?symbol=binance:PEPEUSDT&interval=1h&days=3"); st != 403 || code(body) != CodeGuest {
		t.Errorf("listede olmayan sembol: %d %s", st, body)
	}
	if st, body := get("/api/candles?symbol=BTCUSDT&interval=1h&days=3"); st != 200 || !strings.Contains(body, `"close"`) {
		t.Errorf("listedeki sembol: %d %.120s", st, body)
	}
	if st, body := get("/api/candles?symbol=BTCUSDT&interval=1m&start=2020-01-01&end=2020-01-02"); st != 200 || !strings.Contains(body, `"candles":[]`) {
		t.Errorf("eski dakikalık mum: %d %.120s", st, body)
	}
	if st, body := get(fmt.Sprintf("/api/keylevels?symbol=BTCUSDT&at=%d", time.Now().AddDate(-2, 0, 0).Unix())); st != 403 || code(body) != CodeGuest {
		t.Errorf("iki yıl önceki tekrar: %d %s", st, body)
	}
	for _, q := range []string{"usd", "xau", "nas"} {
		st, body := get("/api/symbols?q=" + q)
		var found []market.Match
		if err := json.Unmarshal([]byte(body), &found); err != nil || st != 200 || len(found) == 0 {
			t.Errorf("%q araması: %d %.200s", q, st, body)
		}
		for _, m := range found {
			if !guestSymbols[m.Symbol] {
				t.Errorf("%q araması listede olmayan %s verdi", q, m.Symbol)
			}
		}
	}
	w := e.do("POST", "/api/chart/active", reqOpts{cookie: c, https: true, body: `{"symbol":"binance:PEPEUSDT","interval":"1m"}`})
	if w.Code != 403 {
		t.Errorf("listede olmayan grafik açıldı: %d %s", w.Code, w.Body)
	}
	if w := e.do("POST", "/api/chart/active", reqOpts{cookie: c, https: true, body: `{"symbol":"binance:BTCUSDT","interval":"1m"}`}); w.Code != 200 {
		t.Errorf("grafik: %d %s", w.Code, w.Body)
	}
}

func TestGuestWindow(t *testing.T) {
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	start, ok := guestWindow("1h", now.AddDate(-5, 0, 0), now, now)
	if !ok || !start.Equal(now.Add(-guestBars*time.Hour)) {
		t.Fatalf("başlangıç %s, %t", start, ok)
	}
	recent := now.Add(-time.Hour)
	if start, ok = guestWindow("1h", recent, now, now); !ok || !start.Equal(recent) {
		t.Fatalf("yakın pencere değişti: %s, %t", start, ok)
	}
}

// Guests are bounded in number, per address and in time, and no session of
// theirs is in the database.
func TestGuestSessionsAreFewAndForgotten(t *testing.T) {
	e := newAuthEnv(t)
	if st, _ := e.guest("198.51.100.7"); st != http.StatusServiceUnavailable {
		t.Fatalf("deneme kapalıyken %d", st)
	}
	e.srv.guestsOn.Store(true)
	if st, _ := e.sample("198.51.100.7"); st != http.StatusServiceUnavailable {
		t.Fatalf("örnek hesap kurulmadan %d", st)
	}
	e.srv.guestReady.Store(true)
	for i := range guestsPerIP {
		if st, c := e.guest("198.51.100.7"); st != http.StatusNoContent || c == nil {
			t.Fatalf("%d. misafir: %d", i+1, st)
		}
	}
	if st, c := e.guest("198.51.100.7"); st != http.StatusTooManyRequests || c != nil {
		t.Fatalf("adres sınırı tutmadı: %d", st)
	}
	var last *http.Cookie
	for i := guestsPerIP; i < maxGuests; i++ {
		_, last = e.guest(fmt.Sprintf("203.0.113.%d", i))
	}
	if st, _ := e.guest("203.0.113.200"); st != http.StatusServiceUnavailable {
		t.Fatalf("toplam sınır tutmadı: %d", st)
	}
	me := func(c *http.Cookie) int {
		return e.do("GET", "/api/auth/me", reqOpts{cookie: c, https: true}).Code
	}
	// A closed page makes room, and its guest can still come back to it.
	e.clock = e.clock.Add(guestLive + time.Second)
	if st, _ := e.guest("203.0.113.200"); st != http.StatusNoContent {
		t.Fatalf("kapananların yeri açılmadı: %d", st)
	}
	if e.clock = e.clock.Add(guestIdle - 10*time.Minute); me(last) != 200 {
		t.Fatal("dönen ziyaretçinin oturumu düştü")
	}
	for end := e.clock.Add(guestMaxAge); e.clock.Before(end); e.clock = e.clock.Add(time.Hour) {
		me(last)
	}
	if me(last) != 401 {
		t.Fatal("ziyaretçi süresinden uzun kaldı")
	}
	// The sample goes with its page.
	_, seen := e.sample("203.0.113.201")
	if e.clock = e.clock.Add(sampleIdle + time.Second); me(seen) != 401 {
		t.Fatal("kapanan örnek hesap oturumu açık")
	}
	if list, _ := e.st.SessionsFor(-1); len(list) != 0 {
		t.Fatal("misafir oturumu veritabanına yazıldı")
	}
}

// Kept guests are bounded too: past the bound the one longest away goes.
func TestTheLongestAwayGuestGivesWay(t *testing.T) {
	d := newGuestDesk()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	var first string
	for i := range maxGuestKept + 1 {
		tok, _, err := d.open(fmt.Sprintf("10.0.%d.%d", i/200, i%200), false, now)
		if err != nil {
			t.Fatalf("%d: %v", i, err)
		}
		if i == 0 {
			first = auth.HashToken(tok)
		}
		now = now.Add(20 * time.Second)
	}
	if _, _, ok := d.resolve(first, now); ok || len(d.guests) != maxGuestKept || len(d.left(now)) != 1 {
		t.Fatalf("%d ziyaretçi tutuluyor", len(d.guests))
	}
}

func TestGuestSignsOutAndIn(t *testing.T) {
	e := guestEnv(t)
	if w := e.do("GET", "/demo", reqOpts{https: true}); w.Code != 302 || w.Header().Get("Location") != "/login?demo" {
		t.Fatalf("/demo: %d %s", w.Code, w.Header().Get("Location"))
	}
	_, c := e.guest("198.51.100.7")
	if w := e.do("GET", "/login", reqOpts{cookie: c, https: true}); w.Code != 200 {
		t.Fatalf("misafir giriş sayfasını açamıyor: %d", w.Code)
	}
	// Signing in from the sample account ends the guest's session.
	w := e.do("POST", "/api/auth/login", reqOpts{cookie: c, https: true, body: loginBody(testEmail, testPassword)})
	if w.Code != 204 && w.Code != 200 {
		t.Fatalf("giriş: %d %s", w.Code, w.Body)
	}
	if w := e.do("GET", "/api/auth/me", reqOpts{cookie: c, https: true}); w.Code != 401 {
		t.Fatalf("eski misafir oturumu açık: %d", w.Code)
	}
	_, c = e.guest("198.51.100.8")
	if w := e.do("POST", "/api/auth/logout", reqOpts{cookie: c, https: true}); w.Code != 204 {
		t.Fatalf("çıkış: %d", w.Code)
	}
	if w := e.do("GET", "/api/auth/me", reqOpts{cookie: c, https: true}); w.Code != 401 {
		t.Fatalf("çıkıştan sonra: %d", w.Code)
	}
}

// The button is no way to lose a real session.
func TestGuestButtonKeepsASignedInAccount(t *testing.T) {
	e := guestEnv(t)
	_, c := e.login(reqOpts{https: true})
	w := e.do("POST", "/api/auth/guest", reqOpts{cookie: c, https: true, body: "{}"})
	if w.Code != 204 || len(w.Result().Cookies()) != 0 {
		t.Fatalf("%d, çerez %v", w.Code, w.Result().Cookies())
	}
}

// The sample is built from candles: every price in it was traded, the books
// add up, and building it again replaces it.
func TestSampleAccountStandsOnItsCandles(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "guest.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := New(feed.New(market.NewSyntheticRegistry(), st), st, os.DirFS(t.TempDir()), "127.0.0.1:8711")
	engine := demo.New(st, nil, srv.DemoValue)
	srv.SetDemo(engine)
	ctx, now := context.Background(), time.Now()
	for range 2 {
		if err := srv.buildGuest(ctx, now); err != nil {
			t.Fatal(err)
		}
	}
	history, err := st.DemoHistory(guestOwner, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) < 12 || len(history) > 30 {
		t.Fatalf("%d kapanmış işlem", len(history))
	}
	balance := float64(demoStart)
	for _, p := range history {
		balance += p.PnL
		cs, err := srv.feed.Candles(ctx, p.Symbol, "1h", p.EntryTime.Add(-time.Hour), p.ExitTime.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		traded := func(at time.Time, price float64) bool {
			for _, c := range cs {
				if !c.Time.After(at) && at.Before(c.Time.Add(time.Hour)) {
					slack := price * 1e-4 // stops and targets are rounded
					return price >= c.Low-slack && price <= c.High+slack
				}
			}
			return false
		}
		if !traded(p.EntryTime, p.Entry) || !traded(*p.ExitTime, p.Exit) {
			t.Errorf("%s %s: giriş %v @%s, çıkış %v @%s mumlarda yok", p.Symbol, p.Outcome, p.Entry, p.EntryTime, p.Exit, p.ExitTime)
		}
		if risk := math.Abs(p.Entry-p.Stop) * p.Lots * p.Contract * p.Rate; risk > 1.5*demoStart*guestRisk {
			t.Errorf("%s riski %.0f $", p.Symbol, risk)
		}
	}
	acct, err := st.DemoAccountOf(guestOwner)
	if err != nil || math.Abs(acct.Balance-balance) > 0.05 {
		t.Fatalf("bakiye %v, işlemlerin toplamı %v (%v)", acct.Balance, balance, err)
	}
	trades, err := st.JournalTrades(guestOwner, store.JournalQuery{})
	if err != nil {
		t.Fatal(err)
	}
	open, _ := st.DemoOpen(guestOwner)
	if len(trades) != len(history)+len(open) {
		t.Fatalf("journal %d işlem, demo %d + %d", len(trades), len(history), len(open))
	}
	for _, tr := range trades {
		if tr.Setup == "" || tr.Note == "" || !tr.Scored {
			t.Errorf("eksik doldurulmuş işlem: %+v", tr)
		}
	}
	alerts, _ := st.Alerts(guestOwner, "")
	fired := 0
	for _, a := range alerts {
		if a.Triggered != nil {
			fired++
		}
	}
	if len(alerts) < 5 || fired != 1 {
		t.Errorf("%d alarm, %d çalmış", len(alerts), fired)
	}
	if ds, _ := st.Drawings(guestOwner, "", "binance:BTCUSDT", ""); len(ds) != 2 {
		t.Errorf("BTC'de %d çizim", len(ds))
	}
	if ws, _ := st.Watchlist(guestOwner); len(ws) != len(defaultWatchlist) {
		t.Errorf("izleme listesinde %d sembol", len(ws))
	}
	if view, err := srv.propAccountView(ctx, guestOwner, now); err != nil || view.Account == nil || view.Error != "" {
		t.Errorf("prop hesabı: %+v %v", view, err)
	}
}

// A stop the market jumped over fills at the bar's open, not at the stop.
func TestSampleStopFillsAtTheGap(t *testing.T) {
	e := newAuthEnv(t)
	at := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	var cs []market.Candle
	for i := range 30 {
		p := 100 + float64(i)
		cs = append(cs, market.Candle{Time: at.Add(time.Duration(i) * time.Hour), Open: p, High: p + 1, Low: p - 1, Close: p})
	}
	cs = append(cs, market.Candle{Time: at.Add(30 * time.Hour), Open: 90, High: 91, Low: 89, Close: 90})
	tr, ok := e.srv.guestTrade(context.Background(), "binance:BTCUSDT", cs, 29, setupTrend, false)
	if !ok {
		t.Fatal("işlem kurulamadı")
	}
	if tr.pos.Side != "long" || tr.outcome != store.DemoHitSL || tr.exit != 90 {
		t.Fatalf("%s %s çıkış %v, açılış fiyatı 90 bekleniyordu", tr.pos.Side, tr.outcome, tr.exit)
	}
}
