package keylevels

import (
	"strings"
	"time"

	"trader/internal/instrument"
	"trader/internal/market"
)

// BrokerDay reports whether ref is read on the broker's day — forex, metals
// and energy, the instruments a prop trader holds at an MT5 or cTrader broker,
// whose daily candle runs 17:00 to 17:00 New York (NY17) and whose week is
// shut from Friday's 17:00 to Sunday's.
//
// The sources do not draw them that way: Yahoo's day is midnight in London
// for EURUSD and in New York for GC=F; Binance's is midnight UTC and trades
// the weekend. So the chart's daily candle and the previous day's high and
// low it draws over it measured different days — on gold 80 $ apart
// (2026-12-04). Yahoo's cash indices stay on their source: they carry the
// exchange's official open and close, which hourly bars would lose.
// Hyperliquid's index perpetuals (hl:SP500) trade around the clock like a
// broker's US500, so they take the broker's day and week.
func BrokerDay(ref string) bool {
	switch instrument.Infer(ref).Class {
	case instrument.ClassForex, instrument.ClassForexJPY, instrument.ClassMetal, instrument.ClassEnergy:
		return true
	case instrument.ClassIndex:
		return strings.HasPrefix(strings.ToLower(ref), "hl:")
	}
	return false
}

// Derived reports whether bars of interval iv are built on the broker's day
// from hourly ones (BrokerBars) rather than taken from the source.
func Derived(iv market.Interval) bool {
	return iv == market.Hour4 || iv == market.Day1 || iv == market.Week1
}

// DropClosed leaves out the bars of the broker's weekend: what a source that
// trades it (gold's perpetual, PAXG) or pads it (Yahoo's stray Sunday bar)
// shows then is not on the broker's chart.
func DropClosed(cs []market.Candle) []market.Candle {
	out := cs[:0]
	for _, c := range cs {
		if !NY17.Closed(c.Time) {
			out = append(out, c)
		}
	}
	return out
}

// BrokerBars builds 4-hour, daily or weekly bars on the broker's day from
// hourly ones, the weekend left out, each stamped at the moment it opened:
//
//   - a day is 17:00 to 17:00 New York (Monday's opens at Sunday's 17:00), as
//     MT5 and OANDA draw it;
//   - a week is Monday's to Friday's, opening at Sunday's 17:00;
//   - a 4-hour bar starts at 17:00, 21:00, 01:00, 05:00, 09:00 or 13:00 New
//     York — the broker's grid, which UTC's 00/04/08 cuts across.
//
// Stamped at the open, a bar's end is its start plus its length, as the
// chart's countdown and the key levels' lines take it.
func BrokerBars(hourly []market.Candle, iv market.Interval) []market.Candle {
	if !Derived(iv) {
		return hourly
	}
	var out []market.Candle
	for _, c := range hourly {
		if NY17.Closed(c.Time) {
			continue
		}
		at := BrokerStart(c.Time, iv)
		if n := len(out); n > 0 && out[n-1].Time.Equal(at) {
			p := &out[n-1]
			p.High = max(p.High, c.High)
			p.Low = min(p.Low, c.Low)
			p.Close = c.Close
			p.Volume += c.Volume
			continue
		}
		out = append(out, market.Candle{Time: at, Open: c.Open, High: c.High, Low: c.Low, Close: c.Close, Volume: c.Volume})
	}
	return out
}

// BrokerStart is the moment the bar of interval iv holding t began, on the
// broker's day: where the hourly bars a derived bar is built from must start.
func BrokerStart(t time.Time, iv market.Interval) time.Time {
	switch iv {
	case market.Day1, market.Week1:
		d := NY17.Day(t)
		if iv == market.Week1 {
			d = Weekly.key(d)
		}
		s := NY17.dayStart(d)
		// Monday's day is counted from Friday's 17:00, but nothing trades
		// until Sunday's: the bar opens then. (On New York's wall clock —
		// the clocks change on a Sunday morning.)
		if NY17.Closed(s) {
			ny := s.In(newYork)
			s = time.Date(ny.Year(), ny.Month(), ny.Day()+2, rollHour, 0, 0, 0, newYork)
		}
		return s.UTC()
	case market.Hour4:
		ny := t.In(newYork)
		h := time.Date(ny.Year(), ny.Month(), ny.Day(), ny.Hour(), 0, 0, 0, newYork)
		return h.Add(-time.Duration((ny.Hour()-rollHour+24)%4) * time.Hour).UTC()
	}
	return t
}
