package prop

import (
	"testing"
	"time"
)

var berlin = func() *time.Location {
	l, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err)
	}
	return l
}()

func TestDayOfFollowsTheFirmsClock(t *testing.T) {
	p := ftmo2Step() // midnight Prague
	p.ID = 1
	at := time.Date(2026, 3, 5, 23, 30, 0, 0, time.UTC) // 00:30 Prague on the 6th
	key, start, next, err := p.DayOf(at)
	if err != nil {
		t.Fatal(err)
	}
	if key != "2026-03-06" || !start.Equal(time.Date(2026, 3, 5, 23, 0, 0, 0, time.UTC)) || !next.Equal(start.Add(24*time.Hour)) {
		t.Fatalf("gün: %s %v %v", key, start, next)
	}

	// 23:00 Berlin: a day that opens the evening before its name says.
	f := p
	f.ResetHour, f.ResetZone = 23, "Europe/Berlin"
	key, start, _, _ = f.DayOf(time.Date(2026, 3, 10, 21, 30, 0, 0, berlin))
	if key != "2026-03-09" || !start.Equal(time.Date(2026, 3, 9, 23, 0, 0, 0, berlin)) {
		t.Fatalf("23:00 sıfırlamada gün: %s %v", key, start)
	}

	// Across the spring clock change the day is 23 hours long, not 24.
	key, start, next, _ = p.DayOf(time.Date(2026, 3, 29, 12, 0, 0, 0, prague))
	if key != "2026-03-29" || next.Sub(start) != 23*time.Hour {
		t.Fatalf("yaz saati günü: %s %v", key, next.Sub(start))
	}
}

func TestStandBooksTradesAfterTheAnchorOnly(t *testing.T) {
	p := ftmo2Step()
	p.ID = 1
	anchorAt := time.Date(2026, 3, 5, 9, 0, 0, 0, prague)
	acct, err := Anchor(p, nil, 101000, 0, 0, anchorAt)
	if err != nil {
		t.Fatal(err)
	}
	booked := []Booked{
		{Exit: anchorAt.Add(-time.Hour), PnL: 500},      // already in the typed balance
		{Exit: anchorAt.Add(2 * time.Hour), PnL: -1200}, // after it
		{Exit: anchorAt.Add(3 * time.Hour), PnL: 300},
	}
	now := anchorAt.Add(4 * time.Hour)
	_, st, err := Stand(p, acct, booked, now)
	if err != nil {
		t.Fatal(err)
	}
	if st.Balance != 100100 || st.Booked != 2 || st.SinceAnchor != -900 {
		t.Fatalf("bakiye %v, %d işlem, %v", st.Balance, st.Booked, st.SinceAnchor)
	}
	// The typed balance opened the day: the daily floor is 5% of the deposit
	// below it, whatever happened since.
	if st.DayStart != 101000 || *st.DailyFloor != 96000 || *st.MaxFloor != 90000 || *st.Target != 110000 {
		t.Fatalf("tabanlar: gün başı %v günlük %v toplam %v hedef %v", st.DayStart, *st.DailyFloor, *st.MaxFloor, *st.Target)
	}
	if st.Today != -400 {
		t.Fatalf("bugünkü sonuç %v (kapanan üç işlemin toplamı -400 olmalı)", st.Today)
	}
}

func TestStandOpensTheNextDayAtTheResetBalance(t *testing.T) {
	p := ftmo2Step()
	p.ID = 1
	p.MaxLossMode = TrailingEOD
	anchorAt := time.Date(2026, 3, 5, 9, 0, 0, 0, prague)
	acct, _ := Anchor(p, nil, 100000, 0, 0, anchorAt)
	booked := []Booked{
		{Exit: time.Date(2026, 3, 5, 15, 0, 0, 0, prague), PnL: 3000}, // day 5
		{Exit: time.Date(2026, 3, 6, 10, 0, 0, 0, prague), PnL: -800}, // day 6
	}
	acct2, st, err := Stand(p, acct, booked, time.Date(2026, 3, 6, 11, 0, 0, 0, prague))
	if err != nil {
		t.Fatal(err)
	}
	// Day 6 opened at 103,000: the balance at midnight Prague.
	if st.DayKey != "2026-03-06" || st.DayStart != 103000 || *st.DailyFloor != 98000 {
		t.Fatalf("yeni gün: %s açılış %v taban %v", st.DayKey, st.DayStart, *st.DailyFloor)
	}
	// The end-of-day trail moved up to that close.
	if st.Peak != 103000 || *st.MaxFloor != 93000 {
		t.Fatalf("takip: zirve %v taban %v", st.Peak, *st.MaxFloor)
	}
	if st.Balance != 102200 || st.Today != -800 {
		t.Fatalf("bakiye %v bugün %v", st.Balance, st.Today)
	}
	// Stored and read again the same day, nothing moves twice.
	acct3, st2, _ := Stand(p, acct2, booked, time.Date(2026, 3, 6, 20, 0, 0, 0, prague))
	if acct3.DayStart != 103000 || st2.Peak != 103000 || acct3.DayKey != "2026-03-06" {
		t.Fatalf("aynı gün ikinci okuma: %+v", acct3)
	}
}

func TestAnchorKeepsTheDaysOpeningWithinTheDay(t *testing.T) {
	p := ftmo2Step()
	p.ID = 1
	morning := time.Date(2026, 3, 5, 9, 0, 0, 0, prague)
	a, _ := Anchor(p, nil, 100000, 0, 0, morning)
	// Later the same day the platform shows less; the day still opened at 100k.
	b, _ := Anchor(p, &a, 98500, 0, 0, morning.Add(5*time.Hour))
	if b.DayStart != 100000 || b.Balance != 98500 {
		t.Fatalf("gün içi güncelleme açılışı değiştirdi: %+v", b)
	}
	// An opening balance given explicitly wins.
	c, _ := Anchor(p, &b, 98500, 99000, 0, morning.Add(6*time.Hour))
	if c.DayStart != 99000 {
		t.Fatalf("elle girilen gün başı: %+v", c)
	}
	// Another profile starts over.
	q := p
	q.ID = 2
	d, _ := Anchor(q, &c, 98500, 0, 0, morning.Add(7*time.Hour))
	if d.DayStart != 98500 || d.Peak != 100000 || d.ProfileID != 2 {
		t.Fatalf("profil değişince sıfırdan: %+v", d)
	}
	// A trail that already moved can be stated.
	e, _ := Anchor(p, nil, 104000, 0, 107000, morning)
	if e.Peak != 107000 {
		t.Fatalf("zirve: %+v", e)
	}
	if _, err := Anchor(p, nil, 0, 0, 0, morning); err == nil {
		t.Fatal("sıfır bakiye kabul edildi")
	}
}

func TestStandWithoutLimits(t *testing.T) {
	p := ftmo2Step()
	p.ID = 1
	p.DailyLossPct, p.ProfitTargetPct = 0, 0
	now := time.Date(2026, 3, 5, 9, 0, 0, 0, prague)
	acct, _ := Anchor(p, nil, 100000, 0, 0, now)
	_, st, err := Stand(p, acct, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if st.DailyFloor != nil || st.Target != nil || st.MaxFloor == nil {
		t.Fatalf("tanımsız limit nil olmalı: %+v", st)
	}
}
