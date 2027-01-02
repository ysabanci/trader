// Package demo runs the demo account: play money traded at live prices.
//
// Orders fill and stops trigger here, on the server, against the same quotes
// the panel shows, so a position is looked after whether or not a page is
// open. A buy fills at the ask and a sell at the bid, as on a broker; where a
// feed gives no bid and ask (the polled markets) both are the last price.
// A stop or target is checked on every quote and closes at the price that
// quote offers, so a market that jumps a level fills beyond it — slippage, as
// a stop order really gets.
package demo

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"trader/internal/live"
	"trader/internal/notify"
	"trader/internal/prop"
	"trader/internal/store"
)

// maxQuoteAge is how old a price may be and still fill a market order or a
// close. The polled markets refresh every few seconds; past this the feed has
// stopped and the price on screen is not one anybody could deal at.
const maxQuoteAge = 3 * time.Minute

// Valuer says, for a symbol, how many units one lot is and what one unit of
// its quote currency is worth in the account's (US dollars).
type Valuer func(ctx context.Context, symbol string) (contract, rate float64, err error)

// Quote is the price a symbol can be dealt at now, or, with its market shut for
// the broker's weekend or a holiday (Closed), the one it closed at: what a
// position is worth and orders are held to until it opens, and nobody deals at.
// Opens is when that is, after a holiday (live.Quote).
type Quote struct {
	Bid, Ask float64
	At       time.Time
	Closed   bool
	Opens    time.Time
}

func quoteOf(q live.Quote) (Quote, bool) {
	if q.Closed {
		// The price that still moves is the perpetual's alone.
		return Quote{Bid: q.Market, Ask: q.Market, At: q.Received, Closed: true, Opens: q.Opens}, q.Market > 0
	}
	if !(q.Price > 0) {
		return Quote{}, false
	}
	out := Quote{Bid: q.Bid, Ask: q.Ask, At: q.Received}
	if !(out.Bid > 0) || !(out.Ask > 0) || out.Bid > out.Ask {
		out.Bid, out.Ask = q.Price, q.Price
	}
	if out.At.IsZero() {
		out.At = time.Now()
	}
	return out, true
}

// openAt and closeAt are the prices a side deals at: a long opens at the ask
// and closes at the bid, a short the other way round.
func (q Quote) openAt(side string) float64 {
	if side == "short" {
		return q.Bid
	}
	return q.Ask
}

func (q Quote) closeAt(side string) float64 {
	if side == "short" {
		return q.Ask
	}
	return q.Bid
}

// Engine keeps the pending orders and open positions in memory, by symbol,
// and checks each quote against them.
type Engine struct {
	store *store.Store
	hub   *live.Hub
	value Valuer
	// fee is what one lot worth value dollars costs owner to open and close;
	// nil, or 0, is free of commission.
	fee func(owner string, demo int64, symbol string, value float64) float64
	// swap is what a night takes from one lot of a position, below 0, or gives
	// it; nil, or 0, is free of swap.
	swap func(p store.DemoPosition) float64
	// lever is how many times its margin a position may be worth (Lend).
	lever func(a store.DemoAccount) func(symbol string) float64
	// tell sends owner a one-line message (Telegram), publish tells owner's
	// pages something changed. Either may be nil.
	tell    func(owner, text string)
	publish func(owner string, data map[string]any)
	now     func() time.Time

	// deal is held while anything opens or closes and while a trial is judged.
	// A close moves a position out of open and its result onto the balance, in
	// the store and in here; judged between the two, a demo that has just taken
	// a profit would look as if it had never had it. It is taken before mu.
	deal sync.Mutex

	mu     sync.Mutex
	orders map[string][]store.DemoOrder    // symbol -> pending
	open   map[string][]store.DemoPosition // symbol -> open
	quotes map[string]Quote
	// moved holds the open positions whose MAE or MFE changed since they
	// were last written: every quote can move them, so they are written
	// every flushEvery rather than on every tick.
	moved map[int64]bool
	// followed holds the ones whose stop has moved by itself since then.
	followed map[int64]bool
	// trials holds the running demos that are held to rules, by id.
	trials map[int64]*trial

	// bars reads closed candles (ReadBars); barDone is the newest one read for
	// each symbol, away when an earlier run last read them and looked when this
	// one last wrote that down. Only the candle loop touches them.
	bars         BarSource
	barDone      map[string]time.Time
	away, looked time.Time
}

// flushEvery is how often the excursions the quotes moved are written. A
// restart loses at most this much of them; the close writes the final ones.
const flushEvery = 30 * time.Second

