package alerts

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // the message clock must resolve on a host without zoneinfo

	"trader/internal/journal"
	"trader/internal/levels"
	"trader/internal/live"
	"trader/internal/notify"
	"trader/internal/store"
)

// Notifier delivers a message to Telegram. kind (notify.KindAlert or
// notify.KindSweep) decides which chats it reaches.
type Notifier interface {
	Send(kind, text string)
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
	tg     Notifier                // nil: no Telegram configured
	toTG   func(owner string) bool // whose alerts may go to that chat
	sweeps SweepSource             // nil: sweep alerts never fire
	now    func() time.Time
	loc    *time.Location

	mu       sync.Mutex
	armed    map[string][]*store.Alert // symbol -> armed alerts
	last     map[string]float64        // symbol -> previous price
	lastFire map[int64]time.Time
	seen     map[int64]map[string]bool // sweep alert -> levels already reported

	reload chan struct{}
}

// New returns an engine. tg may be nil; toTG decides per owner whether their
// alerts go to the configured chat, which belongs to one person.
func New(st *store.Store, hub *live.Hub, tg Notifier, toTG func(string) bool, sweeps SweepSource) *Engine {
	loc, err := time.LoadLocation("Europe/Istanbul")
	if err != nil {
		loc = time.UTC
	}
	if toTG == nil {
		toTG = func(string) bool { return false }
	}
	return &Engine{
		store: st, hub: hub, tg: tg, toTG: toTG, sweeps: sweeps,
		now: time.Now, loc: loc,
		armed: map[string][]*store.Alert{}, last: map[string]float64{},
		lastFire: map[int64]time.Time{}, seen: map[int64]map[string]bool{},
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
				e.OnPrice(q.Symbol, q.Price)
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
	e.armed = armed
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
		a   *store.Alert
		dir string
	}
	var hits []hit
	for _, a := range e.armed[symbol] {
		if a.Expires != nil && now.After(*a.Expires) {
			continue // Expire() disarms it; it must not fire in the meantime
		}
		var ok bool
		var dir string
		switch a.Kind {
		case store.AlertPrice:
			ok, dir = crossed(a.Cond, prev, price, a.Price)
		case store.AlertLine:
			ok, dir = crossed(a.Cond, prev, price, lineAt(a.Points, now.Unix()))
		case store.AlertZone:
			ok = entered(prev, price, a.Points[0].Price, a.Points[1].Price)
			dir = store.CondEnter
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
		hits = append(hits, hit{a, dir})
	}
	e.mu.Unlock()
	for _, h := range hits {
		e.fire(h.a, price, h.dir, now, "")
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
func (e *Engine) fire(a *store.Alert, price float64, dir string, at time.Time, detail string) {
	once := a.Mode == store.ModeOnce
	if err := e.store.MarkAlertFired(a.ID, at, once); err != nil {
		log.Printf("alerts: %d kaydedilemedi: %v", a.ID, err)
	}
	text := e.message(a, price, dir, at, detail)
	if e.tg != nil && e.toTG(a.Owner) {
		kind := notify.KindAlert
		if a.Kind == store.AlertSweep {
			kind = notify.KindSweep
		}
		e.tg.Send(kind, text)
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
	var watch []*store.Alert
	for _, list := range e.armed {
		for _, a := range list {
			if a.Kind == store.AlertSweep {
				watch = append(watch, a)
			}
		}
	}
	e.mu.Unlock()

	bySymbol := map[string][]levels.Level{}
	for _, a := range watch {
		lv, ok := bySymbol[a.Symbol]
		if !ok {
			c, cancel := context.WithTimeout(ctx, 30*time.Second)
			got, err := e.sweeps(c, a.Symbol)
			cancel()
			if err != nil {
				log.Printf("alerts: %s seviyeleri okunamadı: %v", a.Symbol, err)
				continue
			}
			bySymbol[a.Symbol], lv = got, got
		}
		e.mu.Lock()
		seen, primed := e.seen[a.ID]
		if !primed {
			seen = map[string]bool{}
			e.seen[a.ID] = seen
		}
		var fresh []levels.Level
		for _, l := range lv {
			if l.Swept == nil {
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
			e.fire(a, price, "", *l.Swept, sweepDetail(l, e.loc))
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

func (e *Engine) message(a *store.Alert, price float64, dir string, at time.Time, detail string) string {
	var what string
	switch {
	case detail != "":
		what = detail
	case a.Kind == store.AlertZone:
		what = fmt.Sprintf("%s bölgesine girdi (%s – %s)", nameOf(a, "Bölge"),
			fmtPrice(minF(a.Points[0].Price, a.Points[1].Price)), fmtPrice(maxF(a.Points[0].Price, a.Points[1].Price)))
	case a.Kind == store.AlertLine:
		what = fmt.Sprintf("%s %s", nameOf(a, "Çizgi"), dirWord(dir, "çizginin"))
	default:
		what = fmt.Sprintf("%s %s %s", nameOf(a, "Fiyat"), fmtPrice(a.Price), dirWord(dir, "seviyenin"))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "🔔 %s %s\n%s", Display(a.Symbol), fmtPrice(price), what)
	if a.Note != "" {
		fmt.Fprintf(&b, "\nNot: %s", a.Note)
	}
	fmt.Fprintf(&b, "\n🕒 %s · %s", at.In(e.loc).Format("02.01 15:04"), sessionWord(at))
	return b.String()
}

// sessionWord names the session a moment fell in, as a message says it.
func sessionWord(t time.Time) string {
	s := journal.SessionAt(t)
	if s == "" || s == "seans dışı" {
		return "seans dışı"
	}
	return s + " seansı"
}

// levelNames spell out the swept levels; the chart's short labels (PDH,
// Asya L) say little to someone reading a phone away from it.
var levelNames = map[levels.Kind]string{
	levels.PrevDayHigh:  "önceki gün yükseği (PDH)",
	levels.PrevDayLow:   "önceki gün düşüğü (PDL)",
	levels.PrevWeekHigh: "önceki hafta yükseği (PWH)",
	levels.PrevWeekLow:  "önceki hafta düşüğü (PWL)",
	levels.AsiaHigh:     "Asya seansı yükseği",
	levels.AsiaLow:      "Asya seansı düşüğü",
}

// sweepDetail tells what a sweep was: whose stops were taken, at which
// level and from which window it was measured, how price traded it, and what
// that is usually read as — with the caveat that it is not a signal alone.
func sweepDetail(l levels.Level, loc *time.Location) string {
	name := levelNames[l.Kind]
	if name == "" {
		name = l.Label
	}
	var b strings.Builder
	switch l.Kind {
	case levels.PrevDayHigh, levels.PrevWeekHigh, levels.AsiaHigh:
		fmt.Fprintf(&b, "💧 Buy-side likidite alındı: %s %s\n", name, fmtPrice(l.Price))
		b.WriteString("Fiyat seviyenin üstüne çıkıp altında kapattı; üstteki alış stopları alındı.\n")
		b.WriteString("Okuma: aşağı MSS ve FVG gelirse satış kurulumu olabilir; tek başına sinyal değil.")
	case levels.PrevDayLow, levels.PrevWeekLow, levels.AsiaLow:
		fmt.Fprintf(&b, "💧 Sell-side likidite alındı: %s %s\n", name, fmtPrice(l.Price))
		b.WriteString("Fiyat seviyenin altına inip üstünde kapattı; alttaki satış stopları alındı.\n")
		b.WriteString("Okuma: yukarı MSS ve FVG gelirse alış kurulumu olabilir; tek başına sinyal değil.")
	default:
		fmt.Fprintf(&b, "💧 %s %s süpürüldü", name, fmtPrice(l.Price))
	}
	if !l.WindowStart.IsZero() && !l.WindowEnd.IsZero() {
		fmt.Fprintf(&b, "\nSeviyenin ölçüldüğü aralık: %s – %s", l.WindowStart.In(loc).Format("02.01 15:04"), l.WindowEnd.In(loc).Format("02.01 15:04"))
	}
	return b.String()
}

func nameOf(a *store.Alert, fallback string) string {
	if n := toolNames[a.Tool]; n != "" {
		return n
	}
	return fallback
}

// dirWord says which way a level was crossed and what that means for price;
// of is the level in the genitive ("seviyenin", "çizginin").
func dirWord(dir, of string) string {
	switch dir {
	case store.CondUp:
		return "yukarı kesildi: fiyat " + of + " üstüne geçti"
	case store.CondDown:
		return "aşağı kesildi: fiyat " + of + " altına indi"
	}
	return "kesildi"
}

// Display is how a symbol is written in a message: no provider prefix, no
// Yahoo currency suffix.
func Display(symbol string) string {
	if _, s, ok := strings.Cut(symbol, ":"); ok {
		symbol = s
	}
	return strings.TrimSuffix(symbol, "=X")
}

// fmtPrice writes a price with the precision its size calls for: five places
// for a currency pair, two for an index or a coin in the thousands.
func fmtPrice(p float64) string {
	switch {
	case p >= 1000:
		return strconv.FormatFloat(p, 'f', 2, 64)
	case p >= 10:
		return strconv.FormatFloat(p, 'f', 3, 64)
	default:
		return strconv.FormatFloat(p, 'f', 5, 64)
	}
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
