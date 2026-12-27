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
// shut from Friday's 17:00 to Sunday's, besides the holidays (BrokerClosed).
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

// BrokerClosed reports whether the broker's markets are shut at t: the weekend,
// and the two days of the year none of them opens on, Christmas Day and New
// Year's Day. Like any day of theirs these run from 17:00 New York the evening
// before to 17:00 on the day. One that falls on a weekend moves to no other day,
// and one beside a weekend makes a single closure with it: a Friday's ends on
// Sunday at 17:00.
//
// It is a rule of the broker's day and not of the NY17 clock, which also reads
// the exchanges' own indices: Tokyo trades on Christmas Day.
//
// Left out are the days that only end early (24 and 31 December, the American
// holidays): when they stop differs from one market and one broker to the next,
// and until 17:00 the price is taken as the market's. So is Good Friday, which
// shuts gold, oil and the indices but not forex: no symbol is asked for here.
func BrokerClosed(t time.Time) bool {
	return NY17.Closed(t) || holiday(t)
}

// holiday reports whether t is in a broker's day that is one of those two.
func holiday(t time.Time) bool {
	_, month, day := t.In(newYork).Add((24 - rollHour) * time.Hour).Date()
	return month == time.December && day == 25 || month == time.January && day == 1
}

// BrokerOpens is when the broker's markets, shut at t, open again, on New York's
// clock: t itself when they are open. long says that a holiday has a part in the
// closure, before t or after it, so that it is not simply Friday's to Sunday's.
func BrokerOpens(t time.Time) (at time.Time, long bool) {
	at = t.In(newYork)
	for s := at; BrokerClosed(s); s = s.AddDate(0, 0, -1) {
		long = long || !NY17.Closed(s)
	}
	for ; BrokerClosed(at); at = NY17.nextDay(at) {
		long = long || !NY17.Closed(at)
	}
	return at, long
}

// Derived reports whether bars of interval iv are built on the broker's day
// from hourly ones (BrokerBars) rather than taken from the source.
func Derived(iv market.Interval) bool {
	return iv == market.Hour4 || iv == market.Day1 || iv == market.Week1
}

// DropClosed leaves out the bars of the broker's weekend and holidays: what a
// source that trades them (gold's perpetual, PAXG) or pads them (Yahoo's stray
// Sunday bar) shows then is not on the broker's chart.
func DropClosed(cs []market.Candle) []market.Candle {
	out := cs[:0]
	for _, c := range cs {
		if !BrokerClosed(c.Time) {
			out = append(out, c)
		}
	}
	return out
}

// BrokerBars builds 4-hour, daily or weekly bars on the broker's day from
// hourly ones, the weekend and the holidays left out, each stamped at the
// moment it opened:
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
		if BrokerClosed(c.Time) {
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
		// until Sunday's: the bar opens then. After a holiday, likewise.
		s, _ = BrokerOpens(s)
		return s.UTC()
	case market.Hour4:
		ny := t.In(newYork)
		h := time.Date(ny.Year(), ny.Month(), ny.Day(), ny.Hour(), 0, 0, 0, newYork)
		return h.Add(-time.Duration((ny.Hour()-rollHour+24)%4) * time.Hour).UTC()
	}
	return t
}
