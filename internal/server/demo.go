package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"trader/internal/demo"
	"trader/internal/instrument"
	"trader/internal/live"
	"trader/internal/notify"
	"trader/internal/prop"
	"trader/internal/store"
)

// demoStart is the balance a demo account opens with.
const demoStart = 100000

// SetDemo attaches the demo engine and tells it where its messages go: the
// owner's pages always, and Telegram where the owner reads it (Tell).
func (s *Server) SetDemo(e *demo.Engine) {
	s.demo = e
	e.Charge(s.demoFee)
	e.Overnight(s.demoSwap)
	e.Lend(s.demoLends)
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
	mux.HandleFunc("GET /api/demo/day", s.demoDay)
	mux.HandleFunc("POST /api/demo/orders", s.demoOrder)
	mux.HandleFunc("POST /api/demo/orders/{id}", s.demoMove)
	mux.HandleFunc("DELETE /api/demo/orders/{id}", s.demoCancel)
	mux.HandleFunc("POST /api/demo/positions/{id}", s.demoModify)
	mux.HandleFunc("POST /api/demo/positions/{id}/follow", s.demoFollow)
	mux.HandleFunc("POST /api/demo/positions/{id}/close", s.demoClose)
	mux.HandleFunc("POST /api/demo/close", s.demoCloseAll)
	mux.HandleFunc("POST /api/demo/reset", s.demoReset)
	mux.HandleFunc("POST /api/demo/fees", s.demoSetFees)
	s.routeDemoTrials(mux)
}

// demoPosition is an open position priced at the current quote.
type demoPosition struct {
	store.DemoPosition
	Price float64 `json:"price,omitempty"` // what it would close at now; 0 without a price
	Float float64 `json:"float"`
	// Nights is how many its swap has been taken for so far.
	Nights int `json:"nights,omitempty"`
}

type demoView struct {
	// Account is the demo being looked at, Demos every one still running and
	// this one, Trial its standing when it is held to rules.
	Account store.DemoAccount `json:"account"`
	Demos   []demoBrief       `json:"demos"`
	Trial   *demoTrial        `json:"trial,omitempty"`
	// Passed and Failed count the tests that have ended either way.
	Passed int `json:"passed"`
	Failed int `json:"failed"`
	// Starts is what each demo there ever was began with, and Books how it
	// stands and what it is held to, by the name its trades carry in the Journal.
	Starts map[string]float64  `json:"starts"`
	Books  map[string]demoBook `json:"books"`
	Fees   demoFees            `json:"fees"`
	// Night is when the next one is charged for.
	Night demoNight `json:"night"`
	// Markets is what the firm it is held to has, nil where nobody says.
	Markets *prop.Markets `json:"markets,omitempty"`
	Equity  float64       `json:"equity"`
	Float   float64       `json:"float"`
	// Margin is what the open positions tie up of the equity.
	Margin    float64              `json:"margin"`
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
	view := demoView{Account: acct, Fees: s.demoFeesOf(acct), Markets: prop.MarketsFor(acct.Rules), Positions: []demoPosition{}, Orders: []store.DemoOrder{}, Starts: map[string]float64{}, Books: map[string]demoBook{}}
	demos, err := s.store.Demos(ownerKey)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	counts, err := s.store.DemoTradeCounts(ownerKey)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	open, err := s.store.DemoOpen(ownerKey)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	paid, err := s.store.DemoPayouts(ownerKey)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	next := s.nextOf(demos)
	for _, a := range demos {
		if _, ok := view.Starts[a.Name]; !ok { // the newest of a name
			book := demoBookOf(a)
			book.Next = next(a)
			if book.Pays, err = paysOf(a, paid[a.ID], func() ([]store.DemoPosition, error) {
				closed, err := s.store.DemoTradesOf(a.ID)
				for _, p := range open {
					if p.DemoID == a.ID {
						closed = append(closed, p)
					}
				}
				return closed, err
			}); err != nil {
				writeErr(w, http.StatusInternalServerError, err)
				return
			}
			view.Starts[a.Name], view.Books[a.Name] = a.Start, book
		}
		switch {
		case a.Payout != nil: // a funded account is no test to pass or fail
		case a.State == store.DemoPassed:
			view.Passed++
		case a.State == store.DemoFailed:
			view.Failed++
		}
		if a.State == store.DemoRunning || a.ID == acct.ID {
			view.Demos = append(view.Demos, demoBrief{ID: a.ID, Name: a.Name, State: a.State, Start: a.Start, Balance: a.Balance, Equity: a.Balance, Trades: counts[a.ID]})
		}
	}
	now, lever := time.Now(), s.lends(view.Fees.Leverage)
	view.Night = nextNight(now)
	for _, p := range open {
		dp := demoPosition{DemoPosition: p, Nights: p.Nights(now)}
		if q, ok := s.demo.Quote(p.Symbol); ok {
			if p.Side == "short" {
				dp.Price = q.Ask
			} else {
				dp.Price = q.Bid
			}
			dp.Float = round2(p.PnLAt(dp.Price, now))
		}
		if i := slices.IndexFunc(view.Demos, func(d demoBrief) bool { return d.ID == p.DemoID }); i >= 0 {
			view.Demos[i].Open++
			view.Demos[i].Equity = round2(view.Demos[i].Equity + dp.Float)
		}
		if p.DemoID == acct.ID {
			view.Float += dp.Float
			view.Margin += demo.MarginOf(p, lever(p.Symbol))
			view.Positions = append(view.Positions, dp)
		}
	}
	view.Float, view.Margin = round2(view.Float), round2(view.Margin)
	view.Equity = round2(acct.Balance + view.Float)
	pending, err := s.store.DemoPending(ownerKey)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	for _, o := range pending {
		if o.DemoID == acct.ID {
			view.Orders = append(view.Orders, o)
		}
	}
	if view.Trial, err = s.demoTrialOf(acct, view.Positions); err != nil {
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

// demoFollow sets what moves a position's stop by itself: trail has it follow the
// price, even takes it to breakeven at 1R.
func (s *Server) demoFollow(w http.ResponseWriter, r *http.Request) {
	if !s.demoReady(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var req struct {
		Trail bool `json:"trail"`
		Even  bool `json:"even"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	p, err := s.demo.Follow(owner(r), id, req.Trail, req.Even)
	if err != nil {
		demoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// demoModify moves the levels it is given; the other stays where it is, which for a
// stop that follows the price is not where the page has it.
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
		Stop   *float64 `json:"stop"`
		Target *float64 `json:"target"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	p, err := s.demo.Levels(owner(r), id, req.Stop, req.Target)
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

// demoCloseAll closes everything open in one demo: how many, what they put on
// the balance, and the symbols whose market is shut and stay open.
func (s *Server) demoCloseAll(w http.ResponseWriter, r *http.Request) {
	if !s.demoReady(w) {
		return
	}
	var req struct {
		Demo int64 `json:"demo"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("geçersiz istek: %w", err))
		return
	}
	done, left, booked, err := s.demo.CloseAll(owner(r), req.Demo)
	if err != nil {
		demoErr(w, err)
		return
	}
	stay := make([]string, 0, len(left))
	for _, p := range left {
		stay = append(stay, p.Symbol)
	}
	writeJSON(w, http.StatusOK, map[string]any{"closed": len(done), "pnl": booked, "left": stay})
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
