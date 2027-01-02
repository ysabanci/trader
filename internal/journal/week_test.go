package journal

import (
	"math"
	"testing"
	"time"
)

func ptr(v float64) *float64 { return &v }

// The week is Türkiye's, Monday to Monday, whatever the clock of the time asked.
func TestWeekStartIsMondayInIstanbul(t *testing.T) {
	for at, want := range map[string]string{
		"2026-12-27T17:00:00Z": "2026-12-20T21:00:00Z", // Sunday evening
		"2026-12-20T20:59:59Z": "2026-12-13T21:00:00Z", // a second before Monday there
		"2026-12-20T21:00:00Z": "2026-12-20T21:00:00Z",
		"2027-01-01T09:00:00Z": "2026-12-27T21:00:00Z", // over the year
	} {
		in, _ := time.Parse(time.RFC3339, at)
		if got := WeekStart(in).UTC().Format(time.RFC3339); got != want {
			t.Errorf("%s: %s, beklenen %s", at, got, want)
		}
	}
}

func TestWeekIsScoredAsTheJournalPageScoresIt(t *testing.T) {
	monday := time.Date(2026, 12, 21, 0, 0, 0, 0, istanbul)
	at := func(day, hour int) time.Time { return monday.AddDate(0, 0, day).Add(time.Duration(hour) * time.Hour) }
	trades := []Trade{
		// the broker's figures: +2R
		{Symbol: "binancef:XAUUSDT", Outcome: "target", EntryTime: at(0, 10), PnL: ptr(200), RiskUSD: ptr(100)},
		// no risk given: R from the prices, −1R
		{Symbol: "binance:BTCUSDT", Side: "long", Outcome: "stop", EntryTime: at(1, 16), EntryPrice: 100, StopPrice: 90, ExitPrice: 90, PnL: ptr(-120)},
		{Symbol: "binance:BTCUSDT", Side: "short", Outcome: "stop", EntryTime: at(2, 16), EntryPrice: 100, StopPrice: 110, ExitPrice: 110, PnL: ptr(-30)},
		// within the breakeven: neither won nor lost
		{Symbol: "binancef:XAUUSDT", Outcome: "manual", EntryTime: at(3, 9), PnL: ptr(5), RiskUSD: ptr(100)},
		// a P&L and no R: counted, and not in the rate
		{Symbol: "yahoo:EURUSD=X", Outcome: "manual", EntryTime: at(6, 23), PnL: ptr(40)},
		// not this week's: open, a backtest, the Sunday before, the Monday after
		{Symbol: "x", Outcome: OutcomeOpen, EntryTime: at(1, 1), PnL: ptr(999)},
		{Symbol: "x", Outcome: "target", Book: "backtest", EntryTime: at(1, 1), PnL: ptr(999)},
		{Symbol: "x", Outcome: "target", EntryTime: at(-1, 23), PnL: ptr(999)},
		{Symbol: "x", Outcome: "target", EntryTime: at(7, 0), PnL: ptr(999)},
		// a trade is of the week it ended in: held over the Sunday into this one, and out of it
		{Symbol: "yahoo:EURUSD=X", Outcome: "stop", EntryTime: at(-1, 23), ExitTime: at(0, 2), PnL: ptr(-10)},
		{Symbol: "x", Outcome: "target", EntryTime: at(6, 22), ExitTime: at(7, 1), PnL: ptr(999)},
		// a demo's trade deleted from the Journal: its money, and nothing else of it
		{Symbol: "x", Gone: GoneDeleted, Outcome: "stop", EntryTime: at(2, 3), ExitTime: at(2, 4), PnL: ptr(-5)},
		{Gone: GonePayout, Outcome: "manual", EntryTime: at(2, 5), ExitTime: at(2, 5), Taken: 400},
	}
	w := WeekFrom(trades, monday, 0.1)
	if w.Trades != 6 || w.Wins != 1 || w.Losses != 2 || w.Priced != 6 || w.Scored != 4 || math.Abs(w.PnL-80) > 1e-9 || math.Abs(w.R-0.05) > 1e-9 {
		t.Fatalf("%+v", w)
	}
	if rate, ok := w.Rate(); !ok || math.Abs(rate-1.0/3) > 1e-9 {
		t.Errorf("oran %v", rate)
	}
	if n := len(w.Symbols); n != 3 || w.Symbols[0] != (Slice{"binancef:XAUUSDT", 205}) || w.Symbols[2] != (Slice{"binance:BTCUSDT", -150}) {
		t.Errorf("semboller %+v", w.Symbols)
	}
	if last := w.Hours[len(w.Hours)-1]; last != (Slice{"16", -150}) {
		t.Errorf("saatler %+v", w.Hours)
	}
	if _, ok := (Week{}).Rate(); ok {
		t.Error("boş haftanın oranı var")
	}
}
