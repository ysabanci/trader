package alerts

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"trader/internal/market"
	"trader/internal/notify"
	"trader/internal/store"
)

// BarSource reads a symbol's candles, the ones its chart shows.
type BarSource func(ctx context.Context, symbol string, iv market.Interval, from, to time.Time) ([]market.Candle, error)

// Prices reach the engine as samples: one a second from a stream, one every
// fifteen seconds from a polled source. A spike between two samples never
// shows in them, and an alert at its tip stayed silent. Candles hold what the
// samples miss, and a candle is final once it has closed (the feed downloads
// it again after its boundary), so the engine also reads them:
//
//   - a touch alert looks at every one-minute candle that closed since the
//     last look;
//   - a close alert, set to fire only when a candle of its timeframe closes
//     beyond the level, at that timeframe's last two closed candles.

// barEvery is how often candles are looked at: how late a touch between two
// samples, or a close, can be noticed.
const barEvery = 15 * time.Second

// wickLookback caps how far back one-minute candles are read after a pause
// (a restart, a failed read): an older touch is not news any more. The message
// says which minute it was.
const wickLookback = time.Hour

// closeLookback is the same for the candles a close alert waits for, beyond
// the few of its own timeframe that are always read.
const closeLookback = 24 * time.Hour

// lateClose is how old a close may be and still be told without its hour.
const lateClose = 2 * time.Minute

// lookKey keeps when the candles were last read, so that a run knows what the
// one before it did not see.
const lookKey = "alerts.look"

// lastLook is when an earlier run last read the candles; zero on the first.
func (e *Engine) lastLook() time.Time {
	var t time.Time
	if err := e.store.Pref("", lookKey, &t); err != nil && !errors.Is(err, store.ErrNoPref) {
		log.Printf("alerts: son bakış okunamadı: %v", err)
	}
	return t
}

// barReadTimeout bounds one candle read.
const barReadTimeout = 30 * time.Second

var trTime = time.FixedZone("TRT", 3*3600)

// frameNames say a timeframe the way a message does.
var frameNames = map[string]string{
	"1m": "1 dk", "5m": "5 dk", "15m": "15 dk", "30m": "30 dk", "1h": "1 saatlik", "4h": "4 saatlik", "1d": "günlük",
}

func (e *Engine) barLoop(ctx context.Context) {
	t := time.NewTicker(barEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			e.CheckBars(ctx)
		}
	}
}

// CheckBars reads the candles that closed since the last look and fires the
// alerts they cross.
func (e *Engine) CheckBars(ctx context.Context) {
	if e.bars == nil {
		return
	}
	now := e.now()
	touch := map[string][]*store.Alert{}
	closes := map[string][]*store.Alert{} // symbol|timeframe
	e.mu.Lock()
	for sym, list := range e.armed {
		for _, a := range list {
			switch {
			case a.Kind == store.AlertSweep:
			case a.Close == "":
				touch[sym] = append(touch[sym], a)
			default:
				k := sym + "|" + a.Close
				closes[k] = append(closes[k], a)
			}
		}
	}
	e.mu.Unlock()
	e.behind = false
	for sym, list := range touch {
		if ctx.Err() != nil {
			return
		}
		e.checkWicks(ctx, now, sym, list)
	}
	for key, list := range closes {
		if ctx.Err() != nil {
			return
		}
		e.checkCloses(ctx, now, key, list)
	}

	// Once a minute is as often as a candle closes. With a read failed there
	// are candles left to see, and the mark waits for them.
	if !e.behind && now.Sub(e.looked) >= time.Minute {
		if err := e.store.SetPref("", lookKey, now, now); err != nil {
			log.Printf("alerts: son bakış yazılamadı: %v", err)
			return
		}
		e.looked = now
	}
}

type barHit struct {
	a     *store.Alert
	dir   string
	price float64
	extra string
}

