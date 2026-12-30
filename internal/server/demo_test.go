package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"trader/internal/demo"
	"trader/internal/feed"
	"trader/internal/market"
	"trader/internal/store"
)

// demoServer is newServer with a demo engine whose prices the test sets.
func demoServer(t *testing.T) (http.Handler, *demo.Engine) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	reg := market.NewRegistryWith(&stubProvider{name: "binance"},
		&catchAll{stubProvider{name: "yahoo", ivs: []market.Interval{market.Day1}}})
	var web fs.FS = fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<h1>panel</h1>")}}
	srv := New(feed.New(reg, st), st, web, "127.0.0.1:8711")
	srv.SetSoleOwner("local")
	e := demo.New(st, nil, func(context.Context, string) (float64, float64, error) { return 1, 1, nil })
	srv.SetDemo(e)
	return srv.Handler(), e
}

func TestDemoTradesStayOutOfTheProp(t *testing.T) {
	h, e := demoServer(t)
	w, got := do(t, h, "GET", "/api/demo", "")
	wantStatus(t, w, http.StatusOK)
	if got["account"].(map[string]any)["balance"] != float64(demoStart) {
		t.Fatalf("açılış bakiyesi: %v", got["account"])
	}

	e.OnQuote("binance:BTCUSDT", demo.Quote{Bid: 75000, Ask: 75010, At: time.Now()})
	w, got = do(t, h, "POST", "/api/demo/orders", `{"symbol":"binance:BTCUSDT","side":"long","type":"market","lots":0.5,"stop":74000}`)
	wantStatus(t, w, http.StatusOK)
	id := int64(got["id"].(float64))
	w, _ = do(t, h, "POST", fmt.Sprintf("/api/demo/positions/%d", id), `{"stop":76000,"target":0}`)
	wantStatus(t, w, http.StatusBadRequest) // above the bid
	e.OnQuote("binance:BTCUSDT", demo.Quote{Bid: 75600, Ask: 75610, At: time.Now()})
	w, _ = do(t, h, "GET", "/api/demo", "")
	wantStatus(t, w, http.StatusOK)
	var view map[string]any
	_, view = do(t, h, "GET", "/api/demo", "")
	if view["float"] != 295.0 || view["equity"] != float64(demoStart)+295 { // (75600 − 75010) × 0.5
		t.Fatalf("açık pozisyon değeri: float %v equity %v", view["float"], view["equity"])
	}

	// A prop account over the same journal sees no position.
	w, prof := do(t, h, "POST", "/api/prop/profiles",
		`{"name":"FTMO 100k","firm":"FTMO","initialBalance":100000,"currency":"USD","dailyLossPct":5,"resetHour":0,"resetZone":"Europe/Prague","maxLossPct":10,"maxLossMode":"static"}`)
	wantStatus(t, w, http.StatusOK)
	w, _ = do(t, h, "POST", "/api/prop/account", fmt.Sprintf(`{"profileId":%d,"balance":100000}`, int64(prof["id"].(float64))))
	wantStatus(t, w, http.StatusOK)
	_, acct := do(t, h, "GET", "/api/prop/account", "")
	if ps := acct["positions"].([]any); len(ps) != 0 {
		t.Fatalf("prop demo pozisyonu saydı: %v", ps)
	}

	w, _ = do(t, h, "POST", fmt.Sprintf("/api/demo/positions/%d/close", id), "")
	wantStatus(t, w, http.StatusOK)
	w, _ = do(t, h, "POST", fmt.Sprintf("/api/demo/positions/%d/close", id), "")
	wantStatus(t, w, http.StatusConflict)
}

