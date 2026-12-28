package live

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"trader/internal/keylevels"
	"trader/internal/level"
	"trader/internal/market"
)

// The public combined-stream endpoints, spot and USDⓈ-M futures. Market data
// streams need no API key and this client never authenticates or sends orders.
const (
	binanceWSBase = "wss://stream.binance.com:9443/stream?streams="
	// Futures streams are routed by kind: tickers and candles only under
	// /market. The unrouted address still accepts the connection but sends
	// none of them, so the collector saw only silence.
	binanceFWSBase = "wss://fstream.binance.com/market/stream?streams="
)

// Binance streams live tickers and candles over one combined WebSocket. The set
// of streams changes as the user edits the watchlist or opens another chart, so
// the connection is rebuilt on demand rather than one socket per symbol.
type Binance struct {
	hub    *Hub
	prefix string // the provider in the references it publishes: binance, binancef
	ws     string
	levels *level.Levels // brings gold to spot; nil leaves the stream's prices

	mu      sync.Mutex
	streams []string
	wake    chan struct{}
	// quiet are streams kept for what they tell the collector — the day's
	// candle, read for the day's open — whose bars no chart asked for and so
	// are not broadcast.
	quiet map[string]bool
	// days holds each symbol's UTC day so far, from its 1d candle stream.
	days map[string]dayBar
	// formed holds the bars the open broker-day charts are forming (gold's
	// 4-hour, daily, weekly), keyed "SYM|interval": built on the 17:00 New
	// York day by the feed and seeded from it (SetFormed), then carried tick by
	// tick on the ticker's price (carry) — Binance's own candles for them cut
	// the day at midnight UTC.
	formed map[string]Bar

	// firstWait is the pause before dialling again, doubled while that fails;
	// held is how long a connection has to have lasted to start it over.
	firstWait, held time.Duration
}

// dayBar is a symbol's day so far: TradingView's crypto day, 00:00 UTC.
type dayBar struct {
	start                         int64 // ms
	open, high, low, volume, qvol float64
}

// NewBinance returns a collector publishing into hub.
func NewBinance(hub *Hub) *Binance {
	return &Binance{hub: hub, prefix: "binance", ws: binanceWSBase, wake: make(chan struct{}, 1), quiet: map[string]bool{}, days: map[string]dayBar{}, formed: map[string]Bar{},
		firstWait: time.Second, held: time.Minute}
}

// NewBinanceFutures returns the collector for the futures market (gold's
// XAUUSDT, see market.NewBinanceFutures): the same streams, another endpoint.
func NewBinanceFutures(hub *Hub) *Binance {
	b := NewBinance(hub)
	b.prefix, b.ws = "binancef", binanceFWSBase
	return b
}

// SetDay records a symbol's day so far from elsewhere: a broker-day symbol's
// (gold's), whose day is 17:00 New York rather than Binance's midnight UTC.
func (b *Binance) SetDay(sym string, d dayBar) {
	b.mu.Lock()
	b.days[strings.ToUpper(sym)] = d
	b.mu.Unlock()
}

// SetFormedCharts names the broker-day charts open on this market, as
// "SYM|interval"; the bars of any other are let go.
func (b *Binance) SetFormedCharts(keys []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	next := make(map[string]Bar, len(keys))
	for _, k := range keys {
		next[k] = b.formed[k]
	}
	b.formed = next
}

// SetFormed seeds the bar a broker-day chart is forming from the feed's,
// keeping what the ticker has carried it to since: its price, and any high or
// low the feed's hourly bars have not caught up with yet.
func (b *Binance) SetFormed(sym string, bar Bar) {
	k := strings.ToUpper(sym) + "|" + bar.Interval
	b.mu.Lock()
	defer b.mu.Unlock()
	cur, open := b.formed[k]
	switch {
	case !open:
	case cur.Time.IsZero() || bar.Time.After(cur.Time):
		b.formed[k] = bar
	case bar.Time.Equal(cur.Time):
		bar.High, bar.Low, bar.Close = max(bar.High, cur.High), min(bar.Low, cur.Low), cur.Close
		b.formed[k] = bar
	}
}

