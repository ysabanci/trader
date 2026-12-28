package live

import (
	"context"
	"fmt"
	"log"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"trader/internal/health"
	"trader/internal/keylevels"
	"trader/internal/level"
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
	futures *Binance // fapi: gold and the other perpetuals on spot prices
	poller  *Poller
	src     PriceSource
	// kick asks brokerDays to run now: a broker-day chart was just opened and
	// its forming bar wants seeding before the ticker can carry it.
	kick chan struct{}

	mu     sync.Mutex
	watch  []string // canonical provider:symbol
	charts map[string][]chartSub
	now    func() time.Time
}

// chartSub is one chart a viewer has open. Viewers are keyed by session, so
// two people looking at different instruments each get their own candle
// stream; with a single "the open chart" field the second one to switch
// silently cut the first one's live bars off. A viewer may have several —
// a multi-chart layout shows the same instrument on several timeframes.
type chartSub struct {
	symbol   string
	interval string
	seen     time.Time
}

const (
	// chartIdle drops a chart whose viewer has gone quiet. An open tab keeps
	// its entry fresh through the event stream (KeepChart, once a minute), so
	// only a closed tab or a dead session ages out.
	chartIdle = 5 * time.Minute
	// maxCharts bounds how many distinct charts viewers can make the server
	// keep moving at once. Past it the least recently seen are dropped: their
	// candles stand still until they are read again.
	maxCharts = 200
	// maxPolledCharts is the same for the charts without a stream, each of
	// which costs the provider requests of its own.
	maxPolledCharts = 60
	// MaxViewerCharts is how many charts one viewer's layout may stream: the
	// largest layout has four.
	MaxViewerCharts = 4
)

// ChartRef names one open chart.
type ChartRef struct {
	Symbol   string
	Interval string
}

// NewManager wires a manager over hub, polling src for non-streaming symbols.
func NewManager(hub *Hub, src PriceSource) *Manager {
	return &Manager{
		Hub:     hub,
		binance: NewBinance(hub),
		futures: NewBinanceFutures(hub),
		poller:  NewPoller(hub, src),
		src:     src,
		kick:    make(chan struct{}, 1),
		charts:  map[string][]chartSub{},
		now:     time.Now,
	}
}

// PollOnly polls every symbol from the price source, Binance's included, every
// interval, and streams nothing from Binance. It is for a source that is not
// Binance (the synthetic markets), whose prices a Binance stream would
// contradict; standing in for a stream, it is polled about as often as a
// stream ticks. Call it before Run.
func (m *Manager) PollOnly(every time.Duration) {
	m.binance, m.futures = nil, nil
	m.poller.every = every
}

// PollerHealthKey is the poller's line on the Sistem page.
const PollerHealthKey = "poller"

// SetHealth gives the poller a board to report each round to: every symbol
// read, some not (a warning, naming the last), or none (a failure). A round
// that stopped coming shows by its age. Call it before Run.
func (m *Manager) SetHealth(b *health.Board) {
	m.poller.health = b
}

// SetLevels brings gold's stream to spot, as the feed's candles are.
func (m *Manager) SetLevels(l *level.Levels) {
	if m.futures != nil {
		m.futures.levels = l
	}
}

// streamers are the Binance collectors in use, by provider.
func (m *Manager) streamers() map[string]*Binance {
	out := map[string]*Binance{}
	if m.binance != nil {
		out["binance"] = m.binance
	}
	if m.futures != nil {
		out["binancef"] = m.futures
	}
	return out
}

// Run starts the collectors and blocks until ctx is cancelled.
func (m *Manager) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, b := range m.streamers() {
		wg.Add(1)
		go func() { defer wg.Done(); b.Run(ctx) }()
	}
	wg.Add(3)
	go func() { defer wg.Done(); m.poller.Run(ctx) }()
	go func() {
		defer wg.Done()
		t := time.NewTicker(brokerDayEvery)
		defer t.Stop()
		for {
			m.brokerDays(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			case <-m.kick:
			}
		}
	}()
	go func() {
		defer wg.Done()
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if m.expireCharts() {
					m.apply()
				}
			}
		}
	}()
	wg.Wait()
}

