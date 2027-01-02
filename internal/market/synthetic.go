package market

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Synthetic stands in for a real provider with prices that are a fixed
// function of time: the same request always gets the same bars, any range is
// there, and the newest bar moves with the clock. It exists for the browser
// suites (trader -markets synthetic), which otherwise depend on what the
// market did that day and on the providers answering at all.
//
// It takes its name, the symbols it claims and its bar sizes from the real
// provider it stands in for, so references route exactly as they do live.
type Synthetic struct {
	like Provider
	now  func() time.Time
}

// NewSynthetic returns a stand-in for like. like is only asked for its name,
// symbols and bar sizes, never for data.
func NewSynthetic(like Provider) *Synthetic {
	return &Synthetic{like: like, now: time.Now}
}

// NewSyntheticRegistry routes like NewRegistry, every provider synthetic.
func NewSyntheticRegistry() *Registry {
	live := NewRegistry()
	ps := make([]Provider, len(live.providers))
	for i, p := range live.providers {
		ps[i] = NewSynthetic(p)
	}
	return NewRegistryWith(ps...)
}

func (s *Synthetic) Name() string                { return s.like.Name() }
func (s *Synthetic) Supports(symbol string) bool { return s.like.Supports(symbol) }
func (s *Synthetic) Intervals() []Interval       { return s.like.Intervals() }

// Levels a few instruments are drawn around, so a chart looks like the
// instrument; anything else gets a level from its name.
var syntheticBase = map[string]float64{
	"BTCUSDT": 90000, "ETHUSDT": 3000, "SOLUSDT": 150, "BNBUSDT": 600,
	"XAUUSDT": 2650, "XAGUSDT": 31, "CLUSDT": 70, "PAXGUSDT": 2640,
	"EURUSD=X": 1.08, "GBPUSD=X": 1.27, "USDJPY=X": 150, "AUDUSD=X": 0.66,
	"USDCAD=X": 1.39, "USDCHF=X": 0.88, "USDTRY=X": 34.5, syntheticWild: 40,
	"SP500": 6000, "XYZ100": 21000,
}

// waves move the price: a fraction of the level and a period, from weeks down
// to under a minute, so every timeframe has swings to show.
var syntheticWaves = []struct {
	amp    float64
	period time.Duration
}{
	{0.08, 29 * 24 * time.Hour},
	{0.03, 127 * time.Hour},
	{0.012, 19 * time.Hour},
	{0.005, 187 * time.Minute},
	{0.002, 37 * time.Minute},
	{0.0006, 4 * time.Minute},
	{0.0002, 47 * time.Second},
}

// syntheticWild is a coin whose waves of minutes are this many times as high, so that a
// demo held to a firm's rules is won or lost on it within a minute, at the leverage the
// firm gives.
const syntheticWild, syntheticWildness = "AVAXUSDT", 60

func syntheticHash(parts ...string) uint64 {
	h := fnv.New64a()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return h.Sum64()
}

// unit maps a hash to [-1, 1).
func unit(h uint64) float64 { return float64(h>>11)/float64(1<<53)*2 - 1 }

func (s *Synthetic) base(symbol string) float64 {
	if b, ok := syntheticBase[strings.ToUpper(symbol)]; ok {
		return b
	}
	return 20 + 180*(unit(syntheticHash("base", symbol))+1)/2
}

// price is the symbol's price at t: its level moved by the waves, each with a
// phase of its own per symbol, and noise fixed per minute.
func (s *Synthetic) price(symbol string, t time.Time) float64 {
	sec := float64(t.Unix())
	move := 0.0
	for i, w := range syntheticWaves {
		phase := (unit(syntheticHash("phase", symbol, fmt.Sprint(i))) + 1) * math.Pi
		if symbol == syntheticWild && w.period < 5*time.Minute {
			w.amp *= syntheticWildness
		}
		move += w.amp * math.Sin(2*math.Pi*sec/w.period.Seconds()+phase)
	}
	move += 0.0001 * unit(syntheticHash("noise", symbol, fmt.Sprint(t.Unix()/60)))
	base := s.base(symbol)
	return onTick(base*(1+move), tickFor(base))
}

// tickFor is the price step an instrument at this level trades in: the cent
// from ten up, as on Binance, and a tenth of a pip below. The chart reads a
// Binance instrument's precision from the places its bars use.
func tickFor(base float64) int {
	if base >= 10 {
		return 2
	}
	return 5
}

// onTick rounds to places decimals and returns the float that decimal
// parses to, so the bars print as 85611.2, not 85611.20000000001.
func onTick(p float64, places int) float64 {
	v, _ := strconv.ParseFloat(strconv.FormatFloat(p, 'f', places, 64), 64)
	return v
}

