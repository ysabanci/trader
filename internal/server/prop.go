package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"trader/internal/backtest"
	"trader/internal/prop"
)

// routeProp registers the prop firm profile endpoints.
func (s *Server) routeProp(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/prop/presets", s.propPresets)
	mux.HandleFunc("GET /api/prop/zones", s.propZones)
	mux.HandleFunc("GET /api/prop/profiles", s.propList)
	mux.HandleFunc("POST /api/prop/profiles", s.propSave)
	mux.HandleFunc("DELETE /api/prop/profiles/{id}", s.propDelete)
}

// propPresets returns the transcribed firm rule sets. They are templates: the
// panel copies one into the form and the user saves their own.
func (s *Server) propPresets(w http.ResponseWriter, _ *http.Request) {
	if s.propWatch != nil {
		writeJSON(w, http.StatusOK, s.propWatch.Presets())
		return
	}
	writeJSON(w, http.StatusOK, prop.Presets())
}

// propZones lists the reset time zones worth offering. A free-text field would
// let a typo through and time.LoadLocation would only complain at evaluation.
func (s *Server) propZones(w http.ResponseWriter, _ *http.Request) {
	type zone struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	}
	zones := []zone{
		{"Europe/Prague", "Prag (CE(S)T) — FTMO"},
		{"Europe/Berlin", "Berlin (CET/CEST) — Finotive"},
		{"Europe/London", "Londra"},
		{"Europe/Istanbul", "İstanbul (TSİ)"},
		{"America/New_York", "New York (ET)"},
		{"America/Chicago", "Chicago (CT)"},
		{"Asia/Tokyo", "Tokyo"},
		{"Australia/Sydney", "Sidney"},
		{"UTC", "UTC"},
	}
	out := make([]zone, 0, len(zones))
	for _, z := range zones {
		// Only offer what this binary can actually resolve, so a zone cannot be
		// chosen in the form and then fail when a report is run.
		if _, err := time.LoadLocation(z.ID); err == nil {
			out = append(out, z)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) propList(w http.ResponseWriter, r *http.Request) {
	profiles, err := s.store.PropProfiles(owner(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, profiles)
}

func (s *Server) propSave(w http.ResponseWriter, r *http.Request) {
	var p prop.Profile
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&p); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	p.Name = strings.TrimSpace(p.Name)
	saved, err := s.store.SaveProp(owner(r), p)
	if err != nil {
		// Validation failures and a taken name are both the caller's to fix.
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) propDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("geçersiz id"))
		return
	}
	if err := s.store.DeleteProp(owner(r), id); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

/* ── evaluating a simulation against a profile ──────────────────────────── */

// propReport turns a finished backtest into the account observations the rule
// engine reads. The equity curve is the account's history; the trades say which
// days a position was opened, which is what a minimum-trading-day rule counts.
func propReport(p prop.Profile, res *backtest.Result) (*prop.Report, error) {
	points := make([]prop.Point, 0, len(res.Equity))
	for _, e := range res.Equity {
		points = append(points, prop.Point{Time: e.Time, Equity: e.Equity, Balance: e.Balance})
	}
	entries := make([]prop.Entry, 0, len(res.Trades))
	for _, t := range res.Trades {
		entries = append(entries, prop.Entry{Time: t.EntryTime})
	}
	return prop.Evaluate(p, points, entries)
}
