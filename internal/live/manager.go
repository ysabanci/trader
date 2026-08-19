package live

import (
	"context"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"trader/internal/market"
)

// PriceSource is the read side of the candle feed, used to poll instruments that
// have no streaming provider.
type PriceSource interface {
	LastPrice(ctx context.Context, ref string) (float64, time.Time, error)
	Candles(ctx context.Context, ref string, iv market.Interval, start, end time.Time) ([]market.Candle, error)
	// Quote is the provider's own published figures. It is preferred over the
	// candle-derived path because the reference close a change percentage is
	// measured against is the provider's to define, not ours to reconstruct.
	Quote(ctx context.Context, ref string) (market.Quote, error)
}

// Manager turns "what the user is looking at" into collector subscriptions. The
// watchlist decides which tickers stream; the open chart decides which candle
// stream is needed on top.
type Manager struct {
	Hub *Hub

	binance *Binance
	poller  *Poller

	mu       sync.Mutex
	watch    []string // canonical provider:symbol
	chartSym string
	chartIv  string
}

// NewManager wires a manager over hub, polling src for non-streaming symbols.
func NewManager(hub *Hub, src PriceSource) *Manager {
	return &Manager{
		Hub:     hub,
		binance: NewBinance(hub),
		poller:  NewPoller(hub, src),
	}
}

// Run starts the collectors and blocks until ctx is cancelled.
func (m *Manager) Run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); m.binance.Run(ctx) }()
	go func() { defer wg.Done(); m.poller.Run(ctx) }()
	wg.Wait()
}

// SetWatchlist records the symbols the watchlist shows and re-subscribes.
func (m *Manager) SetWatchlist(symbols []string) {
	m.mu.Lock()
	m.watch = append([]string(nil), symbols...)
	m.mu.Unlock()
	m.apply()
}

// SetChart records which chart is open so its candle stream is subscribed. An
// empty symbol means no chart is open.
func (m *Manager) SetChart(symbol, interval string) {
	m.mu.Lock()
	if m.chartSym == symbol && m.chartIv == interval {
		m.mu.Unlock()
		return
	}
	m.chartSym, m.chartIv = symbol, interval
	m.mu.Unlock()
	m.apply()
}

// apply recomputes each collector's subscription from the current view.
func (m *Manager) apply() {
	m.mu.Lock()
	watch := append([]string(nil), m.watch...)
	chartSym, chartIv := m.chartSym, m.chartIv
	m.mu.Unlock()

	// The open chart's symbol is streamed even when it is not on the watchlist.
	all := append([]string(nil), watch...)
	if chartSym != "" {
		all = append(all, chartSym)
	}

	var streams []string
	var polled []string
	for _, ref := range all {
		provider, sym, ok := strings.Cut(ref, ":")
		if !ok {
			continue
		}
		if provider == "binance" {
			streams = append(streams, strings.ToLower(sym)+"@ticker")
		} else {
			polled = append(polled, ref)
		}
	}
	if chartSym != "" && strings.HasPrefix(chartSym, "binance:") {
		if iv := binanceInterval(chartIv); iv != "" {
			sym := strings.ToLower(strings.TrimPrefix(chartSym, "binance:"))
			streams = append(streams, sym+"@kline_"+iv)
		}
	}
	m.binance.SetStreams(streams)
	// Not dedupeSorted: that lowercases, which is right for Binance stream names
	// but would corrupt a canonical symbol like yahoo:EURUSD=X and stop the
	// watchlist from ever matching its own quote.
	m.poller.SetSymbols(dedupeRefs(polled))
}

// binanceInterval maps our interval vocabulary onto Binance's kline suffixes.
func binanceInterval(iv string) string {
	switch iv {
	case "1s", "1m", "5m", "15m", "30m", "1h", "4h", "1d", "1w":
		return iv
	default:
		return ""
	}
}

/* ── poller ─────────────────────────────────────────────────────────────── */

// pollEvery is how often instruments without a stream are refreshed. Forex via
// the public chart endpoints is not tick data; polling faster only spends rate
// limit without showing anything new.
const pollEvery = 15 * time.Second