// New returns an engine over st. hub may be nil in tests, which feed quotes
// through OnQuote.
func New(st *store.Store, hub *live.Hub, value Valuer) *Engine {
	return &Engine{
		store: st, hub: hub, value: value, now: time.Now,
		orders: map[string][]store.DemoOrder{}, open: map[string][]store.DemoPosition{},
		quotes: map[string]Quote{}, moved: map[int64]bool{}, followed: map[int64]bool{}, barDone: map[string]time.Time{},
		trials: map[int64]*trial{},
	}
}

// Tell sets where the engine's messages go.
func (e *Engine) Tell(tell func(owner, text string), publish func(owner string, data map[string]any)) {
	e.tell, e.publish = tell, publish
}

// Charge sets what a lot costs an owner to deal, asked once as it opens.
func (e *Engine) Charge(fee func(owner string, demo int64, symbol string, value float64) float64) {
	e.fee = fee
}

// Overnight sets what holding a position over a night costs. It is asked as one
// opens and stays the position's own.
func (e *Engine) Overnight(swap func(p store.DemoPosition) float64) {
	e.swap = swap
}

func (e *Engine) swapOf(p store.DemoPosition) float64 {
	if e.swap == nil {
		return 0
	}
	return e.swap(p)
}

func (e *Engine) feeOf(p store.DemoPosition) float64 {
	if e.fee == nil {
		return 0
	}
	return max(0, e.fee(p.Owner, p.DemoID, p.Symbol, p.Entry*p.Contract*p.Rate))
}

// Load reads the pending orders and open positions from the store.
func (e *Engine) Load() error {
	orders, err := e.store.DemoPending("")
	if err != nil {
		return err
	}
	open, err := e.store.DemoOpen("")
	if err != nil {
		return err
	}
	ruled, err := e.store.RuledDemos()
	if err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.trials = map[int64]*trial{}
	for _, a := range ruled {
		e.trials[a.ID] = &trial{a: a}
	}
	e.orders, e.open = map[string][]store.DemoOrder{}, map[string][]store.DemoPosition{}
	for _, o := range orders {
		e.orders[o.Symbol] = append(e.orders[o.Symbol], o)
	}
	for _, p := range open {
		e.open[p.Symbol] = append(e.open[p.Symbol], p)
	}
	return nil
}

// Run watches the hub's quotes until ctx is done.
func (e *Engine) Run(ctx context.Context) {
	if err := e.Load(); err != nil {
		log.Printf("demo: okunamadı: %v", err)
	}
	// What the market did while nothing ran comes before its price now: a stop
	// it went through then closes there, not where the first quote stands.
	e.away = e.lastLook()
	first, stop := context.WithTimeout(ctx, firstLook)
	e.CheckBars(first)
	stop()
	e.review()
	go e.barLoop(ctx)
	events, cancel := e.hub.Subscribe()
	defer cancel()
	tick := time.NewTicker(flushEvery)
	defer tick.Stop()
	defer e.Flush()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			e.Flush()
		case ev, ok := <-events:
			if !ok {
				return
			}
			if q, isQuote := ev.Data.(live.Quote); isQuote && ev.Type == "quote" {
				if dq, ok := quoteOf(q); ok {
					e.OnQuote(q.Symbol, dq)
				}
			}
		}
	}
}

// Flush writes the MAE and MFE the quotes have moved since the last flush, and
// the stops that followed them. The pages work out a following stop from the same
// prices; told here, they read what it is.
func (e *Engine) Flush() {
	e.mu.Lock()
	var due, stops []store.DemoPosition
	for _, ps := range e.open {
		for _, p := range ps {
			if e.moved[p.ID] {
				due = append(due, p)
			}
			if e.followed[p.ID] {
				stops = append(stops, p)
			}
		}
	}
	e.moved, e.followed = map[int64]bool{}, map[int64]bool{}
	var days []store.DemoAccount
	for _, t := range e.trials {
		if t.moved {
			days, t.moved = append(days, t.a), false
		}
	}
	e.mu.Unlock()
	for _, a := range days {
		if err := e.store.SaveDemoDay(a); err != nil {
			log.Printf("demo: %d günü yazılamadı: %v", a.ID, err)
		}
	}
	for _, p := range due {
		if err := e.store.SetDemoExcursions(p.ID, p.MAE, p.MFE); err != nil {
			log.Printf("demo: pozisyon %d MAE/MFE yazılamadı: %v", p.ID, err)
		}
	}
	for _, p := range stops {
		if err := e.store.SetDemoStop(p); err != nil {
			log.Printf("demo: pozisyon %d stop'u yazılamadı: %v", p.ID, err)
		}
		e.tellPages(p.Owner, map[string]any{"event": "modify", "position": p.ID})
	}
}

