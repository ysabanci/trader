package server

import (
	"net/http"
	"testing"
)

// TestChartActiveTakesALayout: a multi-chart layout announces all its charts
// at once; the single-chart form keeps working, and a fifth chart is refused
// rather than quietly dropped.
func TestChartActiveTakesALayout(t *testing.T) {
	h := newServer(t)

	w, got := do(t, h, "POST", "/api/chart/active",
		`{"charts":[{"symbol":"binance:BTCUSDT","interval":"15m"},{"symbol":"binance:BTCUSDT","interval":"4h"}]}`)
	wantStatus(t, w, http.StatusOK)
	if list, _ := got["charts"].([]any); len(list) != 2 {
		t.Fatalf("düzenin chart'ları dönmedi: %v", got)
	}
	if got["symbol"] != "binance:BTCUSDT" || got["interval"] != "15m" {
		t.Fatalf("ilk chart eski alanlarda yok: %v", got)
	}

	w, got = do(t, h, "POST", "/api/chart/active", `{"symbol":"binance:ETHUSDT","interval":"1h"}`)
	wantStatus(t, w, http.StatusOK)
	if list, _ := got["charts"].([]any); len(list) != 1 || got["symbol"] != "binance:ETHUSDT" {
		t.Fatalf("tek chart biçimi bozuldu: %v", got)
	}

	w, _ = do(t, h, "POST", "/api/chart/active",
		`{"charts":[{"symbol":"binance:A","interval":"1m"},{"symbol":"binance:B","interval":"1m"},{"symbol":"binance:C","interval":"1m"},{"symbol":"binance:D","interval":"1m"},{"symbol":"binance:E","interval":"1m"}]}`)
	wantStatus(t, w, http.StatusBadRequest)
}
