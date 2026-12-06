package server

import (
	"bufio"
	"encoding/json"
	"fmt"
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

type streamEvent struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// openStream opens /api/live on h and hands back its events as they come.
func openStream(t *testing.T, h http.Handler) <-chan streamEvent {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	req, _ := http.NewRequest("GET", ts.URL+"/api/live", nil)
	req.Host = "127.0.0.1:8711"
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("akış açılmadı: %v %v", err, resp)
	}
	t.Cleanup(func() { resp.Body.Close() })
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
	return out
}

// next returns the next event of one of types, skipping the rest.
func next(t *testing.T, events <-chan streamEvent, types ...string) streamEvent {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				t.Fatal("akış kapandı")
			}
			for _, ty := range types {
				if ev.Type == ty {
					return ev
				}
			}
		case <-deadline:
			t.Fatalf("%v olayı gelmedi", types)
		}
	}
}

func symbolOf(t *testing.T, ev streamEvent) string {
	t.Helper()
	var d struct {
		Symbol string `json:"symbol"`
	}
	if err := json.Unmarshal(ev.Data, &d); err != nil {
		t.Fatal(err)
	}
	return d.Symbol
}

// TestLiveSendsOnlyWhatThePageShows: a stream carries the quotes of the
// account's watchlist and the session's charts and the candles of those
// charts, not every symbol the hub streams for someone; a symbol that joins
// the page gets its latest price at once, a quiet market included.
func TestLiveSendsOnlyWhatThePageShows(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	web := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<h1>panel</h1>")}}
	fd := feed.New(market.NewRegistryWith(&stubProvider{name: "binance"}), st)
	srv := New(fd, st, web, "127.0.0.1:8711")
	srv.SetSoleOwner("local")
	hub := live.NewHub()
	t.Cleanup(hub.Close)
	srv.Attach(hub, live.NewManager(hub, fd), nil)
	h := srv.Handler()

	w, _ := do(t, h, "POST", "/api/watchlist", `{"symbol":"binance:AAAUSDT"}`)
	wantStatus(t, w, http.StatusCreated)
	for _, sym := range []string{"AAAUSDT", "BBBUSDT", "CCCUSDT"} {
		hub.PublishQuote(live.Quote{Symbol: "binance:" + sym, Price: 1})
	}

	events := openStream(t, h)
	snap := next(t, events, "snapshot")
	var body struct {
		Quotes []live.Quote `json:"quotes"`
	}
	json.Unmarshal(snap.Data, &body)
	// The account also got the starting watchlist on its first request;
	// those symbols have no quotes here.
	if len(body.Quotes) != 1 || body.Quotes[0].Symbol != "binance:AAAUSDT" {
		t.Fatalf("anlık durumda yalnız izleme listesi olmalıydı: %+v", body.Quotes)
	}

	hub.PublishQuote(live.Quote{Symbol: "binance:BBBUSDT", Price: 2})
	hub.PublishQuote(live.Quote{Symbol: "binance:AAAUSDT", Price: 2})
	if got := symbolOf(t, next(t, events, "quote")); got != "binance:AAAUSDT" {
		t.Fatalf("listede olmayan %s geldi", got)
	}

	w, _ = do(t, h, "POST", "/api/watchlist", `{"symbol":"binance:BBBUSDT"}`)
	wantStatus(t, w, http.StatusCreated)
	if got := symbolOf(t, next(t, events, "quote")); got != "binance:BBBUSDT" {
		t.Fatalf("listeye eklenen paritenin son fiyatı gelmedi, %s geldi", got)
	}

	w, _ = do(t, h, "POST", "/api/chart/active", `{"symbol":"binance:CCCUSDT","interval":"15m"}`)
	wantStatus(t, w, http.StatusOK)
	if got := symbolOf(t, next(t, events, "quote")); got != "binance:CCCUSDT" {
		t.Fatalf("açılan grafiğin fiyatı gelmedi, %s geldi", got)
	}

	now := time.Now().UTC().Truncate(time.Minute)
	hub.PublishBar(live.Bar{Symbol: "binance:AAAUSDT", Interval: "15m", Time: now})
	hub.PublishBar(live.Bar{Symbol: "binance:CCCUSDT", Interval: "15m", Time: now})
	if got := symbolOf(t, next(t, events, "bar")); got != "binance:CCCUSDT" {
		t.Fatalf("grafikte olmayan %s'in mumu geldi", got)
	}
}

// TestLiveInterestPassesOtherEvents: narrowing is for quotes and candles;
// everything else still reaches the page, and a nil interest (the store
// could not say) lets everything through.
func TestLiveInterestPassesOtherEvents(t *testing.T) {
	in := &liveInterest{quotes: map[string]bool{"binance:AAAUSDT": true}, bars: map[string]bool{}}
	cases := []struct {
		ev   live.Event
		want bool
	}{
		{live.Event{Type: "quote", Data: live.Quote{Symbol: "binance:AAAUSDT"}}, true},
		{live.Event{Type: "quote", Data: live.Quote{Symbol: "binance:BBBUSDT"}}, false},
		{live.Event{Type: "bar", Data: live.Bar{Symbol: "binance:AAAUSDT"}}, false},
		{live.Event{Type: "news", Data: map[string]any{"n": 1}}, true},
		{live.Event{Type: "demo", Owner: "x", Data: map[string]any{}}, true},
	}
	for i, c := range cases {
		if got := in.wants(c.ev); got != c.want {
			t.Errorf("%d: %s → %v, beklenen %v", i, c.ev.Type, got, c.want)
		}
	}
	var none *liveInterest
	if !none.wants(live.Event{Type: "quote", Data: live.Quote{Symbol: "x"}}) {
		t.Error("boş ilgi her şeyi geçirmeli")
	}
	if got := fmt.Sprint(in.added(nil)); got != "[]" {
		t.Errorf("önceki yokken yeni sembol sayılmamalı: %s", got)
	}
}