// Poller keeps quotes fresh for providers that have no push feed, and fills in
// the daily open and previous close a watchlist row needs.
type Poller struct {
	hub *Hub
	src PriceSource

	mu      sync.Mutex
	symbols []string

	// daily caches the session context per symbol so every poll does not refetch
	// a day of candles just to learn yesterday's close.
	daily map[string]dailyContext
}

type dailyContext struct {
	open, high, low, prevClose float64
	fetched                    time.Time
}

// NewPoller returns a poller publishing into hub.
func NewPoller(hub *Hub, src PriceSource) *Poller {
	return &Poller{hub: hub, src: src, daily: map[string]dailyContext{}}
}

// SetSymbols replaces the polled set.
func (p *Poller) SetSymbols(symbols []string) {
	p.mu.Lock()
	p.symbols = append([]string(nil), symbols...)
	p.mu.Unlock()
}

func (p *Poller) current() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.symbols...)
}

// Run polls until ctx is cancelled.
func (p *Poller) Run(ctx context.Context) {
	t := time.NewTicker(pollEvery)
	defer t.Stop()
	p.round(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			p.round(ctx)
		}
	}
}

func (p *Poller) round(ctx context.Context) {
	symbols := p.current()
	if len(symbols) == 0 {
		return
	}
	connected := false
	// Sequential on purpose: a handful of symbols against a rate-limited public
	// endpoint does not want a burst of parallel requests.
	for _, ref := range symbols {
		if ctx.Err() != nil {
			return
		}
		q, err := p.quote(ctx, ref)
		if err != nil {
			log.Printf("live/poller: %s: %v", ref, err)
			continue
		}
		connected = true
		p.hub.PublishQuote(q)
	}
	p.hub.PublishStatus(Status{
		Source: "poller", Connected: connected,
		Detail: pluralSymbols(len(symbols)),
	})
}

// quote prefers the provider's published figures and falls back to rebuilding
// them from candles for a provider that has no quote endpoint.
func (p *Poller) quote(ctx context.Context, ref string) (Quote, error) {
	if mq, err := p.src.Quote(ctx, ref); err == nil && mq.Price > 0 {
		q := Quote{
			Symbol: ref, Price: mq.Price, Open: mq.Open,
			High: mq.High, Low: mq.Low, PrevClose: mq.PrevClose,
			Volume: mq.Volume, Time: mq.Time,
		}
		if q.Time.IsZero() {
			q.Time = time.Now().UTC()
		}
		return q, nil
	}

	price, ts, err := p.src.LastPrice(ctx, ref)
	if err != nil {
		return Quote{}, err
	}
	q := Quote{Symbol: ref, Price: price, Time: ts}
	if d, ok := p.session(ctx, ref); ok {
		q.Open, q.High, q.Low, q.PrevClose = d.open, d.high, d.low, d.prevClose
		if price > d.high {
			q.High = price
		}
		if d.low > 0 && price < d.low {
			q.Low = price
		}
	}
	return q, nil
}

// session returns today's open/high/low and the previous close, refreshed at
// most hourly.
func (p *Poller) session(ctx context.Context, ref string) (dailyContext, bool) {
	p.mu.Lock()
	d, ok := p.daily[ref]
	p.mu.Unlock()
	if ok && time.Since(d.fetched) < time.Hour {
		return d, true
	}

	now := time.Now().UTC()
	cs, err := p.src.Candles(ctx, ref, market.Day1, now.AddDate(0, 0, -10), now)
	if err != nil || len(cs) == 0 {
		return dailyContext{}, false
	}
	last := cs[len(cs)-1]
	d = dailyContext{open: last.Open, high: last.High, low: last.Low, fetched: now}
	if len(cs) >= 2 {
		d.prevClose = cs[len(cs)-2].Close
	}
	p.mu.Lock()
	p.daily[ref] = d
	p.mu.Unlock()
	return d, true
}

func pluralSymbols(n int) string {
	if n == 1 {
		return "1 sembol"
	}
	return itoa(n) + " sembol"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// dedupeRefs removes duplicates while preserving case, because a canonical
// symbol reference is case-sensitive.
func dedupeRefs(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}
