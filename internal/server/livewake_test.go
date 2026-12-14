package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"trader/internal/auth"
	"trader/internal/live"
)

// TestWakeupsWakeOneKey: a fire wakes the streams joined under its key and
// no other, and a key leaves the map with its last stream.
func TestWakeupsWakeOneKey(t *testing.T) {
	var g wakeups
	waitA1, leaveA1 := g.join("a")
	waitA2, leaveA2 := g.join("a")
	waitB, leaveB := g.join("b")
	a1, a2, b := waitA1(), waitA2(), waitB()

	g.fire("a")
	for i, ch := range []<-chan struct{}{a1, a2} {
		select {
		case <-ch:
		default:
			t.Fatalf("a'nın %d. akışı uyanmadı", i+1)
		}
	}
	select {
	case <-b:
		t.Fatal("a'nın değişikliği b'yi uyandırdı")
	default:
	}
	if again := waitA1(); again == a1 {
		t.Fatal("uyanan akış yeni bir bekleme almadı")
	}
	g.fire("nobody") // no stream under the key: nothing to do, nothing kept

	leaveA1()
	leaveA1() // a second leave is harmless
	if len(g.by) != 2 {
		t.Fatalf("a'nın bir akışı hâlâ açıkken anahtarlar: %d", len(g.by))
	}
	leaveA2()
	leaveB()
	if len(g.by) != 0 {
		t.Fatalf("akışlar kapandı ama haritada %d anahtar kaldı", len(g.by))
	}
}

// TestOtherAccountsChangesLeaveTheStreamAlone: what another account does —
// its watchlist, its charts, its alerts — neither wakes this account's
// stream nor costs a store read. The account's own watchlist edit wakes it
// (one read) and its own chart switch reaches it without a read. When the
// stream ends, its keys are gone from both maps.
func TestOtherAccountsChangesLeaveTheStreamAlone(t *testing.T) {
	e := newAuthEnv(t)
	hub := live.NewHub()
	defer hub.Close()
	e.srv.Attach(hub, live.NewManager(hub, e.srv.feed), nil)
	e.h = e.srv.Handler()

	const otherEmail = "baska@example.com"
	hash, err := auth.HashPassword(context.Background(), testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.CreateUser(otherEmail, hash, e.clock); err != nil {
		t.Fatal(err)
	}
	_, mine := e.login(reqOpts{https: true})
	_, theirs := e.login(reqOpts{https: true, body: loginBody(otherEmail, testPassword)})
	if mine == nil || theirs == nil {
		t.Fatal("giriş yapılamadı")
	}
	as := func(c *http.Cookie, method, path, body string) {
		t.Helper()
		if w := e.do(method, path, reqOpts{https: true, cookie: c, body: body}); w.Code >= 300 {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
	}
	for _, sym := range []string{"AAAUSDT", "BBBUSDT", "CCCUSDT", "DDDUSDT"} {
		hub.PublishQuote(live.Quote{Symbol: "binance:" + sym, Price: 1})
	}

	events, stop := openStreamAs(t, e.h, mine)
	next(t, events, "snapshot")
	time.Sleep(100 * time.Millisecond) // the stream's own first read is done
	before := interestReads.Load()

	as(theirs, "POST", "/api/watchlist", `{"symbol":"binance:AAAUSDT"}`)
	as(theirs, "POST", "/api/chart/active", `{"symbol":"binance:BBBUSDT","interval":"15m"}`)
	as(theirs, "POST", "/api/alerts", `{"symbol":"binance:CCCUSDT","kind":"price","price":2,"cond":"up"}`)
	as(mine, "POST", "/api/alerts", `{"symbol":"binance:CCCUSDT","kind":"price","price":2,"cond":"up"}`)
	time.Sleep(300 * time.Millisecond)
	if n := interestReads.Load() - before; n != 0 {
		t.Fatalf("başka hesabın değişiklikleri ve bir alarm akışı %d kez okuttu", n)
	}

	as(mine, "POST", "/api/watchlist", `{"symbol":"binance:DDDUSDT"}`)
	if got := symbolOf(t, next(t, events, "quote")); got != "binance:DDDUSDT" {
		t.Fatalf("listeye eklenen paritenin fiyatı yerine %s geldi", got)
	}
	if n := interestReads.Load() - before; n != 1 {
		t.Fatalf("hesabın kendi değişikliği %d okuma yaptı, 1 olmalıydı", n)
	}

	as(mine, "POST", "/api/chart/active", `{"symbol":"binance:BBBUSDT","interval":"15m"}`)
	if got := symbolOf(t, next(t, events, "quote")); got != "binance:BBBUSDT" {
		t.Fatalf("açılan grafiğin fiyatı yerine %s geldi", got)
	}
	if n := interestReads.Load() - before; n != 1 {
		t.Fatalf("grafik değişimi depoyu okuttu (%d okuma)", n)
	}

	stop()
	deadline := time.Now().Add(3 * time.Second)
	for {
		e.srv.accountWake.mu.Lock()
		accounts := len(e.srv.accountWake.by)
		e.srv.accountWake.mu.Unlock()
		e.srv.chartWake.mu.Lock()
		charts := len(e.srv.chartWake.by)
		e.srv.chartWake.mu.Unlock()
		if accounts == 0 && charts == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("akış kapandı ama %d hesap, %d oturum anahtarı kaldı", accounts, charts)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// openStreamAs opens /api/live with a session cookie, the way nginx hands it
// over; stop ends the stream.
func openStreamAs(t *testing.T, h http.Handler, c *http.Cookie) (<-chan streamEvent, func()) {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	req, _ := http.NewRequest("GET", ts.URL+"/api/live", nil)
	req.Host = "127.0.0.1:8711"
	req.Header.Set("X-Forwarded-Proto", "https")
	req.AddCookie(c)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("akış açılmadı: %v %v", err, resp)
	}
	out := make(chan streamEvent, 64)
	go func() {
		defer close(out)
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			line, ok := strings.CutPrefix(sc.Text(), "data: ")
			if !ok {
				continue
			}
			var ev streamEvent
			if json.Unmarshal([]byte(line), &ev) == nil {
				out <- ev
			}
		}
	}()
	stop := func() { resp.Body.Close() }
	t.Cleanup(stop)
	return out, stop
}
