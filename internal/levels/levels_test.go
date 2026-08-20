package levels

import (
	"testing"
	"time"

	"trader/internal/market"
)

// bars builds an hourly series starting at a given moment. price(i) decides the
// close; the high and low sit one unit either side unless the case overrides
// them afterwards.
func bars(start time.Time, n int, price func(i int) float64) []market.Candle {
	out := make([]market.Candle, n)
	for i := range out {
		p := price(i)
		out[i] = market.Candle{
			Time: start.Add(time.Duration(i) * time.Hour),
			Open: p, High: p + 1, Low: p - 1, Close: p,
		}
	}
	return out
}

func at(y int, m time.Month, d, h int) time.Time {
	return time.Date(y, m, d, h, 0, 0, 0, time.UTC)
}

func find(t *testing.T, cs []market.Candle, now time.Time) map[Kind]Level {
	t.Helper()
	ls, err := Find(cs, Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	out := map[Kind]Level{}
	for _, l := range ls {
		out[l.Kind] = l
	}
	return out
}

func TestPreviousDayExtremes(t *testing.T) {
	// Two days of hourly bars. Day one peaks at 110, bottoms at 90.
	cs := bars(at(2026, time.August, 18, 0), 48, func(i int) float64 {
		if i < 24 {
			switch i {
			case 5:
				return 110
			case 15:
				return 90
			}
			return 100
		}
		return 105
	})
	got := find(t, cs, at(2026, time.August, 19, 12))

	if l, ok := got[PrevDayHigh]; !ok || l.Price != 111 {
		t.Fatalf("PDH %v (fitil dahil 111 bekleniyordu)", l.Price)
	}
	if l, ok := got[PrevDayLow]; !ok || l.Price != 89 {
		t.Fatalf("PDL %v (fitil dahil 89 bekleniyordu)", l.Price)
	}
}

// TestPreviousDaySkipsDaysThatDidNotTrade is the trap a naive "now minus 24
// hours" falls into: on a Monday the previous day is Friday, and after a
// holiday it is the day before that. The store holds no bars for a closed
// market, so the days that exist are the ones to walk.
func TestPreviousDaySkipsDaysThatDidNotTrade(t *testing.T) {
	// Friday trades, the weekend does not, Monday opens.
	friday := bars(at(2026, time.August, 14, 0), 24, func(int) float64 { return 100 })
	monday := bars(at(2026, time.August, 17, 0), 12, func(int) float64 { return 200 })
	cs := append(friday, monday...)

	got := find(t, cs, at(2026, time.August, 17, 10))
	l, ok := got[PrevDayHigh]
	if !ok {
		t.Fatal("PDH bulunamadı")
	}
	if l.Price != 101 {
		t.Fatalf("PDH %v — cuma değil, boş bir hafta sonu okunmuş", l.Price)
	}
	if l.WindowStart.Weekday() != time.Friday {
		t.Fatalf("önceki gün %s çıktı, cuma olmalıydı", l.WindowStart.Weekday())
	}
}

// TestAsianRangeWaitsForTheSessionToClose keeps a moving number from being
// published as a level: while the session is open its extremes can still
// change, and a level that changes is not one.
func TestAsianRangeWaitsForTheSessionToClose(t *testing.T) {
	cs := bars(at(2026, time.August, 19, 0), 10, func(int) float64 { return 100 })

	mid := find(t, cs, at(2026, time.August, 19, 3)) // session still running
	if _, ok := mid[AsiaHigh]; ok {
		t.Fatal("Asya seansı kapanmadan seviye yayınlandı")
	}
	after := find(t, cs, at(2026, time.August, 19, 7))
	if _, ok := after[AsiaHigh]; !ok {
		t.Fatal("seans kapandıktan sonra Asya seviyesi gelmedi")
	}
}

func TestAsianRangeCoversOnlyItsOwnHours(t *testing.T) {
	// A spike at 09:00 is outside the 00:00–06:00 window and must not widen it.
	cs := bars(at(2026, time.August, 19, 0), 12, func(i int) float64 {
		if i == 9 {
			return 500
		}
		return 100
	})
	got := find(t, cs, at(2026, time.August, 19, 12))
	if l := got[AsiaHigh]; l.Price != 101 {
		t.Fatalf("Asya tepesi %v — seans dışı bar sızmış", l.Price)
	}
}

func TestPreviousWeekExtremes(t *testing.T) {
	// Monday 10 Aug 2026 through the following week.
	cs := bars(at(2026, time.August, 10, 0), 24*12, func(i int) float64 {
		if i == 50 { // inside the first week
			return 300
		}
		return 100
	})
	got := find(t, cs, at(2026, time.August, 19, 12))
	if l, ok := got[PrevWeekHigh]; !ok || l.Price != 301 {
		t.Fatalf("PWH %v (301 bekleniyordu)", l.Price)
	}
	if l := got[PrevWeekHigh]; l.WindowStart.Weekday() != time.Monday {
		t.Fatalf("hafta pazartesi başlamalı, %s bulundu", l.WindowStart.Weekday())
	}
}

/* ── sweeps ─────────────────────────────────────────────────────────────── */

// TestATouchIsNotASweep is the difference between an alert worth reading and
// one that is muted within two days.
func TestATouchIsNotASweep(t *testing.T) {
	day1 := bars(at(2026, time.August, 18, 0), 24, func(int) float64 { return 100 })
	// PDH is 101. The next day trades up to it and closes above — traded
	// through, but never rejected.
	day2 := bars(at(2026, time.August, 19, 0), 6, func(int) float64 { return 105 })
	got := find(t, append(day1, day2...), at(2026, time.August, 19, 6))

	if l := got[PrevDayHigh]; l.Swept != nil {
		t.Fatalf("seviyenin üstünde kapanan bar süpürme sayılmış: %v", l.Swept)
	}
}

func TestASweepIsRecordedAtTheBarThatClosedBackInside(t *testing.T) {
	day1 := bars(at(2026, time.August, 18, 0), 24, func(int) float64 { return 100 })
	day2 := bars(at(2026, time.August, 19, 0), 6, func(int) float64 { return 95 })
	// One bar pokes above the previous day's high (101) and closes back under.
	day2[3].High = 120
	cs := append(day1, day2...)

	got := find(t, cs, at(2026, time.August, 19, 6))
	l := got[PrevDayHigh]
	if l.Swept == nil {
		t.Fatal("süpürme yakalanmadı")
	}
	if !l.Swept.Equal(day2[3].Time) {
		t.Fatalf("süpürme %v barında bildirildi, %v olmalıydı", l.Swept, day2[3].Time)
	}
}

// TestASweepIsNotReadFromBeforeTheLevelExisted keeps the detector to the same
// rule the backtest and the replay hold: nothing may be judged by information
// that had not printed yet.
func TestASweepIsNotReadFromBeforeTheLevelExisted(t *testing.T) {
	// Day one itself trades far above where its own high ends up sitting for
	// day two's purposes; those bars must not count as sweeping it.
	day1 := bars(at(2026, time.August, 18, 0), 24, func(i int) float64 {
		if i == 2 {
			return 150
		}
		return 100
	})
	day1[3].High = 200
	day1[3].Close = 100
	day2 := bars(at(2026, time.August, 19, 0), 6, func(int) float64 { return 100 })
	got := find(t, append(day1, day2...), at(2026, time.August, 19, 6))

	l := got[PrevDayHigh]
	if l.Swept != nil {
		t.Fatalf("seviye var olmadan önceki bar süpürme sayılmış: %v", l.Swept)
	}
}

func TestOnlyLiquidityLevelsAreSweepable(t *testing.T) {
	for _, k := range []Kind{PrevDayHigh, PrevDayLow, AsiaHigh, AsiaLow, PrevWeekHigh, PrevWeekLow} {
		if !Sweepable(k) {
			t.Fatalf("%s süpürülebilir olmalı", k)
		}
	}
	// A reference to measure from is not a pool of resting orders.
	for _, k := range []Kind{PrevDayClose, CurrentDayOpn} {
		if Sweepable(k) {
			t.Fatalf("%s süpürülebilir sayılmamalı", k)
		}
	}
}

func TestDayBoundaryFollowsTheGivenLocation(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("saat dilimi veritabanı yok")
	}
	// A bar at 03:00 UTC on the 19th is still the evening of the 18th in New
	// York, so the two conventions disagree about which day it belongs to —
	// which is exactly why the boundary is a stated option rather than a
	// constant. Under UTC it lands in today and leaves the previous day
	// untouched; under New York it lands in the previous day and lifts it.
	cs := bars(at(2026, time.August, 18, 0), 60, func(i int) float64 {
		if i == 27 { // 03:00 UTC on the 19th
			return 400
		}
		return 100
	})

	utc, err := Find(cs, Options{Now: at(2026, time.August, 19, 12)})
	if err != nil {
		t.Fatal(err)
	}
	nyc, err := Find(cs, Options{Now: at(2026, time.August, 19, 12), Location: ny})
	if err != nil {
		t.Fatal(err)
	}
	pick := func(ls []Level) float64 {
		for _, l := range ls {
			if l.Kind == PrevDayHigh {
				return l.Price
			}
		}
		return 0
	}
	if pick(utc) == pick(nyc) {
		t.Fatal("gün sınırı değişmesine rağmen PDH aynı çıktı — konum yok sayılıyor")
	}
}