// SetWatchlist records the symbols the watchlist shows and re-subscribes.
func (m *Manager) SetWatchlist(symbols []string) {
	m.mu.Lock()
	m.watch = append([]string(nil), symbols...)
	m.mu.Unlock()
	m.apply()
}

// SetChart records the one chart viewer has open so its candle stream is
// subscribed. An empty symbol means that viewer has no chart open.
func (m *Manager) SetChart(viewer, symbol, interval string) {
	if symbol == "" {
		m.SetCharts(viewer, nil)
		return
	}
	m.SetCharts(viewer, []ChartRef{{Symbol: symbol, Interval: interval}})
}

// SetCharts records every chart viewer has open — all the cells of a layout —
// replacing what it had before. Beyond MaxViewerCharts the rest are ignored;
// empty symbols are skipped.
func (m *Manager) SetCharts(viewer string, refs []ChartRef) {
	now := m.now()
	var next []chartSub
	for _, r := range refs {
		if r.Symbol == "" || len(next) == MaxViewerCharts {
			continue
		}
		next = append(next, chartSub{symbol: r.Symbol, interval: r.Interval, seen: now})
	}
	m.mu.Lock()
	cur := m.charts[viewer]
	if len(next) == 0 {
		delete(m.charts, viewer)
	} else {
		m.charts[viewer] = next
	}
	changed := len(cur) != len(next)
	for i := 0; !changed && i < len(next); i++ {
		changed = cur[i].symbol != next[i].symbol || cur[i].interval != next[i].interval
	}
	m.mu.Unlock()
	if changed {
		m.apply()
	}
}

// ViewerCharts returns the charts viewer has open, as SetCharts last set them.
func (m *Manager) ViewerCharts(viewer string) []ChartRef {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []ChartRef
	for _, c := range m.charts[viewer] {
		out = append(out, ChartRef{Symbol: c.symbol, Interval: c.interval})
	}
	return out
}

// KeepChart marks viewer as still looking at its charts.
func (m *Manager) KeepChart(viewer string) {
	m.mu.Lock()
	now := m.now()
	for i := range m.charts[viewer] {
		m.charts[viewer][i].seen = now
	}
	m.mu.Unlock()
}

// expireCharts drops charts nobody has kept alive and reports whether any went.
func (m *Manager) expireCharts() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	now, gone := m.now(), false
	for k, cs := range m.charts {
		if len(cs) == 0 || now.Sub(cs[0].seen) > chartIdle {
			delete(m.charts, k)
			gone = true
		}
	}
	return gone
}

// openCharts returns the distinct charts to stream, most recently seen first,
// at most maxCharts of them. The caller holds m.mu.
func (m *Manager) openCharts() []chartSub {
	byKey := map[string]chartSub{}
	for _, cs := range m.charts {
		for _, c := range cs {
			k := c.symbol + "|" + c.interval
			if prev, ok := byKey[k]; !ok || c.seen.After(prev.seen) {
				byKey[k] = c
			}
		}
	}
	out := make([]chartSub, 0, len(byKey))
	for _, c := range byKey {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].seen.After(out[j].seen) })
	if len(out) > maxCharts {
		out = out[:maxCharts]
	}
	return out
}

