// Package live streams real-time quotes and bars to the panel.
//
// Collectors run as long-lived goroutines and push into a Hub; the Hub fans out
// to whoever is watching. This is deliberately separate from the request-driven
// candle feed: a terminal that only moves when someone clicks is not live.
package live

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"trader/internal/keylevels"
)

// Event is one message on the wire to the panel.
type Event struct {
	Type string `json:"type"` // "quote", "bar", "status", "news", "alert", "alerts"
	Data any    `json:"data"`
	// Owner, when set, restricts the event to that account's streams: an
	// alert someone set is theirs, unlike a price, which everyone shares.
	Owner string `json:"-"`

	// frame is the event as it goes on the wire, encoded by the first
	// stream to send it and shared by the rest: a quote on every watchlist
	// went through json.Marshal once per open page. A pointer, so the
	// copies the hub hands each subscriber share it; Publish sets it.
	frame *frame
}

type frame struct {
	once sync.Once
	b    []byte
	err  error
}

// Frame returns the event as one server-sent event: "data: ", its JSON,
// and a blank line. An event that went through Publish is encoded once
// however many streams send it, so the bytes are shared: do not change them.
func (ev Event) Frame() ([]byte, error) {
	f := ev.frame
	if f == nil {
		return encodeFrame(ev)
	}
	f.once.Do(func() { f.b, f.err = encodeFrame(ev) })
	return f.b, f.err
}

func encodeFrame(ev Event) ([]byte, error) {
	payload, err := json.Marshal(ev)
	if err != nil {
		return nil, err
	}
	b := make([]byte, 0, len("data: ")+len(payload)+len("\n\n"))
	b = append(b, "data: "...)
	b = append(b, payload...)
	return append(b, "\n\n"...), nil
}

// Quote is the state of an instrument, carrying the columns a watchlist row is
// expected to show.
type Quote struct {
	Symbol      string  `json:"symbol"`
	Price       float64 `json:"price"`
	Open        float64 `json:"open"`
	High        float64 `json:"high"`
	Low         float64 `json:"low"`
	PrevClose   float64 `json:"prevClose"`
	Change      float64 `json:"change"`
	ChangePct   float64 `json:"changePct"`
	Volume      float64 `json:"volume"`
	QuoteVolume float64 `json:"quoteVolume"`
	Bid         float64 `json:"bid"`
	Ask         float64 `json:"ask"`
	Spread      float64 `json:"spread"`
	// Time is the market's own timestamp for the price. For a polled instrument
	// it is the bar the price came from, so it can legitimately be minutes old
	// even when everything is working.
	Time time.Time `json:"time"`
	// Received is when this collector produced the quote, which is what tells a
	// stalled feed apart from a quiet market: a frozen price with a fresh
	// Received means the market is not moving, a stale Received means we stopped
	// hearing from the source. Nothing on screen should look live without it.
	Received time.Time `json:"received"`
	// Closed marks a broker's-day market that is shut (keylevels.BrokerClosed),
	// in its weekend or on a holiday: the chart stands at the last close, while
	// a price that still moves is the perpetual contract trading on.
	Closed bool `json:"closed,omitempty"`
	// Opens is when it opens again, said when a holiday has a part in that: an
	// ordinary weekend ends as every weekend does.
	Opens time.Time `json:"opens,omitzero"`
	// Market is what such a market closed at: what a position is worth, and what
	// alerts and orders go by, until it opens again. Zero while it is not known.
	Market float64 `json:"market,omitempty"`
}

// Bar is a live candle update for the chart. Closed marks the bar as final, so
// the panel knows whether to replace the forming bar or append a new one.
type Bar struct {
	Symbol   string    `json:"symbol"`
	Interval string    `json:"interval"`
	Time     time.Time `json:"time"`
	Open     float64   `json:"open"`
	High     float64   `json:"high"`
	Low      float64   `json:"low"`
	Close    float64   `json:"close"`
	Volume   float64   `json:"volume"`
	Closed   bool      `json:"closed"`
}