// A stop follows the price once it is told to, and one level moves without the other.
func TestDemoStopFollows(t *testing.T) {
	h, e := demoServer(t)
	do(t, h, "GET", "/api/demo", "")
	e.OnQuote("binance:BTCUSDT", demo.Quote{Bid: 75000, Ask: 75010, At: time.Now()})
	w, got := do(t, h, "POST", "/api/demo/orders", `{"symbol":"binance:BTCUSDT","side":"long","type":"market","lots":0.1}`)
	wantStatus(t, w, http.StatusOK)
	at := fmt.Sprintf("/api/demo/positions/%d", int64(got["id"].(float64)))
	w, _ = do(t, h, "POST", at+"/follow", `{"trail":true}`)
	wantStatus(t, w, http.StatusBadRequest) // no stop to follow with
	w, _ = do(t, h, "POST", at, `{"stop":74500}`)
	wantStatus(t, w, http.StatusOK)
	w, got = do(t, h, "POST", at+"/follow", `{"trail":true,"even":true}`)
	wantStatus(t, w, http.StatusOK)
	if got["trail"] != 500.0 || got["evenAt"] != 75520.0 { // 75000 − 74500; 75010 + 510
		t.Fatalf("takip: %v", got)
	}
	e.OnQuote("binance:BTCUSDT", demo.Quote{Bid: 75300, Ask: 75310, At: time.Now()})
	w, got = do(t, h, "POST", at, `{"target":78000}`)
	wantStatus(t, w, http.StatusOK)
	if got["stop"] != 74800.0 || got["target"] != 78000.0 || got["trail"] != 500.0 {
		t.Fatalf("hedef taşınınca: %v", got)
	}
	w, got = do(t, h, "POST", at+"/follow", `{}`)
	wantStatus(t, w, http.StatusOK)
	if got["trail"] != nil || got["evenAt"] != nil || got["stop"] != 74800.0 {
		t.Fatalf("takip kapanınca: %v", got)
	}
	w, _ = do(t, h, "POST", "/api/demo/positions/999/follow", `{"trail":true}`)
	wantStatus(t, w, http.StatusConflict)
}

func TestDemoJournalTradeKeepsItsPrices(t *testing.T) {
	h, e := demoServer(t)
	do(t, h, "GET", "/api/demo", "")
	e.OnQuote("binance:BTCUSDT", demo.Quote{Bid: 75000, Ask: 75010, At: time.Now()})
	w, _ := do(t, h, "POST", "/api/demo/orders", `{"symbol":"binance:BTCUSDT","side":"short","type":"market","lots":1,"stop":76000}`)
	wantStatus(t, w, http.StatusOK)

	r, list := doList(t, h, "GET", "/api/journal")
	wantStatus(t, r, http.StatusOK)
	j := list[0]
	if j["source"] != "demo" || j["entryPrice"] != 75000.0 {
		t.Fatalf("günlük: %v", j)
	}
	// Rewriting the entry is ignored; the note is kept.
	body := fmt.Sprintf(`{"id":%v,"symbol":"binance:BTCUSDT","side":"short","entryTime":%q,"entryPrice":70000,"stopPrice":76000,"note":"Londra açılışı","setup":"MSS"}`,
		j["id"], j["entryTime"])
	w, saved := do(t, h, "POST", "/api/journal", body)
	wantStatus(t, w, http.StatusOK)
	if saved["entryPrice"] != 75000.0 || saved["note"] != "Londra açılışı" || saved["setup"] != "MSS" || saved["source"] != "demo" {
		t.Fatalf("kaydedilen: %v", saved)
	}
}

// doList is do for an endpoint answering with a list.
func doList(t *testing.T, h http.Handler, method, target string) (*httptest.ResponseRecorder, []map[string]any) {
	t.Helper()
	r := httptest.NewRequest(method, target, nil)
	r.Host = "127.0.0.1:8711"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var out []map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w, out
}

// TestBookSettingsKeepDefaultsForMissingFigures: a save without a figure
// keeps its default; the lists and costs are taken as sent.
func TestBookSettingsKeepDefaultsForMissingFigures(t *testing.T) {
	h, _ := demoServer(t)
	w, got := do(t, h, "POST", "/api/book/settings", `{"startBalance":25000,"riskTarget":0.01,"dailyLimit":0.05,"maxDrawdown":0.1,"profitTarget":0.08,"breakevenR":0.1,"lists":{"symbol":["XAUUSD"]},"costs":{"XAUUSD":0.35}}`)
	wantStatus(t, w, http.StatusOK)
	if got["pricelessCostR"] != 0.05 || got["startBalance"] != 25000.0 {
		t.Fatalf("ayarlar: %v", got)
	}
	if costs := got["costs"].(map[string]any); len(costs) != 1 {
		t.Fatalf("maliyetler birleşti: %v", costs)
	}
}
