package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"trader/internal/journal"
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
}

func (s *Server) journalList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := store.JournalQuery{
		Symbol:  strings.TrimSpace(q.Get("symbol")),
		Setup:   strings.TrimSpace(q.Get("setup")),
		Outcome: strings.TrimSpace(q.Get("outcome")),
		Limit:   500,
	}
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			query.Limit = n
		}
	}
	trades, err := s.store.JournalTrades(query)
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
	saved, err := s.store.SaveJournalTrade(t)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) journalDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("geçersiz id"))
		return
	}
	if err := s.store.DeleteJournalTrade(id); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) journalSetups(w http.ResponseWriter, _ *http.Request) {
	setups, err := s.store.JournalSetups()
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
	trades, err := s.store.JournalTrades(store.JournalQuery{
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
		profile, err := s.store.PropProfile(id)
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
