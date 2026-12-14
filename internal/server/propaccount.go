package server

import (
	"context"
	"errors"
	"log"
	"math"
	"net/http"
	"strings"
	"time"

	"trader/internal/instrument"
	"trader/internal/journal"
	"trader/internal/live"
	"trader/internal/prop"
	"trader/internal/store"
)

// The live prop account: which firm's rules the trader is under right now,
// and how far the account is from each of them.
//
// There is no broker connection yet (that is the MT5 bridge), so the balance
// is the one the trader last read off the platform, plus what the journal says
// closed after it; the open journal trades are priced live on the page.

// propAccountKey is where an account's live prop account is kept.
const propAccountKey = "prop.account"

// livePositionAge bounds how old an open journal trade may be and still be
// priced as a live position. A replay session can leave trades open on bars
// from last year; those are records, not exposure.
const livePositionAge = 7 * 24 * time.Hour

// liveRecording is how soon after its entry a trade must have been recorded
// to count as live rather than as replay. A trade journalled from the last bar
// is recorded within the bar; one taken on history is recorded long after the
// bar it entered on.
const liveRecording = 24 * time.Hour

func (s *Server) routePropAccount(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/prop/account", s.propAccountGet)
	mux.HandleFunc("POST /api/prop/account", s.propAccountSet)
	mux.HandleFunc("DELETE /api/prop/account", s.propAccountDelete)
}

// journalChanged tells the page a trade changed, so the prop panel re-reads
// its balance, and streams any symbol a new open position needs.
func (s *Server) journalChanged(ownerKey string) {
	s.liveSymbolsChanged(ownerKey)
	if s.hub != nil {
		s.hub.Publish(live.Event{Type: "prop", Owner: ownerKey, Data: map[string]any{"changed": "journal"}})
	}
}

// isLive reports whether a journal trade was taken live, by the gap between
// its entry and the moment it was recorded.
func isLive(t journal.Trade, now time.Time) bool {
	if t.EntryTime.After(now) || t.Created.IsZero() {
		return false
	}
	return t.Created.Sub(t.EntryTime) <= liveRecording
}

// Position is an open journal trade the page prices live.
type Position struct {
	ID           int64     `json:"id"`
	Symbol       string    `json:"symbol"`
	Side         string    `json:"side"`
	Lots         float64   `json:"lots"`
	Entry        float64   `json:"entry"`
	Stop         float64   `json:"stop"`
	Target       float64   `json:"target"`
	EntryTime    time.Time `json:"entryTime"`
	ContractSize float64   `json:"contractSize"`
	// Rate converts the quote currency into the account's; 0 means it could
	// not be found and the position cannot be valued.
	Rate float64 `json:"rate"`
	// StopLoss is what the position costs if its stop is hit, 0 without one.
	StopLoss float64 `json:"stopLoss"`
}

// BookedTrade is a closed journal trade counted into the balance.
type BookedTrade struct {
	ID     int64     `json:"id"`
	Symbol string    `json:"symbol"`
	Side   string    `json:"side"`
	Lots   float64   `json:"lots"`
	Exit   time.Time `json:"exit"`
	PnL    float64   `json:"pnl"`
}

type propAccountView struct {
	Account   *prop.Account  `json:"account"`
	Profile   *prop.Profile  `json:"profile"`
	Standing  *prop.Standing `json:"standing"`
	Positions []Position     `json:"positions"`
	Booked    []BookedTrade  `json:"booked"`
	// Unsized counts live trades with no lot size, which cannot be valued.
	Unsized int    `json:"unsized"`
	Error   string `json:"error,omitempty"`
}

func (s *Server) propAccountGet(w http.ResponseWriter, r *http.Request) {
	view, err := s.propAccountView(r.Context(), owner(r), time.Now())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) propAccountSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProfileID int64   `json:"profileId"`
		Balance   float64 `json:"balance"`
		DayStart  float64 `json:"dayStart"`
		Peak      float64 `json:"peak"`
	}
	if err := decode(w, r, &req, 1<<12); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	p, err := s.store.PropProfile(owner(r), req.ProfileID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var prev *prop.Account
	var stored prop.Account
	if err := s.store.Pref(owner(r), propAccountKey, &stored); err == nil {
		prev = &stored
	}
	now := time.Now()
	acct, err := prop.Anchor(p, prev, req.Balance, req.DayStart, req.Peak, now)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.SetPref(owner(r), propAccountKey, acct, now); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	view, err := s.propAccountView(r.Context(), owner(r), now)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) propAccountDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeletePref(owner(r), propAccountKey); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// propAccountView brings the stored account up to now and prices what the
