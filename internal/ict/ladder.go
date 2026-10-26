package ict

import (
	"time"

	"trader/internal/market"
)

// Ladder is a chart's place in the timeframe fractal an ICT reading climbs:
// the chart's own timeframe is where an entry is timed, the one above it is
// where the setup forms, and the one above that sets the direction. The same
// object means a different thing on each rung — an MSS on the daily turns the
// bias, on the hour it confirms a setup, on five minutes it is a trigger — so
// what a reading shows is decided by the rung it was found on, not by its name.
type Ladder struct {
	Chart string `json:"chart"`
	Setup string `json:"setup"` // empty when nothing sits above the chart
	Bias  string `json:"bias"`
}

// LadderFor is the pairing the community converged on (TTrades' fractal model
// and the tables built after it): 1m→15m→D, 5m→1h→D, 15m→4h→D, 1h→D→W,
// 4h→W→M. Thirty minutes is read as fifteen, the daily chart as the
// four-hour, and the weekly has only the month above it.
func LadderFor(iv market.Interval) Ladder {
	l := Ladder{Chart: string(iv)}
	switch iv {
	case market.Sec1, market.Min1:
		l.Setup, l.Bias = "15m", "1d"
	case market.Min5:
		l.Setup, l.Bias = "1h", "1d"
	case market.Min15, market.Min30:
		l.Setup, l.Bias = "4h", "1d"
	case market.Hour1:
		l.Setup, l.Bias = "1d", "1w"
	case market.Hour4, market.Day1:
		l.Setup, l.Bias = "1w", "1M"
	case market.Week1:
		l.Setup = "1M"
	}
	return l
}

// frames are the higher timeframes a reading can be built on, with a nominal
// length. A month counts as thirty days and a week as seven: the length only
// orders frames and sizes how much history to load, never where a candle
// starts.
var frames = map[string]time.Duration{
	"15m": 15 * time.Minute,
	"1h":  time.Hour,
	"4h":  4 * time.Hour,
	"1d":  24 * time.Hour,
	"1w":  7 * 24 * time.Hour,
	"1M":  30 * 24 * time.Hour,
}

// FrameDuration is a frame's nominal length, zero for one not known.
func FrameDuration(frame string) time.Duration { return frames[frame] }
