package levels

import (
	"testing"
	"time"

	"trader/internal/journal"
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

var nyc = mustZone("America/New_York")

func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// at is a moment on the New York clock, which is where the day starts. These
// tests used to be written in UTC, when the day did too.
func at(y int, m time.Month, d, h int) time.Time {
	return time.Date(y, m, d, h, 0, 0, 0, nyc)
}

func utcAt(y int, m time.Month, d, h, min int) time.Time {
	return time.Date(y, m, d, h, min, 0, 0, time.UTC)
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
	if d := l.WindowStart.In(nyc).Weekday(); d != time.Friday {
		t.Fatalf("önceki gün %s çıktı, cuma olmalıydı", d)
	}
}

// TestAsianRangeWaitsForTheSessionToClose keeps a moving number from being
// published as a level: while the session is open its extremes can still
// change, and a level that changes is not one.
func TestAsianRangeWaitsForTheSessionToClose(t *testing.T) {
	cs := bars(at(2026, time.August, 18, 19), 10, func(int) float64 { return 100 })

	mid := find(t, cs, at(2026, time.August, 18, 23)) // session still running
	if _, ok := mid[AsiaHigh]; ok {
		t.Fatal("Asya seansı kapanmadan seviye yayınlandı")
	}
	after := find(t, cs, at(2026, time.August, 19, 1))
	if _, ok := after[AsiaHigh]; !ok {
		t.Fatal("seans kapandıktan sonra Asya seviyesi gelmedi")
	}
}

func TestAsianRangeCoversOnlyItsOwnHours(t *testing.T) {
	// Spikes at 19:00 and at midnight New York sit just outside the 20:00–00:00
	// window and must not widen it.
	cs := bars(at(2026, time.August, 18, 19), 12, func(i int) float64 {
		if i == 0 || i == 5 {
			return 500
		}
		return 100
	})
	got := find(t, cs, at(2026, time.August, 19, 5))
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
	// A bar at 03:00 UTC on the 19th is still the evening of the 18th in New
	// York, so the two conventions disagree about which day it belongs to —
	// which is exactly why the boundary is a stated option rather than a
	// constant. Under UTC it lands in today and leaves the previous day
	// untouched; under New York it lands in the previous day and lifts it.
	cs := bars(utcAt(2026, time.August, 18, 0, 0), 60, func(i int) float64 {
		if i == 27 { // 03:00 UTC on the 19th
			return 400
		}
		return 100
	})
	now := utcAt(2026, time.August, 19, 12, 0)

	pdh := func(opts Options) float64 {
		t.Helper()
		opts.Now = now
		ls, err := Find(cs, opts)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range ls {
			if l.Kind == PrevDayHigh {
				return l.Price
			}
		}
		return 0
	}
	utc, ny, def := pdh(Options{Location: time.UTC}), pdh(Options{Location: nyc}), pdh(Options{})
	if utc == ny {
		t.Fatal("gün sınırı değişmesine rağmen PDH aynı çıktı — konum yok sayılıyor")
	}
	if utc != 101 || ny != 401 {
		t.Fatalf("PDH UTC'de %v (101), New York'ta %v (401) olmalıydı", utc, ny)
	}
	// With no location the day is New York's, like the session bands.
	if def != ny {
		t.Fatalf("varsayılan konum New York değil: PDH %v, New York'ta %v", def, ny)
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

/* ── the New York day ───────────────────────────────────────────────────── */

// bars15 builds a 15 minute series; the chart's reading runs on 15m bars.
func bars15(start time.Time, n int, price func(t time.Time) float64) []market.Candle {
	out := make([]market.Candle, n)
	for i := range out {
		tm := start.Add(time.Duration(i) * 15 * time.Minute)
		p := price(tm)
		out[i] = market.Candle{Time: tm, Open: p, High: p + 1, Low: p - 1, Close: p}
	}
	return out
}

// spikes returns a price function that is 100 everywhere except at the given
// moments.
func spikes(at map[time.Time]float64) func(time.Time) float64 {
	return func(t time.Time) float64 {
		if p, ok := at[t]; ok {
			return p
		}
		return 100
	}
}

// TestAsianRangeFollowsNewYorkInSummer: under EDT the 20:00–00:00 New York
// window is 00:00–04:00 UTC. A fixed UTC window is right in one season only.
func TestAsianRangeFollowsNewYorkInSummer(t *testing.T) {
	cs := bars15(utcAt(2026, time.August, 18, 20, 0), 48, spikes(map[time.Time]float64{
		utcAt(2026, time.August, 18, 23, 45): 800, // outside: 19:45 New York
		utcAt(2026, time.August, 19, 0, 30):  300, // inside: 20:30 New York
		utcAt(2026, time.August, 19, 3, 45):  50,  // inside, the low
		utcAt(2026, time.August, 19, 4, 0):   900, // outside: midnight New York
	}))
	got := find(t, cs, utcAt(2026, time.August, 19, 7, 0))

	hi, lo := got[AsiaHigh], got[AsiaLow]
	if hi.Price != 301 {
		t.Errorf("Asya tepesi %v, 301 olmalıydı (00:30 UTC dahil, 23:45 ve 04:00 UTC hariç)", hi.Price)
	}
	if lo.Price != 49 {
		t.Errorf("Asya dibi %v, 49 olmalıydı", lo.Price)
	}
	if want := utcAt(2026, time.August, 19, 4, 0); !hi.From.Equal(want) {
		t.Errorf("Asya seviyesi %v'de bilinir oldu, %v olmalıydı", hi.From, want)
	}
	if want := utcAt(2026, time.August, 19, 0, 0); !hi.WindowStart.Equal(want) {
		t.Errorf("pencere %v'de başladı, %v olmalıydı", hi.WindowStart, want)
	}
	// Not before the session closes at midnight New York.
	if _, ok := find(t, cs, utcAt(2026, time.August, 19, 3, 59))[AsiaHigh]; ok {
		t.Error("Asya seviyesi seans kapanmadan yayınlandı")
	}
}

// TestAsianRangeFollowsNewYorkInWinter: under EST the same window is 01:00–
// 05:00 UTC.
func TestAsianRangeFollowsNewYorkInWinter(t *testing.T) {
	cs := bars15(utcAt(2026, time.January, 13, 20, 0), 48, spikes(map[time.Time]float64{
		utcAt(2026, time.January, 14, 0, 45): 900, // outside: 19:45 New York
		utcAt(2026, time.January, 14, 1, 15): 300, // inside
		utcAt(2026, time.January, 14, 4, 45): 250, // inside: 23:45 New York
		utcAt(2026, time.January, 14, 5, 0):  800, // outside: midnight New York
	}))
	got := find(t, cs, utcAt(2026, time.January, 14, 8, 0))
	hi := got[AsiaHigh]
	if hi.Price != 301 {
		t.Errorf("kış Asya tepesi %v, 301 olmalıydı", hi.Price)
	}
	if want := utcAt(2026, time.January, 14, 5, 0); !hi.From.Equal(want) {
		t.Errorf("kış Asya seviyesi %v'de bilinir oldu, %v olmalıydı", hi.From, want)
	}
	if want := utcAt(2026, time.January, 14, 1, 0); !hi.WindowStart.Equal(want) {
		t.Errorf("kış penceresi %v'de başladı, %v olmalıydı", hi.WindowStart, want)
	}
}

// TestMondayReadsFridayNotTheSundayOpen is EURUSD's real week: the last Friday
// bar at 17:00 New York, the next one Sunday 19:00. Counted as a day, that
// Sunday stub was Monday's previous day.
func TestMondayReadsFridayNotTheSundayOpen(t *testing.T) {
	friday := bars15(at(2026, time.August, 14, 0), 17*4, spikes(map[time.Time]float64{
		at(2026, time.August, 14, 10): 150,
	}))
	friday[len(friday)-1].Close = 120 // the week's last close
	sunday := bars15(at(2026, time.August, 16, 19), 5*4, spikes(map[time.Time]float64{
		at(2026, time.August, 16, 20): 400, // the Sunday evening high
	}))
	monday := bars15(at(2026, time.August, 17, 0), 9*4, spikes(map[time.Time]float64{
		at(2026, time.August, 17, 0).Add(15 * time.Minute): 130,
	}))
	var cs []market.Candle
	cs = append(append(append(cs, friday...), sunday...), monday...)

	got := find(t, cs, at(2026, time.August, 17, 8))
	if l := got[PrevDayHigh]; l.Price != 151 || l.WindowStart.In(nyc).Weekday() != time.Friday {
		t.Errorf("PDH %v (%s), cumanın 151'i olmalıydı", l.Price, l.WindowStart.In(nyc).Weekday())
	}
	if l := got[PrevDayLow]; l.Price != 99 {
		t.Errorf("PDL %v, 99 olmalıydı", l.Price)
	}
	if l := got[PrevDayClose]; l.Price != 120 {
		t.Errorf("PDC %v, cuma kapanışı 120 olmalıydı", l.Price)
	}
	// The Sunday evening is part of Monday's Asian range.
	if l := got[AsiaHigh]; l.Price != 401 {
		t.Errorf("Asya tepesi %v, pazar akşamının 401'i olmalıydı", l.Price)
	}
	// Monday opens at midnight, not at the Sunday reopen.
	if l := got[CurrentDayOpn]; !l.From.Equal(at(2026, time.August, 17, 0)) {
		t.Errorf("gün açılışı %v, pazartesi 00:00 New York olmalıydı", l.From)
	}
	// And the Sunday evening opens the new week rather than closing the last.
	if l := got[PrevWeekHigh]; l.Price != 151 {
		t.Errorf("PWH %v, geçen haftanın 151'i olmalıydı", l.Price)
	}
	if l := got[PrevWeekHigh]; !l.From.Equal(at(2026, time.August, 14, 17)) {
		t.Errorf("PWH %v'de bilinir oldu, cuma 17:00 New York olmalıydı", l.From)
	}

	// The same holds on Sunday evening itself: the session under way is
	// Monday's, and the previous day is Friday.
	sun := find(t, cs, at(2026, time.August, 16, 22))
	if l := sun[PrevDayHigh]; l.Price != 151 {
		t.Errorf("pazar akşamı PDH %v, cumanın 151'i olmalıydı", l.Price)
	}
}

// TestCryptoSundayIsADay: a market trading from Sunday midnight has a real
// Sunday, and on Monday that is the previous day.
func TestCryptoSundayIsADay(t *testing.T) {
	cs := bars(at(2026, time.August, 15, 0), 24*2+10, func(i int) float64 {
		if i == 24+13 { // Sunday 13:00
			return 700
		}
		return 100
	})
	got := find(t, cs, at(2026, time.August, 17, 9))
	l := got[PrevDayHigh]
	if l.Price != 701 || l.WindowStart.In(nyc).Weekday() != time.Sunday {
		t.Fatalf("PDH %v (%s), pazarın 701'i olmalıydı", l.Price, l.WindowStart.In(nyc).Weekday())
	}
}

// TestAsiaSessionIsTheJournalOne: the level and the band on the chart must be
// measured over the same window, so the two cannot drift apart again.
func TestAsiaSessionIsTheJournalOne(t *testing.T) {
	for _, s := range journal.Sessions() {
		if s.Name != "Asya" {
			continue
		}
		if AsiaSession.FromMin != s.From || AsiaSession.UntilMin != s.To {
			t.Fatalf("Asya penceresi %d–%d, journal'da %d–%d", AsiaSession.FromMin, AsiaSession.UntilMin, s.From, s.To)
		}
		return
	}
	t.Fatal("journal.Sessions() Asya içermiyor")
}

// TestLondonRangeOnlyWhenAsked: the London killzone (02:00–05:00 New York)
// is measured only with Options.London, once it has closed, over its own
// hours; a sweep of it is read like any other.
func TestLondonRangeOnlyWhenAsked(t *testing.T) {
	// Hourly from 00:00: 01:00 and 05:00 spike outside the window, 03:00 is
	// the session's top, and 07:00 trades through it and closes back below.
	cs := bars(at(2026, time.August, 19, 0), 9, func(i int) float64 {
		switch i {
		case 1, 5:
			return 500
		case 3:
			return 110
		}
		return 100
	})
	cs[7].High = 120
	if _, ok := find(t, cs, at(2026, time.August, 19, 8))[LondonHigh]; ok {
		t.Fatal("istenmeden Londra seviyesi geldi")
	}
	london := func(now time.Time) map[Kind]Level {
		ls, err := Find(cs, Options{Now: now, London: true})
		if err != nil {
			t.Fatal(err)
		}
		out := map[Kind]Level{}
		for _, l := range ls {
			out[l.Kind] = l
		}
		return out
	}
	if _, ok := london(at(2026, time.August, 19, 4))[LondonHigh]; ok {
		t.Fatal("Londra kapanmadan seviye yayınlandı")
	}
	got := london(at(2026, time.August, 19, 8))
	hi, lo := got[LondonHigh], got[LondonLow]
	if hi.Price != 111 || lo.Price != 99 || hi.Label != "Londra H" {
		t.Fatalf("Londra aralığı %v–%v (%q), 99–111 bekleniyordu", lo.Price, hi.Price, hi.Label)
	}
	if hi.Swept == nil || !hi.Swept.Equal(cs[7].Time) {
		t.Fatalf("Londra tepesinin süpürülmesi: %v", hi.Swept)
	}
	if !Sweepable(LondonLow) {
		t.Fatal("Londra düşüğü süpürülebilir sayılmalı")
	}
}
