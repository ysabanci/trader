package live

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func klines(m *Manager) []string {
	var out []string
	for _, s := range m.binance.current() {
		if strings.Contains(s, "@kline_") {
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