// checkWicks fires touch alerts a closed one-minute candle went through. The
// candle's order is known only at its open: a move up through the level is
// one that opened below it and reached it, a move down one that opened above
// it and reached it. A candle that began before the alert was set is not
// read, as its range may come from before; samples cover that minute.
func (e *Engine) checkWicks(ctx context.Context, now time.Time, sym string, list []*store.Alert) {
	forming := now.Truncate(time.Minute)
	newest := forming.Add(-time.Minute)
	e.mu.Lock()
	done, seen := e.wickDone[sym]
	e.mu.Unlock()
	if seen && !done.Before(newest) {
		return // no candle has closed since the last look
	}
	from := newest
	switch oldest := forming.Add(-wickLookback); {
	case seen:
		from = maxT(done.Add(time.Minute), oldest)
	case !e.away.IsZero() && e.away.Before(newest):
		// A run's first look begins with the minute the last run ended in.
		from = maxT(e.away.Truncate(time.Minute), oldest)
	}
	c, cancel := context.WithTimeout(ctx, barReadTimeout)
	cs, err := e.bars(c, sym, market.Min1, from, forming)
	cancel()
	if err != nil {
		log.Printf("alerts: %s dakika mumları okunamadı: %v", sym, err)
		e.behind = true
		return
	}
	var hits []barHit
	e.mu.Lock()
	// Moved on whether or not the source had the candles: a closed market
	// has none, and asking again each round would find none either.
	e.wickDone[sym] = newest
	for _, b := range cs {
		if b.Time.Before(from) || b.Time.After(newest) {
			continue
		}
		for _, a := range list {
			if !e.armedLocked(a.ID, sym) || expired(a, now) || b.Time.Before(a.Created) {
				continue
			}
			if !e.firedAtLocked(a).Before(b.Time) {
				continue // already reported in this candle, by a sample
			}
			if a.Mode == store.ModeEvery && now.Sub(e.lastFire[a.ID]) < cooldown {
				continue
			}
			probe := a
			if a.Kind == store.AlertLevel {
				// The level as it stands, and only candles after it existed.
				l, live := e.levelLocked(a, now)
				if !live || b.Time.Before(l.From) {
					continue
				}
				cp := *a
				cp.Kind, cp.Price = store.AlertPrice, l.Price
				probe = &cp
			}
			ok, dir, level := touchedIn(probe, b)
			if !ok {
				continue
			}
			e.lastFire[a.ID] = now
			if a.Mode == store.ModeOnce {
				e.disarmLocked(a.ID, sym)
			}
			hits = append(hits, barHit{a, dir, level, b.Time.In(trTime).Format("15:04") + " mumunda"})
		}
	}
	e.mu.Unlock()
	for _, h := range hits {
		e.fire(h.a, h.price, h.dir, now, "", h.extra)
	}
}

// touchedIn reports whether candle b went through a's level, which way, and
// the level it went through.
func touchedIn(a *store.Alert, b market.Candle) (bool, string, float64) {
	if a.Kind == store.AlertZone {
		lo, hi := minF(a.Points[0].Price, a.Points[1].Price), maxF(a.Points[0].Price, a.Points[1].Price)
		if a.Cond == store.CondExit {
			// Opened inside the band and reached past one of its edges.
			if b.Open < lo || b.Open > hi {
				return false, "", 0
			}
			switch {
			case b.High > hi:
				return true, store.CondExit, hi
			case b.Low < lo:
				return true, store.CondExit, lo
			}
			return false, "", 0
		}
		switch {
		case b.Open < lo && b.High >= lo:
			return true, store.CondEnter, lo
		case b.Open > hi && b.Low <= hi:
			return true, store.CondEnter, hi
		}
		return false, "", 0
	}
	level := a.Price
	if a.Kind == store.AlertLine {
		level = lineAt(a.Points, b.Time.Add(30*time.Second).Unix())
	}
	up := b.Open < level && b.High >= level
	down := b.Open > level && b.Low <= level
	switch {
	case up && (a.Cond == store.CondUp || a.Cond == store.CondCross):
		return true, store.CondUp, level
	case down && (a.Cond == store.CondDown || a.Cond == store.CondCross):
		return true, store.CondDown, level
	}
	return false, "", 0
}