// errShut answers whoever would deal in a market that is closed.
var errShut = errors.New("piyasa kapalı; pazar 17:00'de (New York) açılır")

// shut is errShut for q's market, with the date it opens on after a holiday.
func (q Quote) shut() error {
	if q.Opens.IsZero() {
		return errShut
	}
	return fmt.Errorf("piyasa kapalı; %s günü 17:00'de (New York) açılır", q.Opens.Format("02.01.2006"))
}

// atTheClose allows an order at the very price a closed market stands at, which the
// ticket offers: it waits for the open like any other.
func atTheClose(q Quote, price float64) bool { return q.Closed && price == q.Bid }

// dealing is quote for a trade made now: an open market's.
func (e *Engine) dealing(symbol string) (Quote, error) {
	q, err := e.quote(symbol)
	if err == nil && q.Closed {
		err = q.shut()
	}
	return q, err
}

// quote returns symbol's latest price, from what the engine has seen or the
// hub's memory, if it is fresh enough to deal at. A closed market's stands.
func (e *Engine) quote(symbol string) (Quote, error) {
	e.mu.Lock()
	q, ok := e.quotes[symbol]
	e.mu.Unlock()
	if !ok && e.hub != nil {
		if lq, found := e.hub.Quotes()[symbol]; found {
			q, ok = quoteOf(lq)
		}
	}
	if !ok {
		return Quote{}, errors.New("bu sembolün canlı fiyatı yok; grafiği açıp birkaç saniye sonra tekrar dene")
	}
	if !q.Closed && e.now().Sub(q.At) > maxQuoteAge {
		return Quote{}, errors.New("fiyat akışı durmuş; canlı fiyat gelmeden işlem yapılamaz")
	}
	return q, nil
}

// OnQuote fills the orders and closes the positions a new price reaches. In the
// weekend it only keeps what the market closed at: the first price after it finds
// everything as Friday left it, and what it jumps over it reaches.
func (e *Engine) OnQuote(symbol string, q Quote) {
	e.deal.Lock()
	e.mu.Lock()
	// A day opens with what stood before this price.
	for _, t := range e.heldLocked(symbol) {
		e.turnLocked(t, e.now())
	}
	if q.Closed {
		e.quotes[symbol] = q
		e.mu.Unlock()
		e.deal.Unlock()
		return
	}
	e.quotes[symbol] = q
	var fills []store.DemoOrder
	keep := e.orders[symbol][:0]
	for _, o := range e.orders[symbol] {
		if triggered(o, q) {
			fills = append(fills, o)
		} else {
			keep = append(keep, o)
		}
	}
	e.orders[symbol] = keep
	type hit struct {
		p       store.DemoPosition
		outcome string
	}
	var hits []hit
	stay := e.open[symbol][:0]
	for _, p := range e.open[symbol] {
		if p.Stretch(q.closeAt(p.Side)) {
			e.moved[p.ID] = true
		}
		if p.Follow(q.closeAt(p.Side), e.now()) {
			p.Changed, e.followed[p.ID] = e.now().UTC(), true
		}
		if out := reached(p, q); out != "" {
			delete(e.moved, p.ID)
			delete(e.followed, p.ID)
			hits = append(hits, hit{p, out})
		} else {
			stay = append(stay, p)
		}
	}
	e.open[symbol] = stay
	e.mu.Unlock()

	for _, h := range hits {
		e.close(h.p, q.closeAt(h.p.Side), h.outcome, "")
	}
	e.judge(symbol)
	e.deal.Unlock()
	for _, o := range fills {
		e.fill(o, q, "")
	}
}

// triggered reports whether a pending order's price has been reached.
func triggered(o store.DemoOrder, q Quote) bool {
	px := q.openAt(o.Side)
	switch {
	case o.Side == "long" && o.Type == store.DemoLimit:
		return px <= o.Price
	case o.Side == "long" && o.Type == store.DemoStop:
		return px >= o.Price
	case o.Side == "short" && o.Type == store.DemoLimit:
		return px >= o.Price
	case o.Side == "short" && o.Type == store.DemoStop:
		return px <= o.Price
	}
	return false
}

// reached says how an open position ends at this price: "stop", "target", or
// "" while it stays open.
func reached(p store.DemoPosition, q Quote) string {
	px := q.closeAt(p.Side)
	if p.Side == "long" {
		switch {
		case p.Stop > 0 && px <= p.Stop:
			return store.DemoHitSL
		case p.Target > 0 && px >= p.Target:
			return store.DemoHitTP
		}
		return ""
	}
	switch {
	case p.Stop > 0 && px >= p.Stop:
		return store.DemoHitSL
	case p.Target > 0 && px <= p.Target:
		return store.DemoHitTP
	}
	return ""
}

