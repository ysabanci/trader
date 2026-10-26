package ict

import (
	"testing"
	"time"

	"trader/internal/keylevels"
	"trader/internal/market"
)

func TestResampleQuarterHours(t *testing.T) {
	var m5 []market.Candle
	for i := range 7 { // 10:00 … 10:30
		ts := utcT("2026-10-20T10:00:00Z").Add(time.Duration(i) * 5 * time.Minute)
		m5 = append(m5, market.Candle{Time: ts, Open: 100, High: 101 + float64(i), Low: 99, Close: 100 + float64(i)})
	}
	closed, forming := ResampleForming(m5, "15m", keylevels.UTC, utcT("2026-10-20T10:35:00Z"))
	if len(closed) != 2 || closed[0].High != 103 || closed[1].Close != 105 {
		t.Fatalf("two closed quarters: %+v", closed)
	}
	if forming == nil || !forming.Time.Equal(utcT("2026-10-20T10:30:00Z")) || forming.Close != 106 {
		t.Fatalf("the 10:30 quarter is forming: %+v", forming)
	}
}

func TestResampleWeekAndMonth(t *testing.T) {
	// Crypto: weeks open Monday 00:00 UTC. 2026-10-19 is a Monday.
	h1 := hourly(utcT("2026-10-12T00:00:00Z"), utcT("2026-10-21T00:00:00Z"), flatHour)
	closed, forming := ResampleForming(h1, "1w", keylevels.UTC, utcT("2026-10-21T00:00:00Z"))
	if len(closed) != 1 || !closed[0].Time.Equal(utcT("2026-10-12T00:00:00Z")) || !closed[0].End.Equal(utcT("2026-10-19T00:00:00Z")) {
		t.Fatalf("one closed crypto week: %+v", closed)
	}
	if forming == nil || !forming.End.Equal(utcT("2026-10-26T00:00:00Z")) {
		t.Fatalf("this week is forming until next Monday: %+v", forming)
	}
	// FX: the week closes Friday 17:00 New York (21:00 UTC in October), and
	// the month with its last trading day.
	fx := hourly(utcT("2026-10-12T00:00:00Z"), utcT("2026-10-24T00:00:00Z"), flatHour)
	weeks := Resample(fx, "1w", keylevels.NY17, utcT("2026-10-24T00:00:00Z"))
	if len(weeks) != 2 || !weeks[1].End.Equal(utcT("2026-10-23T21:00:00Z")) {
		t.Fatalf("FX weeks end Friday 17:00 NY: %+v", weeks)
	}
	months, cur := ResampleForming(fx, "1M", keylevels.NY17, utcT("2026-10-24T00:00:00Z"))
	if len(months) != 0 || cur == nil || !cur.End.Equal(utcT("2026-10-30T21:00:00Z")) {
		t.Fatalf("October is forming until Friday 30th 17:00 NY: %+v %+v", months, cur)
	}
}

func TestFindHTFKnownAtTheFrameClose(t *testing.T) {
	// A daily swing high on the 3rd of five days, HTF swing 2: known when the
	// 5th day closes, not a day's length after the 5th day opened.
	var htf []HTF
	highs := []float64{101, 102, 110, 103, 102, 101}
	for i, h := range highs {
		ts := utcT("2026-10-12T00:00:00Z").AddDate(0, 0, i)
		htf = append(htf, HTF{Candle: market.Candle{Time: ts, Open: 100, High: h, Low: 99, Close: 100}, End: ts.Add(24 * time.Hour)})
	}
	res := FindHTF(htf, "1d", Options{HTFSwing: 2})
	if res.High == nil || res.High.Price != 110 || res.High.Known != utcT("2026-10-17T00:00:00Z").Unix() {
		t.Fatalf("swing high known at day 5's close: %+v", res.High)
	}
	if res.Above == nil || res.Above.Price != 110 {
		t.Fatalf("unbroken, so it is the next break up: %+v", res.Above)
	}
}
