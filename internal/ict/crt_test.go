package ict

import (
	"testing"
	"time"

	"trader/internal/keylevels"
	"trader/internal/market"
)

func hourly(from, to time.Time, f func(t time.Time) (o, h, l, c float64)) []market.Candle {
	var out []market.Candle
	for t := from; t.Before(to); t = t.Add(time.Hour) {
		o, h, l, c := f(t)
		out = append(out, market.Candle{Time: t, Open: o, High: h, Low: l, Close: c})
	}
	return out
}

func flatHour(time.Time) (o, h, l, c float64) { return 100, 101, 99, 100 }

func TestResampleUTCFourHours(t *testing.T) {
	h1 := hourly(utcT("2026-10-20T00:00:00Z"), utcT("2026-10-20T10:00:00Z"), flatHour)
	got := Resample(h1, "4h", keylevels.UTC, utcT("2026-10-20T10:00:00Z"))
	// 00–04 and 04–08 are closed; 08–12 is still forming at 10:00.
	if len(got) != 2 || !got[0].Time.Equal(utcT("2026-10-20T00:00:00Z")) || !got[1].End.Equal(utcT("2026-10-20T08:00:00Z")) {
		t.Fatalf("want two closed 4h candles from midnight UTC, got %+v", got)
	}
}

func TestResampleFXClock(t *testing.T) {
	// October: New York is UTC-4, so 17:00 NY is 21:00 UTC.
	h1 := hourly(utcT("2026-10-20T13:00:00Z"), utcT("2026-10-21T06:00:00Z"), flatHour)
	at := utcT("2026-10-21T06:00:00Z")
	four := Resample(h1, "4h", keylevels.NY17, at)
	// Buckets open at 17, 21, 01 NY = 21:00, 01:00, 05:00 UTC; before them
	// 13 NY (17:00 UTC) and 09 NY (13:00 UTC).
	var starts []string
	for _, c := range four {
		starts = append(starts, c.Time.UTC().Format("15:04"))
	}
	if len(four) != 4 || starts[0] != "13:00" || starts[1] != "17:00" || starts[2] != "21:00" || starts[3] != "01:00" {
		t.Fatalf("FX 4h candles open at 17:00 NY and every four hours after: %v", starts)
	}
	day := Resample(h1, "1d", keylevels.NY17, utcT("2026-10-21T22:00:00Z"))
	if len(day) != 2 || !day[0].End.Equal(utcT("2026-10-20T21:00:00Z")) || !day[1].Time.Equal(utcT("2026-10-20T21:00:00Z")) || !day[1].End.Equal(utcT("2026-10-21T21:00:00Z")) {
		t.Fatalf("FX days turn at 17:00 NY: %+v", day)
	}
}

func TestResampleSkipsTheFXWeekend(t *testing.T) {
	// Gold's token trades all weekend; the FX day does not.
	h1 := hourly(utcT("2026-10-23T12:00:00Z"), utcT("2026-10-26T12:00:00Z"), flatHour)
	day := Resample(h1, "1d", keylevels.NY17, utcT("2026-10-26T22:00:00Z"))
	if len(day) != 2 || !day[0].End.Equal(utcT("2026-10-23T21:00:00Z")) || !day[1].Time.Equal(utcT("2026-10-25T21:00:00Z")) {
		t.Fatalf("Friday, then Monday from Sunday's 17:00: %+v", day)
	}
}

func utcT(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

// crtSeries: two 4h candles, the second sweeping the first's high (110) to
// 112 and closing inside at 105; then 15-minute bars that do what follow says.
func crtSeries(after [][4]float64) ([]HTF, []market.Candle) {
	s := utcT("2026-10-20T00:00:00Z")
	htf := []HTF{
		{Candle: market.Candle{Time: s, Open: 104, High: 110, Low: 100, Close: 108}, End: s.Add(4 * time.Hour)},
		{Candle: market.Candle{Time: s.Add(4 * time.Hour), Open: 108, High: 112, Low: 104, Close: 105}, End: s.Add(8 * time.Hour)},
	}
	var ltf []market.Candle
	for i := 0; i < 32; i++ {
		ltf = append(ltf, market.Candle{Time: s.Add(time.Duration(i) * m15), Open: 105, High: 106, Low: 104, Close: 105})
	}
	for i, r := range after {
		ltf = append(ltf, market.Candle{Time: s.Add(8*time.Hour + time.Duration(i)*m15), Open: r[0], High: r[1], Low: r[2], Close: r[3]})
	}
	return htf, ltf
}

func TestCRT(t *testing.T) {
	htf, ltf := crtSeries([][4]float64{{105, 106, 103, 104}, {104, 104.5, 99.5, 100}})
	got := FindCRT(htf, "4h", ltf)
	if len(got) != 1 {
		t.Fatalf("want one range, got %+v", got)
	}
	r := got[0]
	if r.Dir != Down || r.High != 110 || r.Low != 100 || r.Sweep != 112 || r.Target != 100 || r.End != utcT("2026-10-20T08:00:00Z").Unix() {
		t.Errorf("swept the high, closed inside: aims at 100 with 112 the stop: %+v", r)
	}
	if r.State != "hit" || r.At != utcT("2026-10-20T08:15:00Z").Unix() {
		t.Errorf("the second bar after reaches 100: %+v", r)
	}

	_, ltf = crtSeries([][4]float64{{105, 112.5, 104, 112}})
	if r := FindCRT(htf, "4h", ltf)[0]; r.State != "failed" {
		t.Errorf("past the sweep first: failed, got %+v", r)
	}
	_, ltf = crtSeries([][4]float64{{105, 113, 99, 105}})
	if r := FindCRT(htf, "4h", ltf)[0]; r.State != "mixed" {
		t.Errorf("one bar through both ends: mixed, got %+v", r)
	}
	_, ltf = crtSeries(nil)
	if r := FindCRT(htf, "4h", ltf)[0]; r.State != "open" || r.At != 0 {
		t.Errorf("nothing yet: open, got %+v", r)
	}

	// Closing outside the range is a breakout, not a range; sweeping both
	// ends is an outside candle, not a read.
	out := []HTF{htf[0], htf[1]}
	out[1].Close = 111
	if got := FindCRT(out, "4h", ltf); len(got) != 0 {
		t.Errorf("a close beyond the range is no CRT: %+v", got)
	}
	out[1].Close, out[1].Low = 105, 99
	if got := FindCRT(out, "4h", ltf); len(got) != 0 {
		t.Errorf("an outside candle is no CRT: %+v", got)
	}
}

func TestLadder(t *testing.T) {
	cases := map[market.Interval][3]string{
		market.Min1: {"15m", "1d"}, market.Min5: {"1h", "1d"}, market.Min15: {"4h", "1d"}, market.Min30: {"4h", "1d"},
		market.Hour1: {"1d", "1w"}, market.Hour4: {"1w", "1M"}, market.Day1: {"1w", "1M"}, market.Week1: {"1M", ""},
	}
	for iv, want := range cases {
		l := LadderFor(iv)
		if l.Chart != string(iv) || l.Setup != want[0] || l.Bias != want[1] {
			t.Errorf("LadderFor(%s) = %+v, want setup %q bias %q", iv, l, want[0], want[1])
		}
		if FrameFor(iv) != l.Setup {
			t.Errorf("FrameFor(%s) is not the ladder's setup rung", iv)
		}
		for _, f := range []string{l.Setup, l.Bias} {
			if f != "" && FrameDuration(f) <= iv.Duration() {
				t.Errorf("%s: frame %s is not above the chart", iv, f)
			}
		}
	}
}