// journal knows about it. The account is written back when the day turned over
// or the trail moved, so the opening balance is fixed once, at the reset.
func (s *Server) propAccountView(ctx context.Context, ownerKey string, now time.Time) (propAccountView, error) {
	view := propAccountView{Positions: []Position{}, Booked: []BookedTrade{}}
	var acct prop.Account
	if err := s.store.Pref(ownerKey, propAccountKey, &acct); err != nil {
		if errors.Is(err, store.ErrNoPref) {
			return view, nil
		}
		return view, err
	}
	p, err := s.store.PropProfile(ownerKey, acct.ProfileID)
	if err != nil {
		// The profile was deleted under the account; the page asks for another.
		view.Error = "Bu hesabın prop profili silinmiş; yeni bir profil seç."
		return view, nil
	}
	_, began, _, err := p.DayOf(now)
	if err != nil {
		return view, err
	}
	trades, err := s.store.JournalTrades(ownerKey, store.JournalQuery{})
	if err != nil {
		return view, err
	}

	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	rates := map[string]float64{}
	value := func(t journal.Trade) (instrument.Spec, float64) {
		canon, err := s.feed.Canonical(t.Symbol)
		if err != nil {
			canon = t.Symbol
		}
		spec := instrument.Infer(canon)
		q := strings.ToUpper(spec.QuoteCurrency)
		rate, ok := rates[q]
		if !ok {
			rate, _ = s.quoteRate(ctx, q, strings.ToUpper(p.Currency))
			rates[q] = rate
		}
		return spec, rate
	}
	pnl := func(t journal.Trade, price float64, spec instrument.Spec, rate float64) float64 {
		move := price - t.EntryPrice
		if t.Side == "short" {
			move = -move
		}
		return move * t.Lots * spec.ContractSize * rate
	}

	// Only what can move the balance from the anchor on, or what closed today.
	since := acct.BalanceAt
	if began.Before(since) {
		since = began
	}
	var booked []prop.Booked
	for _, t := range trades {
		// The prop panel follows a real account; demo trades are play money.
		if !isLive(t, now) || t.Source == store.SourceDemo {
			continue
		}
		switch {
		case t.Closed():
			if !t.ExitTime.After(since) || t.ExitTime.After(now) {
				continue
			}
			if t.Lots <= 0 {
				if t.ExitTime.After(acct.BalanceAt) {
					view.Unsized++
				}
				continue
			}
			spec, rate := value(t)
			if rate <= 0 {
				log.Printf("prop: %s için kur bulunamadı, işlem %d sayılmadı", t.Symbol, t.ID)
				continue
			}
			v := round2(pnl(t, t.ExitPrice, spec, rate))
			booked = append(booked, prop.Booked{Exit: t.ExitTime, PnL: v})
			if t.ExitTime.After(acct.BalanceAt) {
				view.Booked = append(view.Booked, BookedTrade{ID: t.ID, Symbol: t.Symbol, Side: t.Side, Lots: t.Lots, Exit: t.ExitTime, PnL: v})
			}
		case t.Outcome == journal.OutcomeOpen || t.Outcome == "":
			if now.Sub(t.EntryTime) > livePositionAge {
				continue
			}
			if t.Lots <= 0 {
				view.Unsized++
				continue
			}
			spec, rate := value(t)
			pos := Position{
				ID: t.ID, Symbol: t.Symbol, Side: t.Side, Lots: t.Lots, Entry: t.EntryPrice,
				Stop: t.StopPrice, Target: t.TargetPrice, EntryTime: t.EntryTime,
				ContractSize: spec.ContractSize, Rate: rate,
			}
			if t.StopPrice > 0 && rate > 0 {
				pos.StopLoss = round2(pnl(t, t.StopPrice, spec, rate))
			}
			view.Positions = append(view.Positions, pos)
		}
	}

	next, st, err := prop.Stand(p, acct, booked, now)
	if err != nil {
		return view, err
	}
	if next != acct {
		if err := s.store.SetPref(ownerKey, propAccountKey, next, now); err != nil {
			log.Printf("prop: hesap güncellenemedi: %v", err)
		}
	}
	view.Account, view.Profile, view.Standing = &next, &p, &st
	return view, nil
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
