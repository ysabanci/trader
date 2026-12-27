package alerts

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"sync"
	"time"

	"trader/internal/levels"
	"trader/internal/live"
	"trader/internal/notify"
	"trader/internal/store"
)

// Notifier delivers a message to Telegram. kind (notify.KindAlert or
// notify.KindSweep) decides which chats it reaches.
type Notifier interface {
	// Tell sends an account's message where it reads it, and reports
	// whether it went anywhere.
	Tell(owner, kind, text string) bool
}

// SweepSource reads a symbol's ChartGo levels, swept ones marked.
type SweepSource func(ctx context.Context, symbol string) ([]levels.Level, error)

// cooldown keeps an every-time alert from firing on each tick while the price
// chops back and forth across its level: one message per minute at most.
const cooldown = time.Minute

// sweepEvery is how often swept levels are looked for. The detector reads
// closed bars (15 minutes), so asking more often finds nothing new.
const sweepEvery = time.Minute

// Engine holds the armed alerts in memory, keyed by symbol, and checks every
// live price against them: a cross is a move from the previous price to this
// one that went through the level, so nothing between two prices is missed
// and a price sitting on a level does not fire it twice.
type Engine struct {
	store  *store.Store
	hub    *live.Hub
	tg     Notifier    // nil: no Telegram configured
	sweeps SweepSource // nil: sweep alerts never fire
	bars   BarSource   // nil: only live samples are checked, and close alerts never fire
	now    func() time.Time

	mu       sync.Mutex
	armed    map[string][]*store.Alert // symbol -> armed alerts
	last     map[string]float64        // symbol -> previous price
	lastFire map[int64]time.Time
	seen     map[int64]map[string]bool // sweep alert -> levels already reported

	lvl       map[string]map[levels.Kind]levels.Level // symbol -> the detector's last reading, for level alerts
	wickDone  map[string]time.Time                    // symbol -> last one-minute candle looked at
	closeDone map[string]time.Time                    // symbol|timeframe -> last closed candle looked at
	closeNext map[string]time.Time                    // symbol|timeframe -> when to look again

	reload chan struct{}

	// away is when an earlier run last read the candles, and looked when this
	// one last wrote that down; behind says a read of this round failed. Only
	// the candle loop touches them.
	away, looked time.Time
	behind       bool
}

// New returns an engine. tg may be nil; it decides per owner where their
// alerts go.
func New(st *store.Store, hub *live.Hub, tg Notifier, sweeps SweepSource, bars BarSource) *Engine {
	return &Engine{
		store: st, hub: hub, tg: tg, sweeps: sweeps, bars: bars,
		now:   time.Now,
		armed: map[string][]*store.Alert{}, last: map[string]float64{},
		lastFire: map[int64]time.Time{}, seen: map[int64]map[string]bool{},
		wickDone: map[string]time.Time{}, closeDone: map[string]time.Time{}, closeNext: map[string]time.Time{},
		lvl:    map[string]map[levels.Kind]levels.Level{},
		reload: make(chan struct{}, 1),
	}
}

// Telegram reports whether alerts can reach a phone at all.
func (e *Engine) Telegram() bool { return e != nil && e.tg != nil }

// Reload asks the engine to read the alerts again after a change.
func (e *Engine) Reload() {
	if e == nil {
		return
	}
	select {
	case e.reload <- struct{}{}:
	default:
	}
}

// Run watches until ctx is done.
func (e *Engine) Run(ctx context.Context) {
	e.load()
	events, cancel := e.hub.Subscribe()
	defer cancel()
	e.away = e.lastLook()
	// Candles are read apart from the samples: a slow read must not hold up
	// the prices queued behind it.
	go e.barLoop(ctx)
	tick := time.NewTicker(sweepEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-e.reload:
			e.load()
		case ev, ok := <-events:
			if !ok {
				return
			}
			if q, isQuote := ev.Data.(live.Quote); isQuote && ev.Type == "quote" {
				e.OnQuote(q)
			}
		case <-tick.C:
			e.Expire()
			e.CheckSweeps(ctx)
		}
	}
}