// apply recomputes each collector's subscription from the current view.
func (m *Manager) apply() {
	m.mu.Lock()
	watch := append([]string(nil), m.watch...)
	charts := m.openCharts()
	m.mu.Unlock()

	// An open chart's symbol is streamed even when it is not on a watchlist.
	all := append([]string(nil), watch...)
	for _, c := range charts {
		all = append(all, c.symbol)
	}

	// Each Binance market streams its own symbols: tickers, each symbol's daily
	// candle (for the day's open, quiet unless a daily chart is open on it),
	// and the open charts' candles. Everything else is polled.
	collectors := m.streamers()
	streams := map[string][]string{}
	day := map[string]map[string]bool{"binance": {}, "binancef": {}}
	var polled []string
	for _, ref := range all {
		provider, sym, ok := strings.Cut(ref, ":")
		if !ok {
			continue
		}
		if collectors[provider] != nil {
			streams[provider] = append(streams[provider], strings.ToLower(sym)+"@ticker")
			// A broker-day symbol's day is not Binance's: brokerDays brings it.
			if !keylevels.BrokerDay(ref) {
				day[provider][strings.ToLower(sym)+"@kline_1d"] = true
			}
		} else {
			polled = append(polled, ref)
		}
	}
	formed := map[string][]string{}
	for _, c := range charts {
		provider, sym, _ := strings.Cut(c.symbol, ":")
		if collectors[provider] == nil {
			continue
		}
		if brokerBuilt(c) {
			formed[provider] = append(formed[provider], strings.ToUpper(sym)+"|"+c.interval)
			continue
		}
		if iv := binanceInterval(c.interval); iv != "" && !(provider == "binancef" && iv == "1s") {
			s := strings.ToLower(sym) + "@kline_" + iv
			streams[provider] = append(streams[provider], s)
			delete(day[provider], s) // a daily chart wants its bars
		}
	}
	for provider, b := range collectors {
		var quiet []string
		for s := range day[provider] {
			streams[provider] = append(streams[provider], s)
			quiet = append(quiet, s)
		}
		b.SetQuiet(quiet)
		b.SetFormedCharts(formed[provider])
		b.SetStreams(streams[provider])
	}
	if len(formed) > 0 {
		select {
		case m.kick <- struct{}{}:
		default:
		}
	}
	m.poller.SetCharts(polledCharts(charts, collectors))
	// Not dedupeSorted: that lowercases, which is right for Binance stream names
	// but would corrupt a canonical symbol like yahoo:EURUSD=X and stop the
	// watchlist from ever matching its own quote.
	m.poller.SetSymbols(dedupeRefs(polled))
}

// brokerDayEvery is how often the broker's day so far, and the bars its open
// charts are forming, are read for the broker-day symbols streamed from
// Binance.
const brokerDayEvery = 30 * time.Second

// brokerDays hands the Binance collectors the broker's day so far — 17:00
// New York to now, built by the feed — for the broker-day symbols they stream
// (gold's XAUUSDT): its open is what their change is measured from, as the
// chart's daily candle and the forex rows measure theirs. While the market is
// shut that day is the last it was open, Friday's over a weekend, and its close
// what the market stands at until it opens.
func (m *Manager) brokerDays(ctx context.Context) {
	if m.src == nil {
		return
	}
	m.mu.Lock()
	refs := append([]string(nil), m.watch...)
	var built []chartSub
	for _, cs := range m.charts {
		for _, c := range cs {
			refs = append(refs, c.symbol)
			if brokerBuilt(c) {
				built = append(built, c)
			}
		}
	}
	m.mu.Unlock()
	collectors := m.streamers()
	now := m.now().UTC()
	done := map[string]bool{}
	for _, c := range built {
		provider, sym, _ := strings.Cut(c.symbol, ":")
		b, iv := collectors[provider], market.Interval(c.interval)
		if b == nil || done[c.symbol+c.interval] || ctx.Err() != nil {
			continue
		}
		done[c.symbol+c.interval] = true
		cs, err := m.src.Candles(ctx, c.symbol, iv, keylevels.BrokerStart(now, iv).Add(-time.Hour), now)
		if err != nil || len(cs) == 0 {
			continue
		}
		last := cs[len(cs)-1]
		b.SetFormed(sym, Bar{Symbol: c.symbol, Interval: c.interval, Time: last.Time, Open: last.Open, High: last.High, Low: last.Low, Close: last.Close, Volume: last.Volume})
	}
	seen := map[string]bool{}
	for _, ref := range refs {
		provider, sym, _ := strings.Cut(ref, ":")
		b := collectors[provider]
		unknown := keylevels.BrokerClosed(now) && m.Hub.unclosed(ref)
		if b == nil && !unknown || seen[ref] || !keylevels.BrokerDay(ref) || ctx.Err() != nil {
			continue
		}
		seen[ref] = true
		// Four days reach the last one that traded: the longest closure, a
		// holiday beside a weekend, is three.
		cs, err := m.src.Candles(ctx, ref, market.Day1, now.Add(-4*24*time.Hour), now)
		if err != nil || len(cs) == 0 {
			continue
		}
		last := cs[len(cs)-1]
		if unknown {
			m.Hub.SetClose(ref, last.Close)
		}
		if b == nil {
			continue
		}
		b.SetDay(sym, dayBar{start: last.Time.UnixMilli(), open: last.Open, high: last.High, low: last.Low, volume: last.Volume})
	}
}