// fill opens the position a pending order was waiting for. when says which
// candle showed it, for one no sample did.
func (e *Engine) fill(o store.DemoOrder, q Quote, when string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	contract, rate, err := e.value(ctx, o.Symbol)
	if err != nil {
		// Without a value the position cannot be priced; the order waits
		// for the next quote rather than opening something unmeasurable.
		log.Printf("demo: emir %d doldurulamadı: %v", o.ID, err)
		e.mu.Lock()
		e.orders[o.Symbol] = append(e.orders[o.Symbol], o)
		e.mu.Unlock()
		return
	}
	p := store.DemoPosition{
		Owner: o.Owner, DemoID: o.DemoID, Symbol: o.Symbol, Side: o.Side, Lots: o.Lots, Entry: q.openAt(o.Side),
		EntryTime: e.now().UTC(), Stop: o.Stop, Target: o.Target, Contract: contract, Rate: rate,
	}
	p.Fee, p.Swap = e.feeOf(p), e.swapOf(p)
	p.Stretch(q.closeAt(p.Side))
	e.deal.Lock()
	defer e.deal.Unlock()
	if errors.Is(e.covers(p, false), errMargin) {
		e.turnDown(o, when)
		return
	}
	p, err = e.store.OpenDemoPosition(p, o.ID)
	if err != nil {
		if !errors.Is(err, store.ErrDemoGone) && !errors.Is(err, store.ErrDemoOver) {
			log.Printf("demo: emir %d doldurulamadı: %v", o.ID, err)
		}
		return
	}
	e.mu.Lock()
	e.open[p.Symbol] = append(e.open[p.Symbol], p)
	e.mu.Unlock()
	e.say(o.Owner, fmt.Sprintf("📈 %s %s %s %s @ %s (%s doldu)%s", e.nameOf(p.DemoID), notify.Symbol(p.Symbol), p.Side, lots(p.Lots),
		notify.Price(p.Entry), typeName(o.Type), also(when)), map[string]any{"event": "fill", "order": o.ID, "position": p.ID})
}

// also adds a remark to a message's line.
func also(remark string) string {
	if remark == "" {
		return ""
	}
	return " · " + remark
}

// close ends a position whose stop or target was reached. when is fill's.
// e.deal is held.
func (e *Engine) close(p store.DemoPosition, price float64, outcome, when string) {
	if outcome == store.DemoHitSL && p.Stop != p.FirstStop {
		// The history keeps the stop that was hit, not the one last written.
		if err := e.store.SetDemoStop(p); err != nil {
			log.Printf("demo: pozisyon %d stop'u yazılamadı: %v", p.ID, err)
		}
	}
	done, err := e.store.CloseDemoPosition(p.Owner, p.ID, price, outcome, e.now(), p.MAE, p.MFE)
	if err != nil {
		if !errors.Is(err, store.ErrDemoGone) {
			log.Printf("demo: pozisyon %d kapatılamadı: %v", p.ID, err)
			// Put it back so the next quote tries again.
			e.mu.Lock()
			e.open[p.Symbol] = append(e.open[p.Symbol], p)
			e.mu.Unlock()
		}
		return
	}
	e.book(p, done.Booked, e.now())
	icon, what := "🛑", "SL"
	if outcome == store.DemoHitTP {
		icon, what = "🎯", "TP"
	}
	e.say(p.Owner, fmt.Sprintf("%s %s %s %s %s %s · %s%s", icon, e.nameOf(p.DemoID), notify.Symbol(p.Symbol), p.Side, what,
		notify.Price(price), money(done.PnL), also(when)), map[string]any{"event": outcome, "position": p.ID})
	e.settle(p.DemoID, when)
}

func (e *Engine) say(owner, text string, data map[string]any) {
	if e.tell != nil {
		e.tell(owner, text)
	}
	if e.publish != nil {
		data["text"] = text
		e.publish(owner, data)
	}
}

// OrderRequest is an order as the page sends it. Type "market" fills now;
// "limit" and "stop" wait for Price.
type OrderRequest struct {
	// Demo is which of the owner's demos it is for, 0 the one before them.
	Demo   int64   `json:"demo"`
	Symbol string  `json:"symbol"`
	Side   string  `json:"side"`
	Type   string  `json:"type"`
	Lots   float64 `json:"lots"`
	Price  float64 `json:"price"`
	Stop   float64 `json:"stop"`
	Target float64 `json:"target"`
}