func (e *Engine) load() {
	all, err := e.store.ActiveAlerts()
	if err != nil {
		log.Printf("alerts: okunamadı: %v", err)
		return
	}
	armed := map[string][]*store.Alert{}
	for i := range all {
		a := all[i]
		armed[a.Symbol] = append(armed[a.Symbol], &a)
	}
	e.mu.Lock()
	for sym := range armed {
		if len(e.armed[sym]) == 0 {
			// Nobody watched it: the price it was last seen at may be days old,
			// and a move measured from there would fire a new alert at once.
			delete(e.last, sym)
		}
	}
	e.armed = armed
	e.mu.Unlock()
}

// OnQuote takes a quote from the stream. A market in its weekend fires nothing:
// the price that still moves is the perpetual's, and the chart the alert stands on
// is still. Where it closed is where Monday's first move is measured from, so a
// level the open jumps over is crossed.
func (e *Engine) OnQuote(q live.Quote) {
	if !q.Closed {
		e.OnPrice(q.Symbol, q.Price)
		return
	}
	e.mu.Lock()
	if e.last[q.Symbol] <= 0 {
		e.last[q.Symbol] = q.Market
	}
	e.mu.Unlock()
}

// OnPrice checks one live price against the symbol's armed alerts.
func (e *Engine) OnPrice(symbol string, price float64) {
	if price <= 0 {
		return
	}
	e.mu.Lock()
	prev := e.last[symbol]
	e.last[symbol] = price
	if prev <= 0 {
		e.mu.Unlock()
		return // the first price only sets where the next move is measured from
	}
	now := e.now()
	type hit struct {
		a     *store.Alert
		dir   string
		price float64
	}
	var hits []hit
	for _, a := range e.armed[symbol] {
		if a.Expires != nil && now.After(*a.Expires) {
			continue // Expire() disarms it; it must not fire in the meantime
		}
		if a.Close != "" || a.Kind == store.AlertSweep {
			continue // waits for its candle to close (CheckBars), or for the detector
		}
		var ok bool
		var dir string
		at := price
		switch a.Kind {
		case store.AlertPrice:
			ok, dir = crossed(a.Cond, prev, price, a.Price)
		case store.AlertLine:
			ok, dir = crossed(a.Cond, prev, price, lineAt(a.Points, now.Unix()))
		case store.AlertZone:
			ok = zoneMet(a.Cond, prev, price, a.Points[0].Price, a.Points[1].Price)
			dir = a.Cond
		case store.AlertLevel:
			if l, live := e.levelLocked(a, now); live {
				ok, dir = crossed(store.CondCross, prev, price, l.Price)
				at = l.Price
			}
		}
		if !ok {
			continue
		}
		if a.Mode == store.ModeEvery && now.Sub(e.lastFire[a.ID]) < cooldown {
			continue
		}
		e.lastFire[a.ID] = now
		if a.Mode == store.ModeOnce {
			e.disarmLocked(a.ID, symbol)
		}
		hits = append(hits, hit{a, dir, at})
	}
	e.mu.Unlock()
	for _, h := range hits {
		e.fire(h.a, h.price, h.dir, now, "", "")
	}
}

// disarmLocked takes an alert out of the armed set. Caller holds e.mu.
func (e *Engine) disarmLocked(id int64, symbol string) {
	list := e.armed[symbol]
	for i, a := range list {
		if a.ID == id {
			e.armed[symbol] = append(list[:i:i], list[i+1:]...)
			return
		}
	}
}

