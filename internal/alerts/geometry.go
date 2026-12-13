// Package alerts watches live prices against the alerts people set and tells
// them — on the page and over Telegram — the moment one is met.
package alerts

import (
	"encoding/json"
	"math"

	"trader/internal/store"
)

// FromDrawing reads the alert geometry a drawing implies. A level is a price,
// a sloped line is two anchors, a box is a price band; anything else cannot
// carry an alert and reports ok=false. It is the one place drawing data is
// interpreted, called both when an alert is set on a drawing and whenever
// that drawing is saved again, so dragging the line moves its alert.
func FromDrawing(tool string, data json.RawMessage) (kind string, price float64, points []store.AlertPoint, ok bool) {
	var d struct {
		Points []struct {
			Time  float64 `json:"time"`
			Price float64 `json:"price"`
		} `json:"points"`
	}
	// The panel sends a drawing's data as a JSON string holding the JSON, and
	// it is stored that way; unwrap it before reading the object inside.
	var inner string
	if json.Unmarshal(data, &inner) == nil {
		data = json.RawMessage(inner)
	}
	if err := json.Unmarshal(data, &d); err != nil || len(d.Points) == 0 {
		return "", 0, nil, false
	}
	pts := make([]store.AlertPoint, 0, len(d.Points))
	for _, p := range d.Points {
		pts = append(pts, store.AlertPoint{Time: int64(math.Round(p.Time)), Price: p.Price})
	}
	switch tool {
	case "horizontal", "horizontalRay", "liquidity", "levelLine", "priceLabel":
		if pts[0].Price <= 0 {
			return "", 0, nil, false
		}
		return store.AlertPrice, pts[0].Price, nil, true
	case "trend", "ray", "extended", "infoLine", "arrow":
		if len(pts) < 2 || pts[0].Time == pts[1].Time {
			return "", 0, nil, false
		}
		return store.AlertLine, 0, pts[:2], true
	case "rectangle", "fvg", "orderBlock", "breaker":
		if len(pts) < 2 || pts[0].Price == pts[1].Price {
			return "", 0, nil, false
		}
		return store.AlertZone, 0, pts[:2], true
	}
	return "", 0, nil, false
}

// lineAt is the price of the line through two anchors at epoch second t.
//
// Extended past both ends on purpose: the break a trend line is drawn to catch
// happens after the second anchor, usually well after it, and an alert that
// went quiet at the end of the drawn segment would miss exactly that.
func lineAt(pts []store.AlertPoint, t int64) float64 {
	a, b := pts[0], pts[1]
	if a.Time == b.Time {
		return a.Price
	}
	return a.Price + (b.Price-a.Price)*float64(t-a.Time)/float64(b.Time-a.Time)
}

// crossed reports whether a move from prev to cur went through level in the
// direction cond asks for, and which way it went. Touching counts once the
// price reaches the level; sitting on it does not count again.
func crossed(cond string, prev, cur, level float64) (bool, string) {
	up := prev < level && cur >= level
	down := prev > level && cur <= level
	switch cond {
	case store.CondUp:
		return up, store.CondUp
	case store.CondDown:
		return down, store.CondDown
	case store.CondCross:
		if up {
			return true, store.CondUp
		}
		if down {
			return true, store.CondDown
		}
	}
	return false, ""
}

// entered reports a move from outside a band to inside it.
func entered(prev, cur, a, b float64) bool {
	lo, hi := math.Min(a, b), math.Max(a, b)
	in := func(p float64) bool { return p >= lo && p <= hi }
	return !in(prev) && in(cur)
}

// zoneMet reports whether a move met a zone alert's condition: into the
// band, or out of it.
func zoneMet(cond string, prev, cur, a, b float64) bool {
	if cond == store.CondExit {
		return entered(cur, prev, a, b)
	}
	return entered(prev, cur, a, b)
}
