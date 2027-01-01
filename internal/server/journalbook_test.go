package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"trader/internal/demo"
	"trader/internal/feed"
	"trader/internal/journal"
	"trader/internal/market"
	"trader/internal/store"
)

// The page adds a demo up from what /api/journal gives, and it is what /api/demo says it
// is worth: with a part of a trade taken, and with a trade deleted from the Journal.
func TestTheJournalPageGetsTheDemosMoney(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	reg := market.NewRegistryWith(&stubProvider{name: "binance"}, &catchAll{stubProvider{name: "yahoo", ivs: []market.Interval{market.Day1}}})
	var web fs.FS = fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<h1>panel</h1>")}}
	srv := New(feed.New(reg, st), st, web, "127.0.0.1:8711")
	srv.SetSoleOwner("local")
	e := demo.New(st, nil, func(context.Context, string) (float64, float64, error) { return 1, 1, nil })
	srv.SetDemo(e)
	h := srv.Handler()

	list := func(query string) []journal.Trade {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:8711/api/journal"+query, nil))
		var out []journal.Trade
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != http.StatusOK {
			t.Fatalf("%d %v", w.Code, err)
		}
		return out
	}
	_, a := do(t, h, "POST", "/api/demo/start", `{"firm":"FTMO","program":"2-Step","size":100000}`)
	name := a["name"].(string)
	same := func(what string, trades int) map[string]any {
		t.Helper()
		_, v := do(t, h, "GET", "/api/demo", "")
		made, n := 0.0, 0
		for _, x := range list("") {
			if x.PnL != nil {
				made += *x.PnL
			}
			if x.Gone == "" {
				n++
			}
		}
		if balance := num(t, v, "account", "balance"); math.Abs(100000+made-balance) > 0.001 || n != trades {
			t.Fatalf("%s: Journal %.2f, demo %.2f, %d işlem", what, 100000+made, balance, n)
		}
		return v
	}
	btcAt(e, 75000)
	var ids []string
	for range 2 {
		w, p := do(t, h, "POST", "/api/demo/orders", `{"symbol":"binance:BTCUSDT","side":"long","type":"market","lots":2}`)
		wantStatus(t, w, http.StatusOK)
		ids = append(ids, fmt.Sprint(int64(num(t, p, "id"))))
	}
	btcAt(e, 75500)
	w, _ := do(t, h, "POST", "/api/demo/positions/"+ids[0]+"/close", `{"lots":1}`)
	wantStatus(t, w, http.StatusOK)
	v := same("kısmi kapanış", 2)
	if today := num(t, v, "trial", "today"); today <= 0 || math.Abs(today-(num(t, v, "account", "balance")-100000)) > 0.001 {
		t.Errorf("bugün kapanan %.2f, bakiye %.2f", today, num(t, v, "account", "balance"))
	}
	w, _ = do(t, h, "POST", "/api/demo/positions/"+ids[1]+"/close", "")
	wantStatus(t, w, http.StatusOK)
	for _, x := range list("") {
		if x.Gone == "" && x.PnL != nil {
			w, _ = do(t, h, "DELETE", fmt.Sprintf("/api/journal/%d", x.ID), "")
			wantStatus(t, w, http.StatusNoContent)
		}
	}
	same("silinen işlem", 1)
	if got := list("?limit=500"); len(got) != 1 {
		t.Errorf("süzülmüş liste %d satır: yalnız işlemler beklenir", len(got))
	}

	// How it came out is the demo's to say.
	btcAt(e, 60000) // what is left of the first loses more than the day allows
	v = same("limit aşıldı", 1)
	if num(t, v, "books", name, "floor") != 90000 || v["books"].(map[string]any)[name].(map[string]any)["reason"] == nil || v["books"].(map[string]any)[name].(map[string]any)["ended"] == nil {
		t.Errorf("biten demo: %v", v["books"])
	}

	// A long journal comes whole: its balance is made of every trade.
	many := make([]journal.Trade, 700)
	for i := range many {
		one := 1.0
		many[i] = journal.Trade{Symbol: "X", Side: "long", EntryTime: time.Date(2026, 1, 1, 0, i, 0, 0, time.UTC), EntryPrice: 100, PnL: &one, Account: "Elle"}
	}
	if err := st.ImportJournalTrades("local", many); err != nil {
		t.Fatal(err)
	}
	if got := list(""); len(got) < 700 {
		t.Errorf("700 işlemden %d geldi", len(got))
	}
}