// fire records a trigger and delivers it. A once-alert is disarmed in the
// same write, so a restart cannot deliver it a second time.
// extra, when given, follows the line: what the candle saw.
func (e *Engine) fire(a *store.Alert, price float64, dir string, at time.Time, detail, extra string) {
	once := a.Mode == store.ModeOnce
	if err := e.store.MarkAlertFired(a.ID, at, once); err != nil {
		log.Printf("alerts: %d kaydedilemedi: %v", a.ID, err)
	}
	text := e.message(a, price, dir, detail, extra)
	if e.tg != nil {
		kind := notify.KindAlert
		if a.Kind == store.AlertSweep {
			kind = notify.KindSweep
		}
		e.tg.Tell(a.Owner, kind, text)
	}
	e.hub.Publish(live.Event{Type: "alert", Owner: a.Owner, Data: map[string]any{
		"id": a.ID, "symbol": a.Symbol, "kind": a.Kind, "drawingId": a.DrawingID,
		"price": price, "dir": dir, "text": text, "active": !once, "at": at.UTC(),
	}})
}

// Expire disarms alerts whose time ran out.
func (e *Engine) Expire() {
	now := e.now()
	var gone []*store.Alert
	e.mu.Lock()
	for sym, list := range e.armed {
		for _, a := range list {
			if a.Expires != nil && now.After(*a.Expires) {
				gone = append(gone, a)
				e.disarmLocked(a.ID, sym)
			}
		}
	}
	e.mu.Unlock()
	for _, a := range gone {
		if err := e.store.DisarmAlert(a.ID); err != nil {
			log.Printf("alerts: %d kapatılamadı: %v", a.ID, err)
		}
		e.hub.Publish(live.Event{Type: "alerts", Owner: a.Owner, Data: map[string]any{"expired": a.ID}})
	}
}

// CheckSweeps reports levels newly swept on symbols with a sweep alert. The
// first reading of each alert only records what is already swept: setting the
// alert must not deliver yesterday's sweeps as news.
func (e *Engine) CheckSweeps(ctx context.Context) {
	if e.sweeps == nil {
		return
	}
	e.mu.Lock()
	var watch, levelAlerts []*store.Alert
	need := map[string]bool{}
	for sym, list := range e.armed {
		for _, a := range list {
			switch a.Kind {
			case store.AlertSweep:
				watch = append(watch, a)
				need[sym] = true
			case store.AlertLevel:
				levelAlerts = append(levelAlerts, a)
				need[sym] = true
			}
		}
	}
	e.mu.Unlock()

	// One reading per symbol serves both kinds.
	bySymbol := map[string][]levels.Level{}
	for sym := range need {
		if ctx.Err() != nil {
			return
		}
		c, cancel := context.WithTimeout(ctx, 30*time.Second)
		got, err := e.sweeps(c, sym)
		cancel()
		if err != nil {
			log.Printf("alerts: %s seviyeleri okunamadı: %v", sym, err)
			continue
		}
		bySymbol[sym] = got
		m := make(map[levels.Kind]levels.Level, len(got))
		for _, l := range got {
			m[l.Kind] = l
		}
		e.mu.Lock()
		e.lvl[sym] = m
		e.mu.Unlock()
	}
	e.checkLevelSweeps(levelAlerts, e.now())

	for _, a := range watch {
		lv, ok := bySymbol[a.Symbol]
		if !ok {
			continue
		}
		e.mu.Lock()
		seen, primed := e.seen[a.ID]
		if !primed {
			seen = map[string]bool{}
			e.seen[a.ID] = seen
		}
		var fresh []levels.Level
		for _, l := range lv {
			if l.Swept == nil || !sweepAlertKinds[l.Kind] {
				continue
			}
			key := sweepKey(l)
			if !seen[key] {
				seen[key] = true
				if primed {
					fresh = append(fresh, l)
				}
			}
		}
		once := a.Mode == store.ModeOnce
		if once && len(fresh) > 0 {
			e.disarmLocked(a.ID, a.Symbol)
			fresh = fresh[:1]
		}
		now := e.last[a.Symbol]
		e.mu.Unlock()
		for _, l := range fresh {
			price := now
			if price <= 0 { // no live price yet: the level is the best there is
				price = l.Price
			}
			e.fire(a, price, "", *l.Swept, sweepDetail(l), "")
		}
	}
}