// Place takes an order: a market order opens a position at the current price,
// a limit or stop order waits for its price.
func (e *Engine) Place(ctx context.Context, owner string, r OrderRequest) (any, error) {
	r.Symbol = strings.TrimSpace(r.Symbol)
	if r.Symbol == "" {
		return nil, errors.New("sembol gerekli")
	}
	if r.Side != "long" && r.Side != "short" {
		return nil, errors.New("yön long ya da short olmalı")
	}
	if !(r.Lots > 0) || r.Lots > 1e6 || math.IsInf(r.Lots, 0) {
		return nil, errors.New("lot sıfırdan büyük olmalı")
	}
	if r.Stop < 0 || r.Target < 0 {
		return nil, errors.New("SL ve TP negatif olamaz")
	}
	a, err := e.store.DemoAccountOf(owner)
	if r.Demo != 0 {
		a, err = e.store.Demo(owner, r.Demo)
	}
	if err != nil {
		return nil, err
	}
	if err := ended(a); err != nil {
		return nil, err
	}
	if what := prop.MarketsFor(a.Rules).Lacks(r.Symbol); what != "" {
		return nil, fmt.Errorf("%s hesabında %s yok", a.Rules.Firm, what)
	}
	q, err := e.quote(r.Symbol)
	if err != nil {
		return nil, err
	}
	switch r.Type {
	case "market":
		if q.Closed {
			return nil, q.shut()
		}
		px := q.openAt(r.Side)
		if err := checkLevels(r.Side, px, r.Stop, r.Target); err != nil {
			return nil, err
		}
		contract, rate, err := e.value(ctx, r.Symbol)
		if err != nil {
			return nil, fmt.Errorf("pozisyon değerlenemedi: %w", err)
		}
		p := store.DemoPosition{
			Owner: owner, DemoID: a.ID, Symbol: r.Symbol, Side: r.Side, Lots: r.Lots, Entry: px, EntryTime: e.now().UTC(),
			Stop: r.Stop, Target: r.Target, Contract: contract, Rate: rate,
		}
		p.Fee, p.Swap = e.feeOf(p), e.swapOf(p)
		p.Stretch(q.closeAt(p.Side))
		e.deal.Lock()
		defer e.deal.Unlock()
		if err := e.takes(a.ID); err != nil {
			return nil, err
		}
		if err := e.covers(p, false); err != nil {
			return nil, err
		}
		p, err = e.store.OpenDemoPosition(p, 0)
		if err != nil {
			return nil, err
		}
		e.mu.Lock()
		e.open[p.Symbol] = append(e.open[p.Symbol], p)
		e.mu.Unlock()
		e.say(owner, fmt.Sprintf("📈 %s %s %s %s @ %s", e.nameOf(p.DemoID), notify.Symbol(p.Symbol), p.Side, lots(p.Lots), notify.Price(p.Entry)),
			map[string]any{"event": "open", "position": p.ID})
		return p, nil
	case store.DemoLimit, store.DemoStop:
		if !(r.Price > 0) {
			return nil, errors.New("bekleyen emir için fiyat gerekli")
		}
		o := store.DemoOrder{Owner: owner, DemoID: a.ID, Symbol: r.Symbol, Side: r.Side, Type: r.Type, Lots: r.Lots,
			Price: r.Price, Stop: r.Stop, Target: r.Target, Created: e.now().UTC()}
		if triggered(o, q) && !atTheClose(q, r.Price) {
			// A buy limit above the market, or a buy stop below it, would fill
			// at once: that is a market order typed in the wrong box.
			return nil, fmt.Errorf("%s emri bu fiyatta hemen dolar; %s", typeName(r.Type), wrongSide(r.Side, r.Type))
		}
		if err := checkLevels(r.Side, r.Price, r.Stop, r.Target); err != nil {
			return nil, err
		}
		contract, rate, unvalued := e.value(ctx, r.Symbol)
		e.deal.Lock()
		defer e.deal.Unlock()
		if err := e.takes(a.ID); err != nil {
			return nil, err
		}
		if unvalued == nil { // else it is asked as it fills, which waits for a value
			if err := e.covers(store.DemoPosition{Owner: owner, DemoID: a.ID, Symbol: r.Symbol, Lots: r.Lots, Entry: r.Price, Contract: contract, Rate: rate}, true); err != nil {
				return nil, err
			}
		}
		o, err := e.store.AddDemoOrder(o)
		if err != nil {
			return nil, err
		}
		e.mu.Lock()
		e.orders[o.Symbol] = append(e.orders[o.Symbol], o)
		e.mu.Unlock()
		if e.publish != nil {
			e.publish(owner, map[string]any{"event": "order", "order": o.ID})
		}
		return o, nil
	}
	return nil, fmt.Errorf("bilinmeyen emir türü %q", r.Type)
}

