package keylevels

import (
	"testing"
	"time"

	"trader/internal/market"
)

// hours is one bar an hour from start for n hours, each bar's open, high,
// low and close the hour's index, so a built bar shows which hours it holds.
func hours(start time.Time, n int) []market.Candle {
	out := make([]market.Candle, n)
	for i := range out {
		v := float64(i)
		out[i] = market.Candle{Time: start.Add(time.Duration(i) * time.Hour), Open: v, High: v + 0.5, Low: v - 0.5, Close: v, Volume: 1}
	}
	return out
}

// TestBrokerBarsOnTheNY17Day: a week of gold hours, weekend included as
// Binance trades it. December: New York is UTC−5, 17:00 there is 22:00 UTC.
func TestBrokerBarsOnTheNY17Day(t *testing.T) {
	thu := time.Date(2026, 12, 3, 22, 0, 0, 0, time.UTC) // Thursday 17:00 NY
	hs := hours(thu, 24*6)                               // to Wednesday 22:00 UTC
	at := func(s string) time.Time { v, _ := time.Parse("2006-01-02 15:04", s); return v }

	days := BrokerBars(hs, market.Day1)
	want := []string{"2026-12-03 22:00", "2026-12-06 22:00", "2026-12-07 22:00", "2026-12-08 22:00"} // Fri, Mon, Tue, Wed
	if len(days) != len(want) {
		t.Fatalf("%d gün: %v", len(days), stamps(days))
	}
	for i, w := range want {
		if !days[i].Time.Equal(at(w)) {
			t.Fatalf("gün %d %s, %s bekleniyordu", i, days[i].Time.Format("Mon 2006-01-02 15:04"), w)
		}
	}
	// Friday: Thursday 22:00 to Friday 21:00 UTC — hours 0…23; the weekend
	// (hours 24…71) is in no day; Monday opens Sunday 22:00 UTC (hour 72).
	if fri := days[0]; fri.Open != 0 || fri.Close != 23 || fri.High != 23.5 || fri.Volume != 24 {
		t.Fatalf("Cuma: %+v", fri)
	}
	if mon := days[1]; mon.Open != 72 || mon.Close != 95 || mon.Volume != 24 {
		t.Fatalf("Pazartesi: %+v", mon)
	}

	// 4 hours on the broker's grid: 22, 02, 06, 10, 14, 18 UTC in December.
	h4 := BrokerBars(hs, market.Hour4)
	for _, b := range h4 {
		if h := b.Time.Hour(); h != 22 && h != 2 && h != 6 && h != 10 && h != 14 && h != 18 {
			t.Fatalf("4 saatlik bar %s ızgara dışında", b.Time)
		}
		if NY17.Closed(b.Time) {
			t.Fatalf("hafta sonu 4 saatlik bar: %s", b.Time)
		}
	}
	if h4[0].Volume != 4 || len(h4) != 6+18 {
		t.Fatalf("4 saatlik: %d bar, ilk %+v", len(h4), h4[0])
	}

	// The week: Friday's days belong to last week; this week opens Sunday.
	wk := BrokerBars(hs, market.Week1)
	if len(wk) != 2 || !wk[1].Time.Equal(at("2026-12-06 22:00")) || wk[1].Open != 72 {
		t.Fatalf("hafta: %v", stamps(wk))
	}

	// In summer New York is UTC−4: the day turns at 21:00 UTC.
	jul := BrokerBars(hours(time.Date(2026, 7, 8, 12, 0, 0, 0, time.UTC), 24), market.Day1)
	if len(jul) != 2 || !jul[1].Time.Equal(at("2026-07-08 21:00")) {
		t.Fatalf("yaz saati: %v", stamps(jul))
	}
	if s := BrokerStart(at("2026-12-07 03:30"), market.Day1); !s.Equal(at("2026-12-06 22:00")) {
		t.Fatalf("BrokerStart Pazartesi: %s", s)
	}
}

// TestBrokerDayInstruments: forex, metals and energy, and Hyperliquid's
// round-the-clock index perpetuals are read on the broker's day; Yahoo's
// cash indices keep the exchange's own; crypto has no broker day.
func TestBrokerDayInstruments(t *testing.T) {
	for ref, want := range map[string]bool{
		"yahoo:EURUSD=X": true, "binancef:XAUUSDT": true, "binancef:CLUSDT": true,
		"hl:SP500": true, "hl:XYZ100": true,
		"yahoo:^GSPC": false, "yahoo:^NDX": false, "binance:BTCUSDT": false,
	} {
		if got := BrokerDay(ref); got != want {
			t.Errorf("BrokerDay(%s) = %v, beklenen %v", ref, got, want)
		}
	}
}

func stamps(cs []market.Candle) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Time.Format("Mon 01-02 15:04")
	}
	return out
}