// carry takes the broker-day bars open on sym to price at t, and publishes
// them: what keeps a gold daily chart as live as its 15-minute one. A bar's
// end opens the next at the price; while the market is shut nothing moves.
func (b *Binance) carry(sym string, price float64, t time.Time) {
	if price <= 0 || keylevels.BrokerClosed(t) {
		return
	}
	var out []Bar
	b.mu.Lock()
	for k, bar := range b.formed {
		s, iv, _ := strings.Cut(k, "|")
		if s != sym || bar.Time.IsZero() {
			continue
		}
		if start := keylevels.BrokerStart(t, market.Interval(iv)); start.After(bar.Time) {
			bar = Bar{Symbol: bar.Symbol, Interval: iv, Time: start, Open: price, High: price, Low: price, Close: price}
		} else {
			bar.High, bar.Low, bar.Close = max(bar.High, price), min(bar.Low, price), price
		}
		b.formed[k] = bar
		out = append(out, bar)
	}
	b.mu.Unlock()
	for _, bar := range out {
		b.hub.PublishBar(bar)
	}
}

// SetQuiet names the streams whose bars are not broadcast (see quiet).
func (b *Binance) SetQuiet(streams []string) {
	q := make(map[string]bool, len(streams))
	for _, s := range streams {
		q[strings.ToLower(s)] = true
	}
	b.mu.Lock()
	b.quiet = q
	b.mu.Unlock()
}

// Name identifies the collector in status messages.
func (b *Binance) Name() string { return b.prefix }

// SetStreams replaces the subscription set, e.g. ["btcusdt@ticker",
// "btcusdt@kline_15m"]. It reconnects only when the set actually changed.
func (b *Binance) SetStreams(streams []string) {
	sorted := dedupeSorted(streams)
	b.mu.Lock()
	same := equal(b.streams, sorted)
	if !same {
		b.streams = sorted
	}
	b.mu.Unlock()
	if same {
		return
	}
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

func (b *Binance) current() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.streams...)
}

// Run maintains the connection until ctx is cancelled, reconnecting with
// backoff. It returns only when ctx is done.
func (b *Binance) Run(ctx context.Context) {
	backoff := b.firstWait
	for ctx.Err() == nil {
		streams := b.current()
		if len(streams) == 0 {
			// Nothing to watch: wait for a stream set rather than busy-looping.
			select {
			case <-ctx.Done():
				return
			case <-b.wake:
			}
			continue
		}
		began := time.Now()
		err := b.session(ctx, streams)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			// The wait grows while the connection cannot be had. One that held
			// was had: Binance cuts every stream once a day, and a week of
			// that must not leave each cut half a minute without prices.
			if time.Since(began) > b.held {
				backoff = b.firstWait
			}
			b.hub.PublishStatus(Status{Source: b.Name(), Connected: false, Detail: err.Error()})
			log.Printf("live/binance: %v (yeniden bağlanılıyor %s)", err, backoff)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
		}
		backoff = b.firstWait // a clean exit means the stream set changed
	}
}

// session holds one connection open until it fails or the stream set changes.
func (b *Binance) session(ctx context.Context, streams []string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	url := b.ws + strings.Join(streams, "/")
	dialCtx, dialCancel := context.WithTimeout(ctx, 15*time.Second)
	conn, _, err := websocket.Dial(dialCtx, url, nil)
	dialCancel()
	if err != nil {
		return fmt.Errorf("bağlanılamadı: %w", err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(4 << 20)

	b.hub.PublishStatus(Status{
		Source: b.Name(), Connected: true,
		Detail: fmt.Sprintf("%d akış", len(streams)),
	})
	defer b.hub.PublishStatus(Status{Source: b.Name(), Connected: false, Detail: "bağlantı kapandı"})

	// A stream-set change closes the socket so the outer loop can redial.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-b.wake:
			cancel()
		case <-done:
		case <-ctx.Done():
		}
	}()

	for {
		// Binance sends a frame every second or two on a live pair; a longer
		// silence means the connection is wedged, so give up and redial.
		readCtx, readCancel := context.WithTimeout(ctx, 90*time.Second)
		_, data, err := conn.Read(readCtx)
		readCancel()
		if err != nil {
			if ctx.Err() != nil {
				return nil // deliberate close: stream set changed or shutting down
			}
			return fmt.Errorf("okuma: %w", err)
		}
		b.handle(data)
	}
}

