// Package ictalert tells, as it happens, what the ICT reading finds on a
// watched symbol: a market structure shift, a change in the state of
// delivery, an SMT divergence with its pair, a candle range. Each is told
// once, after the close of the bar that made it a fact, in one line of what
// happened — the chart is there for what it may mean.
package ictalert

import (
	"context"
	"fmt"
	"log"
	"time"

	"trader/internal/ict"
	"trader/internal/keylevels"
	"trader/internal/market"
	"trader/internal/notify"
)

// Event is one thing the reading found, as a message says it.
type Event struct {
	Key   string    // what it is and when, so it is told once
	Kind  string    // mss, cisd, smt or crt (Kinds)
	Frame string    // the timeframe whose bars were read
	Known time.Time // the close that made it a fact
	Text  string
}

// Kinds are the events a reading tells, as an account picks them.
var Kinds = []string{"mss", "cisd", "smt", "crt"}

// crtFrames is the candle a timeframe's bars read ranges on: the 4-hour
// candle from hourly bars, the day from 4-hour ones.
var crtFrames = map[market.Interval]string{market.Hour1: "4h", market.Hour4: "1d"}

// Read finds the events on closed bars cs of interval iv; ps are the pair's
// bars over the same span, for SMT, and may be empty.
func Read(symbol string, iv market.Interval, cs, ps []market.Candle, pair string, inverse bool, at time.Time) []Event {
	d := iv.Duration()
	sym, frame := notify.Symbol(symbol), string(iv)
	closeOf := func(unix int64) time.Time { return time.Unix(unix, 0).UTC().Add(d) }
	var out []Event

	for _, s := range ict.FindShifts(cs, d, false) {
		out = append(out, Event{
			Key:  fmt.Sprintf("mss|%s|%d", frame, s.At),
			Kind: "mss", Frame: frame,
			Known: closeOf(s.At),
			Text:  fmt.Sprintf("⚡ %s %s MSS %s %s%s", sym, frame, arrow(s.Dir), notify.Price(s.Level), took(s, iv)),
		})
	}
	for _, c := range ict.FindCISD(cs) {
		out = append(out, Event{
			Key:  fmt.Sprintf("cisd|%s|%d", frame, c.At),
			Kind: "cisd", Frame: frame,
			Known: closeOf(c.At),
			Text:  fmt.Sprintf("⚡ %s %s CISD %s %s", sym, frame, arrow(c.Dir), notify.Price(c.Level)),
		})
	}
	if pair != "" && len(ps) > 0 {
		other := notify.Symbol(pair)
		for _, v := range ict.FindSMT(cs, ps, d, ict.Options{}.Clamp(), pair, inverse) {
			out = append(out, Event{
				Key:  fmt.Sprintf("smt|%s|%d", frame, v.To),
				Kind: "smt", Frame: frame,
				Known: time.Unix(v.Known, 0).UTC(),
				Text:  fmt.Sprintf("⚡ %s %s SMT %s: %s", sym, frame, arrow(v.Dir), smtWhat(v, sym, other)),
			})
		}
	}
	if f, ok := crtFrames[iv]; ok {
		htf := ict.Resample(cs, f, keylevels.ClockFor(symbol), at)
		for _, r := range ict.FindCRT(htf, f, cs) {
			swept := r.High
			if r.Dir == ict.Up {
				swept = r.Low
			}
			out = append(out, Event{
				Key:  fmt.Sprintf("crt|%s|%d", f, r.End),
				Kind: "crt", Frame: frame,
				Known: time.Unix(r.End, 0).UTC(),
				Text: fmt.Sprintf("⚡ %s %s CRT %s: %s süpürüldü, hedef %s",
					sym, f, arrow(r.Dir), notify.Price(swept), notify.Price(r.Target)),
			})
		}
	}
	return out
}

func arrow(d ict.Dir) string {
	if d == ict.Up {
		return "↑"
	}
	return "↓"
}

// took names the liquidity a shift's raid ran, when it has a name: the
// previous day's or week's extreme, a session's, or the frame above's swing.
func took(s ict.Shift, iv market.Interval) string {
	switch s.Took {
	case "":
		return ""
	case "htf":
		ext := "tepesi"
		if s.Dir == ict.Up {
			ext = "dibi"
		}
		return fmt.Sprintf(" (%s %s alındı)", frameName(ict.FrameAbove(iv.Duration())), ext)
	}
	return " (" + s.Took + " alındı)"
}

func frameName(d time.Duration) string {
	switch {
	case d >= 24*time.Hour:
		return fmt.Sprintf("%dd", int(d/(24*time.Hour)))
	case d >= time.Hour:
		return fmt.Sprintf("%dh", int(d/time.Hour))
	}
	return fmt.Sprintf("%dm", int(d/time.Minute))
}