// Status reports a collector's connection state so the panel can show honestly
// whether what it displays is live or last-known.
type Status struct {
	Source    string    `json:"source"`
	Connected bool      `json:"connected"`
	Detail    string    `json:"detail,omitempty"`
	Since     time.Time `json:"since"`
}

// Hub fans events out to subscribers and remembers the latest quote per symbol
// so a page that opens mid-session is not blank until the next tick.
//
// A page's stream says what it shows (Narrow), and the hub sends it only
// that: the quotes and bars of its symbols, and of the events addressed to
// an account only its own. Sending every event to every stream and leaving
// each to throw most away cost a channel send and a goroutine wake per
// stream per tick, growing with symbols and pages together. The alert and
// demo engines (Subscribe) still get everything: they price every account.
type Hub struct {
	mu     sync.RWMutex
	subs   map[int]*sub
	nextID int
	closed bool

	// Who gets what. Every subscriber is in subs; a quote or bar goes to
	// wide and to those its symbol's set names, an addressed event to
	// anyone (the engines, owner "") and to its owner's.
	wide    map[int]*sub
	quoteBy map[string]map[int]*sub
	barBy   map[string]map[int]*sub
	anyone  map[int]*sub
	ownerBy map[string]map[int]*sub

	quotes map[string]Quote
	status map[string]Status
}

type sub struct {
	id     int
	ch     chan Event
	owner  string
	narrow bool // false: every quote and bar
	quotes map[string]bool
	bars   map[string]bool
}

// NewHub returns an empty hub.
func NewHub() *Hub {
	return &Hub{
		subs: map[int]*sub{}, wide: map[int]*sub{}, anyone: map[int]*sub{},
		quoteBy: map[string]map[int]*sub{}, barBy: map[string]map[int]*sub{}, ownerBy: map[string]map[int]*sub{},
		quotes: map[string]Quote{}, status: map[string]Status{},
	}
}

// Close ends every subscription.
//
// An event stream is an HTTP request that never finishes on its own, so
// http.Server.Shutdown would wait for it until the timeout expired. Closing the
// subscriber channels lets those handlers return and the server stop promptly.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	for id, s := range h.subs {
		delete(h.subs, id)
		h.drop(s)
		close(s.ch)
	}
}

// Subscribe returns a channel of every event and the function that closes
// it: the engines' subscription, which prices every account.
func (h *Hub) Subscribe() (<-chan Event, func()) {
	s := h.subscribe("")
	return s.C, s.Close
}

// Subscription is a page's stream: the events addressed to its account and
// those meant for everyone, and every quote and bar until Narrow says which.
type Subscription struct {
	C  <-chan Event
	h  *Hub
	id int
}

// SubscribeFor opens owner's subscription. Close it when the stream ends.
func (h *Hub) SubscribeFor(owner string) *Subscription { return h.subscribe(owner) }

func (h *Hub) subscribe(owner string) *Subscription {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		// Already shutting down: hand back a closed channel so the caller
		// finishes immediately instead of blocking on a stream that will never
		// carry anything.
		ch := make(chan Event)
		close(ch)
		return &Subscription{C: ch, id: -1}
	}
	id := h.nextID
	h.nextID++
	// Buffered: a subscriber that stalls drops messages instead of blocking the
	// collector that produced them.
	s := &sub{id: id, ch: make(chan Event, 256), owner: owner}
	h.subs[id] = s
	h.index(s)
	return &Subscription{C: s.ch, h: h, id: id}
}

// Narrow limits the quotes and bars the subscription gets to those of the
// symbols named. The sets are the caller's and must not change afterwards;
// a change is a new Narrow. Events already queued are not taken back.
func (s *Subscription) Narrow(quotes, bars map[string]bool) { s.set(true, quotes, bars) }

// Widen lets every quote and bar through again.
func (s *Subscription) Widen() { s.set(false, nil, nil) }

