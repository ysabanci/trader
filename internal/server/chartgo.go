package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"trader/internal/levels"
	"trader/internal/market"
	"trader/internal/store"
)

// GoSpace is the drawing space the detector owns. Keeping it out of the empty
// space — the chart a person draws on — is the whole point: the two are meant
// to be compared, which is only possible while neither is editing the other.
const GoSpace = "go"

// goInterval is what the levels are measured on. It has to be intraday for a
// session range to exist at all, and fine enough that a sweep is a wick rather
// than a whole bar; 15 minutes is the coarsest that still reads honestly.
const goInterval = market.Min15

// goLookback is how much history the detector reads. A previous week plus the
// current one, with room for a market that closes at weekends.
const goLookback = 21 * 24 * time.Hour

// routeChartGo registers the detector's endpoints.
func (s *Server) routeChartGo(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/chartgo/levels", s.goLevels)
	mux.HandleFunc("POST /api/chartgo/build", s.goBuild)
}

// goLevels reports what the detector reads on a symbol right now, without
// writing anything. It is the honest way to look before committing: the same
// computation the build uses, so what is previewed is what gets stored.
func (s *Server) goLevels(w http.ResponseWriter, r *http.Request) {
	symbol := strings.TrimSpace(r.URL.Query().Get("symbol"))
	if symbol == "" {
		writeErr(w, http.StatusBadRequest, errors.New("symbol gerekli"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), handlerTimeout)
	defer cancel()

	found, canon, err := s.detect(ctx, symbol, r.URL.Query().Get("at"))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"symbol":   canon,
		"interval": string(goInterval),
		"levels":   found,
	})
}

// goBuild writes the detected levels into the detector's own drawing space,
// replacing whatever it put there last time.
//
// Replacing rather than adding is deliberate. These are not annotations that
// accumulate; they are one reading of one moment, and yesterday's previous-day
// high left lying around next to today's is not history, it is clutter that
// looks like analysis.
func (s *Server) goBuild(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Symbol string `json:"symbol"`
		At     string `json:"at"`
	}
	if err := decode(w, r, &req, 1<<16); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	req.Symbol = strings.TrimSpace(req.Symbol)
	if req.Symbol == "" {
		writeErr(w, http.StatusBadRequest, errors.New("symbol gerekli"))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), handlerTimeout)
	defer cancel()

	found, canon, err := s.detect(ctx, req.Symbol, req.At)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}

	who := owner(r)
	if _, err := s.store.ClearSpace(who, GoSpace, canon); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	for _, l := range found {
		d, err := levelDrawing(canon, l)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if err := s.store.PutDrawing(who, GoSpace, d); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"symbol":   canon,
		"interval": string(goInterval),
		"written":  len(found),
		"levels":   found,
	})
}

// detect loads the candles a reading needs and runs the finder over them.
func (s *Server) detect(ctx context.Context, symbol, at string) ([]levels.Level, string, error) {
	canon, err := s.feed.Canonical(symbol)
	if err != nil || canon == "" {
		canon = symbol
	}

	now := time.Now().UTC()
	if at != "" {
		// A stated moment is what makes this usable on a chart being replayed:
		// the reading is of that moment, not of the latest bar downloaded.
		parsed, perr := time.Parse(time.RFC3339, at)
		if perr != nil {
			return nil, canon, fmt.Errorf("geçersiz an: %w", perr)
		}
		now = parsed.UTC()
	}

	cs, err := s.feed.Candles(ctx, canon, goInterval, now.Add(-goLookback), now)
	if err != nil {
		return nil, canon, err
	}
	found, err := levels.Find(cs, levels.Options{Now: now})
	if err != nil {
		return nil, canon, err
	}
	return found, canon, nil
}

/* ── turning a level into a drawing ─────────────────────────────────────── */

// levelColour keeps the reading legible at a glance without competing with the
// candles. The hues are desaturated on purpose: these lines are the furniture
// analysis is done against, not the analysis, and a chart whose furniture is
// louder than its price action is harder to read, not easier.
//
// A swept level goes grey rather than disappearing — that it was taken is
// information, and often the most useful thing on the chart.
func levelColour(k levels.Kind, swept bool) string {
	if swept {
		return "#8b98a8"
	}
	switch k {
	case levels.PrevDayHigh, levels.PrevWeekHigh, levels.AsiaHigh:
		return "#c07f7c"
	case levels.PrevDayLow, levels.PrevWeekLow, levels.AsiaLow:
		return "#6fa39c"
	default:
		return "#8194b3"
	}
}

// levelDrawing renders one level as a line starting where the level became
// known, so the chart shows when it came into existence rather than implying it
// was always there.
func levelDrawing(symbol string, l levels.Level) (store.Drawing, error) {
	body := map[string]any{
		"points": []map[string]any{
			{"time": l.From.Unix(), "price": l.Price},
		},
		"style": map[string]any{
			"color": levelColour(l.Kind, l.Swept != nil),
			"width": 1,
			"dash":  dashFor(l.Kind),
			"text":  l.Label,
			// Already taken: still drawn, but stepped back so what is still
			// standing is what the eye lands on first.
			"faded": l.Swept != nil,
		},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return store.Drawing{}, err
	}
	return store.Drawing{
		// Stable per level kind and symbol: rebuilding overwrites the previous
		// reading instead of stacking a new copy beside it.
		ID:     "go:" + symbol + ":" + string(l.Kind),
		Symbol: symbol,
		// Empty means every timeframe. A previous day's high is the same price
		// whether you are looking at a minute chart or a daily one, so pinning
		// it to the timeframe it was measured on would hide it the moment you
		// changed the one you are reading.
		Interval: "",
		Tool:     "levelLine",
		Data:     raw,
	}, nil
}

// dashFor separates the levels that mark resting liquidity from the ones that
// are only a reference to measure against. A solid hairline is something to
// watch; a dotted one is something to measure from.
func dashFor(k levels.Kind) []int {
	if levels.Sweepable(k) {
		return nil
	}
	return []int{2, 4}
}
