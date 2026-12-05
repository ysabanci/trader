package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"trader/internal/store"
)

func TestLimitClassOf(t *testing.T) {
	cases := []struct {
		method, path string
		class        limitClass
		extra, lim   bool
	}{
		{"GET", "/api/candles", limitMarket, true, true},
		{"GET", "/api/keylevels", limitMarket, true, true},
		{"GET", "/api/alerts", limitMarket, false, true}, // a read from the store: the API bucket only
		{"POST", "/api/alerts", limitWrite, true, true},
		{"DELETE", "/api/watchlist", limitWrite, true, true},
		{"POST", "/api/backtest", limitMarket, true, true},
		{"POST", "/api/news/refresh", limitSlow, true, true},
		{"POST", "/api/alerts/test", limitSlow, true, true},
		{"GET", "/api/live", 0, false, false},
		{"GET", "/api/health", 0, false, false},
		{"POST", "/api/auth/logout", 0, false, false},
		{"GET", "/api/auth/me", 0, false, false},
		{"GET", "/grafik/BTCUSDT/15m", 0, false, false},
	}
	for _, c := range cases {
		class, extra, lim := limitClassOf(httptest.NewRequest(c.method, c.path, nil))
		if lim != c.lim || extra != c.extra || (extra && class != c.class) {
			t.Errorf("%s %s: sınıf %d ek %v sınırlı %v; beklenen %d %v %v", c.method, c.path, class, extra, lim, c.class, c.extra, c.lim)
		}
	}
}

// TestBucketsRefillAndRefusalsCostNothing: a bucket gives its burst at once,
// then one at its pace; a refused request takes nothing from the others.
func TestBucketsRefillAndRefusalsCostNothing(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	l := newLimiter()
	l.now = func() time.Time { return now }

	for i := 0; i < limitRates[limitMarket].burst; i++ {
		if w, _, _ := l.take(7, limitAPI, limitMarket); w != 0 {
			t.Fatalf("%d. piyasa isteği reddedildi", i+1)
		}
	}
	w, by, logIt := l.take(7, limitAPI, limitMarket)
	if w != limitRates[limitMarket].every || by != limitMarket || !logIt {
		t.Fatalf("dolu kova: bekle %s kova %d günlük %v", w, by, logIt)
	}
	if _, _, again := l.take(7, limitAPI, limitMarket); again {
		t.Fatal("aynı reddedişler her seferinde günlüğe yazılıyor")
	}
	api := l.accounts[7].buckets[limitAPI].tokens
	if want := float64(limitRates[limitAPI].burst - limitRates[limitMarket].burst); api != want {
		t.Fatalf("reddedilen istekler API kovasından düştü: %v, beklenen %v", api, want)
	}
	// Plain reads still pass while market data waits.
	if w, _, _ := l.take(7, limitAPI); w != 0 {
		t.Fatal("piyasa kovası dolunca düz okuma da kesildi")
	}
	// Another account has its own buckets.
	if w, _, _ := l.take(8, limitAPI, limitMarket); w != 0 {
		t.Fatal("bir hesabın kovası ötekini kesti")
	}

	now = now.Add(limitRates[limitMarket].every)
	if w, _, _ := l.take(7, limitAPI, limitMarket); w != 0 {
		t.Fatal("kova dolmadı")
	}
	if w, _, _ := l.take(7, limitAPI, limitMarket); w == 0 {
		t.Fatal("bir aralıkta birden çok istek geçti")
	}

	// Idle accounts are forgotten once every bucket would be full again.
	now = now.Add(limitIdle + time.Minute)
	l.take(8, limitAPI)
	if _, ok := l.accounts[7]; ok {
		t.Fatal("boştaki hesap silinmedi")
	}
}

// TestRequestLimitsSpareTheAdmin: an account past its bucket is answered 429
// with Retry-After and the code; the admin is not limited.
func TestRequestLimitsSpareTheAdmin(t *testing.T) {
	e := newAuthEnv(t)
	_, cookie := e.login(reqOpts{})
	if cookie == nil {
		t.Fatal("giriş yapılamadı")
	}
	refresh := func() *httptest.ResponseRecorder {
		return e.do("POST", "/api/news/refresh", reqOpts{cookie: cookie, site: "same-origin"})
	}
	for i := 0; i < limitRates[limitSlow].burst; i++ {
		if w := refresh(); w.Code == http.StatusTooManyRequests {
			t.Fatalf("%d. yenileme reddedildi", i+1)
		}
	}
	w := refresh()
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "30" {
		t.Fatalf("sınır aşımı: %d Retry-After %q: %s", w.Code, w.Header().Get("Retry-After"), w.Body)
	}
	if !strings.Contains(w.Body.String(), `"code":"rate_limited"`) || !strings.Contains(w.Body.String(), "30 saniye sonra") {
		t.Fatalf("yanıt: %s", w.Body)
	}
	// The session's own endpoints are never limited: sign-out must work.
	if w := e.do("GET", "/api/auth/me", reqOpts{cookie: cookie}); w.Code != http.StatusOK {
		t.Fatalf("auth/me sınıra takıldı: %d", w.Code)
	}

	u, _ := e.st.UserByEmail(testEmail)
	if err := e.st.SetRole(u.ID, store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		if w := refresh(); w.Code == http.StatusTooManyRequests {
			t.Fatalf("yönetici sınıra takıldı (%d. istek)", i+1)
		}
	}
}