func (s *Subscription) set(narrow bool, quotes, bars map[string]bool) {
	if s.h == nil {
		return
	}
	h := s.h
	h.mu.Lock()
	defer h.mu.Unlock()
	if x, ok := h.subs[s.id]; ok {
		h.drop(x)
		x.narrow, x.quotes, x.bars = narrow, quotes, bars
		h.index(x)
	}
}

// Close ends the subscription and closes its channel.
func (s *Subscription) Close() {
	if s.h == nil {
		return
	}
	h := s.h
	h.mu.Lock()
	defer h.mu.Unlock()
	if x, ok := h.subs[s.id]; ok {
		delete(h.subs, s.id)
		h.drop(x)
		close(x.ch)
	}
}

// index files s under what it gets; drop takes it out again. Both run with
// h.mu held.
func (h *Hub) index(s *sub) {
	if s.owner == "" {
		h.anyone[s.id] = s
	} else {
		addTo(h.ownerBy, s.owner, s)
	}
	if !s.narrow {
		h.wide[s.id] = s
		return
	}
	for sym := range s.quotes {
		addTo(h.quoteBy, sym, s)
	}
	for sym := range s.bars {
		addTo(h.barBy, sym, s)
	}
}

func (h *Hub) drop(s *sub) {
	delete(h.anyone, s.id)
	removeFrom(h.ownerBy, s.owner, s.id)
	delete(h.wide, s.id)
	for sym := range s.quotes {
		removeFrom(h.quoteBy, sym, s.id)
	}
	for sym := range s.bars {
		removeFrom(h.barBy, sym, s.id)
	}
}

func addTo(m map[string]map[int]*sub, key string, s *sub) {
	set := m[key]
	if set == nil {
		set = map[int]*sub{}
		m[key] = set
	}
	set[s.id] = s
}

// removeFrom takes id out of key's set; an empty set goes, so symbols and
// accounts nobody streams any more leave nothing behind.
func removeFrom(m map[string]map[int]*sub, key string, id int) {
	if set := m[key]; set != nil {
		delete(set, id)
		if len(set) == 0 {
			delete(m, key)
		}
	}
}