// checkLevels refuses a stop or target on the wrong side of the price it is
// measured from: it would close the position the moment it opened.
func checkLevels(side string, px, stop, target float64) error {
	if side == "long" {
		if stop > 0 && stop >= px {
			return fmt.Errorf("long'da SL fiyatın (%s) altında olmalı", notify.Price(px))
		}
		if target > 0 && target <= px {
			return fmt.Errorf("long'da TP fiyatın (%s) üstünde olmalı", notify.Price(px))
		}
		return nil
	}
	if stop > 0 && stop <= px {
		return fmt.Errorf("short'ta SL fiyatın (%s) üstünde olmalı", notify.Price(px))
	}
	if target > 0 && target >= px {
		return fmt.Errorf("short'ta TP fiyatın (%s) altında olmalı", notify.Price(px))
	}
	return nil
}

func wrongSide(side, typ string) string {
	switch {
	case side == "long" && typ == store.DemoLimit:
		return "buy limit fiyatın altında olmalı"
	case side == "long":
		return "buy stop fiyatın üstünde olmalı"
	case typ == store.DemoLimit:
		return "sell limit fiyatın üstünde olmalı"
	}
	return "sell stop fiyatın altında olmalı"
}

// Cancel cancels a pending order.
func (e *Engine) Cancel(owner string, id int64) error {
	if err := e.store.CancelDemoOrder(owner, id, e.now()); err != nil {
		return err
	}
	e.mu.Lock()
	for sym, os := range e.orders {
		keep := os[:0]
		for _, o := range os {
			if o.ID != id {
				keep = append(keep, o)
			}
		}
		e.orders[sym] = keep
	}
	e.mu.Unlock()
	if e.publish != nil {
		e.publish(owner, map[string]any{"event": "cancel", "order": id})
	}
	return nil
}

// Move changes a pending order's price, stop and target, under the same rules
// as placing it.
func (e *Engine) Move(owner string, id int64, price, stop, target float64) (store.DemoOrder, error) {
	var o store.DemoOrder
	found := false
	e.mu.Lock()
	for _, os := range e.orders {
		for _, x := range os {
			if x.ID == id && x.Owner == owner {
				o, found = x, true
			}
		}
	}
	e.mu.Unlock()
	if !found {
		return o, store.ErrDemoGone
	}
	if !(price > 0) || stop < 0 || target < 0 {
		return o, errors.New("fiyat sıfırdan büyük, SL ve TP negatif olmamalı")
	}
	q, err := e.quote(o.Symbol)
	if err != nil {
		return o, err
	}
	next := o
	next.Price, next.Stop, next.Target, next.Changed = price, stop, target, e.now().UTC()
	if triggered(next, q) && !atTheClose(q, price) {
		return o, fmt.Errorf("%s emri bu fiyatta hemen dolar; %s", typeName(o.Type), wrongSide(o.Side, o.Type))
	}
	if err := checkLevels(o.Side, price, stop, target); err != nil {
		return o, err
	}
	if err := e.store.MoveDemoOrder(owner, id, price, stop, target, next.Changed); err != nil {
		return o, err
	}
	e.mu.Lock()
	for i, x := range e.orders[o.Symbol] {
		if x.ID == id {
			e.orders[o.Symbol][i] = next
		}
	}
	e.mu.Unlock()
	if e.publish != nil {
		e.publish(owner, map[string]any{"event": "move", "order": id})
	}
	return next, nil
}

// find returns owner's open position id.
func (e *Engine) find(owner string, id int64) (store.DemoPosition, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, ps := range e.open {
		for _, p := range ps {
			if p.ID == id && p.Owner == owner {
				return p, true
			}
		}
	}
	return store.DemoPosition{}, false
}

// Close closes an open position at the current price: lots of it when lots is
// above 0 and below what is open, all of it otherwise.
func (e *Engine) Close(owner string, id int64, lots float64) (store.DemoPosition, error) {
	p, ok := e.find(owner, id)
	if !ok {
		return p, store.ErrDemoGone
	}
	if lots < 0 || math.IsNaN(lots) || math.IsInf(lots, 0) {
		return p, errors.New("lot negatif olamaz")
	}
	q, err := e.dealing(p.Symbol)
	if err != nil {
		return p, err
	}
	e.deal.Lock()
	defer e.deal.Unlock()
	e.mu.Lock()
	if t := e.trials[p.DemoID]; t != nil {
		e.turnLocked(t, e.now())
	}
	e.mu.Unlock()
	// A hair under the whole position is all of it: what is left would be
	// float noise nobody could close.
	if lots > 0 && lots < p.Lots*(1-1e-9) {
		return e.closePart(p, lots, q.closeAt(p.Side))
	}
	done, err := e.store.CloseDemoPosition(owner, id, q.closeAt(p.Side), store.DemoClosed, e.now(), p.MAE, p.MFE)
	if err != nil {
		return done, err
	}
	e.book(p, done.Booked, e.now())
	e.tellPages(owner, map[string]any{"event": "close", "position": id})
	e.settle(p.DemoID, "")
	return done, nil
}

