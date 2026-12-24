package server

import (
	"fmt"
	"testing"
	"time"

	"trader/internal/store"
)

// TestNetworkIsCountedAsOne: every address of an IPv6 network has the same key,
// so rotating through them brings no further allowance.
func TestNetworkIsCountedAsOne(t *testing.T) {
	for addr, want := range map[string]string{
		"198.51.100.7": "198.51.100.7", "2001:db8:1:2::1": "2001:db8:1:2::/64", "2001:db8:1:2:ffff:1:2:3": "2001:db8:1:2::/64",
		"2001:db8:1:3::1": "2001:db8:1:3::/64", "::ffff:198.51.100.7": "::ffff:198.51.100.7", "yok": "yok",
	} {
		if got := netOf(addr); got != want {
			t.Errorf("%s: %s, beklenen %s", addr, got, want)
		}
	}
	e := newAuthEnv(t)
	register := func(i int, ip string) int {
		return e.do("POST", "/api/auth/register", reqOpts{https: true, xff: ip, body: fmt.Sprintf(
			`{"username":"kisi%d","firstName":"Ad","lastName":"Soyad","email":"kisi%d@example.com","password":"cok-uzun-bir-sifre-%d"}`, i, i, i)}).Code
	}
	last := 0
	for i := range 6 {
		last = register(i, fmt.Sprintf("2001:db8:1:2::%d", i+1))
	}
	if last != 429 {
		t.Fatalf("aynı ağdan altıncı başvuru alındı: %d", last)
	}
	if got := register(9, "2001:db8:9:9::1"); got != 202 {
		t.Fatalf("başka ağ da durduruldu: %d", got)
	}
}

// TestFullSignupListSaysSo: the answer is the same for an address that has an
// account, and the administrator hears of it once.
func TestFullSignupListSaysSo(t *testing.T) {
	e := newAuthEnv(t)
	for i := range maxPending {
		if _, err := e.st.CreateRegistration(store.Registration{Username: fmt.Sprintf("bekleyen%d", i), FirstName: "A", LastName: "B",
			Email: fmt.Sprintf("b%d@example.com", i), PasswordHash: "x"}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	for i, email := range []string{"yeni@example.com", testEmail} {
		w := e.do("POST", "/api/auth/register", reqOpts{https: true, xff: "198.51.100.9", body: fmt.Sprintf(
			`{"username":"yeni%d","firstName":"Ad","lastName":"Soyad","email":%q,"password":"cok-uzun-bir-sifre-9"}`, i, email)})
		if w.Code != 503 {
			t.Fatalf("%s: liste dolu ama %d döndü", email, w.Code)
		}
	}
}

// TestGuessesElsewhereDoNotKeepTheOwnerOut: at a place the account signed in
// from, only the wrong passwords given there slow it.
func TestGuessesElsewhereDoNotKeepTheOwnerOut(t *testing.T) {
	e := newAuthEnv(t)
	const home, away = "2001:db8:1:2::1", "2001:db8:7:7::1"
	if w, _ := e.login(reqOpts{xff: home}); w.Code != 200 {
		t.Fatal("ilk giriş olmadı")
	}
	wrong := func(ip string) int {
		return e.do("POST", "/api/auth/login", reqOpts{xff: ip, body: loginBody(testEmail, "yanlis-sifre-uzun-12")}).Code
	}
	for i := range 8 {
		wrong(fmt.Sprintf("203.0.113.%d", i+1))
	}
	if w, _ := e.login(reqOpts{xff: away}); w.Code != 429 {
		t.Fatalf("tanınmayan yerden giriş yavaşlatılmadı: %d", w.Code)
	}
	if w, _ := e.login(reqOpts{xff: "2001:db8:1:2:aaaa::5"}); w.Code != 200 {
		t.Fatalf("hesap sahibi kendi ağından giremedi: %d", w.Code)
	}
	for range 6 {
		wrong(home)
	}
	if w, _ := e.login(reqOpts{xff: home}); w.Code != 429 {
		t.Fatalf("aynı ağdaki yanlış denemeler sayılmadı: %d", w.Code)
	}
}

// TestResolveKeepsToTheChartWindow: a trade years back on one-minute bars asks
// for millions of them.
func TestResolveKeepsToTheChartWindow(t *testing.T) {
	e := newAuthEnv(t)
	_, c := e.login(reqOpts{})
	w := e.post("/api/journal/resolve", `{"symbol":"BTCUSDT","interval":"1m","side":"long","entryTime":"2016-01-01T00:00:00Z","entryPrice":100,"stopPrice":90,"targetPrice":120}`, c)
	if w.Code != 400 {
		t.Fatalf("çok geniş aralık okundu: %d %s", w.Code, w.Body)
	}
}

// TestGuestPairIsAGuestSymbol: the second symbol of a reading is held to the
// same list as the first.
func TestGuestPairIsAGuestSymbol(t *testing.T) {
	e := guestEnv(t)
	_, c := e.guest("198.51.100.3")
	for smt, want := range map[string]bool{"yahoo:AAPL": true, "auto": false, "off": false} {
		w := e.do("GET", "/api/ict?symbol=binance:BTCUSDT&interval=1h&smt="+smt, reqOpts{cookie: c, https: true})
		if (w.Code == 403) != want {
			t.Errorf("smt=%s: %d", smt, w.Code)
		}
	}
}

func TestStreamsPerAccount(t *testing.T) {
	var c streamCount
	for range maxStreams {
		if !c.enter("u1") {
			t.Fatal("sınırdan önce durdurdu")
		}
	}
	if c.enter("u1") || !c.enter("u2") {
		t.Fatal("sınır hesap başına değil")
	}
	c.leave("u1")
	if !c.enter("u1") {
		t.Fatal("kapanan sayfanın yeri açılmadı")
	}
}
