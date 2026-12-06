package server

import (
	"context"
	"time"

	"trader/internal/levels"
	"trader/internal/market"
)

// The detector's levels — the previous day's and week's highs and lows and
// the Asian range — once also written into ChartGo as lines. The key levels
// draw those live on every chart now, and ChartGo draws the ICT reading
// (ict.go); the detector remains what sweep and level alerts watch, the
// London range included for the latter.

// goInterval is what the levels are measured on. It has to be intraday for a
// session range to exist at all, and fine enough that a sweep is a wick rather
// than a whole bar; 15 minutes is the coarsest that still reads honestly.
const goInterval = market.Min15

// goLookback is how much history the detector reads. A previous week plus the
// current one, with room for a market that closes at weekends.
const goLookback = 21 * 24 * time.Hour

// detect loads the candles a reading needs and runs the finder over them.
func (s *Server) detect(ctx context.Context, symbol string) ([]levels.Level, error) {
	canon, err := s.feed.Canonical(symbol)
	if err != nil || canon == "" {
		canon = symbol
	}
	now := time.Now().UTC()
	cs, err := s.feed.Candles(ctx, canon, goInterval, now.Add(-goLookback), now)
	if err != nil {
		return nil, err
	}
	return levels.Find(cs, levels.Options{Now: now, London: true})
}