// CloseAll closes what owner has open in one demo, each at its price now, and
// says what that put on the balance. What nobody can deal in at the moment, its
// market shut or its price stopped, stays open and comes back in left.
func (e *Engine) CloseAll(owner string, demo int64) (done, left []store.DemoPosition, booked float64, err error) {
	e.mu.Lock()
	var all []store.DemoPosition
	for _, ps := range e.open {
		for _, p := range ps {
			if p.Owner == owner && p.DemoID == demo {
				all = append(all, p)
			}
		}
	}
	e.mu.Unlock()
	slices.SortFunc(all, func(a, b store.DemoPosition) int { return cmp.Compare(a.ID, b.ID) })
	for _, p := range all {
		if _, err := e.dealing(p.Symbol); err != nil {
			left = append(left, p)
			continue
		}
		x, err := e.Close(owner, p.ID, 0)
		if errors.Is(err, store.ErrDemoGone) {
			continue // its stop, or the end of the demo, came first
		}
		if err != nil {
			return done, left, booked, err
		}
		done, booked = append(done, x), booked+x.Booked
	}
	return done, left, booked, nil
}

// closePart closes lots of p at price and keeps the rest open. e.deal is held.
func (e *Engine) closePart(p store.DemoPosition, lots, price float64) (store.DemoPosition, error) {
	left, err := e.store.PartCloseDemoPosition(p.Owner, p.ID, lots, price, e.now())
	if err != nil {
		return left, err
	}
	e.mu.Lock()
	for i, x := range e.open[p.Symbol] {
		if x.ID == p.ID {
			x.Lots, x.ClosedLots, x.ClosedSum, x.Realized = left.Lots, left.ClosedLots, left.ClosedSum, left.Realized
			x.Swapped, x.Parted = left.Swapped, left.Parted
			e.open[p.Symbol][i] = x
			left.MAE, left.MFE = x.MAE, x.MFE
		}
	}
	e.paidLocked(p.DemoID, left.Booked, e.now())
	e.mu.Unlock()
	e.tellPages(p.Owner, map[string]any{"event": "partial", "position": p.ID})
	e.settle(p.DemoID, "")
	return left, nil
}

// Modify moves an open position's stop and target; 0 removes one. Each must
// still be on its own side of the price the position would close at now.
func (e *Engine) Modify(owner string, id int64, stop, target float64) (store.DemoPosition, error) {
	return e.Levels(owner, id, &stop, &target)
}

// Levels is Modify for one level or both: nil leaves the one there is, which for a
// stop that follows the price is not the one a page has read. Moved by hand, such a
// stop goes on from the distance it is given; removed, nothing moves it any more.
func (e *Engine) Levels(owner string, id int64, stop, target *float64) (store.DemoPosition, error) {
	return e.change(owner, id, func(p *store.DemoPosition, px float64) error {
		was := p.Stop
		if stop != nil {
			p.Stop = *stop
		}
		if target != nil {
			p.Target = *target
		}
		if p.Stop < 0 || p.Target < 0 {
			return errors.New("SL ve TP negatif olamaz")
		}
		if err := checkLevels(p.Side, px, p.Stop, p.Target); err != nil {
			return err
		}
		if p.Stop == 0 {
			p.Trail, p.EvenAt = 0, 0
		} else if p.Trail > 0 && p.Stop != was {
			p.Trail = store.Tidy(p.Ahead(px, p.Stop))
		}
		if p.EvenAt > 0 && p.Ahead(p.Stop, p.EvenPrice(e.now())) >= 0 {
			p.EvenAt = 0 // it is there already
		}
		return nil
	})
}

// Follow sets what moves an open position's stop by itself. With trail it stays as
// far behind the best price as it stands from the price now; with even it goes, once
// the position is ahead by what its first stop risked, to where nothing is lost.
// What is on already goes on as it is.
func (e *Engine) Follow(owner string, id int64, trail, even bool) (store.DemoPosition, error) {
	return e.change(owner, id, func(p *store.DemoPosition, px float64) error {
		if (trail || even) && !(p.Stop > 0) {
			return errors.New("önce SL koy: takip onun uzaklığından başlar")
		}
		switch far := p.Ahead(px, p.Stop); {
		case !trail:
			p.Trail = 0
		case p.Trail > 0:
		case !(far > 0):
			return errors.New("fiyat stop'un ötesinde; takip başlatılamaz")
		default:
			p.Trail = store.Tidy(far)
		}
		switch at, ok := p.OneR(); {
		case !even:
			p.EvenAt = 0
		case p.EvenAt > 0:
		case p.Ahead(p.Stop, p.EvenPrice(e.now())) >= 0:
			return errors.New("stop zaten başabaşta ya da ilerisinde")
		case !ok:
			return errors.New("1R ilk stop'tan ölçülür; bu pozisyonun ilk stop'u zarar tarafında değildi")
		default:
			p.EvenAt = at
		}
		return nil
	})
}

