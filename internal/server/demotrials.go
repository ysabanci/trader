package server

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"trader/internal/demo"
	"trader/internal/prop"
	"trader/internal/store"
)

func (s *Server) routeDemoTrials(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/demo/start", s.demoStart)
	mux.HandleFunc("POST /api/demo/count", s.demoCount)
	mux.HandleFunc("POST /api/demo/pick", s.demoPick)
	mux.HandleFunc("POST /api/demo/next", s.demoNext)
	mux.HandleFunc("POST /api/demo/leave", s.demoLeave)
	mux.HandleFunc("GET /api/demo/trials", s.demoTrials)
	mux.HandleFunc("DELETE /api/demo/trials/{id}", s.demoDrop)
}

// demoBrief is one demo as the list to choose from shows it.
type demoBrief struct {
	ID      int64   `json:"id"`
	Name    string  `json:"name"`
	State   string  `json:"state"`
	Start   float64 `json:"start"`
	Balance float64 `json:"balance"`
	Equity  float64 `json:"equity"`
	Open    int     `json:"open"`
	Trades  int     `json:"trades"` // positions it has had, open or closed
}

// demoBook is what the Journal holds a demo's own trades to, and how the demo came out:
// it was weighed at every price and by its firm's own day, which the trades alone are not.
type demoBook struct {
	State  string     `json:"state"`
	Reason string     `json:"reason,omitempty"`
	Ended  *time.Time `json:"ended,omitempty"`
	// Target, DayLimit and MaxLimit are the firm's, in money; a free demo has
	// none.
	Target   float64 `json:"target,omitempty"`
	DayLimit float64 `json:"dayLimit,omitempty"`
	MaxLimit float64 `json:"maxLimit,omitempty"`
	// DayPauses is a firm whose daily limit stops the day's trading, and ends nothing.
	DayPauses bool `json:"dayPauses,omitempty"`
	// Floor is the balance that ends the demo, or ended it: it climbs with some firms.
	Floor float64 `json:"floor,omitempty"`
}

func demoBookOf(a store.DemoAccount) demoBook {
	out := demoBook{State: a.State, Reason: a.Reason, Ended: a.Ended}
	if p := a.Rules; p != nil {
		out.Target, out.DayLimit, out.MaxLimit = a.Start*p.ProfitTargetPct/100, p.DailyLimit(a.Start), a.Start*p.MaxLossPct/100
		out.DayPauses = p.DailyPauses
		if p.MaxLossPct > 0 {
			out.Floor = prop.MaxFloor(*p, a.Peak)
		}
	}
	return out
}

// demoTrial is where the demo being looked at stands against its firm's rules.
type demoTrial struct {
	DayStart  float64       `json:"dayStart"`
	DayFloor  *float64      `json:"dayFloor"`
	MaxFloor  *float64      `json:"maxFloor"`
	NextReset time.Time     `json:"nextReset,omitzero"`
	Today     float64       `json:"today"` // what closed since the firm's day began
	Paused    bool          `json:"paused,omitempty"`
	Progress  prop.Progress `json:"progress"`
	// Next is the phase that follows a passed one, "" after the last.
	Next string `json:"next,omitempty"`
}

// demoTrialOf is a's standing with open still open, nil for a free demo.
func (s *Server) demoTrialOf(a store.DemoAccount, open []demoPosition) (*demoTrial, error) {
	if a.Rules == nil {
		return nil, nil
	}
	trades, err := s.store.DemoTradesOf(a.ID)
	if err != nil {
		return nil, err
	}
	for _, p := range open {
		trades = append(trades, p.DemoPosition) // its day is traded already
	}
	out := &demoTrial{DayStart: a.DayStart}
	if out.Progress, err = demo.Progress(a.Rules, a.Balance, trades); err != nil {
		return nil, err
	}
	if live, day, most, ok := s.demo.Standing(a.ID); ok {
		out.DayStart, out.DayFloor, out.MaxFloor, out.Paused = live.DayStart, day, most, live.Paused != ""
		if _, began, next, err := a.Rules.DayOf(time.Now()); err == nil {
			out.NextReset = next
			for _, t := range trades {
				if t.ExitTime != nil && t.ExitTime.After(began) {
					out.Today += t.PnL
				} else if t.ExitTime == nil && t.Parted.After(began) {
					out.Today += t.Realized
				}
			}
			out.Today = round2(out.Today)
		}
	}
	if a.State == store.DemoPassed {
		if _, next := s.phaseAfter(a.Rules); next != "" {
			out.Next = next
		}
	}
	return out, nil
}

