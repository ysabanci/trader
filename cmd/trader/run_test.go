package main

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"trader/internal/auth"
	"trader/internal/market"
	"trader/internal/store"
)

// stubMarket answers every symbol with no bars, so nothing the service starts
// asks a real exchange.
type stubMarket struct{}

func (stubMarket) Name() string                 { return "stub" }
func (stubMarket) Supports(string) bool         { return true }
func (stubMarket) Intervals() []market.Interval { return market.Intervals() }
func (stubMarket) Candles(context.Context, string, market.Interval, time.Time, time.Time) ([]market.Candle, error) {
	return nil, nil
}

// offline keeps the process off the internet. No Telegram and no mail, and a
// proxy that refuses everything for whatever else would still reach out: a
// request missed here fails at once instead of depending on the network.
// Loopback is never proxied, so the test's own servers stay reachable.
func offline(t *testing.T) {
	t.Helper()
	for _, k := range []string{"TRADER_TELEGRAM_TOKEN", "TRADER_TELEGRAM_CHAT", "TRADER_TELEGRAM_GROUP",
		"TRADER_RESEND_KEY", "TRADER_MAIL_FROM", "TRADER_MAIL_LOG", "TRADER_PUBLIC_URL", "NO_PROXY", "no_proxy"} {
		t.Setenv(k, "")
	}
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		t.Setenv(k, "http://127.0.0.1:1")
	}
}

// shortDir is a data directory whose admin.sock fits a Unix socket path
// (104 bytes on macOS); t.TempDir carries the test's name and can exceed it.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "trader")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// calendarStub stands in for the calendar feed and counts the downloads.
func calendarStub(t *testing.T) (url string, hits *atomic.Int32) {
	t.Helper()
	hits = new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/xml")
		w.Write([]byte(`<?xml version="1.0"?><weeklyevents></weeklyevents>`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL, hits
}

// eventually polls cond for up to five seconds.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("5 sn içinde olmadı: %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestRunStartsWiredAndStopsPromptly starts the service the way main does and
// checks what only the wiring in run decides: that sign-in, the demo account,
// alerts, the calendar and the live stream are attached, that the first backup
// and the admin socket appear, and that stopping with a live stream open ends
// it at once rather than after Shutdown's ten-second timeout.
func TestRunStartsWiredAndStopsPromptly(t *testing.T) {
	offline(t)
	dir := shortDir(t)
	db := filepath.Join(dir, "trader.db")

	const email, password = "op@example.com", "dogru-sifre-uzun-12"
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := auth.HashPassword(context.Background(), password)
	if err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser(email, hash, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// An account with a list of its own is not given the default one, whose
	// Binance symbols would open a stream to Binance.
	if err := st.AddWatch(u.Owner(), "stub:AAA"); err != nil {
		t.Fatal(err)
	}
	st.Close()

	calURL, calHits := calendarStub(t)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	addr := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, config{
			addr: "127.0.0.1:0", db: db,
			backupEvery: time.Hour, backupKeep: 1,
			markets:     market.NewRegistryWith(stubMarket{}),
			calendarURL: calURL,
			ready:       func(a string) { addr <- a },
		})
	}()
	var base string
	select {
	case a := <-addr:
		base = "http://" + a
	case err := <-done:
		t.Fatalf("run başlamadan döndü: %v", err)
	case <-time.After(15 * time.Second):
		t.Fatal("run 15 sn içinde dinlemeye başlamadı")
	}

	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	get := func(path string) int {
		t.Helper()
		res, err := c.Get(base + path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		res.Body.Close()
		return res.StatusCode
	}

	if code := get("/api/health?deep=1"); code != 200 {
		t.Fatalf("derin sağlık denetimi: %d", code)
	}
	if code := get("/api/demo"); code != 401 {
		t.Fatalf("oturumsuz /api/demo: %d, 401 beklenirdi", code)
	}
	res, err := c.Post(base+"/api/auth/login", "application/json",
		strings.NewReader(`{"email":"`+email+`","password":"`+password+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("giriş: %d", res.StatusCode)
	}
	for _, path := range []string{"/api/demo", "/api/alerts", "/api/calendar", "/api/watchlist"} {
		if code := get(path); code != 200 {
			t.Errorf("%s: %d", path, code)
		}
	}

	eventually(t, "takvim indirilmedi", func() bool { return calHits.Load() > 0 })
	eventually(t, "açılış yedeği alınmadı", func() bool {
		backups, _ := filepath.Glob(filepath.Join(dir, "backups", "*"))
		return len(backups) > 0
	})
	eventually(t, "yönetim soketi açılmadı", func() bool {
		_, err := os.Stat(filepath.Join(dir, "admin.sock"))
		return err == nil
	})

	// A live stream, left open while the service stops.
	stream, err := (&http.Client{Jar: jar}).Get(base + "/api/live")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	if stream.StatusCode != 200 || !strings.HasPrefix(stream.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("canlı akış: %d %s", stream.StatusCode, stream.Header.Get("Content-Type"))
	}
	line, err := bufio.NewReader(stream.Body).ReadString('\n')
	if err != nil || !strings.Contains(line, `"snapshot"`) {
		t.Fatalf("canlı akışın ilk olayı: %q %v", line, err)
	}

	start := time.Now()
	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run hata ile döndü: %v", err)
		}
		if took := time.Since(start); took > 5*time.Second {
			t.Fatalf("kapanış %s sürdü: açık akış Shutdown'ı bekletiyor", took)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("run kapanmadı")
	}
}

// TestRunReturnsWhenThePortIsTaken: a listen failure comes back as an error
// rather than leaving the process up without a server.
func TestRunReturnsWhenThePortIsTaken(t *testing.T) {
	offline(t)
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	calURL, _ := calendarStub(t)
	db := filepath.Join(shortDir(t), "trader.db")

	done := make(chan error, 1)
	go func() {
		done <- run(context.Background(), config{
			addr: busy.Addr().String(), db: db,
			markets:     market.NewRegistryWith(stubMarket{}),
			calendarURL: calURL,
		})
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("dolu porta rağmen run hatasız döndü")
		}
	case <-time.After(15 * time.Second):
		t.Fatal("dolu portta run dönmedi")
	}
}
