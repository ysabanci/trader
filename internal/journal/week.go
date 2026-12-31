package journal

import (
	"math"
	"sort"
	"time"
)

// istanbul is the clock the Journal page dates its trades by (web/bookmath.js):
// Türkiye keeps UTC+3 all year.
var istanbul = time.FixedZone("UTC+3", 3*3600)

// Week is an account's trades from a Monday to the next, scored as the Journal
// page scores them (web/bookmath.js): a trade belongs to the day it ended on, R is
// the broker's figures where both are known and the price move over the stop
// otherwise, and the rate leaves breakevens out. A trade still open is not in it.
// What a demo made without a trade to show for it (Trade.Gone) is in the P&L alone.
type Week struct {
	Trades       int
	Wins, Losses int
	R            float64
	Scored       int // trades with an R
	PnL          float64
	Priced       int // trades with a P&L
	Symbols      []Slice
	Hours        []Slice // by the hour of entry, "16": when it was decided
}

// Slice is what a part of the week made, the best first: in money when the week
// has any, in R otherwise.
type Slice struct {
	Key  string
	Made float64
}

// Rate is the share of wins among wins and losses, false with neither.
func (w Week) Rate() (float64, bool) {
	n := w.Wins + w.Losses
	return float64(w.Wins) / float64(max(n, 1)), n > 0
}

// WeekStart is the Monday midnight of t's week.
func WeekStart(t time.Time) time.Time {
	d := t.In(istanbul)
	return time.Date(d.Year(), d.Month(), d.Day()-(int(d.Weekday())+6)%7, 0, 0, 0, 0, istanbul)
}

// WeekFrom scores the trades that ended in the seven days from start. breakeven is
// the R within which a result is neither a win nor a loss. Backtests are not the
// account's trading.
func WeekFrom(trades []Trade, start time.Time, breakeven float64) Week {
	end := start.AddDate(0, 0, 7)
	var in []*Trade
	var w Week
	for i := range trades {
		t := &trades[i]
		if t.Book != "" || t.End().Before(start) || !t.End().Before(end) {
			continue
		}
		if t.Gone != "" {
			w.PnL += *t.PnL
			continue
		}
		if t.Outcome == OutcomeOpen || t.Outcome == "" && t.PnL == nil {
			continue
		}
		in = append(in, t)
		w.Trades++
		if t.PnL != nil {
			w.PnL += *t.PnL
			w.Priced++
		}
		if r, ok := t.result(); ok {
			w.R += r
			w.Scored++
			switch {
			case r > breakeven:
				w.Wins++
			case r < -breakeven:
				w.Losses++
			}
		}
	}
	made := func(t *Trade) float64 {
		if w.Priced > 0 {
			if t.PnL == nil {
				return 0
			}
			return *t.PnL
		}
		r, _ := t.result()
		return r
	}
	w.Symbols = slicesOf(in, made, func(t *Trade) string { return t.Symbol })
	w.Hours = slicesOf(in, made, func(t *Trade) string { return t.EntryTime.In(istanbul).Format("15") })
	return w
}

// result is the trade's R as the Journal page has it.
func (t *Trade) result() (float64, bool) {
	if t.PnL != nil && t.RiskUSD != nil {
		return *t.PnL / *t.RiskUSD, *t.RiskUSD != 0
	}
	if !(t.EntryPrice > 0) || !(t.StopPrice > 0) || !(t.ExitPrice > 0) || t.EntryPrice == t.StopPrice {
		return 0, false
	}
	return (t.ExitPrice - t.EntryPrice) / (t.EntryPrice - t.StopPrice), true
}

func slicesOf(trades []*Trade, made func(*Trade) float64, key func(*Trade) string) []Slice {
	sums := map[string]float64{}
	for _, t := range trades {
		sums[key(t)] += made(t)
	}
	out := make([]Slice, 0, len(sums))
	for k, v := range sums {
		if !math.IsInf(v, 0) && !math.IsNaN(v) {
			out = append(out, Slice{k, v})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Made != out[j].Made {
			return out[i].Made > out[j].Made
		}
		return out[i].Key < out[j].Key
	})
	return out
}
