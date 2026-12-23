package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"trader/internal/demo"
	"trader/internal/instrument"
	"trader/internal/live"
	"trader/internal/notify"
	"trader/internal/store"
)

// demoStart is the balance a demo account opens with.
const demoStart = 100000

// SetDemo attaches the demo engine and tells it where its messages go: the
// owner's pages always, and Telegram where the owner reads it (Tell).
func (s *Server) SetDemo(e *demo.Engine) {
	s.demo = e
	e.Charge(s.demoFee)
	e.Tell(func(ownerKey, text string) {
		s.Tell(ownerKey, notify.KindDemo, text)
	}, func(ownerKey string, data map[string]any) {
		// A fill or a close opens or ends a symbol's need to stream, and
		// changes the journal.
		s.liveSymbolsChanged(ownerKey)
		if s.hub != nil {
			s.hub.Publish(live.Event{Type: "demo", Owner: ownerKey, Data: data})
		}
	})
}

// DemoValue is the demo engine's Valuer: a lot's units from the instrument's
// contract, and the quote currency's worth in dollars.
func (s *Server) DemoValue(ctx context.Context, symbol string) (contract, rate float64, err error) {
	canon, err := s.feed.Canonical(symbol)
	if err != nil {
		canon = symbol
	}
	spec := instrument.Infer(canon)
	rate, how := s.quoteRate(ctx, spec.QuoteCurrency, "USD")
	if !(rate > 0) {
		return 0, 0, fmt.Errorf("%s için %s→USD kuru %s", symbol, spec.QuoteCurrency, how)
	}
	return spec.ContractSize, rate, nil
}

func (s *Server) routeDemo(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/demo", s.demoGet)
	mux.HandleFunc("POST /api/demo/orders", s.demoOrder)
	mux.HandleFunc("POST /api/demo/orders/{id}", s.demoMove)
	mux.HandleFunc("DELETE /api/demo/orders/{id}", s.demoCancel)
	mux.HandleFunc("POST /api/demo/positions/{id}", s.demoModify)
	mux.HandleFunc("POST /api/demo/positions/{id}/close", s.demoClose)
	mux.HandleFunc("POST /api/demo/reset", s.demoReset)
	mux.HandleFunc("POST /api/demo/fees", s.demoSetFees)
}

// demoPosition is an open position priced at the current quote.
type demoPosition struct {
	store.DemoPosition
	Price float64 `json:"price,omitempty"` // what it would close at now; 0 without a price
	Float float64 `json:"float"`
}

type demoView struct {
	Account   store.DemoAccount    `json:"account"`
	Fees      demoFees             `json:"fees"`
	Equity    float64              `json:"equity"`
	Float     float64              `json:"float"`
	Positions []demoPosition       `json:"positions"`
	Orders    []store.DemoOrder    `json:"orders"`
	History   []store.DemoPosition `json:"history"`
}

func (s *Server) demoReady(w http.ResponseWriter) bool {
	if s.demo == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("demo hesap kapalı"))
		return false
	}
	return true
}

func (s *Server) demoGet(w http.ResponseWriter, r *http.Request) {
	if !s.demoReady(w) {
		return
	}
	ownerKey := owner(r)
	acct, err := s.store.DemoAccountOf(ownerKey)
	if errors.Is(err, store.ErrNoDemo) {
		acct, err = s.demo.Reset(ownerKey, demoStart)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	view := demoView{Account: acct, Fees: s.demoFeesOf(ownerKey, acct.Fees), Positions: []demoPosition{}}
	open, err := s.store.DemoOpen(ownerKey)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	for _, p := range open {
		dp := demoPosition{DemoPosition: p}
		if q, ok := s.demo.Quote(p.Symbol); ok {
			if p.Side == "short" {
				dp.Price = q.Ask
			} else {
				dp.Price = q.Bid
			}
			dp.Float = round2(p.PnLAt(dp.Price))
			view.Float += dp.Float
		}
		view.Positions = append(view.Positions, dp)
	}
	view.Float = round2(view.Float)
	view.Equity = round2(acct.Balance + view.Float)
	if view.Orders, err = s.store.DemoPending(ownerKey); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if view.History, err = s.store.DemoHistory(ownerKey, 100); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) demoOrder(w http.ResponseWriter, r *http.Request) {
	if !s.demoReady(w) {
		return
	}
	var req demo.OrderRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	if canon, err := s.feed.Canonical(strings.TrimSpace(req.Symbol)); err == nil {
		req.Symbol = canon
	}
	ownerKey := owner(r)
	if _, err := s.store.DemoAccountOf(ownerKey); errors.Is(err, store.ErrNoDemo) {
		if _, err := s.demo.Reset(ownerKey, demoStart); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	got, err := s.demo.Place(ctx, ownerKey, req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, got)
}

func demoErr(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrDemoGone) {
		writeErr(w, http.StatusConflict, err)
		return
	}
	writeErr(w, http.StatusBadRequest, err)
}

func (s *Server) demoCancel(w http.ResponseWriter, r *http.Request) {
	if !s.demoReady(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.demo.Cancel(owner(r), id); err != nil {
		demoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) demoMove(w http.ResponseWriter, r *http.Request) {
	if !s.demoReady(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var req struct {
		Price  float64 `json:"price"`
		Stop   float64 `json:"stop"`
		Target float64 `json:"target"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	o, err := s.demo.Move(owner(r), id, req.Price, req.Stop, req.Target)
	if err != nil {
		demoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) demoModify(w http.ResponseWriter, r *http.Request) {
	if !s.demoReady(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var req struct {
		Stop   float64 `json:"stop"`
		Target float64 `json:"target"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	p, err := s.demo.Modify(owner(r), id, req.Stop, req.Target)
	if err != nil {
		demoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) demoClose(w http.ResponseWriter, r *http.Request) {
	if !s.demoReady(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	// No body, or no lots in it, closes the whole position.
	var req struct {
		Lots float64 `json:"lots"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	p, err := s.demo.Close(owner(r), id, req.Lots)
	if err != nil {
		demoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) demoReset(w http.ResponseWriter, r *http.Request) {
	if !s.demoReady(w) {
		return
	}
	var req struct {
		Balance float64 `json:"balance"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	a, err := s.demo.Reset(owner(r), req.Balance)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}
