package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"trader/internal/ict"
	"trader/internal/market"
)

// ictBars is how much of a series the ICT reading covers. Enough that the
// gaps and pools still open today are found where they formed; not so much
// that a minute chart drags a year of bars through the detector on every
// close. Older objects are, almost without exception, long filled or taken.
const ictBars = 2000

// routeICT registers ChartGo's ICT reading.
func (s *Server) routeICT(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/ict", s.ictReading)
}

// ictReading finds fair value gaps, liquidity, sweeps and breaks of structure
// on a symbol's timeframe — now, or with `at` (Unix seconds) at a moment being
// replayed. Only closed bars are read: an object found on a bar still forming
// is one the next tick can take back.
func (s *Server) ictReading(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	symbol := strings.TrimSpace(q.Get("symbol"))
	if symbol == "" {
		writeErr(w, http.StatusBadRequest, errors.New("symbol gerekli"))
		return
	}
	iv := market.Interval(q.Get("interval"))
	if !iv.Valid() {
		writeErr(w, http.StatusBadRequest, errors.New("geçersiz periyot"))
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
		if t := time.Unix(sec, 0).UTC(); t.Before(now) {
			at, replay = t, true
		}
	}
	num := func(k string) float64 {
		v, _ := strconv.ParseFloat(q.Get(k), 64)
		return v
	}
	opts := ict.Options{
		Swing:       int(num("swing")),
		EqualATR:    num("eq"),
		MinGapATR:   num("gap"),
		DisplaceATR: num("disp"),
	}.Clamp()

	ctx, cancel := context.WithTimeout(r.Context(), handlerTimeout)
	defer cancel()

	// Markets close at night and at weekends, so the window asked for is wider
	// than the bars wanted; a century of weekly bars is not.
	d := iv.Duration()
	span := min(time.Duration(float64(d)*ictBars*1.6), 15*365*24*time.Hour)
	cs, err := s.feed.Candles(ctx, canon, iv, at.Add(-span), at)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	cs = closedBy(cs, d, at)
	if len(cs) > ictBars {
		cs = cs[len(cs)-ictBars:]
	}

	res := ict.Find(cs, d, opts)
	var first int64
	if len(cs) > 0 {
		first = cs[0].Time.Unix()
	}
	writeJSON(w, http.StatusOK, struct {
		Symbol   string      `json:"symbol"`
		Interval string      `json:"interval"`
		At       int64       `json:"at"`
		Replay   bool        `json:"replay"`
		Bars     int         `json:"bars"`
		First    int64       `json:"first"`
		Options  ict.Options `json:"options"`
		ict.Result
	}{canon, string(iv), at.Unix(), replay, len(cs), first, opts, res})
}
