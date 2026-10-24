package server

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"trader/internal/keylevels"
	"trader/internal/market"
)

// The windows the chart's key levels are read over. Hourly bars carry the
// periods: twenty months back, so the monthly statistics have their twenty
// samples, and inside Yahoo's 730-day hourly limit. Quarter-hour bars carry the
// killzones: twenty sessions of an FX pair take four weeks, and Yahoo keeps
// sixty days of them.
const (
	klHourlyLookback  = 680 * 24 * time.Hour
	klQuarterLookback = 35 * 24 * time.Hour
)

// routeKeyLevels registers the chart's key levels and session table.
func (s *Server) routeKeyLevels(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/keylevels", s.keyLevels)
}

// keyLevels reads the period opens, the previous periods' extremes and the
// killzone statistics for a symbol, now or — with `at`, in Unix seconds — at a
// moment being replayed.
func (s *Server) keyLevels(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	symbol := strings.TrimSpace(q.Get("symbol"))
	if symbol == "" {
		writeErr(w, http.StatusBadRequest, errors.New("symbol gerekli"))
		return
	}
	canon, err := s.feed.Canonical(symbol)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	now := time.Now().UTC()
	at, replay := now, false
	if v := q.Get("at"); v != "" {
		sec, perr := strconv.ParseInt(v, 10, 64)
		if perr != nil {
			writeErr(w, http.StatusBadRequest, errors.New("geçersiz an"))
			return
		}
		// A moment at or past now is the present, whatever the page's clock
		// thought; only a moment behind it is a replay.
		if t := time.Unix(sec, 0).UTC(); t.Before(now) {
			at, replay = t, true
		}
	}
	n := keylevels.DefaultN
	if v := q.Get("n"); v != "" {
		if k, perr := strconv.Atoi(v); perr == nil {
			n = min(max(k, 5), 60)
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), handlerTimeout)
	defer cancel()

	hourly, err := s.feed.Candles(ctx, canon, market.Hour1, at.Add(-klHourlyLookback), at)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	// Without the killzone bars the periods still stand; the table says it has
	// nothing rather than the whole reading failing.
	quarter, err := s.feed.Candles(ctx, canon, market.Min15, at.Add(-klQuarterLookback), at)
	if err != nil {
		log.Printf("keylevels: %s 15m alınamadı: %v", canon, err)
		quarter = nil
	}
	// Live, the bar still forming is the present and belongs in the reading. In
	// replay it reaches past the moment being replayed — a day's high taken
	// forty minutes "early" is exactly the spoiler replay exists to avoid — so
	// only bars that had closed by then are kept.
	if replay {
		hourly = closedBy(hourly, time.Hour, at)
		quarter = closedBy(quarter, 15*time.Minute, at)
	}

	res := keylevels.Compute(hourly, quarter, keylevels.Options{
		At: at, Clock: keylevels.ClockFor(canon), N: n,
	})
	writeJSON(w, http.StatusOK, struct {
		Symbol string `json:"symbol"`
		Replay bool   `json:"replay"`
		keylevels.Result
	}{canon, replay, res})
}

// closedBy drops the bars that had not closed by at. The series is ascending,
// so only its end can need trimming.
func closedBy(cs []market.Candle, d time.Duration, at time.Time) []market.Candle {
	i := len(cs)
	for i > 0 && cs[i-1].Time.Add(d).After(at) {
		i--
	}
	return cs[:i]
}
