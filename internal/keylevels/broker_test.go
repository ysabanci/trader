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

// inNY is a moment as New York's clocks say it.
func inNY(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, newYork)
	if err != nil {
		panic(err)
	}
	return t
}

// TestBrokerHolidays: Christmas Day and New Year's Day are shut from 17:00 New
// York the evening before to 17:00 on the day, whatever the year, and make one
// closure with the weekend they touch.
func TestBrokerHolidays(t *testing.T) {
	for _, c := range []struct {
		at, opens string // opens is empty while the market is open
		long      bool
	}{
		// 2026: Christmas is a Friday, and so is the New Year after it.
		{"2026-12-24 16:59", "", false},
		{"2026-12-24 17:00", "2026-12-27 17:00", true},
		{"2026-12-25 12:00", "2026-12-27 17:00", true},
		{"2026-12-26 12:00", "2026-12-27 17:00", true}, // the same closure on its Saturday
		{"2026-12-27 16:59", "2026-12-27 17:00", true},
		{"2026-12-27 17:00", "", false},
		{"2026-12-31 16:59", "", false},
		{"2027-01-01 12:00", "2027-01-03 17:00", true},
		// 2030: a Wednesday, a closure of its own.
		{"2030-12-24 16:59", "", false},
		{"2030-12-24 17:00", "2030-12-25 17:00", true},
		{"2030-12-25 12:00", "2030-12-25 17:00", true},
		{"2030-12-25 17:00", "", false},
		// 2028: a Monday, which the weekend before it runs into.
		{"2028-12-23 12:00", "2028-12-25 17:00", true},
		// 2033: a Sunday. The weekend is no longer for it, and Monday trades.
		{"2033-12-23 16:59", "", false},
		{"2033-12-24 18:00", "2033-12-25 17:00", false},
		{"2033-12-26 12:00", "", false},
		// A weekend like any other, and one the clocks change in.
		{"2026-12-19 12:00", "2026-12-20 17:00", false},
		{"2027-03-13 12:00", "2027-03-14 17:00", false},
	} {
		at := inNY(c.at)
		if got := BrokerClosed(at); got != (c.opens != "") {
			t.Errorf("%s: closed %v", c.at, got)
		}
		opens, long := BrokerOpens(at.UTC())
		want := at
		if c.opens != "" {
			want = inNY(c.opens)
		}
		if !opens.Equal(want) || long != c.long {
			t.Errorf("%s: opens %s (long %v), want %s (%v)", c.at, opens, long, want, c.long)
		}
	}
	// The exchanges' own indices are read on the same clock, and Tokyo trades
	// on Christmas Day.
	if tokyo := time.Date(2026, 12, 25, 1, 0, 0, 0, time.UTC); NY17.Closed(tokyo) {
		t.Error("the holiday is the broker's, not the clock's")
	}
}

