package liqmap

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"trader/internal/notify"
)

// fapi is Binance's futures API, where open interest is published.
const fapi = "https://fapi.binance.com"

// Source reads the futures market: the last hours with their open interest,
// and the price now.
type Source interface {
	Bars(ctx context.Context, symbol string) ([]Bar, error)
	Price(ctx context.Context, symbol string) (float64, error)
}

// Binance is the Source on Binance's public futures endpoints: up to 500
// hours, which is all the open interest history they keep (thirty days).
type Binance struct{ Client *http.Client }

func (b Binance) get(ctx context.Context, url string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	c := b.Client
	if c == nil {
		c = http.DefaultClient
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("binance futures %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

// Bars joins the hourly candles with the open interest at each hour.
func (b Binance) Bars(ctx context.Context, symbol string) ([]Bar, error) {
	var oi []struct {
		OI        string `json:"sumOpenInterest"`
		Timestamp int64  `json:"timestamp"`
	}
	if err := b.get(ctx, fapi+"/futures/data/openInterestHist?period=1h&limit=500&symbol="+symbol, &oi); err != nil {
		return nil, err
	}
	var kl [][]any
	if err := b.get(ctx, fapi+"/fapi/v1/klines?interval=1h&limit=500&symbol="+symbol, &kl); err != nil {
		return nil, err
	}
	// Open interest is stamped at the hour; a candle opens there and closes
	// an hour later, when the next stamp falls.
	at := map[int64]float64{}
	for _, o := range oi {
		v, _ := strconv.ParseFloat(o.OI, 64)
		at[o.Timestamp] = v
	}
	var out []Bar
	for _, k := range kl {
		open, _ := k[0].(float64)
		v, ok := at[int64(open)+time.Hour.Milliseconds()]
		if !ok {
			continue
		}
		f := func(i int) float64 { s, _ := k[i].(string); x, _ := strconv.ParseFloat(s, 64); return x }
		out = append(out, Bar{Time: time.UnixMilli(int64(open)).UTC(), High: f(2), Low: f(3), Close: f(4), OI: v})
	}
	return out, nil
}

// Price is the futures' last price.
func (b Binance) Price(ctx context.Context, symbol string) (float64, error) {
	var t struct {
		Price string `json:"price"`
	}
	if err := b.get(ctx, fapi+"/fapi/v1/ticker/price?symbol="+symbol, &t); err != nil {
		return 0, err
	}
	return strconv.ParseFloat(t.Price, 64)
}

// Watcher keeps a symbol's zones current and says when price enters one.
type Watcher struct {
	symbol string // as Binance futures names it: BTCUSDT
	src    Source
	send   func(string)
	now    func() time.Time

	mu    sync.Mutex
	zones []Zone
	last  float64
	told  map[string]time.Time // zone -> when its entry was told
}

// How often the zones are estimated again (the data is hourly) and the price
// is read, and how long an entered zone stays quiet.
const (
	refreshEvery = 30 * time.Minute
	priceEvery   = 15 * time.Second
	quiet        = 12 * time.Hour
)

// New returns a watcher. send delivers a message.
func New(symbol string, src Source, send func(string)) *Watcher {
	return &Watcher{symbol: symbol, src: src, send: send, now: time.Now, told: map[string]time.Time{}}
}

// Zones is the latest estimate.
func (w *Watcher) Zones() []Zone {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]Zone(nil), w.zones...)
}

// Run watches until ctx is done.
func (w *Watcher) Run(ctx context.Context) {
	w.Refresh(ctx)
	log.Printf("liqmap: %s izleniyor, %d bölge", w.symbol, len(w.Zones()))
	refresh := time.NewTicker(refreshEvery)
	defer refresh.Stop()
	price := time.NewTicker(priceEvery)
	defer price.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-refresh.C:
			w.Refresh(ctx)
		case <-price.C:
			c, cancel := context.WithTimeout(ctx, 10*time.Second)
			p, err := w.src.Price(c, w.symbol)
			cancel()
			if err == nil {
				w.OnPrice(p)
			}
		}
	}
}

// Refresh estimates the zones again.
func (w *Watcher) Refresh(ctx context.Context) {
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	bars, err := w.src.Bars(c, w.symbol)
	if err != nil || len(bars) < 2 {
		log.Printf("liqmap: %s okunamadı: %v", w.symbol, err)
		return
	}
	z := Estimate(bars, bars[len(bars)-1].Close)
	w.mu.Lock()
	w.zones = z
	w.mu.Unlock()
}

// OnPrice tells the zones price moved into since the last price: entered, or
// crossed on the way through. The first price only sets where moves are
// measured from, so a zone price already sits in is not news.
func (w *Watcher) OnPrice(p float64) {
	if p <= 0 {
		return
	}
	w.mu.Lock()
	prev := w.last
	w.last = p
	now := w.now()
	var hits []Zone
	if prev > 0 {
		for _, z := range w.zones {
			inside := func(x float64) bool { return x >= z.Low && x <= z.High }
			through := (prev > z.High && p < z.Low) || (prev < z.Low && p > z.High)
			if inside(prev) || !(inside(p) || through) {
				continue
			}
			k := key(z)
			if t, ok := w.told[k]; ok && now.Sub(t) < quiet {
				continue
			}
			w.told[k] = now
			hits = append(hits, z)
		}
	}
	w.mu.Unlock()
	for _, z := range hits {
		w.send(Message(w.symbol, z))
	}
}

func key(z Zone) string {
	return fmt.Sprintf("%t|%.0f", z.Long, (z.Low+z.High)/2)
}

// Message is what entering a zone says: whose liquidations, and where.
func Message(symbol string, z Zone) string {
	side := "short"
	if z.Long {
		side = "long"
	}
	return fmt.Sprintf("💥 %s %s likidasyon bölgesine girdi: %s–%s",
		notify.Symbol(symbol), side, notify.Price(z.Low), notify.Price(z.High))
}
