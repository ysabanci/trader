package demo

import (
	"errors"
	"fmt"
	"log"
	"math"
	"strconv"

	"trader/internal/notify"
	"trader/internal/store"
)

// A position ties up its value over the leverage, its margin, for as long as it is open. A
// demo opens no more than it has margin for, as at a broker: what it is worth at the prices
// now, less what its open positions tie up. Where a loss eats into that margin nothing is
// closed for it; the limits of a firm come long before.

// Lend sets how many times its margin a position may be worth, by the demo and then the
// symbol. Without it, and where it says 0, no margin is asked for.
func (e *Engine) Lend(lever func(a store.DemoAccount) func(symbol string) float64) { e.lever = lever }

// MarginOf is what p ties up where it may be worth lever times its margin.
func MarginOf(p store.DemoPosition, lever float64) float64 {
	if !(lever > 0) {
		return 0
	}
	return p.Entry * p.Contract * p.Rate * p.Lots / lever
}

var errMargin = errors.New("teminat yetmiyor")

// covers is errMargin, with the figures, where p's demo has not the margin for it. An order
// that will wait is held to all the demo is worth: what is open now may be closed by the
// time it fills, which is when it is asked again. e.deal is held.
func (e *Engine) covers(p store.DemoPosition, waits bool) error {
	if e.lever == nil {
		return nil
	}
	a, err := e.store.Demo(p.Owner, p.DemoID)
	if err != nil {
		return err
	}
	leverOf := e.lever(a)
	lever := leverOf(p.Symbol)
	need := MarginOf(p, lever)
	if need == 0 {
		return nil
	}
	has, where := a.Balance, "boşta"
	used := 0.0
	e.mu.Lock()
	for _, x := range e.positionsLocked(a.ID) {
		if q, ok := e.quotes[x.Symbol]; ok { // else it is worth what it was opened at
			has += x.PnLAt(q.closeAt(x.Side), e.now())
		}
		used += MarginOf(x, leverOf(x.Symbol))
	}
	e.mu.Unlock()
	if waits {
		where = "hesapta"
	} else {
		has -= used
	}
	if need <= has*(1+1e-9) {
		return nil
	}
	has = max(has, 0)
	most := math.Floor(has/need*p.Lots*100+1e-6) / 100
	return fmt.Errorf("%w: %s lot 1:%s kaldıraçla %s $ ister, %s %s $ var; en çok %s lot açılabilir",
		errMargin, lots(p.Lots), strconv.FormatFloat(lever, 'f', -1, 64), dollars(math.Ceil(need)), where, dollars(math.Floor(has)), lots(most))
}

// turnDown cancels an order whose demo had not the margin for it when its price came. when
// is fill's.
func (e *Engine) turnDown(o store.DemoOrder, when string) {
	if err := e.store.CancelDemoOrder(o.Owner, o.ID, e.now()); err != nil {
		if !errors.Is(err, store.ErrDemoGone) {
			log.Printf("demo: emir %d iptal edilemedi: %v", o.ID, err)
		}
		return
	}
	e.say(o.Owner, fmt.Sprintf("⚠️ %s %s %s %s %s emri iptal: teminat yetmedi%s", e.nameOf(o.DemoID), notify.Symbol(o.Symbol), o.Side, lots(o.Lots),
		typeName(o.Type), also(when)), map[string]any{"event": "cancel", "order": o.ID})
}

// dollars writes a whole amount by its thousands: 220,000.
func dollars(v float64) string {
	s := strconv.FormatFloat(v, 'f', 0, 64)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
