package live

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestFuturesStreamsUseTheMarketRoute: Binance serves futures tickers and
// candles only on the /market route; on the unrouted address the socket opens
// and stays silent, and gold, silver and oil never moved.
func TestFuturesStreamsUseTheMarketRoute(t *testing.T) {
	b := NewBinanceFutures(NewHub())
	if !strings.HasPrefix(b.ws, "wss://fstream.binance.com/market/stream?streams=") {
		t.Fatalf("vadeli akış /market yolunda değil: %s", b.ws)
	}
}

// TestFuturesChartsStreamFromTheFuturesMarket: a chart on binancef:XAUUSDT
// opens its ticker and candles on the futures stream — none on spot's — and
// is not polled; Binance's own daily candle is not opened for it (gold's day
// is the broker's, brought by brokerDays). Its daily chart, built on the
// broker's day, is polled rather than streamed.
func TestFuturesChartsStreamFromTheFuturesMarket(t *testing.T) {
	m := NewManager(NewHub(), &fakeSource{})
	m.SetChart("ali", "binancef:XAUUSDT", "15m")
	m.SetChart("veli", "binance:BTCUSDT", "1h")
	fut, spot := m.futures.current(), m.binance.current()
	for _, s := range []string{"xauusdt@ticker", "xauusdt@kline_15m"} {
		if !slices.Contains(fut, s) {
			t.Fatalf("vadelide %s yok: %v", s, fut)
		}
	}
	if slices.Contains(fut, "xauusdt@kline_1d") {
		t.Fatalf("altına UTC günü açıldı: %v", fut)
	}
	for _, s := range spot {
		if strings.HasPrefix(s, "xauusdt") {
			t.Fatalf("spota vadeli akış sızdı: %v", spot)
		}
	}
	if !slices.Contains(spot, "btcusdt@kline_1h") || !slices.Contains(spot, "btcusdt@kline_1d") {
		t.Fatalf("spot grafik ya da kriptonun gün mumu yok: %v", spot)
	}
	for _, c := range m.poller.currentCharts() {
		if c.symbol == "binancef:XAUUSDT" {
			t.Fatal("15 dakikalık vadeli grafik yoklanıyor")
		}
	}

	m.SetChart("ali", "binancef:XAUUSDT", "1d")
	if slices.Contains(m.futures.current(), "xauusdt@kline_1d") {
		t.Fatalf("altının günlük grafiği Binance'in UTC mumuyla akıyor: %v", m.futures.current())
	}
	for _, c := range m.poller.currentCharts() {
		if c.symbol == "binancef:XAUUSDT" {
			t.Fatal("altının günlük grafiği yoklanıyor; ticker taşımalı")
		}
	}
	m.futures.mu.Lock()
	_, formed := m.futures.formed["XAUUSDT|1d"]
	m.futures.mu.Unlock()
	if !formed {
		t.Fatal("altının günlük grafiği broker günü barı olarak açılmadı")
	}
}

// TestGoldDailyBarRidesTheTicker: the bar a gold daily chart is forming is
// seeded from the feed and carried on the ticker — its close the price, its
// extremes widened; the broker's day ending opens the next bar at the price;
// the weekend moves nothing; a reseed keeps the live close and extremes.
func TestGoldDailyBarRidesTheTicker(t *testing.T) {
	h := NewHub()
	b := NewBinanceFutures(h)
	events, cancel := h.Subscribe()
	defer cancel()
	open := time.Date(2026, 12, 9, 22, 0, 0, 0, time.UTC) // Wednesday 17:00 NY
	tick := func(at time.Time, px string) {
		b.handleTicker([]byte(fmt.Sprintf(`{"e":"24hrTicker","E":%d,"s":"XAUUSDT","c":"%s","o":"1","h":"1","l":"1","v":"1"}`, at.UnixMilli(), px)))
	}
	last := func() Bar {
		var got Bar
		for {
			select {
			case ev := <-events:
				if bar, ok := ev.Data.(Bar); ok && ev.Type == "bar" {
					got = bar
				}
			default:
				return got
			}
		}
	}

	b.SetFormedCharts([]string{"XAUUSDT|1d"})
	tick(open.Add(time.Hour), "3710") // not seeded yet: nothing to carry
	if got := last(); !got.Time.IsZero() {
		t.Fatalf("tohumsuz bar yayınlandı: %+v", got)
	}
	b.SetFormed("XAUUSDT", Bar{Symbol: "binancef:XAUUSDT", Interval: "1d", Time: open, Open: 3700, High: 3712, Low: 3695, Close: 3709, Volume: 40})
	tick(open.Add(2*time.Hour), "3720")
	if got := last(); !got.Time.Equal(open) || got.Open != 3700 || got.High != 3720 || got.Low != 3695 || got.Close != 3720 {
		t.Fatalf("ticker barı taşımadı: %+v", got)
	}
	// The feed's hourly bars lag: a reseed keeps the live close and high.
	b.SetFormed("XAUUSDT", Bar{Symbol: "binancef:XAUUSDT", Interval: "1d", Time: open, Open: 3700, High: 3715, Low: 3690, Close: 3714, Volume: 60})
	tick(open.Add(3*time.Hour), "3718")
	if got := last(); got.High != 3720 || got.Low != 3690 || got.Close != 3718 || got.Volume != 60 {
		t.Fatalf("yeniden tohumlama canlıyı ezdi: %+v", got)
	}
	// Thursday 17:00 NY: Friday's bar opens at the price.
	tick(open.Add(24*time.Hour+time.Second), "3730")
	if got := last(); !got.Time.Equal(open.Add(24*time.Hour)) || got.Open != 3730 || got.High != 3730 {
		t.Fatalf("yeni gün açılmadı: %+v", got)
	}
	// Saturday: the perpetual trades, the broker's chart does not move.
	tick(time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC), "3600")
	if got := last(); !got.Time.IsZero() {
		t.Fatalf("hafta sonu bar yayınlandı: %+v", got)
	}
	// Christmas Day, a Friday: nor then.
	tick(time.Date(2026, 12, 25, 15, 0, 0, 0, time.UTC), "3600")
	if got := last(); !got.Time.IsZero() {
		t.Fatalf("tatilde bar yayınlandı: %+v", got)
	}
}

