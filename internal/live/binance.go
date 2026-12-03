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
)

// The public combined-stream endpoints, spot and USDⓈ-M futures. Market data
// streams need no API key and this client never authenticates or sends orders.
const (
	binanceWSBase  = "wss://stream.binance.com:9443/stream?streams="
	binanceFWSBase = "wss://fstream.binance.com/stream?streams="
)

// Binance streams live tickers and candles over one combined WebSocket. The set
// of streams changes as the user edits the watchlist or opens another chart, so
// the connection is rebuilt on demand rather than one socket per symbol.
type Binance struct {
	hub    *Hub
	prefix string // the provider in the references it publishes: binance, binancef
	ws     string

	mu      sync.Mutex
	streams []string
	wake    chan struct{}
	// quiet are streams kept for what they tell the collector — the day's
	// candle, read for the day's open — whose bars no chart asked for and so
	// are not broadcast.
	quiet map[string]bool
	// days holds each symbol's UTC day so far, from its 1d candle stream.
	days map[string]dayBar
}

// dayBar is a symbol's day so far: TradingView's crypto day, 00:00 UTC.
type dayBar struct {
	start                         int64 // ms
	open, high, low, volume, qvol float64
}

// NewBinance returns a collector publishing into hub.
func NewBinance(hub *Hub) *Binance {
	return &Binance{hub: hub, prefix: "binance", ws: binanceWSBase, wake: make(chan struct{}, 1), quiet: map[string]bool{}, days: map[string]dayBar{}}
}

// NewBinanceFutures returns the collector for the futures market (gold's
// XAUUSDT, see market.NewBinanceFutures): the same streams, another endpoint.
func NewBinanceFutures(hub *Hub) *Binance {
	b := NewBinance(hub)
	b.prefix, b.ws = "binancef", binanceFWSBase
	return b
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
	backoff := time.Second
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
		err := b.session(ctx, streams)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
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
		backoff = time.Second // a clean exit means the stream set changed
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
	// The ticker's figures are a rolling 24 hours. The chart's day — its daily
	// candle, its daily open line, TradingView's change — starts at 00:00 UTC,
	// and the forex rows beside it measure from the previous close: so once
	// today's candle is known, the day's own open, range and volume are what
	// the quote carries, and the change is measured from that open.
	b.mu.Lock()
	day, ok := b.days[strings.ToUpper(t.Symbol)]
	b.mu.Unlock()
	today := q.Time.Truncate(24 * time.Hour).UnixMilli()
	if ok && day.start == today && day.open > 0 && q.Price > 0 {
		q.Open, q.PrevClose = day.open, day.open
		q.High, q.Low = max(day.high, q.Price), min(day.low, q.Price)
		q.Volume, q.QuoteVolume = day.volume, day.qvol
		q.Change = q.Price - day.open
		q.ChangePct = q.Change / day.open * 100
	}
	b.hub.PublishQuote(q)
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
	if k.K.Interval == "1d" {
		sym := strings.ToUpper(k.Symbol)
		b.mu.Lock()
		b.days[sym] = dayBar{start: k.K.Start, open: f(k.K.Open), high: f(k.K.High), low: f(k.K.Low), volume: f(k.K.Volume), qvol: f(k.K.QuoteVolume)}
		quiet := b.quiet[strings.ToLower(k.Symbol)+"@kline_1d"]
		b.mu.Unlock()
		if quiet {
			return
		}
	}
	b.hub.PublishBar(Bar{
		Symbol:   b.prefix + ":" + strings.ToUpper(k.Symbol),
		Interval: k.K.Interval,
		Time:     time.UnixMilli(k.K.Start).UTC(),
		Open:     f(k.K.Open),
		High:     f(k.K.High),
		Low:      f(k.K.Low),
		Close:    f(k.K.Close),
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
