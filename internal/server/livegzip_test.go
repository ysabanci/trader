package server

import (
	"bufio"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"trader/internal/feed"
	"trader/internal/live"
	"trader/internal/market"
	"trader/internal/store"
)

// liveServer is a server with a hub, its account watching one symbol.
func liveServer(t *testing.T) (*Server, *live.Hub, http.Handler) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	fd := feed.New(market.NewRegistryWith(&stubProvider{name: "binance"}), st)
	srv := New(fd, st, fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<h1>panel</h1>")}}, "127.0.0.1:8711")
	srv.SetSoleOwner("local")
	hub := live.NewHub()
	t.Cleanup(hub.Close)
	srv.Attach(hub, live.NewManager(hub, fd), nil)
	h := srv.Handler()
	w, _ := do(t, h, "POST", "/api/watchlist", `{"symbol":"binance:AAAUSDT"}`)
	wantStatus(t, w, http.StatusCreated)
	return srv, hub, h
}

// rawStream opens /api/live asking for gzip or not, and hands back the
// response as it comes off the wire, undecoded.
func rawStream(t *testing.T, h http.Handler, gz bool) *http.Response {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	req, _ := http.NewRequest("GET", ts.URL+"/api/live", nil)
	req.Host = "127.0.0.1:8711"
	if gz {
		req.Header.Set("Accept-Encoding", "gzip")
	}
	// Our own Accept-Encoding: the transport leaves the body as it came.
	resp, err := (&http.Client{Transport: &http.Transport{DisableCompression: true}}).Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("akış açılmadı: %v %v", err, resp)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// events reads data lines off r as they arrive.
func events(r io.Reader) <-chan string {
	out := make(chan string, 64)
	go func() {
		defer close(out)
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			if line, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				out <- line
			}
		}
	}()
	return out
}

func within(t *testing.T, ch <-chan string, what string) string {
	t.Helper()
	select {
	case s, ok := <-ch:
		if !ok {
			t.Fatalf("%s: akış kapandı", what)
		}
		return s
	case <-time.After(3 * time.Second):
		t.Fatalf("%s gelmedi: sıkıştırma olayı tutuyor", what)
	}
	return ""
}

// TestLiveStreamIsGzippedEventByEvent: a browser that takes gzip gets the
// stream compressed, and every event can be read the moment it is sent —
// gzip holding bytes back for more would freeze the panel.
func TestLiveStreamIsGzippedEventByEvent(t *testing.T) {
	_, hub, h := liveServer(t)
	hub.PublishQuote(live.Quote{Symbol: "binance:AAAUSDT", Price: 1})
	resp := rawStream(t, h, true)
	if resp.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("akış sıkıştırılmadı: %v", resp.Header)
	}
	zr, err := gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	evs := events(zr)
	if s := within(t, evs, "anlık durum"); !strings.Contains(s, `"snapshot"`) {
		t.Fatalf("ilk olay: %s", s)
	}
	for _, price := range []float64{2, 3} {
		hub.PublishQuote(live.Quote{Symbol: "binance:AAAUSDT", Price: price})
		if s := within(t, evs, "fiyat"); !strings.Contains(s, `"quote"`) {
			t.Fatalf("fiyat olayı: %s", s)
		}
	}
}

// TestLiveStreamPlainWhenNotCompressing: a client that does not take gzip,
// the switch turned off, and every slot taken all get the stream as before.
func TestLiveStreamPlainWhenNotCompressing(t *testing.T) {
	srv, hub, h := liveServer(t)
	hub.PublishQuote(live.Quote{Symbol: "binance:AAAUSDT", Price: 1})
	plain := func(why string, gz bool) {
		t.Helper()
		resp := rawStream(t, h, gz)
		if enc := resp.Header.Get("Content-Encoding"); enc != "" {
			t.Fatalf("%s: akış %s geldi", why, enc)
		}
		if s := within(t, events(resp.Body), why); !strings.Contains(s, `"snapshot"`) {
			t.Fatalf("%s: ilk olay %s", why, s)
		}
	}
	plain("gzip istemeyen istemci", false)

	for i := 0; i < cap(srv.liveGzip.slots); i++ {
		srv.liveGzip.slots <- struct{}{}
	}
	plain("yer kalmadığında", true)
	for i := 0; i < cap(srv.liveGzip.slots); i++ {
		<-srv.liveGzip.slots
	}

	srv.liveGzip.on = false
	plain("TRADER_LIVE_GZIP=0", true)
}

// A stream that ends gives its slot back.
func TestLiveStreamGivesBackItsSlot(t *testing.T) {
	srv, _, h := liveServer(t)
	resp := rawStream(t, h, true)
	if resp.Header.Get("Content-Encoding") != "gzip" || len(srv.liveGzip.slots) != 1 {
		t.Fatalf("sıkıştırılan akış yer tutmadı: %d", len(srv.liveGzip.slots))
	}
	resp.Body.Close()
	deadline := time.Now().Add(3 * time.Second)
	for len(srv.liveGzip.slots) != 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if n := len(srv.liveGzip.slots); n != 0 {
		t.Fatalf("kapanan akış yerini bırakmadı: %d", n)
	}
}

// TestLiveGzipMax: TRADER_LIVE_GZIP_MAX sets how many streams are compressed
// at once; 0 compresses none, and a value that is not a count keeps 64.
func TestLiveGzipMax(t *testing.T) {
	for v, want := range map[string]int{
		"": 64, "200": 200, " 8 ": 8, "0": 0,
		"-1": 64, "çok": 64, "1.5": 64,
	} {
		if got := liveGzipMax(v); got != want {
			t.Errorf("TRADER_LIVE_GZIP_MAX=%q: %d, %d beklenirdi", v, got, want)
		}
	}

	t.Setenv("TRADER_LIVE_GZIP_MAX", "0")
	srv, _, h := liveServer(t)
	if n := cap(srv.liveGzip.slots); n != 0 {
		t.Fatalf("sunucu %d yer açtı", n)
	}
	resp := rawStream(t, h, true)
	if enc := resp.Header.Get("Content-Encoding"); enc != "" {
		t.Fatalf("TRADER_LIVE_GZIP_MAX=0 iken akış %s geldi", enc)
	}
}
