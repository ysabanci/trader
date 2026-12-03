package live

import (
	"slices"
	"testing"
)

// TestFuturesChartsStreamFromTheFuturesMarket: a chart on binancef:XAUUSDT
// opens its ticker, its candles and its day's candle on the futures stream —
// none on spot's — and is not polled.
func TestFuturesChartsStreamFromTheFuturesMarket(t *testing.T) {
	m := NewManager(NewHub(), &fakeSource{})
	m.SetChart("ali", "binancef:XAUUSDT", "15m")
	m.SetChart("veli", "binance:BTCUSDT", "1h")
	fut, spot := m.futures.current(), m.binance.current()
	for _, s := range []string{"xauusdt@ticker", "xauusdt@kline_15m", "xauusdt@kline_1d"} {
		if !slices.Contains(fut, s) {
			t.Fatalf("vadelide %s yok: %v", s, fut)
		}
	}
	for _, s := range spot {
		if s[:7] == "xauusdt" {
			t.Fatalf("spota vadeli akış sızdı: %v", spot)
		}
	}
	if !slices.Contains(spot, "btcusdt@kline_1h") {
		t.Fatalf("spot grafik kayboldu: %v", spot)
	}
	for _, c := range m.poller.currentCharts() {
		if c.symbol == "binancef:XAUUSDT" {
			t.Fatal("vadeli grafik yoklanıyor")
		}
	}
	if m.futures.Name() != "binancef" {
		t.Fatalf("durum kaynağı %q", m.futures.Name())
	}
}
