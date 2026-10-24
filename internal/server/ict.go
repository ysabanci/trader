package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"trader/internal/ict"
	"trader/internal/keylevels"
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

	// Candle ranges on the higher timeframe, built from hours on the
	// market's own clock and followed on this chart's bars.
	frame := q.Get("crt")
	if frame == "" || frame == "auto" {
		frame = ict.FrameFor(iv)
	}
	if fd := crtFrames[frame]; fd <= d {
		frame = "" // off, unknown, or not above the chart's own timeframe
	}
	crt, crtErr := []ict.Range{}, ""
	if frame != "" && len(cs) > 0 {
		from := cs[0].Time.Add(-2*crtFrames[frame] - 72*time.Hour)
		h1, herr := s.feed.Candles(ctx, canon, market.Hour1, from, at)
		if herr != nil {
			crtErr = herr.Error()
		} else {
			htf := ict.Resample(closedBy(h1, time.Hour, at), frame, keylevels.ClockFor(canon), at)
			crt = ict.FindCRT(htf, frame, cs)
		}
	}

	// SMT against the instrument's natural pair, or one named by hand.
	with, inverse := ict.Pair(canon)
	switch v := strings.TrimSpace(q.Get("smt")); v {
	case "", "auto":
	case "off":
		with = ""
	default:
		if c, cerr := s.feed.Canonical(v); cerr == nil {
			with, inverse = c, q.Get("inv") == "1"
		}
	}
	if with == canon {
		with = ""
	}
	smt, smtErr := []ict.Divergence{}, ""
	if with != "" && len(cs) > 0 {
		bs, berr := s.feed.Candles(ctx, with, iv, cs[0].Time, at)
		if berr != nil {
			smtErr = berr.Error()
		} else {
			smt = ict.FindSMT(cs, closedBy(bs, d, at), d, opts, with, inverse)
		}
	}

	writeJSON(w, http.StatusOK, struct {
		Symbol     string           `json:"symbol"`
		Interval   string           `json:"interval"`
		At         int64            `json:"at"`
		Replay     bool             `json:"replay"`
		Bars       int              `json:"bars"`
		First      int64            `json:"first"`
		Options    ict.Options      `json:"options"`
		CRT        []ict.Range      `json:"crt"`
		CRTFrame   string           `json:"crtFrame"`
		CRTError   string           `json:"crtError,omitempty"`
		SMT        []ict.Divergence `json:"smt"`
		SMTWith    string           `json:"smtWith"`
		SMTInverse bool             `json:"smtInverse"`
		SMTError   string           `json:"smtError,omitempty"`
		ict.Result
	}{canon, string(iv), at.Unix(), replay, len(cs), first, opts, crt, frame, crtErr, smt, with, inverse, smtErr, res})
}

// crtFrames are the higher timeframes a CRT can be read on.
var crtFrames = map[string]time.Duration{"1h": time.Hour, "4h": 4 * time.Hour, "1d": 24 * time.Hour}