// smtWhat says which of the two made the new extreme and which did not.
func smtWhat(v ict.Divergence, sym, other string) string {
	high := v.Dir == ict.Down
	word := "tepe"
	if !high {
		word = "dip"
	}
	symNew := v.PriceTo > v.PriceFrom
	if !high {
		symNew = v.PriceTo < v.PriceFrom
	}
	if symNew {
		return fmt.Sprintf("%s yeni %s %s, %s yapmadı", sym, word, notify.Price(v.PriceTo), other)
	}
	return fmt.Sprintf("%s yeni %s yaptı, %s yapmadı (%s)", other, word, sym, notify.Price(v.PriceTo))
}

// Candles reads a symbol's bars between two moments.
type Candles func(ctx context.Context, symbol string, iv market.Interval, from, to time.Time) ([]market.Candle, error)

// Watcher reads a symbol on each of its frames after every bar close and
// sends what is new.
type Watcher struct {
	symbol  string
	frames  []market.Interval
	candles Candles
	send    func(Event)
	now     func() time.Time

	started time.Time
	done    map[market.Interval]time.Time // the last close read, by frame
	seen    map[string]time.Time          // event key -> when it was known
}

// bars is how many closed bars each reading looks at: enough for the
// detectors' swings and the frame above's, as on the chart.
const bars = 400

// settle is how long after a close the reading waits, for the provider to
// have the closed bar.
const settle = 20 * time.Second

// New returns a watcher for symbol on frames. send delivers an event.
func New(symbol string, frames []market.Interval, candles Candles, send func(Event)) *Watcher {
	return &Watcher{
		symbol: symbol, frames: frames, candles: candles, send: send, now: time.Now,
		done: map[market.Interval]time.Time{}, seen: map[string]time.Time{},
	}
}

// Run reads until ctx is done. Nothing known before it started is sent:
// events from before are history, not news.
func (w *Watcher) Run(ctx context.Context) {
	w.begin()
	log.Printf("ictalert: %s %v izleniyor", w.symbol, w.frames)
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			w.Check(ctx)
		}
	}
}

// begin marks where the news starts: the next close of every frame.
func (w *Watcher) begin() {
	w.started = w.now().UTC()
	for _, iv := range w.frames {
		w.done[iv] = w.started.Truncate(iv.Duration())
	}
}

// Check reads every frame whose bar has closed since it was last read.
func (w *Watcher) Check(ctx context.Context) {
	now := w.now().UTC()
	for _, iv := range w.frames {
		d := iv.Duration()
		close := now.Truncate(d)
		if !close.After(w.done[iv]) || now.Before(close.Add(settle)) {
			continue
		}
		if w.read(ctx, iv, close) {
			w.done[iv] = close
		}
	}
	w.prune(now)
}

// read reads one frame at a close, and reports whether it could: a reading
// without the bar that just closed is tried again.
func (w *Watcher) read(ctx context.Context, iv market.Interval, close time.Time) bool {
	d := iv.Duration()
	c, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cs, err := w.candles(c, w.symbol, iv, close.Add(-bars*d), close)
	if err != nil {
		log.Printf("ictalert: %s %s okunamadı: %v", w.symbol, iv, err)
		return false
	}
	cs = closedBy(cs, d, close)
	if len(cs) == 0 || !cs[len(cs)-1].Time.Add(d).Equal(close) {
		return false
	}
	pair, inverse := ict.Pair(w.symbol)
	var ps []market.Candle
	if pair != "" {
		got, perr := w.candles(c, pair, iv, cs[0].Time, close)
		if perr != nil {
			log.Printf("ictalert: %s %s okunamadı: %v", pair, iv, perr)
		} else {
			ps = closedBy(got, d, close)
		}
	}
	for _, e := range Read(w.symbol, iv, cs, ps, pair, inverse, close) {
		if _, ok := w.seen[e.Key]; ok {
			continue
		}
		w.seen[e.Key] = e.Known
		// Only what this close made a fact, and nothing from before the
		// watcher started; an older event first read now is not news.
		if e.Known.After(w.started) && !e.Known.Before(close.Add(-d)) {
			w.send(e)
		}
	}
	return true
}

// prune forgets events old enough that no reading can find them as new.
func (w *Watcher) prune(now time.Time) {
	for k, t := range w.seen {
		if now.Sub(t) > 30*24*time.Hour {
			delete(w.seen, k)
		}
	}
}

// closedBy drops the bars still open at a moment.
func closedBy(cs []market.Candle, d time.Duration, at time.Time) []market.Candle {
	i := len(cs)
	for i > 0 && cs[i-1].Time.Add(d).After(at) {
		i--
	}
	return cs[:i]
}
