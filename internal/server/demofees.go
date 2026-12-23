package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"trader/internal/instrument"
	"trader/internal/prop"
	"trader/internal/store"
)

// demoFees is whose commission an account's demo trades pay, and how much.
type demoFees struct {
	// Firm and Program are the firm's; empty when nobody's is charged.
	Firm    string `json:"firm,omitempty"`
	Program string `json:"program,omitempty"`
	// Costs is what it takes, nil when that is not known.
	Costs *prop.Costs `json:"costs,omitempty"`
	// Free says the firm takes it only once the account is funded, and this
	// one is still being tested.
	Free bool `json:"free,omitempty"`
}

// charged is the cost of a class of instrument, nothing when none is taken.
func (f demoFees) charged(class instrument.Class) prop.Cost {
	if f.Costs == nil || f.Free {
		return prop.Cost{}
	}
	return f.Costs.Of(class)
}

func (s *Server) presets() []prop.Preset {
	if s.propWatch != nil {
		return s.propWatch.Presets()
	}
	return prop.Presets()
}

// demoFeesOf resolves a DemoAccount.Fees setting. The account follows the
// prop account unless it was told otherwise, so that practising costs what the
// evaluation will.
func (s *Server) demoFeesOf(ownerKey, setting string) demoFees {
	var firm, program, phase string
	switch setting {
	case store.DemoNoFees:
		return demoFees{}
	case "":
		var acct prop.Account
		if err := s.store.Pref(ownerKey, propAccountKey, &acct); err != nil {
			return demoFees{}
		}
		p, err := s.store.PropProfile(ownerKey, acct.ProfileID)
		if err != nil {
			return demoFees{}
		}
		firm, program, phase = p.Firm, p.Program, p.Phase
	default:
		firm, program, _ = strings.Cut(setting, "|")
	}
	var found *prop.Preset
	for _, p := range s.presets() {
		// Rules typed by hand name a firm at most; its first programme's costs
		// stand for it.
		if strings.EqualFold(p.Firm, firm) && (found == nil || p.Program == program) {
			found = &p
			if p.Program == program {
				break
			}
		}
	}
	if found == nil {
		return demoFees{}
	}
	return demoFees{Firm: found.Firm, Program: found.Program, Costs: found.Costs,
		Free: found.Costs != nil && found.Costs.FundedOnly && phase != prop.FundedPhase}
}

// demoFee is the demo engine's: what one lot worth value dollars costs
// ownerKey to open and close.
func (s *Server) demoFee(ownerKey, symbol string, value float64) float64 {
	acct, err := s.store.DemoAccountOf(ownerKey)
	if err != nil {
		return 0
	}
	if canon, err := s.feed.Canonical(symbol); err == nil {
		symbol = canon
	}
	return s.demoFeesOf(ownerKey, acct.Fees).charged(instrument.Infer(symbol).Class).On(value)
}

// demoSetFees chooses whose commission is charged from the next trade on. What
// is open keeps the one it was opened with.
func (s *Server) demoSetFees(w http.ResponseWriter, r *http.Request) {
	if !s.demoReady(w) {
		return
	}
	var req struct {
		Fees string `json:"fees"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	ownerKey := owner(r)
	if req.Fees != "" && req.Fees != store.DemoNoFees && s.demoFeesOf(ownerKey, req.Fees).Firm == "" {
		writeErr(w, http.StatusBadRequest, errors.New("bu firma listede yok"))
		return
	}
	if err := s.store.SetDemoFees(ownerKey, req.Fees); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, s.demoFeesOf(ownerKey, req.Fees))
}