// brokerBuilt: gold's (and any broker-day instrument's) 4-hour, daily and
// weekly bars are built on the 17:00 New York day (feed.Candles). Binance's own
// candles for them cut the day at midnight UTC; streamed, they would overwrite
// the chart's bar with a different one. On Binance such a chart's bar is
// seeded from the feed and carried on the ticker (Binance.carry).
func brokerBuilt(c chartSub) bool {
	return keylevels.BrokerDay(c.symbol) && keylevels.Derived(market.Interval(c.interval))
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

// polledCharts picks the open charts that have no candle stream: everything
// not on a streamed Binance market, whose kline stream already moves the
// chart. One-second bars exist only there.
func polledCharts(charts []chartSub, streamed map[string]*Binance) []chartRef {
	var out []chartRef
	for _, c := range charts {
		if provider, _, _ := strings.Cut(c.symbol, ":"); streamed[provider] != nil {
			continue
		}
		iv := market.Interval(c.interval)
		if !iv.Valid() || iv == market.Sec1 {
			continue
		}
		out = append(out, chartRef{symbol: c.symbol, interval: iv})
		if len(out) == maxPolledCharts { // charts come most recently seen first
			break
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].symbol != out[j].symbol {
			return out[i].symbol < out[j].symbol
		}
		return out[i].interval < out[j].interval
	})
	return out
}

/* ── poller ─────────────────────────────────────────────────────────────── */

// pollEvery is how often instruments without a stream are refreshed. Forex via
// the public chart endpoints is not tick data; polling faster only spends rate
// limit without showing anything new.
const pollEvery = 15 * time.Second

// Poller keeps quotes fresh for providers that have no push feed, and fills in
// the daily open and previous close a watchlist row needs.
type Poller struct {
	hub   *Hub
	src   PriceSource
	every time.Duration // 0: pollEvery

	mu      sync.Mutex
	symbols []string
	charts  []chartRef
	now     func() time.Time

	// daily caches the session context per symbol so every poll does not refetch
	// a day of candles just to learn yesterday's close.
	daily map[string]dailyContext

	// resting holds the symbols that keep failing while others answer: one
	// that does not exist, or no longer trades. Each is asked again less and
	// less often instead of holding up the rest every round.
	resting map[string]rest

	health *health.Board // SetHealth; nil reports nowhere
}

type rest struct {
	misses int
	until  time.Time
}

const (
	freeMisses = 3                // misses in a row before a symbol rests
	maxRest    = 10 * time.Minute // the longest it is left alone
	pollers    = 4                // quotes asked for at once, when there are many
	perPoller  = 10               // symbols that are worth one more
)

// chartRef is one open chart the poller keeps moving.
type chartRef struct {
	symbol   string
	interval market.Interval
}

