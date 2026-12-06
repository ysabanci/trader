package alerts

import (
	"time"

	"trader/internal/levels"
	"trader/internal/store"
)

// A level alert follows one of the detector's levels — the previous day's
// high, the Asian low, the midnight open — rather than a fixed price. The
// detector is read once a minute per symbol (CheckSweeps), and when the day
// or the week turns its reading carries the new level: an every-time alert
// then waits for that one, reporting each level at most once. The level the
// alert last reported is told apart by when the level became known (From).

// sweepAlertKinds are what the older "swept" switch watches: the levels it
// names. The London range came later, for level alerts, and does not join it
// unasked.
var sweepAlertKinds = map[levels.Kind]bool{
	levels.PrevDayHigh: true, levels.PrevDayLow: true,
	levels.PrevWeekHigh: true, levels.PrevWeekLow: true,
	levels.AsiaHigh: true, levels.AsiaLow: true,
}

// levelLocked returns the level a touch-level alert watches now, and whether
// it is one to watch: known by now and not yet reported. Caller holds e.mu.
func (e *Engine) levelLocked(a *store.Alert, now time.Time) (levels.Level, bool) {
	if a.Cond != store.CondCross {
		return levels.Level{}, false
	}
	l, ok := e.lvl[a.Symbol][levels.Kind(a.Level)]
	if !ok || l.Price <= 0 || now.Before(l.From) || !e.firedAtLocked(a).Before(l.From) {
		return levels.Level{}, false
	}
	return l, true
}

// checkLevelSweeps fires sweep-level alerts whose level the detector has seen
// traded through and closed back from, after the alert was set.
func (e *Engine) checkLevelSweeps(list []*store.Alert, now time.Time) {
	for _, a := range list {
		if a.Cond != store.CondSweep {
			continue
		}
		e.mu.Lock()
		l, ok := e.lvl[a.Symbol][levels.Kind(a.Level)]
		if !ok || l.Swept == nil || !l.Swept.After(a.Created) || !e.armedLocked(a.ID, a.Symbol) ||
			expired(a, now) || !e.firedAtLocked(a).Before(l.From) {
			e.mu.Unlock()
			continue
		}
		e.lastFire[a.ID] = now
		if a.Mode == store.ModeOnce {
			e.disarmLocked(a.ID, a.Symbol)
		}
		price := e.last[a.Symbol]
		if price <= 0 {
			price = l.Price
		}
		e.mu.Unlock()
		e.fire(a, price, "", *l.Swept, sweepDetail(l), "")
	}
}