type combined struct {
	Stream string          `json:"stream"`
	Data   json.RawMessage `json:"data"`
}

func (b *Binance) handle(raw []byte) {
	var msg combined
	if err := json.Unmarshal(raw, &msg); err != nil || len(msg.Data) == 0 {
		return
	}
	switch {
	case strings.HasSuffix(msg.Stream, "@ticker"):
		b.handleTicker(msg.Data)
	case strings.Contains(msg.Stream, "@kline_"):
		b.handleKline(msg.Data)
	}
}

// bnTicker mirrors Binance's 24hrTicker payload.
//
// Every key is declared, including the ones this code never reads. Binance
// separates many fields by case alone ("e"/"E", "o"/"O", "c"/"C", "l"/"L",
// "q"/"Q"), and encoding/json falls back to a case-insensitive match when no
// field claims a key exactly. Leaving the uppercase numeric keys undeclared
// makes them land on the lowercase string fields, and the whole message is then
// dropped as a type error — silently, because the ticker simply never arrives.
type bnTicker struct {
	EventType   string `json:"e"`
	EventTime   int64  `json:"E"`
	Symbol      string `json:"s"`
	Change      string `json:"p"`
	ChangePct   string `json:"P"`
	WeightedAvg string `json:"w"`
	PrevClose   string `json:"x"`
	Last        string `json:"c"`
	LastQty     string `json:"Q"`
	Bid         string `json:"b"`
	BidQty      string `json:"B"`
	Ask         string `json:"a"`
	AskQty      string `json:"A"`
	Open        string `json:"o"`
	High        string `json:"h"`
	Low         string `json:"l"`
	Volume      string `json:"v"`
	QuoteVolume string `json:"q"`
	OpenTime    int64  `json:"O"`
	CloseTime   int64  `json:"C"`
	FirstID     int64  `json:"F"`
	LastID      int64  `json:"L"`
	Count       int64  `json:"n"`
}

func (b *Binance) handleTicker(data []byte) {
	var t bnTicker
	if err := json.Unmarshal(data, &t); err != nil {
		return
	}
	q := Quote{
		Symbol:      b.prefix + ":" + strings.ToUpper(t.Symbol),
		Price:       f(t.Last),
		Open:        f(t.Open),
		High:        f(t.High),
		Low:         f(t.Low),
		PrevClose:   f(t.PrevClose),
		Change:      f(t.Change),
		ChangePct:   f(t.ChangePct),
		Volume:      f(t.Volume),
		QuoteVolume: f(t.QuoteVolume),
		Bid:         f(t.Bid),
		Ask:         f(t.Ask),
		Time:        time.UnixMilli(t.EventTime).UTC(),
	}
	// Gold is brought to spot here, before anything measures from it; its day,
	// from the feed, is there already.
	for _, p := range []*float64{&q.Price, &q.Open, &q.High, &q.Low, &q.PrevClose, &q.Change, &q.Bid, &q.Ask} {
		*p = b.levels.Price(q.Symbol, q.Time, *p)
	}
	// The ticker's figures are a rolling 24 hours. The chart's day — its daily
	// candle, its daily open line, TradingView's change — starts at 00:00 UTC,
	// and the forex rows beside it measure from the previous close: so once
	// today's candle is known, the day's own open, range and volume are what
	// the quote carries, and the change is measured from that open.
	b.mu.Lock()
	day, ok := b.days[strings.ToUpper(t.Symbol)]
	b.mu.Unlock()
	today := q.Time.Truncate(24 * time.Hour).UnixMilli()
	if keylevels.BrokerDay(q.Symbol) { // gold: the broker's day, 17:00 New York
		// Over the broker's weekend the day is still Friday's, as on its
		// chart: the perpetual trading on is measured from Friday's open, and
		// over a holiday from the open of the day before it.
		at := q.Time
		for keylevels.BrokerClosed(at) {
			at = at.Add(-time.Hour)
		}
		today = keylevels.BrokerStart(at, market.Day1).UnixMilli()
	}
	if ok && day.start == today && day.open > 0 && q.Price > 0 {
		q.Open, q.PrevClose = day.open, day.open
		q.High, q.Low = max(day.high, q.Price), min(day.low, q.Price)
		q.Volume, q.QuoteVolume = day.volume, day.qvol
		q.Change = q.Price - day.open
		q.ChangePct = q.Change / day.open * 100
	}
	b.hub.PublishQuote(q)
	b.carry(strings.ToUpper(t.Symbol), q.Price, q.Time)
}