type dailyContext struct {
	open, high, low, prevClose float64
	day                        time.Time // the daily bar's start
	fetched                    time.Time
}

// sessionRetry is how often a day that should have ended is asked for again.
// Over a weekend or a holiday no new bar comes, and asking every round would
// spend the source's patience on nothing.
const sessionRetry = 5 * time.Minute

// NewPoller returns a poller publishing into hub.
func NewPoller(hub *Hub, src PriceSource) *Poller {
	return &Poller{hub: hub, src: src, daily: map[string]dailyContext{}, now: time.Now}
}

// SetCharts replaces the charts whose bars are polled.
func (p *Poller) SetCharts(charts []chartRef) {
	p.mu.Lock()
	p.charts = append([]chartRef(nil), charts...)
	p.mu.Unlock()
}

func (p *Poller) currentCharts() []chartRef {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]chartRef(nil), p.charts...)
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
	every := p.every
	if every <= 0 {
		every = pollEvery
	}
	t := time.NewTicker(every)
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
	p.bars(ctx)
	symbols := p.current()
	if len(symbols) == 0 {
		p.health.OK(PollerHealthKey, "izlenen sembol yok")
		return
	}
	connected := false
	failed := 0
	var lastErr error
	var missed, answered []string
	// One after another while they are few: a rate-limited public endpoint does
	// not want a burst. With many, a few at a time, or the round would outlast
	// the pause between rounds and every price would come later and later.
	var mu sync.Mutex
	var wg sync.WaitGroup
	next := make(chan string)
	for range min(pollers, 1+len(symbols)/perPoller) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ref := range next {
				q, err := p.quote(ctx, ref)
				mu.Lock()
				if err != nil {
					failed++
					lastErr = fmt.Errorf("%s: %w", ref, err)
					missed = append(missed, ref)
				} else {
					connected = true
					answered = append(answered, ref)
				}
				mu.Unlock()
				if err != nil {
					log.Printf("live/poller: %s: %v", ref, err)
					continue
				}
				p.hub.PublishQuote(q)
			}
		}()
	}
	for _, ref := range p.awake(symbols) {
		if ctx.Err() != nil {
			break
		}
		next <- ref
	}
	close(next)
	wg.Wait()
	if ctx.Err() != nil {
		return
	}
	p.rest(missed, answered, symbols)
	switch {
	case failed == 0:
		p.health.OK(PollerHealthKey, pluralSymbols(len(symbols)))
	case connected:
		p.health.Warn(PollerHealthKey, fmt.Sprintf("%d/%d sembol okunamadı — %v", failed, len(symbols), lastErr))
	default:
		p.health.Fail(PollerHealthKey, lastErr)
	}
	p.hub.PublishStatus(Status{
		Source: "poller", Connected: connected,
		Detail: pluralSymbols(len(symbols)),
	})
}

// awake is symbols without the ones resting.
func (p *Poller) awake(symbols []string) []string {
	now := p.now()
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]string, 0, len(symbols))
	for _, ref := range symbols {
		if r, ok := p.resting[ref]; !ok || !now.Before(r.until) {
			out = append(out, ref)
		}
	}
	return out
}

// rest takes a round's misses into account. When nothing at all answered it is
// the provider that is away, not the symbols: none is put to rest, so that all
// of them are back with it.
func (p *Poller) rest(missed, answered, symbols []string) {
	now := p.now()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.resting == nil {
		p.resting = map[string]rest{}
	}
	for _, ref := range answered {
		delete(p.resting, ref)
	}
	if len(answered) == 0 {
		return
	}
	for _, ref := range missed {
		r := p.resting[ref]
		r.misses++
		if over := r.misses - freeMisses; over > 0 {
			r.until = now.Add(min(maxRest, time.Minute<<min(over-1, 8)))
		}
		p.resting[ref] = r
	}
	for ref := range p.resting {
		if !slices.Contains(symbols, ref) {
			delete(p.resting, ref) // nobody watches it any more
		}
	}
}