func TestFindRejectsAnEmptySeries(t *testing.T) {
	if _, err := Find(nil, Options{}); err == nil {
		t.Fatal("boş seri kabul edildi")
	}
	// A series that is entirely in the future is empty for this purpose, and
	// saying so beats returning levels measured over nothing.
	cs := bars(at(2026, time.August, 19, 0), 4, func(int) float64 { return 100 })
	if _, err := Find(cs, Options{Now: at(2026, time.August, 18, 0)}); err == nil {
		t.Fatal("tamamı gelecekte olan seri kabul edildi")
	}
}

// TestTheSameSeriesAnswersDifferentlyAsTheCursorMoves is what lets replay use
// this: the caller holds one downloaded series and moves a cursor through it,
// so the answer has to follow the cursor rather than the end of the array.
func TestTheSameSeriesAnswersDifferentlyAsTheCursorMoves(t *testing.T) {
	// A spike late on the 19th. Read at midday on the 19th it is still in the
	// future; read on the 20th it is the previous day's high.
	cs := bars(at(2026, time.August, 18, 0), 48, func(i int) float64 {
		if i == 40 { // 16:00 on the 19th
			return 900
		}
		return 100
	})

	if l := find(t, cs, at(2026, time.August, 19, 12))[PrevDayHigh]; l.Price != 101 {
		t.Fatalf("19'unda öğlen PDH %v, 101 olmalıydı", l.Price)
	}
	if l := find(t, cs, at(2026, time.August, 20, 0))[PrevDayHigh]; l.Price != 901 {
		t.Fatalf("20'sinde PDH %v, 901 olmalıydı", l.Price)
	}
}

// A sweep cannot be reported from a bar that has not printed either.
func TestSweepIsNotReadFromTheFuture(t *testing.T) {
	day1 := bars(at(2026, time.August, 18, 0), 24, func(int) float64 { return 100 })
	day2 := bars(at(2026, time.August, 19, 0), 12, func(int) float64 { return 95 })
	day2[9].High = 150 // sweeps the previous day's high at 09:00
	cs := append(day1, day2...)

	before := find(t, cs, at(2026, time.August, 19, 5))
	if l := before[PrevDayHigh]; l.Swept != nil {
		t.Fatalf("henüz oluşmamış bar süpürme olarak bildirildi: %v", l.Swept)
	}
	after := find(t, cs, at(2026, time.August, 19, 11))
	if l := after[PrevDayHigh]; l.Swept == nil {
		t.Fatal("bar oluştuktan sonra süpürme görülmedi")
	}
}