// Publish delivers an event to whoever gets it, skipping any subscriber that
// is full. The sets it walks never share a subscriber, so none gets an
// event twice.
func (h *Hub) Publish(ev Event) {
	if ev.frame == nil {
		ev.frame = &frame{}
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.closed {
		return // channels are gone; sending would panic
	}
	switch d := ev.Data.(type) {
	case Quote:
		h.sendTo(h.wide, ev)
		h.sendTo(h.quoteBy[d.Symbol], ev)
	case Bar:
		h.sendTo(h.wide, ev)
		h.sendTo(h.barBy[d.Symbol], ev)
	default:
		if ev.Owner != "" {
			h.sendTo(h.anyone, ev)
			h.sendTo(h.ownerBy[ev.Owner], ev)
			return
		}
		h.sendTo(h.subs, ev)
	}
}

func (h *Hub) sendTo(set map[int]*sub, ev Event) {
	for _, s := range set {
		if ev.Owner != "" && s.owner != "" && s.owner != ev.Owner {
			continue // a quote or bar addressed to one account
		}
		select {
		case s.ch <- ev:
		default: // slow consumer: drop rather than stall the market feed
		}
	}
}

// shut reports whether symbol's market is closed at t, for the broker's weekend
// or a holiday. The clock is asked first: most ticks of a week are settled by it
// alone.
func shut(symbol string, t time.Time) bool {
	return keylevels.BrokerClosed(t) && keylevels.BrokerDay(symbol)
}

// opensAt is q's Opens, as of when it was received.
func opensAt(q Quote) time.Time {
	if q.Closed {
		if at, long := keylevels.BrokerOpens(q.Received); long {
			return at
		}
	}
	return time.Time{}
}

// closedAt is the price q's market closed at, from the quote before it: the last
// one of the week, or what that one knew already. A symbol nobody had open since
// Tuesday has Tuesday's quote before it, which is no close: that one waits for the
// week's last candle (SetClose). Yahoo's price stands still over the weekend and
// is the close itself.
func closedAt(q, prev Quote) float64 {
	switch {
	case !q.Closed:
		return 0
	case strings.HasPrefix(q.Symbol, "yahoo:"):
		return q.Price
	case prev.Closed && prev.Market > 0 && !openedSince(prev.Received, q.Received):
		return prev.Market
	case !prev.Closed && prev.Price > 0 && q.Received.Sub(prev.Received) < 10*time.Minute:
		return prev.Price
	}
	return 0
}

// openedSince reports whether the broker's markets, shut at then, have opened
// by now: what was known of that closure is not this one's.
func openedSince(then, now time.Time) bool {
	at, _ := keylevels.BrokerOpens(then)
	return !now.Before(at)
}

// unclosed reports whether symbol has a weekend's quote and no price it closed at.
func (h *Hub) unclosed(symbol string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	q := h.quotes[symbol]
	return q.Closed && q.Market == 0
}

// SetClose says what symbol's market closed at, for a process that was not
// running to see it. It answers whether that was news.
func (h *Hub) SetClose(symbol string, price float64) bool {
	h.mu.Lock()
	q := h.quotes[symbol]
	news := price > 0 && q.Closed && q.Market == 0
	if news {
		q.Market = price
		h.quotes[symbol] = q
	}
	h.mu.Unlock()
	if news {
		h.Publish(Event{Type: "quote", Data: q})
	}
	return news
}

// PublishQuote records the quote as the symbol's latest and broadcasts it.
func (h *Hub) PublishQuote(q Quote) {
	h.mu.Lock()
	prev := h.quotes[q.Symbol]
	// Collectors that only carry a price (a REST poll) keep the richer fields a
	// full ticker already established, so the row does not flicker to zeroes.
	if q.Open == 0 {
		q.Open = prev.Open
	}
	if q.High == 0 {
		q.High = prev.High
	}
	if q.Low == 0 {
		q.Low = prev.Low
	}
	if q.PrevClose == 0 {
		q.PrevClose = prev.PrevClose
	}
	if q.Volume == 0 {
		q.Volume = prev.Volume
	}
	if q.ChangePct == 0 && q.PrevClose > 0 && q.Price > 0 {
		q.Change = q.Price - q.PrevClose
		q.ChangePct = q.Change / q.PrevClose * 100
	}
	if q.Bid > 0 && q.Ask > 0 {
		q.Spread = q.Ask - q.Bid
	}
	q.Received = time.Now().UTC()
	q.Closed = shut(q.Symbol, q.Received)
	q.Opens = opensAt(q)
	q.Market = closedAt(q, prev)
	h.quotes[q.Symbol] = q
	h.mu.Unlock()
	h.Publish(Event{Type: "quote", Data: q})
}

// PublishBar broadcasts a live candle update.
func (h *Hub) PublishBar(b Bar) { h.Publish(Event{Type: "bar", Data: b}) }

// PublishStatus records and broadcasts a collector's connection state.
func (h *Hub) PublishStatus(s Status) {
	s.Since = time.Now().UTC()
	h.mu.Lock()
	h.status[s.Source] = s
	h.mu.Unlock()
	h.Publish(Event{Type: "status", Data: s})
}

// Quotes returns the latest known quote for every symbol seen so far.
func (h *Hub) Quotes() map[string]Quote {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make(map[string]Quote, len(h.quotes))
	for k, v := range h.quotes {
		out[k] = v
	}
	return out
}

// QuotesOf returns the latest known quote of each symbol named that has one.
// A page asks for its own few, not for a copy of every symbol's.
func (h *Hub) QuotesOf(symbols []string) []Quote {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]Quote, 0, len(symbols))
	for _, sym := range symbols {
		if q, ok := h.quotes[sym]; ok {
			out = append(out, q)
		}
	}
	return out
}

// Statuses returns each collector's current connection state.
func (h *Hub) Statuses() []Status {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]Status, 0, len(h.status))
	for _, s := range h.status {
		out = append(out, s)
	}
	return out
}

// Subscribers reports how many panels are currently listening.
func (h *Hub) Subscribers() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.subs)
}
