package market

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestBinanceFutures: the futures market reads /fapi/v1, keeps perpetuals
// (gold's XAUUSDT is a TradFi one) and not dated contracts, claims no bare
// symbol before it knows its list, and has no one-second bars.
func TestBinanceFutures(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/fapi/v1/exchangeInfo":
			w.Write([]byte(`{"symbols":[
				{"symbol":"XAUUSDT","status":"TRADING","contractType":"TRADIFI_PERPETUAL"},
				{"symbol":"BTCUSDT","status":"TRADING","contractType":"PERPETUAL"},
				{"symbol":"BTCUSDT_261226","status":"TRADING","contractType":"CURRENT_QUARTER"},
				{"symbol":"OLDUSDT","status":"SETTLING","contractType":"PERPETUAL"}]}`))
		case "/fapi/v1/klines":
			w.Write([]byte(`[[1796342400000,"3733.10","3736.00","3731.50","3734.20","812.5",1796342459999,"0",1,"0","0","0"]]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	b := NewBinanceFutures(srv.Client())
	b.base = srv.URL
	if b.Name() != "binancef" || b.Supports("XAUUSDT") {
		t.Fatalf("ad %q; liste yüklenmeden çıplak sembol sahiplenildi", b.Name())
	}
	if err := b.Warm(context.Background()); err != nil {
		t.Fatal(err)
	}
	for sym, want := range map[string]bool{"XAUUSDT": true, "BTCUSDT": true, "BTCUSDT_261226": false, "OLDUSDT": false} {
		if b.Supports(sym) != want {
			t.Fatalf("Supports(%s) = %v", sym, !want)
		}
	}
	cs, err := b.Candles(context.Background(), "XAUUSDT", Min1, time.UnixMilli(1796342400000), time.UnixMilli(1796342460000))
	if err != nil || len(cs) != 1 || cs[0].Open != 3733.10 || cs[0].Close != 3734.20 || cs[0].Volume != 812.5 {
		t.Fatalf("mumlar: %+v %v", cs, err)
	}
	if paths[len(paths)-1] != "/fapi/v1/klines" {
		t.Fatalf("yol %s", paths[len(paths)-1])
	}
	if _, err := b.Candles(context.Background(), "XAUUSDT", Sec1, time.Now().Add(-time.Minute), time.Now()); err == nil {
		t.Fatal("vadelide 1 saniyelik bar istendi")
	}
	for _, iv := range b.Intervals() {
		if iv == Sec1 {
			t.Fatal("vadeli 1s sunuyor")
		}
	}
}