// bnKline mirrors Binance's kline payload. As with bnTicker every key is
// declared: the kline object separates the last trade ID ("L", a number) from
// the low ("l", a string), the close time ("T") from the open time ("t") and the
// taker volume ("V") from the volume ("v") by case alone. Left undeclared, "L"
// falls onto Low and the message fails to decode, so no bar is ever published.
type bnKline struct {
	EventType string `json:"e"`
	EventTime int64  `json:"E"`
	Symbol    string `json:"s"`
	K         struct {
		Start            int64  `json:"t"`
		End              int64  `json:"T"`
		Symbol           string `json:"s"`
		Interval         string `json:"i"`
		FirstID          int64  `json:"f"`
		LastID           int64  `json:"L"`
		Open             string `json:"o"`
		Close            string `json:"c"`
		High             string `json:"h"`
		Low              string `json:"l"`
		Volume           string `json:"v"`
		Count            int64  `json:"n"`
		Closed           bool   `json:"x"`
		QuoteVolume      string `json:"q"`
		TakerVolume      string `json:"V"`
		TakerQuoteVolume string `json:"Q"`
		Ignore           string `json:"B"`
	} `json:"k"`
}

func (b *Binance) handleKline(data []byte) {
	var k bnKline
	if err := json.Unmarshal(data, &k); err != nil {
		return
	}
	if k.K.Interval == "1d" && !keylevels.BrokerDay(b.prefix+":"+strings.ToUpper(k.Symbol)) {
		sym := strings.ToUpper(k.Symbol)
		b.mu.Lock()
		b.days[sym] = dayBar{start: k.K.Start, open: f(k.K.Open), high: f(k.K.High), low: f(k.K.Low), volume: f(k.K.Volume), qvol: f(k.K.QuoteVolume)}
		quiet := b.quiet[strings.ToLower(k.Symbol)+"@kline_1d"]
		b.mu.Unlock()
		if quiet {
			return
		}
	}
	// The broker's weekend and holidays are not on its chart (feed.Candles):
	// gold's perpetual trading through them does not put bars there.
	ref := b.prefix + ":" + strings.ToUpper(k.Symbol)
	if keylevels.BrokerDay(ref) && keylevels.BrokerClosed(time.UnixMilli(k.K.Start)) {
		return
	}
	at := time.UnixMilli(k.K.Start).UTC()
	b.hub.PublishBar(Bar{
		Symbol:   ref,
		Interval: k.K.Interval,
		Time:     at,
		Open:     b.levels.Price(ref, at, f(k.K.Open)),
		High:     b.levels.Price(ref, at, f(k.K.High)),
		Low:      b.levels.Price(ref, at, f(k.K.Low)),
		Close:    b.levels.Price(ref, at, f(k.K.Close)),
		Volume:   f(k.K.Volume),
		Closed:   k.K.Closed,
	})
}

// f parses one of Binance's quoted numbers, yielding 0 for anything unusable.
func f(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

func dedupeSorted(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	// Sorting makes the "did the set change" comparison order-independent.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