// checkCloses fires close alerts of one symbol and timeframe: a candle closed
// beyond the level the one before it closed short of, or, for a zone, inside
// it from outside (outside from inside, for an exit alert). Every candle that
// closed since the last look is held to the one before it, for a late source
// or a restart brings more than one at once. A candle that closed before the
// alert was set does not count; one that was forming then does.
func (e *Engine) checkCloses(ctx context.Context, now time.Time, key string, list []*store.Alert) {
	sym, frame, _ := strings.Cut(key, "|")
	iv := market.Interval(frame)
	dur := iv.Duration()
	if dur <= 0 {
		return
	}
	e.mu.Lock()
	next, after := e.closeNext[key], e.closeDone[key]
	e.mu.Unlock()
	if now.Before(next) {
		return
	}
	if after.IsZero() && !e.away.IsZero() {
		after = e.away.Add(-dur) // what was forming when the last run ended
	}
	span := 6 * dur
	if !after.IsZero() {
		span = max(span, min(now.Sub(after)+2*dur, closeLookback))
	}

	closed, err := e.closedBars(ctx, now, sym, iv, span)
	if err == nil && len(closed) < 2 {
		// Across a weekend the candle before the last is days back.
		closed, err = e.closedBars(ctx, now, sym, iv, 4*24*time.Hour)
	}
	if err != nil {
		log.Printf("alerts: %s %s mumları okunamadı: %v", sym, frame, err)
		e.behind = true
		e.mu.Lock()
		e.closeNext[key] = now.Add(time.Minute)
		e.mu.Unlock()
		return
	}
	var hits []barHit
	e.mu.Lock()
	if len(closed) < 2 || !closed[len(closed)-1].Time.After(e.closeDone[key]) {
		// Nothing new yet: the source has not caught up, or the market is
		// shut. Ask again in a minute.
		e.closeNext[key] = now.Add(min(dur, time.Minute))
		e.mu.Unlock()
		return
	}
	newest := closed[len(closed)-1]
	e.closeDone[key] = newest.Time
	e.closeNext[key] = newest.Time.Add(2 * dur)
	for i := 1; i < len(closed); i++ {
		p, b := closed[i-1], closed[i]
		if !b.Time.After(after) || (after.IsZero() && i < len(closed)-1) {
			continue // seen before; with nothing to go by, only the newest is news
		}
		pAt, bAt := p.Time.Add(dur), b.Time.Add(dur)
		for _, a := range list {
			if !e.armedLocked(a.ID, sym) || expired(a, now) || !bAt.After(a.Created) {
				continue
			}
			if !e.firedAtLocked(a).Before(bAt) {
				continue // this close was reported already
			}
			var ok bool
			var dir string
			switch a.Kind {
			case store.AlertPrice:
				ok, dir = crossed(a.Cond, p.Close, b.Close, a.Price)
			case store.AlertLine:
				// Each close against the line where it stood then.
				ok, dir = crossed(a.Cond, p.Close-lineAt(a.Points, pAt.Unix()), b.Close-lineAt(a.Points, bAt.Unix()), 0)
			case store.AlertZone:
				ok, dir = zoneMet(a.Cond, p.Close, b.Close, a.Points[0].Price, a.Points[1].Price), a.Cond
			}
			if !ok {
				continue
			}
			e.lastFire[a.ID] = now
			if a.Mode == store.ModeOnce {
				e.disarmLocked(a.ID, sym)
			}
			extra := fmt.Sprintf("%s kapanış %s", frameNames[frame], notify.Price(b.Close))
			if now.Sub(bAt) > lateClose {
				extra += " (" + bAt.In(trTime).Format("15:04") + ")"
			}
			hits = append(hits, barHit{a, dir, b.Close, extra})
		}
	}
	e.mu.Unlock()
	for _, h := range hits {
		e.fire(h.a, h.price, h.dir, now, "", h.extra)
	}
}

// closedBars reads the candles of the last span that have closed by now.
func (e *Engine) closedBars(ctx context.Context, now time.Time, sym string, iv market.Interval, span time.Duration) ([]market.Candle, error) {
	c, cancel := context.WithTimeout(ctx, barReadTimeout)
	defer cancel()
	cs, err := e.bars(c, sym, iv, now.Add(-span), now)
	if err != nil {
		return nil, err
	}
	out := cs[:0:0]
	for _, b := range cs {
		if !b.Time.Add(iv.Duration()).After(now) {
			out = append(out, b)
		}
	}
	return out, nil
}

// armedLocked reports whether alert id is still armed: a sample may have
// fired a once-alert while its candles were being read. Caller holds e.mu.
func (e *Engine) armedLocked(id int64, symbol string) bool {
	for _, a := range e.armed[symbol] {
		if a.ID == id {
			return true
		}
	}
	return false
}

// firedAtLocked is when a last fired, as far as anything knows: this run's
// record, or the stored one from before a restart. Caller holds e.mu.
func (e *Engine) firedAtLocked(a *store.Alert) time.Time {
	t := e.lastFire[a.ID]
	if a.Triggered != nil && a.Triggered.After(t) {
		t = *a.Triggered
	}
	return t
}

func expired(a *store.Alert, now time.Time) bool {
	return a.Expires != nil && now.After(*a.Expires)
}

func maxT(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
