package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"trader/internal/market"
	"trader/internal/store"
)

// dayStep is how far apart the points of a demo's day are, its candles' length.
const dayStep = 5 * time.Minute

// demoDay is GET /api/demo/day: what the demo looked at was worth through today, from
// midnight in Istanbul or from when it was started. A demo's worth is not kept as it
// goes, so what was open is weighed again by the candles of the time.
func (s *Server) demoDay(w http.ResponseWriter, r *http.Request) {
	if !s.demoReady(w) {
		return
	}
	ownerKey := owner(r)
	acct, err := s.store.DemoAccountOf(ownerKey)
	if errors.Is(err, store.ErrNoDemo) {
		writeJSON(w, http.StatusOK, map[string]any{"points": [][2]float64{}})
		return
	}
	var closed, open []store.DemoPosition
	var paid map[int64][]store.DemoPayout
	if err == nil {
		closed, err = s.store.DemoTradesOf(acct.ID)
	}
	if err == nil {
		open, err = s.store.DemoOpen(ownerKey)
	}
	if err == nil {
		paid, err = s.store.DemoPayouts(ownerKey)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	now := time.Now()
	y, m, d := now.In(botZone).Date()
	from := time.Date(y, m, d, 0, 0, 0, 0, botZone)
	if acct.Created.After(from) {
		from = acct.Created
	}
	var trades []store.DemoPosition
	for _, p := range append(closed, open...) {
		if p.DemoID == acct.ID && (p.ExitTime == nil || p.ExitTime.After(from)) {
			trades = append(trades, p)
		}
	}
	payouts := slices.DeleteFunc(paid[acct.ID], func(p store.DemoPayout) bool { return !p.At.After(from) })
	ctx, cancel := context.WithTimeout(r.Context(), handlerTimeout)
	defer cancel()
	bars := map[string][]market.Candle{}
	for _, p := range trades {
		if _, asked := bars[p.Symbol]; asked {
			continue
		}
		// Back over a weekend: at midnight a shut market stands at its last price.
		cs, err := s.AlertBars(ctx, p.Symbol, market.Min5, from.Add(-4*24*time.Hour), now)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		bars[p.Symbol] = cs
	}
	writeJSON(w, http.StatusOK, map[string]any{"points": dayWorth(acct.Balance, trades, payouts, bars, from, now)})
}

// dayWorth is what an account whose balance is balance now was worth every dayStep from
// from to now, in Unix milliseconds and dollars: what it came in with, what trades made
// as they closed, and what they stood at while they were open, at the close of the last
// bar before each moment. trades are those that were open at from or since, and payouts
// what was taken out of it since.
func dayWorth(balance float64, trades []store.DemoPosition, payouts []store.DemoPayout, bars map[string][]market.Candle, from, now time.Time) [][2]float64 {
	// part is what a trade has booked by closing some of its lots, all of it at the
	// last one's moment.
	part := func(p store.DemoPosition) (float64, time.Time) { return p.Realized, p.Parted }
	came := balance
	for _, p := range trades {
		if p.ExitTime != nil {
			came -= p.PnL
		} else if made, at := part(p); made != 0 && at.After(from) {
			came -= made
		}
	}
	for _, p := range payouts {
		came += p.Amount
	}
	next := make([]int, len(trades)) // the first bar of each trade's symbol not over yet
	out := make([][2]float64, 0, int(now.Sub(from)/dayStep)+1)
	for t := from; !t.After(now); t = t.Add(dayStep) {
		worth := came
		for _, p := range payouts {
			if !p.At.After(t) {
				worth -= p.Amount
			}
		}
		for i, p := range trades {
			if p.EntryTime.After(t) {
				continue
			}
			if p.ExitTime != nil && !p.ExitTime.After(t) {
				worth += p.PnL
				continue
			}
			if made, at := part(p); made != 0 && p.ExitTime == nil && at.After(from) && !at.After(t) {
				worth += made
			}
			cs := bars[p.Symbol]
			for next[i] < len(cs) && !cs[next[i]].Time.Add(dayStep).After(t) {
				next[i]++
			}
			price := p.Entry
			if k := next[i] - 1; k >= 0 && cs[k].Time.Add(dayStep).After(p.EntryTime) {
				price = cs[k].Close
			}
			worth += p.PnLAt(price, t)
		}
		out = append(out, [2]float64{float64(t.UnixMilli()), round2(worth)})
	}
	return out
}
