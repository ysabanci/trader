package ict

import (
	"time"
	_ "time/tzdata" // newYork must resolve on a host without zoneinfo

	"trader/internal/keylevels"
	"trader/internal/market"
)

// Candle range theory reads two candles of a higher timeframe: the first sets
// a range, the second runs the stops beyond one end of it and closes back
// inside. That close is the tell — the run was liquidity taken, not a
// breakout — and the other end of the first candle's range is where price is
// read to be going next.

// Range is one such pair and what came of it.
type Range struct {
	// Dir is where it points: down when the second candle swept the high.
	Dir   Dir    `json:"dir"`
	Frame string `json:"frame"`
	// Start is the first candle's open, Mid the second's, End the second's
	// close — the moment the pattern is known.
	Start int64   `json:"start"`
	Mid   int64   `json:"mid"`
	End   int64   `json:"end"`
	High  float64 `json:"high"` // the first candle's range
	Low   float64 `json:"low"`
	// Sweep is how far the second candle ran past the range: beyond it, the
	// read is wrong. Target is the far end of the range.
	Sweep  float64 `json:"sweep"`
	Target float64 `json:"target"`
	// State follows the chart's own bars after End: hit when the target was
	// reached first, failed when the sweep was exceeded first, mixed when one
	// bar did both and its order cannot be told.
	State string `json:"state"` // open | hit | failed | mixed
	At    int64  `json:"at,omitempty"`
}

// FrameFor is the higher timeframe a chart's CRT is read on: the pairing ICT
// traders use, an hour under minutes, four hours under quarter hours, the day
// over hours. Daily charts and up have none.
func FrameFor(iv market.Interval) string {
	switch iv {
	case market.Sec1, market.Min1, market.Min5:
		return "1h"
	case market.Min15, market.Min30:
		return "4h"
	case market.Hour1, market.Hour4:
		return "1d"
	}
	return ""
}

var newYork = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	return loc
}()

// HTF is a higher-timeframe candle with its nominal close.
type HTF struct {
	market.Candle
	End time.Time
}

// Resample builds closed higher-timeframe candles from hourly ones, on the
// market's own clock: four-hour and daily candles of an FX pair start at
// 17:00 New York, as at every FX broker, and a crypto's at midnight UTC. A
// provider's own daily bar is not used for that reason — Yahoo's FX day
// starts at London midnight, a different candle with a different range.
//
// A candle is returned only once its nominal close has passed by at. Its time
// is its first traded hour, which is where it begins on the chart; the
// weekend an FX market is shut is no candle at all.
func Resample(h1 []market.Candle, frame string, clock keylevels.Clock, at time.Time) []HTF {
	var out []HTF
	var cur *HTF
	var key time.Time
	flush := func() {
		if cur != nil && !cur.End.After(at) {
			out = append(out, *cur)
		}
		cur = nil
	}
	for _, c := range h1 {
		if clock.Closed(c.Time) {
			continue
		}
		k, end := bucket(c.Time, frame, clock)
		if cur != nil && !k.Equal(key) {
			flush()
		}
		if cur == nil {
			cur, key = &HTF{Candle: c, End: end}, k
			continue
		}
		cur.High = max(cur.High, c.High)
		cur.Low = min(cur.Low, c.Low)
		cur.Close = c.Close
		cur.Volume += c.Volume
	}
	flush()
	return out
}

// bucket names the higher-timeframe candle an hour belongs to and says when
// that candle closes.
func bucket(t time.Time, frame string, clock keylevels.Clock) (key, end time.Time) {
	switch frame {
	case "1h":
		s := t.Truncate(time.Hour)
		return s, s.Add(time.Hour)
	case "1d":
		d := clock.Day(t)
		if clock == keylevels.UTC {
			return d, d.Add(24 * time.Hour)
		}
		// The FX day dated d ends at 17:00 New York on d.
		return d, time.Date(d.Year(), d.Month(), d.Day(), 17, 0, 0, 0, newYork)
	}
	// Four hours: from midnight UTC, or from 17:00 New York.
	if clock == keylevels.UTC {
		u := t.UTC()
		s := time.Date(u.Year(), u.Month(), u.Day(), u.Hour()/4*4, 0, 0, 0, time.UTC)
		return s, s.Add(4 * time.Hour)
	}
	ny := t.In(newYork)
	since := (ny.Hour() - 17 + 24) % 24
	s := time.Date(ny.Year(), ny.Month(), ny.Day(), ny.Hour()-since%4, 0, 0, 0, newYork)
	return s, s.Add(4 * time.Hour)
}

// FindCRT reads candle ranges on closed higher-timeframe candles and follows
// each to its outcome on the chart's own closed bars. Ranges known before the
// chart's first bar cannot be followed and are left out.
func FindCRT(htf []HTF, frame string, ltf []market.Candle) []Range {
	out := []Range{}
	if len(htf) < 2 || len(ltf) == 0 {
		return out
	}
	first := ltf[0].Time
	for i := 1; i < len(htf); i++ {
		a, b := htf[i-1], htf[i]
		if b.End.Before(first) {
			continue
		}
		above, below := b.High > a.High, b.Low < a.Low
		inside := b.Close < a.High && b.Close > a.Low
		if !inside || above == below {
			continue
		}
		r := Range{
			Frame: frame, Start: a.Time.Unix(), Mid: b.Time.Unix(), End: b.End.Unix(),
			High: a.High, Low: a.Low, State: "open",
		}
		if above {
			r.Dir, r.Sweep, r.Target = Down, b.High, a.Low
		} else {
			r.Dir, r.Sweep, r.Target = Up, b.Low, a.High
		}
		follow(&r, ltf, b.End)
		out = append(out, r)
	}
	return out
}

// follow walks the bars after a range was known until one reaches its target
// or its sweep.
func follow(r *Range, ltf []market.Candle, from time.Time) {
	for _, c := range ltf {
		if c.Time.Before(from) {
			continue
		}
		var hit, failed bool
		if r.Dir == Down {
			hit, failed = c.Low <= r.Target, c.High > r.Sweep
		} else {
			hit, failed = c.High >= r.Target, c.Low < r.Sweep
		}
		switch {
		case hit && failed:
			r.State = "mixed"
		case hit:
			r.State = "hit"
		case failed:
			r.State = "failed"
		default:
			continue
		}
		r.At = c.Time.Unix()
		return
	}
}
