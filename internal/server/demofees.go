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

// demoFeesOf resolves a demo's Fees setting. One held to a firm's rules pays
// that firm's commission, and a free one the prop account's, unless it was
// told otherwise: practising then costs what the evaluation will.
func (s *Server) demoFeesOf(a store.DemoAccount) demoFees {
	var firm, program, phase string
	switch {
	case a.Fees == store.DemoNoFees:
		return demoFees{}
	case a.Fees == "" && a.Rules != nil:
		firm, program, phase = a.Rules.Firm, a.Rules.Program, a.Rules.Phase
	case a.Fees == "":
		var acct prop.Account
		if err := s.store.Pref(a.Owner, propAccountKey, &acct); err != nil {
			return demoFees{}
		}
		p, err := s.store.PropProfile(a.Owner, acct.ProfileID)
		if err != nil {
			return demoFees{}
		}
		firm, program, phase = p.Firm, p.Program, p.Phase
	default:
		firm, program, _ = strings.Cut(a.Fees, "|")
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
func (s *Server) demoFee(ownerKey string, demoID int64, symbol string, value float64) float64 {
	acct, err := s.store.Demo(ownerKey, demoID)
	if err != nil {
		return 0
	}
	if canon, err := s.feed.Canonical(symbol); err == nil {
		symbol = canon
	}
	return s.demoFeesOf(acct).charged(instrument.Infer(symbol).Class).On(value)
}

// demoSetFees chooses whose commission is charged from the next trade on. What
// is open keeps the one it was opened with.
func (s *Server) demoSetFees(w http.ResponseWriter, r *http.Request) {
	if !s.demoReady(w) {
		return
	}
	var req struct {
		Demo int64  `json:"demo"` // 0 is the one being looked at
		Fees string `json:"fees"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	acct, err := s.store.DemoAccountOf(owner(r))
	if req.Demo != 0 {
		acct, err = s.store.Demo(owner(r), req.Demo)
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	acct.Fees = req.Fees
	fees := s.demoFeesOf(acct)
	if req.Fees != "" && req.Fees != store.DemoNoFees && fees.Firm == "" {
		writeErr(w, http.StatusBadRequest, errors.New("bu firma listede yok"))
		return
	}
	if err := s.store.SetDemoFees(acct.Owner, acct.ID, req.Fees); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, fees)
}