// presetOf finds the programme rules came from, nil when it is not offered
// (any more).
func (s *Server) presetOf(firm, program string) *prop.Preset {
	for _, p := range s.presets() {
		if p.Firm == firm && p.Program == program {
			return &p
		}
	}
	return nil
}

// phaseAfter is the programme rules came from and the phase that follows
// theirs, "" after the last or for rules typed by hand.
func (s *Server) phaseAfter(rules *prop.Profile) (*prop.Preset, string) {
	p := s.presetOf(rules.Firm, rules.Program)
	if p == nil {
		return nil, ""
	}
	i := slices.IndexFunc(p.Phases, func(x prop.Phase) bool { return x.Name == rules.Phase })
	if i < 0 || i+1 >= len(p.Phases) {
		return p, ""
	}
	return p, p.Phases[i+1].Name
}

// evaluation is a demo under one phase of a programme at one size. What the
// firm asks for it is its first phase's: the ones after come with it.
func evaluation(ownerKey string, p *prop.Preset, phase string, size float64) (store.DemoAccount, error) {
	i := 0
	if phase != "" {
		if i = slices.IndexFunc(p.Phases, func(x prop.Phase) bool { return x.Name == phase }); i < 0 {
			return store.DemoAccount{}, fmt.Errorf("%s %s programında %q aşaması yok", p.Firm, p.Program, phase)
		}
	}
	j := slices.IndexFunc(p.Sizes, func(x prop.Size) bool { return x.InitialBalance == size })
	if j < 0 {
		return store.DemoAccount{}, fmt.Errorf("%s %s programında bu boyut yok", p.Firm, p.Program)
	}
	rules := p.At(i, size)
	a := store.DemoAccount{Owner: ownerKey, Name: rules.Name, Currency: rules.Currency, Start: size, Rules: &rules, DayHigher: p.DayHigher}
	if i == 0 {
		a.Price, a.PriceCurrency, a.PriceMonthly = p.Sizes[j].Fee, p.FeeCurrency, p.Monthly
	}
	return a, nil
}

// demoStart opens an evaluation beside the demos already running: a firm's
// programme, or one of the owner's own rule sets.
func (s *Server) demoStart(w http.ResponseWriter, r *http.Request) {
	if a, ok := s.demoAsked(w, r); ok {
		s.startDemo(w, a)
	}
}

// demoCount makes the evaluation asked for out of the free demo: the trades
// already in it are held to its rules (demo.Engine.Count).
func (s *Server) demoCount(w http.ResponseWriter, r *http.Request) {
	like, ok := s.demoAsked(w, r)
	if !ok {
		return
	}
	done, err := s.demo.Count(like.Owner, like)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	out := map[string]any{"account": done[len(done)-1]}
	passed, failed := 0, 0
	for _, a := range done {
		switch a.State {
		case store.DemoPassed:
			passed++
		case store.DemoFailed:
			failed++
		}
	}
	out["passed"], out["failed"] = passed, failed
	writeJSON(w, http.StatusOK, out)
}

// demoAsked reads which evaluation a request is for: a profile by its id, or a
// firm's programme, phase and size. It answers the request itself when there is
// none such.
func (s *Server) demoAsked(w http.ResponseWriter, r *http.Request) (store.DemoAccount, bool) {
	if !s.demoReady(w) {
		return store.DemoAccount{}, false
	}
	var req struct {
		Firm    string  `json:"firm"`
		Program string  `json:"program"`
		Phase   string  `json:"phase"`
		Size    float64 `json:"size"`
		Profile int64   `json:"profile"`
	}
	err := decode(w, r, &req, 1<<12)
	var a store.DemoAccount
	switch {
	case err != nil:
	case req.Profile != 0:
		a, err = s.ownEvaluation(owner(r), req.Profile)
	default:
		if p := s.presetOf(req.Firm, req.Program); p != nil {
			a, err = evaluation(owner(r), p, req.Phase, req.Size)
		} else {
			err = errors.New("bu program listede yok")
		}
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return a, false
	}
	return a, true
}