// change moves an open position's levels by edit, which is given what it could close
// at now, and writes them. No quote comes between what edit saw and what it left.
func (e *Engine) change(owner string, id int64, edit func(p *store.DemoPosition, px float64) error) (store.DemoPosition, error) {
	e.deal.Lock()
	defer e.deal.Unlock()
	p, ok := e.find(owner, id)
	if !ok {
		return p, store.ErrDemoGone
	}
	q, err := e.quote(p.Symbol)
	if err != nil {
		return p, err
	}
	if err := edit(&p, q.closeAt(p.Side)); err != nil {
		return p, err
	}
	if p.FirstStop == 0 {
		p.FirstStop = p.Stop
	}
	p.Changed = e.now().UTC()
	if err := e.store.SaveDemoLevels(owner, p, p.Changed); err != nil {
		return p, err
	}
	e.mu.Lock()
	for i, x := range e.open[p.Symbol] {
		if x.ID == id {
			e.open[p.Symbol][i] = p
		}
	}
	e.mu.Unlock()
	if e.publish != nil {
		e.publish(owner, map[string]any{"event": "modify", "position": id})
	}
	return p, nil
}

// Reset starts owner's free demo over at balance, refusing while a position is
// open in the one it takes the place of; that one's pending orders go with it.
func (e *Engine) Reset(owner string, balance float64) (store.DemoAccount, error) {
	e.deal.Lock()
	defer e.deal.Unlock()
	was, err := e.store.FreeDemo(owner)
	if err != nil && !errors.Is(err, store.ErrNoDemo) {
		return was, err
	}
	a, err := e.store.ResetDemo(owner, balance, e.now())
	if err != nil {
		return a, err
	}
	e.mu.Lock()
	e.dropOrdersOfLocked(was.ID)
	e.mu.Unlock()
	e.tellPages(owner, map[string]any{"event": "reset"})
	return a, nil
}

// Forget drops owner's pending orders and open positions from memory, once
// the store no longer has the account they belong to.
func (e *Engine) Forget(owner string) {
	e.deal.Lock()
	defer e.deal.Unlock()
	e.mu.Lock()
	defer e.mu.Unlock()
	e.forgetLocked(owner)
}

func (e *Engine) forgetLocked(owner string) {
	for sym, os := range e.orders {
		e.orders[sym] = slices.DeleteFunc(os, func(o store.DemoOrder) bool { return o.Owner == owner })
	}
	for id, t := range e.trials {
		if t.a.Owner == owner {
			delete(e.trials, id)
		}
	}
	for sym, ps := range e.open {
		e.open[sym] = slices.DeleteFunc(ps, func(p store.DemoPosition) bool { return p.Owner == owner })
	}
}

// Adopt takes up owner's pending orders and open positions as the store has
// them, for an account whose rows were written there directly.
func (e *Engine) Adopt(owner string) error {
	e.deal.Lock()
	defer e.deal.Unlock()
	orders, err := e.store.DemoPending(owner)
	if err != nil {
		return err
	}
	open, err := e.store.DemoOpen(owner)
	if err != nil {
		return err
	}
	ruled, err := e.store.RuledDemos()
	if err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.forgetLocked(owner)
	for _, a := range ruled {
		if a.Owner == owner {
			e.trials[a.ID] = &trial{a: a}
		}
	}
	for _, o := range orders {
		e.orders[o.Symbol] = append(e.orders[o.Symbol], o)
	}
	for _, p := range open {
		e.open[p.Symbol] = append(e.open[p.Symbol], p)
	}
	return nil
}

// Quote returns the price symbol can be dealt at now, for the page.
func (e *Engine) Quote(symbol string) (Quote, bool) {
	q, err := e.quote(symbol)
	return q, err == nil
}

func typeName(t string) string {
	if t == store.DemoStop {
		return "stop"
	}
	return "limit"
}

func lots(v float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", v), "0"), ".")
}

// money writes a P&L as the messages do: sign, two decimals, dollars.
func money(v float64) string {
	sign := "+"
	if v < 0 {
		sign, v = "−", -v
	}
	return fmt.Sprintf("%s%.2f$", sign, v)
}