// TestBrokerBarsOverAHoliday: a source that trades through the holiday leaves
// no day for it, no hour of it in another, and the day after opens where the
// market does.
func TestBrokerBarsOverAHoliday(t *testing.T) {
	for _, c := range []struct {
		name, from  string // the first hour, 17:00 New York
		days        int
		opens, week []string
	}{
		{"Friday, 2026", "2026-12-23 17:00", 6,
			[]string{"2026-12-23 17:00", "2026-12-27 17:00", "2026-12-28 17:00"},
			[]string{"2026-12-20 17:00", "2026-12-27 17:00"}},
		{"New Year, 2027", "2026-12-30 17:00", 5,
			[]string{"2026-12-30 17:00", "2027-01-03 17:00"},
			[]string{"2026-12-27 17:00", "2027-01-03 17:00"}},
		{"Wednesday, 2030", "2030-12-23 17:00", 4,
			[]string{"2030-12-23 17:00", "2030-12-25 17:00", "2030-12-26 17:00"},
			[]string{"2030-12-22 17:00"}},
		{"Monday, 2028", "2028-12-21 17:00", 6,
			[]string{"2028-12-21 17:00", "2028-12-25 17:00", "2028-12-26 17:00"},
			[]string{"2028-12-17 17:00", "2028-12-25 17:00"}},
		{"Sunday, 2033", "2033-12-22 17:00", 4,
			[]string{"2033-12-22 17:00", "2033-12-25 17:00"},
			[]string{"2033-12-18 17:00", "2033-12-25 17:00"}},
	} {
		hs := hours(inNY(c.from).UTC(), 24*c.days)
		days := BrokerBars(hs, market.Day1)
		if len(days) != len(c.opens) {
			t.Errorf("%s: %d days: %v", c.name, len(days), stamps(days))
			continue
		}
		for i, w := range c.opens {
			d := days[i]
			first := d.Time.Sub(hs[0].Time).Hours()
			if !d.Time.Equal(inNY(w)) || d.Volume != 24 || d.Open != first || d.Close != first+23 {
				t.Errorf("%s: day %d %+v, want the 24 hours from %s", c.name, i, d, w)
			}
		}
		weeks := BrokerBars(hs, market.Week1)
		if len(weeks) != len(c.week) {
			t.Errorf("%s: %d weeks: %v", c.name, len(weeks), stamps(weeks))
			continue
		}
		for i, w := range c.week {
			if !weeks[i].Time.Equal(inNY(w)) {
				t.Errorf("%s: week %d opens %s, want %s", c.name, i, weeks[i].Time, w)
			}
		}
		h4 := BrokerBars(hs, market.Hour4)
		if len(h4) != 6*len(c.opens) {
			t.Errorf("%s: %d four-hour bars", c.name, len(h4))
		}
		for _, b := range h4 {
			if BrokerClosed(b.Time) || b.Volume != 4 {
				t.Errorf("%s: four-hour bar %+v", c.name, b)
			}
		}
	}
}

// TestLevelsOverAHoliday: over Christmas the day is still the last that traded,
// and on the Monday after it is the previous one; no level and no killzone is
// read off what a source traded meanwhile.
func TestLevelsOverAHoliday(t *testing.T) {
	var all []market.Candle
	for ts := inNY("2026-12-13 17:00").UTC(); ts.Before(inNY("2026-12-28 12:00")); ts = ts.Add(time.Hour) {
		p := 4000.0
		if BrokerClosed(ts) {
			p = 9000
		}
		all = append(all, market.Candle{Time: ts, Open: p, High: p + 1, Low: p - 1, Close: p})
	}
	for _, c := range []struct{ at, day, prev string }{
		{"2026-12-25 12:00", "2026-12-23 17:00", "2026-12-22 17:00"},
		{"2026-12-28 12:00", "2026-12-27 17:00", "2026-12-23 17:00"},
	} {
		at := inNY(c.at)
		var bars []market.Candle
		for _, b := range all {
			if b.Time.Before(at) {
				bars = append(bars, b)
			}
		}
		bars = DropClosed(bars) // as the feed hands them on
		r := Compute(bars, bars, Options{At: at, Clock: NY17})
		d := frameOf(r, Daily)
		if d.Current == nil || d.Prev == nil || d.Current.Start != inNY(c.day).Unix() || d.Prev.Start != inNY(c.prev).Unix() {
			t.Fatalf("%s: day %+v, the one before %+v", c.at, d.Current, d.Prev)
		}
		if c.at == "2026-12-25 12:00" && d.Current.Until != inNY("2026-12-24 17:00").Unix() {
			t.Errorf("Thursday ends at its 17:00 close: until %d", d.Current.Until)
		}
		for _, f := range r.Frames {
			if f.Current == nil || f.Current.High > 5000 {
				t.Errorf("%s: %s reads the holiday: %+v", c.at, f.Frame, f.Current)
			}
		}
		for _, s := range r.Sessions {
			if s.Last == nil || s.Last.High > 5000 || BrokerClosed(time.Unix(s.Last.Start, 0)) {
				t.Errorf("%s: %s was read on the holiday: %+v", c.at, s.Name, s.Last)
			}
		}
	}
}