// barLookback is how many bars back each chart poll asks for: enough to hold
// the last two across a short gap in trading, few enough to stay in the cache.
const barLookback = 4

// barMinWindow is the shortest look back for a delayed feed's newest bar.
const barMinWindow = 30 * time.Minute

// bars publishes the latest two bars of every open chart that has no stream.
//
// Without it a polled chart never moved: the panel only advances its candles on
// a bar event, and nothing but the Binance kline stream produced one. The
// candles come through the feed, so a poll is normally a cache read, and the
// forming bar is re-downloaded behind it at the feed's own pace rather than on
// every round. The bar before the last is sent too, as closed: a round that
// lands just after a boundary is what finalises it on screen.
func (p *Poller) bars(ctx context.Context) {
	for _, c := range p.currentCharts() {
		if ctx.Err() != nil {
			return
		}
		now := p.now().UTC()
		dur := c.interval.Duration()
		// At least half an hour back, whatever the timeframe: futures on the
		// public feed arrive ten minutes late (CME licensing), so a window of a
		// few one-minute bars held nothing and the chart's last candle never
		// moved. The newest two bars found are what is sent, however old.
		back := barLookback * dur
		if back < barMinWindow {
			back = barMinWindow
		}
		cs, err := p.src.Candles(ctx, c.symbol, c.interval, now.Add(-back), now)
		if err != nil {
			log.Printf("live/poller: %s %s bar: %v", c.symbol, c.interval, err)
			continue
		}
		if len(cs) > 2 {
			cs = cs[len(cs)-2:]
		}
		for i, b := range cs {
			last := i == len(cs)-1
			p.hub.PublishBar(Bar{
				Symbol: c.symbol, Interval: string(c.interval), Time: b.Time.UTC(),
				Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: b.Volume,
				Closed: !last || !b.Time.Add(dur).After(now),
			})
		}
	}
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
		// A provider that publishes only its price (Hyperliquid) leaves the
		// day to the candles, read on the chart's own day.
		if q.Open == 0 && q.PrevClose == 0 {
			p.withDay(ctx, &q)
		}
		return q, nil
	}

	price, ts, err := p.src.LastPrice(ctx, ref)
	if err != nil {
		return Quote{}, err
	}
	q := Quote{Symbol: ref, Price: price, Time: ts}
	p.withDay(ctx, &q)
	return q, nil
}

// withDay fills a quote's day — open, range, previous close — from the
// session's daily bars, the range stretched to take in the price.
func (p *Poller) withDay(ctx context.Context, q *Quote) {
	d, ok := p.session(ctx, q.Symbol)
	if !ok {
		return
	}
	q.Open, q.High, q.Low, q.PrevClose = d.open, d.high, d.low, d.prevClose
	if q.Price > d.high {
		q.High = q.Price
	}
	if d.low > 0 && q.Price < d.low {
		q.Low = q.Price
	}
}

// session returns today's open/high/low and the previous close, refreshed
// hourly — and as soon as the day it holds is over, so a market that turns
// its day at 17:00 New York does not measure its change from yesterday's
// open for the hour after.
func (p *Poller) session(ctx context.Context, ref string) (dailyContext, bool) {
	now := p.now().UTC()
	p.mu.Lock()
	d, ok := p.daily[ref]
	p.mu.Unlock()
	age := now.Sub(d.fetched)
	if ok && age < time.Hour && (now.Before(d.day.Add(24*time.Hour)) || age < sessionRetry) {
		return d, true
	}

	cs, err := p.src.Candles(ctx, ref, market.Day1, now.AddDate(0, 0, -10), now)
	if err != nil || len(cs) == 0 {
		return dailyContext{}, false
	}
	last := cs[len(cs)-1]
	d = dailyContext{open: last.Open, high: last.High, low: last.Low, day: last.Time, fetched: now}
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
