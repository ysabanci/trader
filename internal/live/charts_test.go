package live

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func klines(m *Manager) []string {
	var out []string
	m.binance.mu.Lock()
	quiet := m.binance.quiet
	m.binance.mu.Unlock()
	for _, s := range m.binance.current() {
		if strings.Contains(s, "@kline_") && !quiet[s] { // a chart's, not a day open's
			out = append(out, s)
		}
	}
	return out
}

// TestTwoViewersKeepTheirOwnCandles is the multi-user bug: with one "open
// chart" field, the second person to switch cut the first one's live bars.
func TestTwoViewersKeepTheirOwnCandles(t *testing.T) {
	m := NewManager(NewHub(), &fakeSource{})
	m.SetChart("ali", "binance:BTCUSDT", "15m")
	m.SetChart("veli", "binance:ETHUSDT", "1h")
	got := strings.Join(klines(m), ",")
	if !strings.Contains(got, "btcusdt@kline_15m") || !strings.Contains(got, "ethusdt@kline_1h") {
		t.Fatalf("iki izleyicinin akışı birlikte açık değil: %s", got)
	}
	// Same chart twice is one stream.
	m.SetChart("ayse", "binance:BTCUSDT", "15m")
	if n := len(klines(m)); n != 2 {
		t.Fatalf("aynı chart iki akış açtı: %d", n)
	}
	// Closing one viewer's chart leaves the other's alone.
	m.SetChart("veli", "", "")
	got = strings.Join(klines(m), ",")
	if strings.Contains(got, "ethusdt") || !strings.Contains(got, "btcusdt@kline_15m") {
		t.Fatalf("kapanan chart sonrası: %s", got)
	}
}

func TestIdleChartsExpireButKeptOnesStay(t *testing.T) {
	m := NewManager(NewHub(), &fakeSource{})
	now := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	m.SetChart("acik-sekme", "binance:BTCUSDT", "15m")
	m.SetChart("kapanan-sekme", "binance:ETHUSDT", "15m")

	for i := 0; i < 10; i++ { // ten minutes, the open tab pinging every minute
		now = now.Add(time.Minute)
		m.KeepChart("acik-sekme")
		if m.expireCharts() {
			m.apply()
		}
	}
	got := strings.Join(klines(m), ",")
	if !strings.Contains(got, "btcusdt") || strings.Contains(got, "ethusdt") {
		t.Fatalf("süre dolumu yanlış: %s", got)
	}
}

func TestChartStreamsAreCapped(t *testing.T) {
	m := NewManager(NewHub(), &fakeSource{})
	now := time.Now()
	m.now = func() time.Time { return now }
	for i := 0; i < maxCharts+20; i++ {
		now = now.Add(time.Second)
		m.SetChart(fmt.Sprintf("v%d", i), fmt.Sprintf("binance:C%dUSDT", i), "1m")
	}
	ks := klines(m)
	if len(ks) != maxCharts {
		t.Fatalf("akış sayısı %d, sınır %d", len(ks), maxCharts)
	}
	// The newest survive.
	if !strings.Contains(strings.Join(ks, ","), fmt.Sprintf("c%dusdt", maxCharts+19)) {
		t.Fatal("en yeni chart sınırda düştü")
	}
}

// TestOneViewerStreamsEveryChartOfItsLayout: a multi-chart layout is one
// viewer with several charts; announcing the layout must open every one of
// them, and a smaller layout must close the ones it no longer shows.
func TestOneViewerStreamsEveryChartOfItsLayout(t *testing.T) {
	m := NewManager(NewHub(), &fakeSource{})
	m.SetCharts("ali", []ChartRef{
		{"binance:BTCUSDT", "15m"}, {"binance:BTCUSDT", "1h"}, {"binance:BTCUSDT", "4h"}, {"binance:ETHUSDT", "1d"},
		{"binance:SOLUSDT", "1m"}, // a fifth is past the limit
	})
	got := strings.Join(klines(m), ",")
	for _, want := range []string{"btcusdt@kline_15m", "btcusdt@kline_1h", "btcusdt@kline_4h", "ethusdt@kline_1d"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%s açılmadı: %s", want, got)
		}
	}
	if strings.Contains(got, "solusdt") {
		t.Fatalf("sınırın ötesindeki chart açıldı: %s", got)
	}
	m.SetCharts("ali", []ChartRef{{"binance:BTCUSDT", "15m"}})
	if ks := klines(m); len(ks) != 1 || ks[0] != "btcusdt@kline_15m" {
		t.Fatalf("küçülen düzen eski akışları kapatmadı: %v", ks)
	}
	// KeepChart keeps every chart of the viewer alive, not only the first.
	now := time.Now()
	m.now = func() time.Time { return now }
	m.SetCharts("ali", []ChartRef{{"binance:BTCUSDT", "15m"}, {"binance:BTCUSDT", "4h"}})
	for i := 0; i < 10; i++ {
		now = now.Add(time.Minute)
		m.KeepChart("ali")
		if m.expireCharts() {
			m.apply()
		}
	}
	if n := len(klines(m)); n != 2 {
		t.Fatalf("canlı tutulan düzenin akış sayısı %d, 2 olmalı", n)
	}
}

// TestPollOnlyPollsBinanceToo: with PollOnly, Binance's symbols and charts go
// to the poller like any other provider's, and Run starts no Binance stream.
func TestPollOnlyPollsBinanceToo(t *testing.T) {
	m := NewManager(NewHub(), &fakeSource{})
	m.PollOnly(time.Second)
	m.SetWatchlist([]string{"binance:BTCUSDT", "binancef:XAUUSDT", "yahoo:EURUSD=X"})
	m.SetChart("ali", "binance:ETHUSDT", "15m")

	m.poller.mu.Lock()
	symbols := strings.Join(m.poller.symbols, ",")
	charts := fmt.Sprint(m.poller.charts)
	m.poller.mu.Unlock()
	for _, ref := range []string{"binance:BTCUSDT", "binancef:XAUUSDT", "yahoo:EURUSD=X", "binance:ETHUSDT"} {
		if !strings.Contains(symbols, ref) {
			t.Errorf("%s yoklanmıyor: %s", ref, symbols)
		}
	}
	if !strings.Contains(charts, "binance:ETHUSDT") {
		t.Errorf("ETH grafiği yoklanmıyor: %s", charts)
	}
	if len(m.streamers()) != 0 {
		t.Fatalf("Binance toplayıcısı kaldı: %v", m.streamers())
	}
}
