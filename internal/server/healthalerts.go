package server

import (
	"context"
	"sort"
	"strings"
	"time"

	"trader/internal/health"
)

// Telegram for the Sistem page: a message when a line has been failing for a
// while, and one when it recovers — never one per error. Warnings stay on
// the page: a news source or one browser's push service is not worth a
// message. The lines are read whole, the way the page reads them, so a
// failure the page only works out (a backup that stopped coming) is told
// too.

const (
	// healthAlertEvery is how often the lines are read.
	healthAlertEvery = time.Minute
	// healthAlertGrace is how long a line must fail before it is told: a
	// stream that reconnects or a send retried in a minute is no news.
	healthAlertGrace = 10 * time.Minute
)

// RunHealthAlerts reads the Sistem page's lines every minute until ctx ends
// and tells notify of each that started or stopped failing.
func (s *Server) RunHealthAlerts(ctx context.Context, notify func(string)) {
	if notify == nil {
		return
	}
	a := newHealthAlerts(healthAlertGrace)
	t := time.NewTicker(healthAlertEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			now := time.Now().UTC()
			var checks []health.Check
			for _, g := range s.healthGroups(now) {
				checks = append(checks, g.Checks...)
			}
			if msg := a.step(now, checks); msg != "" {
				notify(msg)
			}
		}
	}
}

// healthAlerts remembers which lines are failing, since when, and which of
// them were told.
type healthAlerts struct {
	grace time.Duration
	since map[string]time.Time // a failing line → when it was first seen failing
	told  map[string]bool
}

func newHealthAlerts(grace time.Duration) *healthAlerts {
	return &healthAlerts{grace: grace, since: map[string]time.Time{}, told: map[string]bool{}}
}

// step takes one reading of every line and returns the message to send, if
// any: one line per change, failures first.
func (a *healthAlerts) step(now time.Time, checks []health.Check) string {
	var down, up []string
	seen := map[string]bool{}
	for _, c := range checks {
		seen[c.Key] = true
		if c.State == health.Fail {
			first, ok := a.since[c.Key]
			if !ok {
				a.since[c.Key] = now
				first = now
			}
			if !a.told[c.Key] && now.Sub(first) >= a.grace {
				a.told[c.Key] = true
				line := "🔴 " + c.Name
				if c.Err != "" {
					line += " — " + c.Err
				}
				down = append(down, line)
			}
			continue
		}
		if a.told[c.Key] {
			up = append(up, "🟢 "+c.Name+" düzeldi · "+health.Ago(now.Sub(a.since[c.Key]))+" sürdü")
		}
		delete(a.since, c.Key)
		delete(a.told, c.Key)
	}
	// A line gone from the page (a news source switched off) is forgotten
	// without a word.
	for k := range a.since {
		if !seen[k] {
			delete(a.since, k)
			delete(a.told, k)
		}
	}
	if len(down)+len(up) == 0 {
		return ""
	}
	sort.Strings(down)
	sort.Strings(up)
	return "Sistem:\n" + strings.Join(append(down, up...), "\n")
}
