package keylevels

import (
	"math"
	"testing"
	"time"

	"trader/internal/journal"
	"trader/internal/market"
)

func utc(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func date(s string) time.Time { return utc(s + "T00:00:00Z") }

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

/* ── the trading day ────────────────────────────────────────────────────── */

func TestDayUTC(t *testing.T) {
	cases := map[string]string{
		"2026-10-23T23:59:59Z": "2026-10-23",
		"2026-10-24T00:00:00Z": "2026-10-24", // Saturday is a day of its own for crypto
		"2026-10-25T12:00:00Z": "2026-10-25",
	}
	for in, want := range cases {
		if got := UTC.Day(utc(in)); !got.Equal(date(want)) {
			t.Errorf("UTC.Day(%s) = %s, want %s", in, got.Format("2006-01-02"), want)
		}
	}
}

func TestDayNY17(t *testing.T) {
	cases := map[string]string{
		// October is daylight time: 17:00 New York is 21:00 UTC.
		"2026-10-22T20:59:00Z": "2026-10-22", // Thursday 16:59
		"2026-10-22T21:00:00Z": "2026-10-23", // Thursday 17:00 opens Friday
		"2026-10-23T21:00:00Z": "2026-10-26", // Friday 17:00 opens Monday
		"2026-10-24T12:00:00Z": "2026-10-26", // Saturday belongs to Monday
		"2026-10-25T22:00:00Z": "2026-10-26", // Sunday's reopen is Monday's open
		"2026-10-26T20:59:00Z": "2026-10-26",
		// December is standard time: 17:00 New York is 22:00 UTC.
		"2026-12-01T21:59:00Z": "2026-12-01",
		"2026-12-01T22:00:00Z": "2026-12-02",
	}
	for in, want := range cases {
		if got := NY17.Day(utc(in)); !got.Equal(date(want)) {
			t.Errorf("NY17.Day(%s) = %s, want %s", in, got.Format("2006-01-02"), want)
		}
	}
}

func TestClockFor(t *testing.T) {
	cases := map[string]Clock{
		"binance:BTCUSDT":  UTC,
		"binance:ETHUSDT":  UTC,
		"binance:PAXGUSDT": NY17, // charted as XAUUSD, compared with XAUUSD
		"yahoo:EURUSD=X":   NY17,
		"yahoo:GC=F":       NY17,
		"yahoo:^GSPC":      NY17,
	}
	for ref, want := range cases {
		if got := ClockFor(ref); got != want {
			t.Errorf("ClockFor(%s) = %s, want %s", ref, got, want)
		}
	}
}

/* ── periods ────────────────────────────────────────────────────────────── */

// rising builds hourly bars from..to where day d (from the first) opens at
// 100+d and climbs 0.1 an hour: every day's high is above the day before's,
// and no low is ever below it.
func rising(from, to time.Time) []market.Candle {
	var out []market.Candle
	for ts := from; !ts.After(to); ts = ts.Add(time.Hour) {
		d := float64(int(ts.Sub(from).Hours()) / 24)
		h := float64(ts.UTC().Hour())
		o := 100 + d + h*0.1
		out = append(out, market.Candle{Time: ts, Open: o, High: o + 0.05, Low: o - 0.05, Close: o + 0.02})
	}
	return out
}

func frameOf(r Result, f Frame) FrameResult {
	for _, x := range r.Frames {
		if x.Frame == f {
			return x
		}
	}
	return FrameResult{}
}

func TestPeriodsCrypto(t *testing.T) {
	start := utc("2026-09-01T00:00:00Z")
	at := utc("2026-10-21T12:00:00Z") // Wednesday, the 50th day
	r := Compute(rising(start, at), nil, Options{At: at, Clock: UTC})

	day := frameOf(r, Daily)
	if day.Current == nil || day.Prev == nil {
		t.Fatalf("want a current and a previous day, got %+v", day)
	}
	if !near(day.Current.Open, 150) || day.Current.Start != utc("2026-10-21T00:00:00Z").Unix() {
		t.Errorf("daily open %v at %d, want 150 at the day's first bar", day.Current.Open, day.Current.Start)
	}
	if !near(day.Prev.High, 149+2.3+0.05) || !near(day.Prev.Low, 149-0.05) {
		t.Errorf("previous day %v–%v, want %v–%v", day.Prev.Low, day.Prev.High, 149-0.05, 149+2.35)
	}
	// Every day broke the one before's high and none its low.
	if day.Stats.N != DefaultN || day.Stats.HitN != DefaultN || day.Stats.HighHits != DefaultN || day.Stats.LowHits != 0 {
		t.Errorf("daily stats %+v, want %d samples, all highs taken, no lows", day.Stats, DefaultN)
	}
	if !near(day.Stats.AvgRange, 2.4) || !near(day.Stats.MedianRange, 2.4) {
		t.Errorf("daily range avg %v median %v, want 2.4", day.Stats.AvgRange, day.Stats.MedianRange)
	}

	week := frameOf(r, Weekly)
	if week.Current == nil || week.Current.Start != utc("2026-10-19T00:00:00Z").Unix() || !near(week.Current.Open, 148) {
		t.Errorf("weekly open %+v, want Monday 19 Oct at 148", week.Current)
	}
	if week.Prev == nil || week.Prev.Start != utc("2026-10-12T00:00:00Z").Unix() || !near(week.Prev.High, 147+2.35) {
		t.Errorf("previous week %+v, want 12–18 Oct with high 149.35", week.Prev)
	}

	month := frameOf(r, Monthly)
	if month.Current == nil || month.Current.Start != utc("2026-10-01T00:00:00Z").Unix() || !near(month.Current.Open, 130) {
		t.Errorf("monthly open %+v, want 1 Oct at 130", month.Current)
	}
	// September is the first month the data reaches, but it reaches it from
	// its first hour — it is still marked: the code cannot know that.
	if month.Prev == nil || !month.Prev.Partial {
		t.Errorf("the first period in the data must be marked partial: %+v", month.Prev)
	}
	if quarter := frameOf(r, Quarterly); quarter.Current == nil || quarter.Current.Start != month.Current.Start {
		t.Errorf("Q4 opens with October: %+v", quarter.Current)
	}
	// The year began long before the data did: its open is not known.
	if year := frameOf(r, Yearly); year.Current == nil || !year.Current.Partial {
		t.Errorf("a year the data enters late must be partial: %+v", year.Current)
	}
}

func TestPeriodsFX(t *testing.T) {
	// EURUSD-like: trades Sunday 17:00 to Friday 17:00 New York.
	var bars []market.Candle
	for ts := utc("2026-09-27T21:00:00Z"); ts.Before(utc("2026-10-21T15:00:00Z")); ts = ts.Add(time.Hour) {
		ny := ts.In(newYork)
		wd := ny.Weekday()
		closed := wd == time.Saturday || (wd == time.Friday && ny.Hour() >= 17) || (wd == time.Sunday && ny.Hour() < 17)
		if closed {
			continue
		}
		p := 1.10 + float64(ts.Unix()%1000)/1e6
		bars = append(bars, market.Candle{Time: ts, Open: p, High: p + 0.001, Low: p - 0.001, Close: p})
	}
	at := utc("2026-10-21T14:00:00Z") // Wednesday 10:00 New York
	r := Compute(bars, nil, Options{At: at, Clock: NY17})

	day := frameOf(r, Daily)
	if day.Current == nil || day.Current.Start != utc("2026-10-20T21:00:00Z").Unix() {
		t.Errorf("Wednesday opens Tuesday 17:00 NY (21:00 UTC): %+v", day.Current)
	}
	week := frameOf(r, Weekly)
	if week.Current == nil || week.Current.Start != utc("2026-10-18T21:00:00Z").Unix() {
		t.Errorf("the week opens on Sunday's 17:00 reopen: %+v", week.Current)
	}
	if week.Prev == nil || week.Prev.Start != utc("2026-10-11T21:00:00Z").Unix() || week.Prev.End != utc("2026-10-16T21:00:00Z").Unix() {
		t.Errorf("previous week runs Sunday 17:00 to Friday 17:00: %+v", week.Prev)
	}

	if day.Current.Until != utc("2026-10-21T21:00:00Z").Unix() {
		t.Errorf("Wednesday ends at 17:00 NY: until %d", day.Current.Until)
	}
	if week.Current.Until != utc("2026-10-23T21:00:00Z").Unix() {
		t.Errorf("the week ends on Friday at 17:00 NY: until %d", week.Current.Until)
	}

	// On Saturday nothing has traded into Monday yet, so the platform's chart
	// still reads Friday as the day and this week as the week, and so does this.
	sat := utc("2026-10-17T15:00:00Z")
	var upTo []market.Candle
	for _, b := range bars {
		if !b.Time.After(sat) {
			upTo = append(upTo, b)
		}
	}
	r = Compute(upTo, nil, Options{At: sat, Clock: NY17})
	d := frameOf(r, Daily)
	if d.Current == nil || d.Current.Start != utc("2026-10-15T21:00:00Z").Unix() || d.Prev == nil || d.Prev.Start != utc("2026-10-14T21:00:00Z").Unix() {
		t.Fatalf("Saturday: Friday is the day, Thursday the one before: %+v / %+v", d.Current, d.Prev)
	}
	if d.Current.Until != utc("2026-10-16T21:00:00Z").Unix() {
		t.Errorf("Friday ends at its 17:00 close, so weekend prices are not folded into it: until %d", d.Current.Until)
	}
	if w := frameOf(r, Weekly); w.Current == nil || w.Current.Start != utc("2026-10-11T21:00:00Z").Unix() || w.Prev == nil {
		t.Errorf("Saturday: the week just ended is still the week: %+v", w.Current)
	}
}

func TestWeekendBarsAreNoDay(t *testing.T) {
	// Gold through PAXG: hourly bars all weekend long, at a price nowhere near
	// the week's. Monday must open at Sunday's 17:00 bar, as at the broker, and
	// the weekend's prices must not reach any high or low.
	var bars []market.Candle
	for ts := utc("2026-10-12T00:00:00Z"); !ts.After(utc("2026-10-26T14:00:00Z")); ts = ts.Add(time.Hour) {
		p := 4000.0
		if NY17.Closed(ts) {
			p = 9000
		}
		if ts.Equal(utc("2026-10-25T21:00:00Z")) { // Sunday 17:00 New York
			p = 4010
		}
		bars = append(bars, market.Candle{Time: ts, Open: p, High: p + 1, Low: p - 1, Close: p})
	}
	at := utc("2026-10-26T14:00:00Z") // Monday 10:00 New York
	// The same bars stand in for the killzones' quarter hours.
	r := Compute(bars, bars, Options{At: at, Clock: NY17})
	day := frameOf(r, Daily)
	if day.Current == nil || day.Current.Start != utc("2026-10-25T21:00:00Z").Unix() || !near(day.Current.Open, 4010) {
		t.Errorf("Monday opens at Sunday's 17:00 bar: %+v", day.Current)
	}
	if week := frameOf(r, Weekly); week.Prev == nil || week.Prev.High > 5000 || week.Current == nil || !near(week.Current.Open, 4010) {
		t.Errorf("the weekend is no part of either week: prev %+v current %+v", week.Prev, week.Current)
	}
	if day.Prev == nil || day.Prev.End != utc("2026-10-23T21:00:00Z").Unix() {
		t.Errorf("Friday ends at its 17:00 close: %+v", day.Prev)
	}
	for _, s := range r.Sessions {
		if s.Last != nil && s.Last.High > 5000 {
			t.Errorf("%s was read off a weekend bar: %+v", s.Name, s.Last)
		}
	}
	if !NY17.Closed(utc("2026-10-23T21:00:00Z")) || NY17.Closed(utc("2026-10-25T21:00:00Z")) || UTC.Closed(utc("2026-10-24T12:00:00Z")) {
		t.Error("the weekend runs from Friday 17:00 to Sunday 17:00 New York, and only on the FX clock")
	}
}

func TestQuarterHourTailExtendsTheCurrentPeriod(t *testing.T) {
	// Replay at 12:30: hourly bars stop at the last full hour, and the half
	// hour after it comes from the 15-minute series.
	at := utc("2026-10-21T12:30:00Z")
	hourly := rising(utc("2026-10-01T00:00:00Z"), utc("2026-10-21T11:00:00Z"))
	quarter := []market.Candle{
		{Time: utc("2026-10-21T11:45:00Z"), Open: 1, High: 999, Low: 1, Close: 1}, // inside the last hour: ignored
		{Time: utc("2026-10-21T12:00:00Z"), Open: 151, High: 160, Low: 151, Close: 155},
		{Time: utc("2026-10-21T12:15:00Z"), Open: 155, High: 156, Low: 110, Close: 150},
	}
	day := frameOf(Compute(hourly, quarter, Options{At: at, Clock: UTC}), Daily)
	if day.Current == nil || !near(day.Current.High, 160) || !near(day.Current.Low, 110) || !near(day.Current.Close, 150) || day.Current.End != at.Unix() {
		t.Fatalf("the quarter-hour tail must extend today: %+v", day.Current)
	}
}

/* ── killzones ──────────────────────────────────────────────────────────── */

func londonOf(r Result) SessionResult {
	for _, s := range r.Sessions {
		if s.Name == "Londra" {
			return s
		}
	}
	return SessionResult{}
}

// flatDays builds 15-minute bars that drift between 99.5 and 100.5, except in
// London (02:00–05:00 New York): on even days it spikes to 105/95, a range
// nothing afterwards reaches; on odd days it stays inside 99.7–100.3, which
// the rest of the day trades straight through.
func flatDays(from, to time.Time) []market.Candle {
	london := journal.Sessions()[1]
	var out []market.Candle
	for ts := from; ts.Before(to); ts = ts.Add(15 * time.Minute) {
		c := market.Candle{Time: ts, Open: 100, High: 100.5, Low: 99.5, Close: 100}
		if inside(london, ts) {
			if ts.In(newYork).Day()%2 == 0 {
				c.High, c.Low = 105, 95
			} else {
				c.High, c.Low = 100.3, 99.7
			}
		}
		out = append(out, c)
	}
	return out
}

func TestSessionStats(t *testing.T) {
	from := utc("2026-09-20T00:00:00Z")
	at := utc("2026-10-20T12:00:00Z") // Tuesday 08:00 New York: London closed at 05:00
	r := Compute(nil, flatDays(from, at), Options{At: at, Clock: UTC})
	ldn := londonOf(r)
	if ldn.Last == nil || ldn.Last.Active {
		t.Fatalf("want a finished London run, got %+v", ldn.Last)
	}
	if ldn.Last.Start != utc("2026-10-20T06:00:00Z").Unix() || ldn.Last.End != utc("2026-10-20T09:00:00Z").Unix() {
		t.Errorf("London window %d–%d, want 06:00–09:00 UTC in daylight time", ldn.Last.Start, ldn.Last.End)
	}
	// The 20th is even: the spike stands.
	if ldn.Last.HighHit || ldn.Last.LowHit || !near(ldn.Last.High, 105) {
		t.Errorf("an even-day London is never taken: %+v", ldn.Last)
	}
	// 20 closed runs before it, half of them odd days.
	if ldn.Stats.HitN != DefaultN {
		t.Fatalf("hit samples %d, want %d", ldn.Stats.HitN, DefaultN)
	}
	odd := 0
	for d := 0; d < DefaultN; d++ {
		if utc("2026-10-19T12:00:00Z").AddDate(0, 0, -d).Day()%2 == 1 {
			odd++
		}
	}
	if ldn.Stats.HighHits != odd || ldn.Stats.LowHits != odd {
		t.Errorf("hits %d/%d, want %d each", ldn.Stats.HighHits, ldn.Stats.LowHits, odd)
	}
	// The range samples include the newest run: its range is final at 05:00.
	if ldn.Stats.N != DefaultN {
		t.Errorf("range samples %d, want %d", ldn.Stats.N, DefaultN)
	}

	// An odd day's London is taken once price trades outside 99.7–100.3.
	at = utc("2026-10-21T12:00:00Z")
	ldn = londonOf(Compute(nil, flatDays(from, at), Options{At: at, Clock: UTC}))
	if !ldn.Last.HighHit || !ldn.Last.LowHit {
		t.Errorf("an odd-day London is taken after it closes: %+v", ldn.Last)
	}
}

func TestActiveSessionIsNotASample(t *testing.T) {
	from := utc("2026-09-20T00:00:00Z")
	at := utc("2026-10-20T07:30:00Z") // 03:30 New York, inside London
	var bars []market.Candle
	for _, b := range flatDays(from, at.Add(15*time.Minute)) {
		if !b.Time.After(at) {
			bars = append(bars, b)
		}
	}
	ldn := londonOf(Compute(nil, bars, Options{At: at, Clock: UTC}))
	if ldn.Last == nil || !ldn.Last.Active || ldn.Last.HighHit || ldn.Last.LowHit {
		t.Fatalf("want an active run with no hits, got %+v", ldn.Last)
	}
	if ldn.Last.End != utc("2026-10-20T09:00:00Z").Unix() {
		t.Errorf("an active run still ends at the window's close, got %d", ldn.Last.End)
	}
	if ldn.Stats.N != DefaultN || ldn.Stats.HitN != DefaultN {
		t.Errorf("stats %+v must be over finished runs only", ldn.Stats)
	}
}

func TestAsiaCrossesMidnight(t *testing.T) {
	from := utc("2026-10-10T00:00:00Z")
	at := utc("2026-10-20T05:00:00Z") // 01:00 New York, an hour after Asia
	r := Compute(nil, flatDays(from, at), Options{At: at, Clock: UTC})
	var asia SessionResult
	for _, s := range r.Sessions {
		if s.Name == "Asya" {
			asia = s
		}
	}
	// 20:00–00:00 New York on the 19th is 00:00–04:00 UTC on the 20th.
	if asia.Last == nil || asia.Last.Start != utc("2026-10-20T00:00:00Z").Unix() || asia.Last.End != utc("2026-10-20T04:00:00Z").Unix() {
		t.Fatalf("Asia window %+v, want 00:00–04:00 UTC", asia.Last)
	}
}

func TestRefreshAt(t *testing.T) {
	// 08:00 New York: London closed at 05:00, NY AM opens at 09:30.
	if got := refreshAt(utc("2026-10-20T12:00:00Z"), UTC); !got.Equal(utc("2026-10-20T13:30:00Z")) {
		t.Errorf("refresh at %s, want NY AM's open", got)
	}
	// 16:30 New York: the FX day turns at 17:00, before Asia at 20:00.
	if got := refreshAt(utc("2026-10-20T20:30:00Z"), NY17); !got.Equal(utc("2026-10-20T21:00:00Z")) {
		t.Errorf("refresh at %s, want the 17:00 roll", got)
	}
	// Crypto's day turns at midnight UTC, inside Asia (20:00 NY = 00:00 UTC).
	if got := refreshAt(utc("2026-10-20T23:00:00Z"), UTC); !got.Equal(utc("2026-10-21T00:00:00Z")) {
		t.Errorf("refresh at %s, want midnight UTC", got)
	}
}
