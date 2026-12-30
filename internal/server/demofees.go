package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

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
	// Swap is what the firm says of positions held overnight, and Rates what a
	// night takes from one, by the broker's name of the instrument or its class
	// (prop.SwapRates): none on an account free of it (SwapFree).
	Swap     *prop.SwapPolicy         `json:"swap,omitempty"`
	SwapFree bool                     `json:"swapFree,omitempty"`
	Rates    map[string]prop.SwapRate `json:"rates,omitempty"`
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
	f := demoFees{Firm: found.Firm, Program: found.Program, Costs: found.Costs,
		Free: found.Costs != nil && found.Costs.FundedOnly && phase != prop.FundedPhase, Swap: found.Swap}
	f.SwapFree = a.SwapFree && f.Swap != nil && f.Swap.SellsFree
	if !f.SwapFree {
		f.Rates = prop.SwapRates(found.Firm)
	}
	return f
}

// demoSwap is the demo engine's: what a night takes from one lot of p, below 0,
// or gives it, on the firm's terms as it opens.
func (s *Server) demoSwap(p store.DemoPosition) float64 {
	acct, err := s.store.Demo(p.Owner, p.DemoID)
	if err != nil {
		return 0
	}
	symbol := p.Symbol
	if canon, err := s.feed.Canonical(symbol); err == nil {
		symbol = canon
	}
	r, _ := prop.SwapRateIn(s.demoFeesOf(acct).Rates, symbol)
	return r.Lot(p.Side, p.Entry, p.Contract, p.Rate)
}

// demoNight is the next turn of the broker's day, and how many nights it charges
// each class for, by the names prop.Listed has for them.
type demoNight struct {
	At     time.Time      `json:"at"`
	Counts map[string]int `json:"counts"`
}

func nextNight(now time.Time) demoNight {
	at, _ := prop.NextNight(instrument.ClassCrypto, now)
	out := demoNight{At: at.UTC(), Counts: map[string]int{}}
	for name, class := range map[string]instrument.Class{"forex": instrument.ClassForex, "metals": instrument.ClassMetal,
		"energy": instrument.ClassEnergy, "indices": instrument.ClassIndex, "crypto": instrument.ClassCrypto} {
		if on, n := prop.NextNight(class, now); on.Equal(at) {
			out.Counts[name] = n
		}
	}
	return out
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
		// SwapFree puts it on the firm's account without swap; absent, it stays.
		SwapFree *bool `json:"swapFree"`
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
	if req.SwapFree != nil {
		acct.SwapFree = *req.SwapFree
	}
	fees := s.demoFeesOf(acct)
	if req.Fees != "" && req.Fees != store.DemoNoFees && fees.Firm == "" {
		writeErr(w, http.StatusBadRequest, errors.New("bu firma listede yok"))
		return
	}
	err = s.store.SetDemoFees(acct.Owner, acct.ID, req.Fees)
	if err == nil && req.SwapFree != nil {
		err = s.store.SetDemoSwapFree(acct.Owner, acct.ID, *req.SwapFree)
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, fees)
}
