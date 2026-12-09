package server

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"trader/internal/ictalert"
	"trader/internal/journal"
	"trader/internal/market"
	"trader/internal/store"
)

// Each account picks which ICT events reach its Telegram: on which of its
// symbols, on which timeframes, which kinds, and optionally only inside
// some killzones. Before, one fixed reading — BTC, 1h and 4h — went to the
// administrator alone; an administrator who has not chosen still gets exactly
// that.

const ictPrefKey = "ict.alerts"

type ictPrefs struct {
	Symbols []string `json:"symbols"`
	Frames  []string `json:"frames"`
	Kinds   []string `json:"kinds"` // empty: every kind
	Zones   []string `json:"zones"` // empty: any time
}

// filled gives every list a value, so the page reads [] rather than null.
func (p ictPrefs) filled() ictPrefs {
	for _, l := range []*[]string{&p.Symbols, &p.Frames, &p.Kinds, &p.Zones} {
		if *l == nil {
			*l = []string{}
		}
	}
	return p
}

// ictAdminDefault is what the administrator heard before there was a choice.
var ictAdminDefault = ictPrefs{Symbols: []string{"binance:BTCUSDT"}, Frames: []string{"1h", "4h"}}

// ictPrefsOf returns an account's choice and whether it made one.
func (s *Server) ictPrefsOf(owner string, admin bool) (ictPrefs, bool) {
	var p ictPrefs
	err := s.store.Pref(owner, ictPrefKey, &p)
	if errors.Is(err, store.ErrNoPref) {
		if admin {
			return ictAdminDefault, false
		}
		return ictPrefs{}, false
	}
	return p, err == nil
}

// ICTSubs lists what every account whose messages reach a phone asked for.
func (s *Server) ICTSubs() []ictalert.Sub {
	users, err := s.store.Users()
	if err != nil {
		return nil
	}
	var out []ictalert.Sub
	for _, u := range users {
		p, _ := s.ictPrefsOf(u.Owner(), u.IsAdmin())
		if len(p.Symbols) == 0 || len(p.Frames) == 0 || !s.Reaches(u.Owner()) {
			continue
		}
		sub := ictalert.Sub{Owner: u.Owner(), Symbols: p.Symbols, Kinds: p.Kinds, Zones: p.Zones}
		for _, f := range p.Frames {
			sub.Frames = append(sub.Frames, market.Interval(f))
		}
		out = append(out, sub)
	}
	return out
}

func (s *Server) routeICTAlerts(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/alerts/ict", s.ictAlertsGet)
	mux.HandleFunc("PUT /api/alerts/ict", s.ictAlertsPut)
}

func zoneNames() []string {
	var out []string
	for _, z := range journal.Sessions() {
		out = append(out, z.Name)
	}
	return out
}

func frameNames() []string {
	var out []string
	for _, f := range ictalert.Frames {
		out = append(out, string(f))
	}
	return out
}

func (s *Server) ictAlertsGet(w http.ResponseWriter, r *http.Request) {
	a := authedOf(r)
	p, chosen := s.ictPrefsOf(owner(r), a != nil && a.user.IsAdmin())
	writeJSON(w, http.StatusOK, map[string]any{
		"prefs": p.filled(), "chosen": chosen,
		"frames": frameNames(), "kinds": ictalert.Kinds, "zones": zoneNames(),
		"max": ictalert.MaxSymbols, "telegram": s.TelegramReaches(owner(r)),
		"phone": s.Reaches(owner(r)),
	})
}

func (s *Server) ictAlertsPut(w http.ResponseWriter, r *http.Request) {
	var p ictPrefs
	if err := decode(w, r, &p, 1<<13); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	clean, err := s.cleanICTPrefs(p)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.SetPref(owner(r), ictPrefKey, clean, time.Now()); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"prefs": clean.filled(), "chosen": true})
}

// cleanICTPrefs checks a choice and puts it in a stable form: symbols as the
// feed names them, without repeats, the lists in their canonical order.
func (s *Server) cleanICTPrefs(p ictPrefs) (ictPrefs, error) {
	var out ictPrefs
	for _, sym := range p.Symbols {
		sym = strings.TrimSpace(sym)
		if sym == "" {
			continue
		}
		canon, err := s.feed.Canonical(sym)
		if err != nil || canon == "" {
			return out, say(fmt.Sprintf("%s tanınmadı", sym))
		}
		if !slices.Contains(out.Symbols, canon) {
			out.Symbols = append(out.Symbols, canon)
		}
	}
	if len(out.Symbols) > ictalert.MaxSymbols {
		return out, say(fmt.Sprintf("ICT alarmı en fazla %d sembolde izlenir", ictalert.MaxSymbols))
	}
	pick := func(got, allowed []string, what string) ([]string, error) {
		var keep []string
		for _, v := range allowed {
			if slices.Contains(got, v) {
				keep = append(keep, v)
			}
		}
		for _, v := range got {
			if !slices.Contains(allowed, v) {
				return nil, say(fmt.Sprintf("bilinmeyen %s %q", what, v))
			}
		}
		return keep, nil
	}
	var err error
	if out.Frames, err = pick(p.Frames, frameNames(), "periyot"); err != nil {
		return out, err
	}
	if out.Kinds, err = pick(p.Kinds, ictalert.Kinds, "olay"); err != nil {
		return out, err
	}
	if out.Zones, err = pick(p.Zones, zoneNames(), "killzone"); err != nil {
		return out, err
	}
	return out, nil
}