// ownEvaluation is a demo under one of the owner's saved rule sets.
func (s *Server) ownEvaluation(ownerKey string, profile int64) (store.DemoAccount, error) {
	rules, err := s.store.PropProfile(ownerKey, profile)
	if err != nil {
		return store.DemoAccount{}, err
	}
	if rules.Currency != "USD" {
		return store.DemoAccount{}, fmt.Errorf("demo dolar hesabıyla çalışır; bu profil %s", rules.Currency)
	}
	// A profile made from a programme is that programme: it has its price and
	// goes on to its next phase. What was changed in it since is what counts.
	a := store.DemoAccount{Owner: ownerKey, Name: rules.Name, Currency: rules.Currency, Start: rules.InitialBalance}
	if p := s.presetOf(rules.Firm, rules.Program); p != nil {
		if same, err := evaluation(ownerKey, p, rules.Phase, rules.InitialBalance); err == nil {
			a = same
		}
	}
	a.Rules = &rules
	return a, nil
}

func (s *Server) startDemo(w http.ResponseWriter, a store.DemoAccount) {
	a, err := s.demo.Start(a)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

type demoID struct {
	ID int64 `json:"id"`
}

func (s *Server) demoPick(w http.ResponseWriter, r *http.Request) {
	var req demoID
	if err := decode(w, r, &req, 1<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.PickDemo(owner(r), req.ID, time.Now()); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// demoNext starts the phase that follows a passed one: the same programme and
// size, a clean balance and the new phase's target.
func (s *Server) demoNext(w http.ResponseWriter, r *http.Request) {
	if !s.demoReady(w) {
		return
	}
	var req demoID
	if err := decode(w, r, &req, 1<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	was, err := s.store.Demo(owner(r), req.ID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if was.State != store.DemoPassed || was.Rules == nil {
		writeErr(w, http.StatusBadRequest, errors.New("sıradaki aşama ancak geçilen demodan sonra başlar"))
		return
	}
	p, phase := s.phaseAfter(was.Rules)
	if phase == "" {
		writeErr(w, http.StatusBadRequest, errors.New("bu programın sıradaki aşaması yok"))
		return
	}
	a, err := evaluation(was.Owner, p, phase, was.Start)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	a.Fees, a.SwapFree = was.Fees, was.SwapFree
	s.startDemo(w, a)
}

func (s *Server) demoLeave(w http.ResponseWriter, r *http.Request) {
	if !s.demoReady(w) {
		return
	}
	var req demoID
	if err := decode(w, r, &req, 1<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	a, err := s.demo.Leave(owner(r), req.ID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// demoDrop deletes a demo that has ended, with its trades: from the statistics, the
// Journal and Pano alike.
func (s *Server) demoDrop(w http.ResponseWriter, r *http.Request) {
	if !s.demoReady(w) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("geçersiz id"))
		return
	}
	if err := s.demo.Drop(owner(r), id); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.journalChanged(owner(r))
	w.WriteHeader(http.StatusNoContent)
}

/* ── the statistics ─────────────────────────────────────────────────────── */

// demoRow is one evaluation run on the demo, as the statistics read it.
type demoRow struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	Firm          string     `json:"firm"`
	Program       string     `json:"program"`
	Phase         string     `json:"phase"`
	Size          float64    `json:"size"`
	State         string     `json:"state"`
	Reason        string     `json:"reason,omitempty"`
	Created       time.Time  `json:"created"`
	Ended         *time.Time `json:"ended,omitempty"`
	Price         float64    `json:"price,omitempty"`
	PriceCurrency string     `json:"priceCurrency,omitempty"`
	PriceMonthly  bool       `json:"priceMonthly,omitempty"`
	// Unpriced is a first phase whose firm shows its price only at the till. A
	// later one has none because it comes with the first.
	Unpriced bool `json:"unpriced,omitempty"`

	PnL         float64 `json:"pnl"`
	Trades      int     `json:"trades"`
	Wins        int     `json:"wins"`
	TradingDays int     `json:"tradingDays"`
	// RiskPct is what a trade put at risk on average, in percent of the size,
	// over the ones that had a stop; NoStop counts the ones that had none
	// (DemoPosition.Risk).
	RiskPct *float64 `json:"riskPct,omitempty"`
	NoStop  int      `json:"noStop,omitempty"`
	// Fees is the commission paid, WorstDay and WorstMax the most of each
	// limit ever used up, 1 being all of it.
	Fees     float64 `json:"fees,omitempty"`
	WorstDay float64 `json:"worstDay,omitempty"`
	WorstMax float64 `json:"worstMax,omitempty"`
	// Target, DayLimit and MaxLimit are what the phase asked and allowed, in
	// money; 0 is none.
	Target   float64 `json:"target,omitempty"`
	DayLimit float64 `json:"dayLimit,omitempty"`
	MaxLimit float64 `json:"maxLimit,omitempty"`
	// Loss is the single trade that took most of the limit a failed one broke:
	// of its last day for the day's, of all its days for the overall.
	Loss *demoLoss `json:"loss,omitempty"`
	// Curve is the profit after each trade, thinned out for a long one.
	Curve []float64 `json:"curve"`
}

type demoLoss struct {
	Symbol string  `json:"symbol"`
	Side   string  `json:"side"`
	PnL    float64 `json:"pnl"`
}

// curvePoints is as many as a line the width of a card can show.
const curvePoints = 60

// demoTrials returns every evaluation owner ran on the demo, the newest
// first. Free demos are held to nothing and prove nothing about a firm.
func (s *Server) demoTrials(w http.ResponseWriter, r *http.Request) {
	demos, err := s.store.Demos(owner(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	trades, err := s.store.DemoTrades(owner(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	by := map[int64][]store.DemoPosition{}
	for _, t := range trades {
		by[t.DemoID] = append(by[t.DemoID], t)
	}
	out := []demoRow{}
	for _, a := range demos {
		if a.Rules == nil {
			continue
		}
		row := demoRowOf(a, by[a.ID])
		if p := s.presetOf(row.Firm, row.Program); p != nil && row.Price == 0 {
			row.Unpriced = p.Phases[0].Name == row.Phase
		}
		out = append(out, row)
	}
	writeJSON(w, http.StatusOK, out)
}

func demoRowOf(a store.DemoAccount, trades []store.DemoPosition) demoRow {
	out := demoRow{ID: a.ID, Name: a.Name, Firm: a.Rules.Firm, Program: a.Rules.Program, Phase: a.Rules.Phase, Size: a.Start,
		State: a.State, Reason: a.Reason, Created: a.Created, Ended: a.Ended, Price: a.Price, PriceCurrency: a.PriceCurrency, PriceMonthly: a.PriceMonthly,
		PnL: round2(a.Balance - a.Start), Trades: len(trades), WorstDay: a.WorstDay, WorstMax: a.WorstMax,
		DayLimit: a.Rules.DailyLimit(a.DayStart), MaxLimit: a.Start * a.Rules.MaxLossPct / 100, Curve: []float64{0}}
	if got, err := demo.Progress(a.Rules, a.Balance, trades); err == nil {
		out.TradingDays, out.Target = got.TradingDays, got.Target
	}
	var since time.Time // of the losses that count against the limit it broke
	if a.Reason == store.DemoDailyLoss && a.Ended != nil {
		if _, began, _, err := a.Rules.DayOf(*a.Ended); err == nil {
			since = began
		}
	}
	var risk, made float64
	stopped := 0
	for _, t := range trades {
		if t.PnL > 0 {
			out.Wins++
		}
		if v, ok := t.Risk(); ok {
			risk += v / a.Start * 100
			stopped++
		} else {
			out.NoStop++
		}
		if a.State == store.DemoFailed && t.PnL < 0 && !t.ExitTime.Before(since) && (out.Loss == nil || t.PnL < out.Loss.PnL) {
			out.Loss = &demoLoss{t.Symbol, t.Side, t.PnL}
		}
		out.Fees += t.Fee * t.Lots
		made += t.PnL
		out.Curve = append(out.Curve, round2(made))
	}
	if round2(made) != out.PnL {
		out.Curve = append(out.Curve, out.PnL) // what was taken of one still open
	}
	if stopped > 0 {
		v := round2(risk / float64(stopped))
		out.RiskPct = &v
	}
	out.Fees = round2(out.Fees)
	if n := len(out.Curve); n > curvePoints {
		thin := make([]float64, 0, curvePoints)
		for i := range curvePoints {
			thin = append(thin, out.Curve[i*(n-1)/(curvePoints-1)])
		}
		out.Curve = thin
	}
	return out
}
