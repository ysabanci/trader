// Package level puts gold where spot gold is.
//
// XAUUSD is drawn from Binance's XAUUSDT perpetual, the one free source whose
// candles have the real market's shape. The contract does not stand at spot's
// price, though: over its first year it was between 0.4 % above it and 0.12 %
// below, 5 to 6 $ above in December 2026, and the gap moves by about a dollar
// from one day to the next. What a trader has beside this chart is their broker's,
// and that is spot.
//
// So every day of the broker's has one factor the contract's prices are multiplied
// by: what the exchanges' public gold indices were to it over the last four hours
// the market was open before that day began. It is fixed while the day lasts, so a
// candle keeps its shape and none is redrawn under its reader. Measured against
// eleven sources over a week of December 2026: 5.4 to 6.4 $ off without it, 0.35 $
// with it, within 1.2 $ in 95 % of the minutes.
//
// The candles kept in the database are the contract's own. They are brought to
// spot where they are read (feed), and the live prices where they arrive (live).
package level

import (
	_ "embed"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"trader/internal/keylevels"
	"trader/internal/market"
)

// Gold is the symbol that has a level.
const Gold = "binancef:XAUUSDT"

// goldDays are the days up to the release, a date and its factor to a line, worked
// out as Run does the ones after it. The contract's first is 12 December 2025.
//
//go:embed gold.txt
var goldDays string

// Levels is what gold's prices are multiplied by, day after day. A nil one, or one
// asked about any other symbol, leaves them as they are.
type Levels struct {
	mu     sync.RWMutex
	starts []int64 // when each day opens, in Unix seconds, in order
	k      []float64
}

// New returns the days the release came with.
func New() *Levels {
	l := &Levels{}
	for line := range strings.Lines(goldDays) {
		date, k, _ := strings.Cut(strings.TrimSpace(line), " ")
		d, err := time.Parse(time.DateOnly, date)
		f, ferr := strconv.ParseFloat(k, 64)
		if err != nil || ferr != nil {
			panic(fmt.Sprintf("level: gold.txt: %q", line)) // a release that cannot be read; level_test reads it
		}
		l.Set(opens(d), f)
	}
	return l
}

// opens is when the broker's day named by d's date opens.
func opens(d time.Time) time.Time {
	return keylevels.BrokerStart(time.Date(d.Year(), d.Month(), d.Day(), 17, 0, 0, 0, time.UTC), market.Day1)
}

// after is when the day after the one that opens at start does.
func after(start time.Time) time.Time {
	return keylevels.BrokerStart(start.Add(25*time.Hour), market.Day1)
}

// Set gives the day that opens at start its factor.
func (l *Levels) Set(start time.Time, k float64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	i, found := slices.BinarySearch(l.starts, start.Unix())
	if found {
		l.k[i] = k
		return
	}
	l.starts = slices.Insert(l.starts, i, start.Unix())
	l.k = slices.Insert(l.k, i, k)
}

// At is what ref's price at t is multiplied by. While the market is shut that is
// the last day's factor; before the first day it is the first one's.
func (l *Levels) At(ref string, t time.Time) float64 {
	if l == nil || ref != Gold {
		return 1
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	if len(l.k) == 0 {
		return 1
	}
	i := sort.Search(len(l.starts), func(i int) bool { return l.starts[i] > t.Unix() })
	return l.k[max(i-1, 0)]
}

// last is the newest day and its factor.
func (l *Levels) last() (time.Time, float64) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	n := len(l.k) - 1
	if n < 0 {
		return time.Time{}, 1
	}
	return time.Unix(l.starts[n], 0).UTC(), l.k[n]
}

// Price is one of ref's prices at t at its level, to the cent as gold is quoted.
func (l *Levels) Price(ref string, t time.Time, p float64) float64 {
	if k := l.At(ref, t); k != 1 {
		return cents(p * k)
	}
	return p
}

// Candles brings ref's bars, as its source gives them, to their days' levels.
func (l *Levels) Candles(ref string, cs []market.Candle) {
	if l == nil || ref != Gold {
		return
	}
	for i := range cs {
		c, k := &cs[i], l.At(ref, cs[i].Time)
		c.Open, c.High, c.Low, c.Close = cents(c.Open*k), cents(c.High*k), cents(c.Low*k), cents(c.Close*k)
	}
}

func cents(v float64) float64 { return math.Round(v*100) / 100 }
