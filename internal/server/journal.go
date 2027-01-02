package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"trader/internal/journal"
	"trader/internal/market"
	"trader/internal/prop"
	"trader/internal/store"
)

// routeJournal registers the replay-journal endpoints.
func (s *Server) routeJournal(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/journal", s.journalList)
	mux.HandleFunc("POST /api/journal", s.journalSave)
	mux.HandleFunc("DELETE /api/journal/{id}", s.journalDelete)
	mux.HandleFunc("GET /api/journal/summary", s.journalSummary)
	mux.HandleFunc("GET /api/journal/setups", s.journalSetups)
	mux.HandleFunc("GET /api/journal/markers", s.journalMarkers)
	mux.HandleFunc("POST /api/journal/resolve", s.journalResolve)
}

type resolveRequest struct {
	Symbol      string          `json:"symbol"`
	Interval    market.Interval `json:"interval"`
	Side        string          `json:"side"`
	EntryTime   time.Time       `json:"entryTime"`
	EntryPrice  float64         `json:"entryPrice"`
	StopPrice   float64         `json:"stopPrice"`
	TargetPrice float64         `json:"targetPrice"`
}

// journalResolve plays a planned trade forward over real candles and reports
// what the market did to it: which level was reached first, when, and how far
// the trade went against itself on the way.
//
// This is work the panel should not ask a person to do. The candles are already
// here, and a remembered exit price is a guess where a scanned one is a fact.
func (s *Server) journalResolve(w http.ResponseWriter, r *http.Request) {
	var req resolveRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	if req.Symbol == "" || req.EntryTime.IsZero() || req.EntryPrice <= 0 || req.StopPrice <= 0 {
		writeErr(w, http.StatusBadRequest,
			errors.New("sembol, giriş zamanı, giriş fiyatı ve stop gerekli"))
		return
	}
	if req.Interval == "" {
		req.Interval = market.Min15
	}
	plan := journal.Plan{
		Side: req.Side, EntryTime: req.EntryTime, EntryPrice: req.EntryPrice,
		StopPrice: req.StopPrice, TargetPrice: req.TargetPrice,
	}

	ctx, cancel := context.WithTimeout(r.Context(), handlerTimeout)
	defer cancel()

	// Forward only, and no further than now: a trade cannot be resolved by bars
	// that have not printed.
	end := time.Now().UTC()
	if !req.EntryTime.Before(end) {
		writeErr(w, http.StatusBadRequest, errors.New("giriş zamanı gelecekte olamaz"))
		return
	}
	if err := checkWindow(req.Interval, req.EntryTime, end); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	cs, err := s.feed.Candles(ctx, req.Symbol, req.Interval, req.EntryTime, end)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	res := journal.Resolve(cs, plan, req.Interval)

	if res.Ambiguous {
		res = s.refine(ctx, req, plan, res)
	}
	writeJSON(w, http.StatusOK, res)
}

// refine re-reads the one bar that held both levels at the finest timeframe the
// provider serves, which is the only honest way to say which was reached first.
// When even that bar is ambiguous the pessimistic reading stands.
func (s *Server) refine(ctx context.Context, req resolveRequest, plan journal.Plan, coarse journal.Resolution) journal.Resolution {
	p, _, err := s.feed.Reg.Resolve(req.Symbol)
	if err != nil {
		return coarse
	}
	iv := req.Interval
	for {
		finer := journal.FinerInterval(iv, p.Intervals())
		if finer == "" {
			return coarse
		}
		iv = finer

		// Only the ambiguous bar's own span needs a closer look.
		start := coarse.AmbiguousAt
		cs, err := s.feed.Candles(ctx, req.Symbol, iv, start, start.Add(req.Interval.Duration()))
		if err != nil || len(cs) == 0 {
			return coarse
		}
		// The plan is replayed from the ambiguous bar rather than the entry: the
		// earlier bars already had their say and only this one is in doubt.
		inner := plan
		inner.EntryTime = start
		fine := journal.Resolve(cs, inner, iv)
		if fine.Outcome == journal.OutcomeOpen {
			return coarse
		}
		// Excursions measured over one bar would understate the whole trade.
		fine.MAEPrice, fine.MFEPrice = coarse.MAEPrice, coarse.MFEPrice
		fine.Bars = coarse.Bars
		if !fine.Ambiguous {
			return fine
		}
		coarse = fine
	}
}

func (s *Server) journalList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := store.JournalQuery{
		Symbol:  strings.TrimSpace(q.Get("symbol")),
		Setup:   strings.TrimSpace(q.Get("setup")),
		Outcome: strings.TrimSpace(q.Get("outcome")),
	}
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			query.Limit = n
		}
	}
	var trades []journal.Trade
	var err error
	if query == (store.JournalQuery{}) {
		trades, err = s.store.BookTrades(owner(r)) // all of them: balances are made of it
	} else {
		trades, err = s.store.JournalTrades(owner(r), query)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, trades)
}

