package server

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestJournalMarkersByChartSymbol(t *testing.T) {
	h := newServer(t)
	for _, body := range []string{
		`{"symbol":"binance:BTCUSDT","side":"long","entryTime":"2026-12-01T10:00:00Z","entryPrice":90000,"exitTime":"2026-12-01T14:00:00Z","exitPrice":91000,"outcome":"target","lots":0.1}`,
		`{"symbol":"binance:BTCUSDT","side":"short","entryTime":"2026-12-02T10:00:00Z","entryPrice":92000}`,
		`{"symbol":"binance:ETHUSDT","side":"long","entryTime":"2026-12-01T10:00:00Z","entryPrice":3000}`,
		`{"book":"backtest","symbol":"binance:BTCUSDT","side":"short","entryTime":"2026-09-16T09:00:00Z","manualR":-1}`,
		`{"book":"backtest","symbol":"binance:BTCUSDT","side":"long","entryTime":"2026-09-17T09:00:00Z","entryPrice":60000,"stopPrice":59000,"exitTime":"2026-09-17T12:00:00Z","exitPrice":61000}`,
	} {
		w, _ := do(t, h, "POST", "/api/journal", body)
		wantStatus(t, w, http.StatusOK)
	}
	w, _ := do(t, h, "GET", "/api/journal/markers?symbol=binance:BTCUSDT", "")
	wantStatus(t, w, http.StatusOK)
	var got []tradeMarker
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("BTC işlemleri: %+v", got)
	}
	var closed, open *tradeMarker
	for i := range got {
		if got[i].Side == "long" {
			closed = &got[i]
		} else {
			open = &got[i]
		}
	}
	if closed == nil || open == nil || closed.ExitPrice != 91000 || closed.ExitTime.IsZero() || closed.Outcome != "target" ||
		open.EntryPrice != 92000 || !open.ExitTime.IsZero() {
		t.Fatalf("işaretler: %+v", got)
	}

	w, _ = do(t, h, "GET", "/api/journal/markers", "")
	wantStatus(t, w, http.StatusBadRequest)
}
