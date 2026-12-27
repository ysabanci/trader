package live

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Over the broker's weekend gold's chart stands still while its perpetual
// trades on: the quote has to say so. Crypto has no weekend.
func TestQuoteSaysTheMarketIsShut(t *testing.T) {
	saturday := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	sundayNight := time.Date(2026, 12, 20, 22, 30, 0, 0, time.UTC) // 17:30 New York
	christmas := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)    // a Friday
	for _, c := range []struct {
		symbol string
		at     time.Time
		want   bool
	}{
		{"binancef:XAUUSDT", saturday, true},
		{"yahoo:EURUSD=X", saturday, true},
		{"hl:SP500", saturday, true},
		{"binance:BTCUSDT", saturday, false},
		{"binancef:XAUUSDT", sundayNight, false},
		{"binancef:XAUUSDT", saturday.AddDate(0, 0, -2), false},
		{"binancef:XAUUSDT", christmas, true},
		{"yahoo:EURUSD=X", christmas, true},
		{"hl:SP500", christmas, true},
		{"binance:BTCUSDT", christmas, false},
		{"yahoo:^N225", christmas, false},                      // Tokyo trades on it
		{"binancef:XAUUSDT", christmas.AddDate(0, 0, 7), true}, // 1 January
	} {
		if got := shut(c.symbol, c.at); got != c.want {
			t.Errorf("%s %s: %v", c.symbol, c.at, got)
		}
	}
}

// Through the weekend a quote carries what its market closed at, whatever the
// perpetual does meanwhile; Monday's first is a price like any other.
func TestQuoteKeepsWhatTheMarketClosedAt(t *testing.T) {
	saturday := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	gold := func(price float64, closed bool) Quote {
		return Quote{Symbol: "binancef:XAUUSDT", Price: price, Closed: closed, Received: saturday}
	}
	friday := gold(3640, false)
	q := gold(3652, true)
	q.Market = closedAt(q, friday)
	if q.Market != 3640 {
		t.Fatalf("cumartesi: %v", q.Market)
	}
	next := gold(3661, true)
	if next.Market = closedAt(next, q); next.Market != 3640 {
		t.Fatalf("pazar: %v", next.Market)
	}
	if got := closedAt(gold(3648, false), next); got != 0 {
		t.Errorf("pazartesi: %v", got)
	}
	// Started over the weekend, nobody saw the close: not known until the
	// week's last candle says it. A market that stands still says it itself.
	if got := closedAt(gold(3652, true), Quote{}); got != 0 {
		t.Errorf("görülmemiş kapanış: %v", got)
	}
	// Last seen on Tuesday, or on the Saturday before: neither is this close.
	old, now := gold(3500, false), gold(3652, true)
	old.Received = saturday.AddDate(0, 0, -4)
	if got := closedAt(now, old); got != 0 {
		t.Errorf("salı günkü fiyat kapanış sayıldı: %v", got)
	}
	old = gold(3500, true)
	old.Market, old.Received = 3490, saturday.AddDate(0, 0, -7)
	if got := closedAt(now, old); got != 0 {
		t.Errorf("geçen haftanın kapanışı: %v", got)
	}
	// A closure is one for as long as the market does not open: Christmas on a
	// Friday runs into the weekend, one on a Wednesday is over before the next.
	for _, c := range []struct {
		then, now time.Time
		want      float64
	}{
		{time.Date(2026, 12, 24, 22, 30, 0, 0, time.UTC), time.Date(2026, 12, 27, 21, 30, 0, 0, time.UTC), 3490},
		{time.Date(2024, 12, 25, 21, 59, 0, 0, time.UTC), time.Date(2024, 12, 27, 22, 1, 0, 0, time.UTC), 0},
	} {
		old.Received, now.Received = c.then, c.now
		if got := closedAt(now, old); got != c.want {
			t.Errorf("%s'den %s'ye: %v, %v bekleniyordu", c.then, c.now, got, c.want)
		}
	}
	euro := Quote{Symbol: "yahoo:EURUSD=X", Price: 1.0704, Closed: true}
	if got := closedAt(euro, Quote{}); got != 1.0704 {
		t.Errorf("duran piyasa: %v", got)
	}
}

func TestCloseIsTakenFromTheLastCandle(t *testing.T) {
	h := NewHub()
	defer h.Close()
	h.quotes["hl:SP500"] = Quote{Symbol: "hl:SP500", Price: 7020, Closed: true}
	h.quotes["binance:BTCUSDT"] = Quote{Symbol: "binance:BTCUSDT", Price: 50000}
	if !h.unclosed("hl:SP500") || h.unclosed("binance:BTCUSDT") || h.unclosed("yok") {
		t.Fatal("kapanışı bilinmeyen yanlış seçildi")
	}
	sub := h.SubscribeFor("")
	defer sub.Close()
	if !h.SetClose("hl:SP500", 6990) || h.SetClose("hl:SP500", 6000) || h.SetClose("binance:BTCUSDT", 1) {
		t.Fatal("kapanış bir kez ve yalnız kapalı piyasaya yazılır")
	}
	if q := (<-sub.C).Data.(Quote); q.Market != 6990 || q.Price != 7020 {
		t.Errorf("sayfalara giden: %+v", q)
	}
}

// Only a holiday's end is said: a weekend's is the same every week.
func TestQuoteSaysWhenAHolidayEnds(t *testing.T) {
	at := func(day int, closed bool) Quote {
		return Quote{Symbol: "binancef:XAUUSDT", Price: 3652, Closed: closed, Received: time.Date(2026, 12, day, 12, 0, 0, 0, time.UTC)}
	}
	sunday := time.Date(2026, 12, 27, 22, 0, 0, 0, time.UTC)
	for _, day := range []int{25, 26, 27} {
		if got := opensAt(at(day, true)); !got.Equal(sunday) {
			t.Errorf("%d December: opens %s", day, got)
		}
	}
	for _, q := range []Quote{at(19, true), at(28, false), at(25, false)} { // a weekend, a Monday, a coin's
		if got := opensAt(q); !got.IsZero() {
			t.Errorf("%s: opens %s", q.Received, got)
		}
	}
	q := at(25, true)
	q.Opens = opensAt(q)
	if b, err := json.Marshal(q); err != nil || !strings.Contains(string(b), `"opens":"2026-12-27T17:00:00-05:00"`) {
		t.Errorf("to the page: %s %v", b, err)
	}
	if b, _ := json.Marshal(at(28, false)); strings.Contains(string(b), "opens") {
		t.Errorf("an open market: %s", b)
	}
}