func (s *Server) journalSave(w http.ResponseWriter, r *http.Request) {
	var t journal.Trade
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&t); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	t.Symbol = strings.TrimSpace(t.Symbol)
	t.Setup = strings.TrimSpace(t.Setup)
	t.Source, t.Gone, t.Taken = "", "", 0 // the store's to say
	if t.ID != 0 {
		// A demo trade's prices and times are what the demo account dealt
		// at, and its balance was booked from them: only the notes are the
		// trader's to change.
		if was, err := s.store.JournalTrade(owner(r), t.ID); err == nil && was.Source == store.SourceDemo {
			was.Setup, was.Note, was.Interval, was.RiskPct = t.Setup, t.Note, t.Interval, t.RiskPct
			was.SessionTag, was.Bias, was.Overnight, was.RulesOK, was.Emotion = t.SessionTag, t.Bias, t.Overnight, t.RulesOK, t.Emotion
			was.Lesson, was.Shot = t.Lesson, t.Shot
			// The excursions the demo account measured stay; a trade it
			// closed before it measured them takes the trader's.
			if was.MAEPrice == 0 || was.MFEPrice == 0 {
				was.MAEPrice, was.MFEPrice = t.MAEPrice, t.MFEPrice
			}
			was.MFER = t.MFER
			t = was
		}
	}
	saved, err := s.store.SaveJournalTrade(owner(r), t)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.journalChanged(owner(r))
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) journalDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("geçersiz id"))
		return
	}
	if err := s.store.DeleteJournalTrade(owner(r), id); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	s.journalChanged(owner(r))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) journalSetups(w http.ResponseWriter, r *http.Request) {
	setups, err := s.store.JournalSetups(owner(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, setups)
}

// journalSummary scores the journal, and — when a firm profile is named — runs
// the recorded trades through the same rule engine a simulation goes through.
// The question a discretionary trader actually has is not whether the method is
// profitable but whether trading it would have kept the account.
func (s *Server) journalSummary(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	trades, err := s.store.JournalTrades(owner(r), store.JournalQuery{
		Symbol: strings.TrimSpace(q.Get("symbol")),
		Setup:  strings.TrimSpace(q.Get("setup")),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	resp := struct {
		Summary journal.Summary `json:"summary"`
		Prop    *prop.Report    `json:"prop"`
	}{Summary: journal.Summarise(trades)}

	if v := q.Get("propProfileId"); v != "" && v != "0" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("geçersiz profil id"))
			return
		}
		profile, err := s.store.PropProfile(owner(r), id)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		risk := 1.0
		if v := q.Get("riskPct"); v != "" {
			if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
				risk = f
			}
		}
		points, entries := journal.Curve(trades, profile.InitialBalance, risk)
		pp := make([]prop.Point, len(points))
		for i, p := range points {
			pp[i] = prop.Point{Time: p.Time, Equity: p.Equity, Balance: p.Balance}
		}
		pe := make([]prop.Entry, len(entries))
		for i, t := range entries {
			pe[i] = prop.Entry{Time: t}
		}
		report, err := prop.Evaluate(profile, pp, pe)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		resp.Prop = report
	}

	writeJSON(w, http.StatusOK, resp)
}

// tradeMarker is one trade as the chart marks it: an arrow at its entry and,
// once closed, a mark at its exit.
type tradeMarker struct {
	ID         int64     `json:"id"`
	Side       string    `json:"side"`
	EntryTime  time.Time `json:"entryTime"`
	EntryPrice float64   `json:"entryPrice"`
	ExitTime   time.Time `json:"exitTime,omitzero"`
	ExitPrice  float64   `json:"exitPrice,omitempty"`
	Lots       float64   `json:"lots,omitempty"`
	Outcome    string    `json:"outcome,omitempty"`
	Source     string    `json:"source,omitempty"`
	Account    string    `json:"account,omitempty"`
	PnL        *float64  `json:"pnl,omitempty"`
	// R is the result in risk units, given only for a closed trade with a
	// stop: without one there is no unit to count it in.
	R *float64 `json:"r,omitempty"`
}

// markerLimit bounds how many trades one chart is sent: years of a busy
// symbol would bury the bars under arrows anyway.
const markerLimit = 2000

// journalMarkers lists the account's trades on one chart symbol, for the
// arrows the chart draws at their entries and exits. The journal keeps a
// symbol as typed ("XAUUSD"); each is matched by the name the chart opens it
// under, the way the prices on the page are. The demo account's closed trades
// are in the journal too; the backtest book's replayed trades are not shown.
func (s *Server) journalMarkers(w http.ResponseWriter, r *http.Request) {
	sym := strings.TrimSpace(r.URL.Query().Get("symbol"))
	if sym == "" {
		writeErr(w, http.StatusBadRequest, errors.New("sembol gerekli"))
		return
	}
	if canon, err := s.feed.Canonical(sym); err == nil {
		sym = canon
	}
	trades, err := s.store.JournalTrades(owner(r), store.JournalQuery{Limit: markerLimit})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	canonical := map[string]string{}
	out := []tradeMarker{}
	for _, t := range trades {
		if t.Book == journal.BookBacktest || t.EntryTime.IsZero() || !(t.EntryPrice > 0) {
			continue // a replayed trade was never taken; one without prices has nowhere to go
		}
		c, ok := canonical[t.Symbol]
		if !ok {
			c = t.Symbol
			if v, err := s.feed.Canonical(t.Symbol); err == nil {
				c = v
			}
			canonical[t.Symbol] = c
		}
		if c != sym {
			continue
		}
		m := tradeMarker{ID: t.ID, Side: t.Side, EntryTime: t.EntryTime, EntryPrice: t.EntryPrice,
			Lots: t.Lots, Outcome: t.Outcome, Source: t.Source, Account: t.Account, PnL: t.PnL}
		// Closed as the journal counts it: an exit typed in without an outcome
		// leaves the trade open there, and so here.
		if t.Closed() && !t.ExitTime.IsZero() {
			m.ExitTime, m.ExitPrice = t.ExitTime, t.ExitPrice
			if r, ok := t.Result(); ok {
				m.R = &r
			}
		}
		out = append(out, m)
	}
	writeJSON(w, http.StatusOK, out)
}