// syntheticSpot is what a search finds on the synthetic Binance spot market,
// which has no exchange to list its pairs.
var syntheticSpot = []string{
	"BTCUSDT", "ETHUSDT", "SOLUSDT", "BNBUSDT", "XRPUSDT", "ADAUSDT", "DOGEUSDT",
	"LTCUSDT", "LINKUSDT", "DOTUSDT", "AVAXUSDT", "TRXUSDT", "PAXGUSDT", "ETHBTC",
}

// Search finds pairs on the synthetic Binance spot market the way
// Binance.Search does: exact, then prefix, then anywhere in the name.
func (s *Synthetic) Search(q string, limit int) []string {
	if b, ok := s.like.(*Binance); !ok || b.Futures() {
		return nil
	}
	q = strings.ToUpper(strings.TrimSpace(q))
	var exact, prefix, contains []string
	for _, sym := range syntheticSpot {
		switch {
		case sym == q:
			exact = append(exact, sym)
		case q == "" || strings.HasPrefix(sym, q):
			prefix = append(prefix, sym)
		case strings.Contains(sym, q):
			contains = append(contains, sym)
		}
	}
	sort.Slice(prefix, func(i, j int) bool { return rankPair(prefix[i], prefix[j]) })
	sort.Slice(contains, func(i, j int) bool { return rankPair(contains[i], contains[j]) })
	out := append(exact, append(prefix, contains...)...)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// sampleStep is how finely a bar's high and low are searched: fine enough that
// the boundaries of the shorter bars inside it are among the samples.
func sampleStep(d time.Duration) time.Duration {
	switch {
	case d <= 5*time.Minute:
		return time.Second
	case d <= 15*time.Minute:
		return 5 * time.Second
	case d <= time.Hour:
		return 15 * time.Second
	case d <= 4*time.Hour:
		return time.Minute
	case d <= 24*time.Hour:
		return 3 * time.Minute
	default:
		return 15 * time.Minute
	}
}

// barStart is the open of the bar containing t. Weeks open on Monday, as
// Binance's do; the Unix epoch was a Thursday.
func barStart(t time.Time, d time.Duration) time.Time {
	var off time.Duration
	if d == 7*24*time.Hour {
		off = 4 * 24 * time.Hour
	}
	n := t.Sub(time.Unix(0, 0).UTC().Add(off)) / d
	start := time.Unix(0, 0).UTC().Add(off + n*d)
	if start.After(t) {
		start = start.Add(-d)
	}
	return start
}

func (s *Synthetic) bar(symbol string, t0 time.Time, d time.Duration, now time.Time) Candle {
	end := t0.Add(d)
	if end.After(now) {
		end = now // the forming bar closes at the current price
	}
	c := Candle{Time: t0, Open: s.price(symbol, t0), Close: s.price(symbol, end)}
	c.High, c.Low = math.Max(c.Open, c.Close), math.Min(c.Open, c.Close)
	step := sampleStep(d)
	for t := t0.Add(step); t.Before(end); t = t.Add(step) {
		p := s.price(symbol, t)
		c.High, c.Low = math.Max(c.High, p), math.Min(c.Low, p)
	}
	c.Volume = math.Round(100 + 80*unit(syntheticHash("volume", symbol, fmt.Sprint(t0.Unix()))))
	return c
}

// Candles returns the bars opening in [start, end), up to now.
func (s *Synthetic) Candles(ctx context.Context, symbol string, iv Interval, start, end time.Time) ([]Candle, error) {
	supported := false
	for _, x := range s.Intervals() {
		supported = supported || x == iv
	}
	if !supported {
		return nil, fmt.Errorf("%s %s aralığını sunmuyor", s.Name(), iv)
	}
	d := iv.Duration()
	now := s.now().UTC()
	if end.After(now) {
		end = now.Add(time.Nanosecond) // the forming bar opens at or before now
	}
	t0 := barStart(start.UTC(), d)
	if t0.Before(start) {
		t0 = t0.Add(d)
	}
	var out []Candle
	for ; t0.Before(end); t0 = t0.Add(d) {
		if len(out)%512 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		out = append(out, s.bar(symbol, t0, d, now))
	}
	return out, nil
}

// Quote reports the price now against the UTC day: its open, range and the
// previous day's close.
func (s *Synthetic) Quote(ctx context.Context, symbol string) (Quote, error) {
	now := s.now().UTC()
	day := s.bar(symbol, barStart(now, 24*time.Hour), 24*time.Hour, now)
	return Quote{
		Price: day.Close, Open: day.Open, High: day.High, Low: day.Low,
		PrevClose: day.Open, Volume: day.Volume, Time: now,
	}, nil
}
