package calendar

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"trader/internal/store"
)

// PrefKey is where an account's calendar settings are kept.
const PrefKey = "calendar"

// Currencies are the ones the source grades. "All" marks events that are not
// tied to one economy (IMF, G20) and is matched by every selection.
var Currencies = []string{"USD", "EUR", "GBP", "JPY", "AUD", "NZD", "CAD", "CHF", "CNY"}

// Prefs is what an account watches and how it wants to be told.
type Prefs struct {
	// Currencies whose releases count. Empty means every one.
	Currencies []string `json:"currencies"`
	// Impact is the lowest grade that counts down and warns: "high" (red
	// folder) or "medium" (red and orange).
	Impact string `json:"impact"`
	// LeadMin is how many minutes ahead a warning goes out; 0 sends none.
	LeadMin int `json:"leadMin"`
	// WindowMin is the stand-aside window either side of a release. Firms
	// that restrict news trading mostly say two minutes before and after.
	WindowMin int `json:"windowMin"`
	// Telegram sends the warning to the phone as well as the page.
	Telegram bool `json:"telegram"`
	// ChartLines marks the releases on intraday charts.
	ChartLines bool `json:"chartLines"`
}

// DefaultPrefs is what an account starts with: the red folder for the dollar,
// euro and pound — the releases that move gold and the majors.
func DefaultPrefs() Prefs {
	return Prefs{
		Currencies: []string{"USD", "EUR", "GBP"},
		Impact:     store.ImpactHigh, LeadMin: 15, WindowMin: 2,
		Telegram: true, ChartLines: true,
	}
}

// Validate normalises p in place and says what is wrong with it.
func (p *Prefs) Validate() error {
	seen := map[string]bool{}
	clean := []string{}
	for _, c := range p.Currencies {
		c = strings.ToUpper(strings.TrimSpace(c))
		if !slices.Contains(Currencies, c) {
			return fmt.Errorf("bilinmeyen para birimi %q", c)
		}
		if !seen[c] {
			seen[c] = true
			clean = append(clean, c)
		}
	}
	p.Currencies = clean
	if p.Impact != store.ImpactHigh && p.Impact != store.ImpactMedium {
		return errors.New("etki düzeyi high ya da medium olmalı")
	}
	if p.LeadMin < 0 || p.LeadMin > 240 {
		return errors.New("uyarı süresi 0 ile 240 dakika arasında olmalı")
	}
	if p.WindowMin < 0 || p.WindowMin > 30 {
		return errors.New("yasak penceresi 0 ile 30 dakika arasında olmalı")
	}
	return nil
}

// Load reads an account's settings, or the defaults if it never saved any.
func Load(st *store.Store, owner string) Prefs {
	p := DefaultPrefs()
	if err := st.Pref(owner, PrefKey, &p); err != nil {
		return DefaultPrefs()
	}
	if p.Validate() != nil {
		return DefaultPrefs()
	}
	return p
}

// Matches reports whether an event is one the account counts down to.
func (p Prefs) Matches(e store.CalendarEvent) bool {
	switch e.Impact {
	case store.ImpactHigh:
	case store.ImpactMedium:
		if p.Impact != store.ImpactMedium {
			return false
		}
	default:
		return false
	}
	if len(p.Currencies) == 0 || e.Currency == "ALL" {
		return true
	}
	return slices.Contains(p.Currencies, e.Currency)
}

// Group is the events that share one moment — a CPI print comes with its
// core figure and a y/y in the same second, and is one thing to wait out.
type Group struct {
	Time   time.Time
	Events []store.CalendarEvent
}

// Upcoming groups the matching timed events in (from, to], earliest first.
func (p Prefs) Upcoming(events []store.CalendarEvent, from, to time.Time) []Group {
	var out []Group
	for _, e := range events {
		if !e.Timed() || !p.Matches(e) || !e.Time.After(from) || e.Time.After(to) {
			continue
		}
		if n := len(out); n > 0 && out[n-1].Time.Equal(e.Time) {
			out[n-1].Events = append(out[n-1].Events, e)
			continue
		}
		out = append(out, Group{Time: e.Time, Events: []store.CalendarEvent{e}})
	}
	return out
}