func sweepKey(l levels.Level) string {
	return string(l.Kind) + "|" + strconv.FormatFloat(l.Price, 'f', -1, 64) + "|" + l.From.UTC().Format(time.RFC3339)
}

/* ── message ────────────────────────────────────────────────────────────── */

var toolNames = map[string]string{
	"horizontal": "Yatay çizgi", "horizontalRay": "Yatay ışın", "liquidity": "Likidite",
	"levelLine": "Seviye", "priceLabel": "Fiyat etiketi",
	"trend": "Trend çizgisi", "ray": "Işın", "extended": "Sonsuz çizgi", "infoLine": "Bilgi çizgisi", "arrow": "Ok",
	"rectangle": "Dikdörtgen", "fvg": "FVG", "orderBlock": "Order block", "breaker": "Breaker block",
}

// message says what happened in one line — the symbol, the level and which
// way — and nothing about what it may mean: the chart is there for that, and
// a phone is read at a glance. A note written on the alert follows it.
func (e *Engine) message(a *store.Alert, price float64, dir, detail, extra string) string {
	sym := notify.Symbol(a.Symbol)
	var line string
	switch {
	case detail != "":
		line = fmt.Sprintf("💧 %s %s", sym, detail)
	case a.Kind == store.AlertZone:
		lo, hi := minF(a.Points[0].Price, a.Points[1].Price), maxF(a.Points[0].Price, a.Points[1].Price)
		went := "bölgesine girdi"
		if a.Cond == store.CondExit {
			went = "bölgesinden çıktı"
		}
		line = fmt.Sprintf("🔔 %s %s–%s %s", sym, notify.Price(lo), notify.Price(hi), went)
		if n := toolNames[a.Tool]; n != "" {
			line += " (" + n + ")"
		}
	case a.Kind == store.AlertLine:
		line = fmt.Sprintf("🔔 %s %s %s · %s", sym, nameOf(a, "Çizgi"), dirWord(dir), notify.Price(price))
	case a.Kind == store.AlertLevel:
		line = fmt.Sprintf("🔔 %s %s %s %s", sym, levelName(levels.Kind(a.Level)), notify.Price(price), dirWord(dir))
	default:
		line = fmt.Sprintf("🔔 %s %s %s", sym, notify.Price(a.Price), dirWord(dir))
	}
	if extra != "" {
		line += " · " + extra
	}
	if a.Note != "" {
		line += "\n" + a.Note
	}
	return line
}

// levelNames are the swept levels' names, as the chart writes them.
var levelNames = map[levels.Kind]string{
	levels.PrevDayHigh:   "PDH",
	levels.PrevDayLow:    "PDL",
	levels.PrevWeekHigh:  "PWH",
	levels.PrevWeekLow:   "PWL",
	levels.AsiaHigh:      "Asya yükseği",
	levels.AsiaLow:       "Asya düşüğü",
	levels.LondonHigh:    "Londra yükseği",
	levels.LondonLow:     "Londra düşüğü",
	levels.CurrentDayOpn: "Gece yarısı açılışı",
}

// sweepDetail says which level was swept, at what price.
func sweepDetail(l levels.Level) string {
	name := levelNames[l.Kind]
	if name == "" {
		name = l.Label
	}
	return fmt.Sprintf("%s %s süpürüldü", name, notify.Price(l.Price))
}

func levelName(k levels.Kind) string {
	if n := levelNames[k]; n != "" {
		return n
	}
	return k.Label()
}

func nameOf(a *store.Alert, fallback string) string {
	if n := toolNames[a.Tool]; n != "" {
		return n
	}
	return fallback
}

// dirWord says which way a level was crossed.
func dirWord(dir string) string {
	switch dir {
	case store.CondUp:
		return "yukarı kırıldı"
	case store.CondDown:
		return "aşağı kırıldı"
	}
	return "kesildi"
}

func minF(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
