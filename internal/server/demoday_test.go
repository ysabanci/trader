package server

import (
	"testing"
	"time"

	"trader/internal/market"
	"trader/internal/store"
)

// A day of an account: it comes in with what it had, a trade held overnight counts from
// midnight at the price of the time, one opened and closed inside it moves it while it
// is open and stays with what it made, and the day ends on what it is worth now.
func TestTheDayIsWeighedByItsCandles(t *testing.T) {
	from := time.Date(2026, 12, 27, 21, 0, 0, 0, time.UTC) // midnight in Istanbul
	at := func(min int) time.Time { return from.Add(time.Duration(min) * time.Minute) }
	var up, flat []market.Candle
	for i := -12; i < 24; i++ { // one dollar a bar, 100 at midnight
		up = append(up, market.Candle{Time: at(i * 5), Close: 101 + float64(i)})
		flat = append(flat, market.Candle{Time: at(i * 5), Close: 50})
	}
	shut := at(32)
	trades := []store.DemoPosition{
		// Held since yesterday from 90: 10 $ ahead at midnight.
		{Symbol: "up", Side: "long", Lots: 1, Contract: 1, Rate: 1, Entry: 90, EntryTime: at(-600)},
		// Short from 50 at 00:12, closed at 00:32 for 7 $, commission and all.
		{Symbol: "flat", Side: "short", Lots: 2, Contract: 1, Rate: 1, Entry: 50, Fee: 0.5, EntryTime: at(12), ExitTime: &shut, PnL: 7},
	}
	bars := map[string][]market.Candle{"up": up, "flat": flat}
	got := dayWorth(1007, trades, nil, bars, from, at(41))
	want := []float64{
		1010, 1011, 1012, // 00:00, 00:05, 00:10: the balance without the short's 7, and the long
		1012, 1013, 1014, 1015, // the short is open: its commission counts at once
		1024, 1025, // 00:35: closed with 7
	}
	if len(got) != len(want) {
		t.Fatalf("%d nokta, %d bekleniyordu: %v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i][1] != w || got[i][0] != float64(at(i*5).UnixMilli()) {
			t.Errorf("%d. dakika: %v, %v bekleniyordu", i*5, got[i], w)
		}
	}
	if got := dayWorth(500, nil, nil, nil, from, at(7)); len(got) != 2 || got[1][1] != 500 {
		t.Errorf("işlemsiz gün: %v", got)
	}
	// 400 $ paid out at 00:37: it was there until then, and the balance now is without it.
	got = dayWorth(607, trades, []store.DemoPayout{{At: at(37), Amount: 400}}, bars, from, at(41))
	if got[0][1] != 1010 || got[7][1] != 1024 || got[8][1] != 625 {
		t.Errorf("ödeme alınan gün: %v", got)
	}
}