// TestGoldChangeFromTheBrokersDay: gold's change is measured from the open
// of the broker's day (17:00 New York, 22:00 UTC in winter), as its daily
// candle is drawn; a day that is not today's broker day is not used.
func TestGoldChangeFromTheBrokersDay(t *testing.T) {
	h := NewHub()
	b := NewBinanceFutures(h)
	open := time.Date(2026, 12, 9, 22, 0, 0, 0, time.UTC) // Wednesday 17:00 NY → Thursday
	now := open.Add(12 * time.Hour)
	b.SetDay("XAUUSDT", dayBar{start: open.UnixMilli(), open: 3700, high: 3741, low: 3690, volume: 5000})
	b.handleTicker([]byte(fmt.Sprintf(`{"e":"24hrTicker","E":%d,"s":"XAUUSDT","p":"9","P":"0.24","c":"3737","o":"3728","h":"3745","l":"3680","v":"9000"}`, now.UnixMilli())))
	q := h.Quotes()["binancef:XAUUSDT"]
	if q.Open != 3700 || abs(q.ChangePct-1.0) > 1e-9 || q.High != 3741 || q.Low != 3690 {
		t.Fatalf("broker gününe göre değil: %+v", q)
	}
	// The next broker day has begun: yesterday's open no longer counts.
	b.handleTicker([]byte(fmt.Sprintf(`{"e":"24hrTicker","E":%d,"s":"XAUUSDT","p":"9","P":"0.24","c":"3737","o":"3728","h":"3745","l":"3680","v":"9000"}`, open.Add(24*time.Hour+time.Minute).UnixMilli())))
	if q := h.Quotes()["binancef:XAUUSDT"]; q.ChangePct != 0.24 {
		t.Fatalf("eski broker günü kullanıldı: %+v", q)
	}
	// Saturday: the broker's day is still Friday's (from Thursday's 17:00).
	b.SetDay("XAUUSDT", dayBar{start: open.Add(24 * time.Hour).UnixMilli(), open: 3800, high: 3810, low: 3790, volume: 1})
	b.handleTicker([]byte(fmt.Sprintf(`{"e":"24hrTicker","E":%d,"s":"XAUUSDT","p":"9","P":"0.24","c":"3838","o":"3728","h":"3745","l":"3680","v":"9000"}`, time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC).UnixMilli())))
	if q := h.Quotes()["binancef:XAUUSDT"]; q.Open != 3800 || abs(q.ChangePct-1.0) > 1e-9 {
		t.Fatalf("hafta sonu Cuma'nın açılışına göre değil: %+v", q)
	}
	// Christmas is a Friday in 2026: up to Sunday's opening, three days on, the
	// day is still Thursday's.
	b.SetDay("XAUUSDT", dayBar{start: time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC).UnixMilli(), open: 4000, high: 4010, low: 3990, volume: 1})
	for _, at := range []time.Time{time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC), time.Date(2026, 12, 27, 21, 59, 0, 0, time.UTC)} {
		b.handleTicker([]byte(fmt.Sprintf(`{"e":"24hrTicker","E":%d,"s":"XAUUSDT","p":"9","P":"0.24","c":"4040","o":"3728","h":"3745","l":"3680","v":"9000"}`, at.UnixMilli())))
		if q := h.Quotes()["binancef:XAUUSDT"]; q.Open != 4000 || abs(q.ChangePct-1.0) > 1e-9 {
			t.Fatalf("%s: tatilde perşembenin açılışına göre değil: %+v", at, q)
		}
	}
}
