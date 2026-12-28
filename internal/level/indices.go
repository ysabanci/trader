package level

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strconv"
	"time"

	"trader/internal/keylevels"
	"trader/internal/market"
)

const quarter = 15 * 60 // the bars the indices are read in, in seconds

const (
	// wanted is how many open quarter hours a day's factor is read from, four
	// hours of them, and enough how few of one index still count.
	wanted, enough = 16, 8
	// lookback is how far before the day they may lie: over Christmas the market
	// was shut for eighty hours.
	lookback = 6 * 24 * time.Hour
	// openMove is how much, in ten-thousandths, the indices move in a quarter hour
	// while gold trades: 6 and more in 95 of 100, where on a weekend, and on a day
	// that ended early, 95 of 100 are under 2. The calendar does not know the
	// early ends, and hours of a shut market read as open put the level 3 $ off
	// (28 December 2026).
	openMove = 5.0
	// maxStep is the largest change from one day to the next that is believed.
	// The largest of the first year was 0.34 %.
	maxStep = 0.006
	// minIndices is how many of the indices have to answer.
	minIndices = 2
)

// bar is a quarter hour of an index.
type bar struct{ high, low, close float64 }

// index is an exchange's public price of spot gold.
type index struct {
	name   string
	tether bool          // it is in USDT, not in dollars
	page   time.Duration // how much of it one answer holds
	url    func(from, to int64) string
	read   func(body []byte) (map[int64]bar, error)
}

var indices = []index{
	{name: "kraken", page: 7 * 24 * time.Hour,
		url: func(from, to int64) string {
			return fmt.Sprintf("https://futures.kraken.com/api/charts/v1/spot/PF_XAUUSD/15m?from=%d&to=%d", from, to)
		},
		read: func(body []byte) (map[int64]bar, error) {
			var v struct {
				Candles []struct {
					Time             int64
					High, Low, Close string
				}
			}
			if err := json.Unmarshal(body, &v); err != nil {
				return nil, err
			}
			out := map[int64]bar{}
			for _, c := range v.Candles {
				out[c.Time/1000] = bar{num(c.High), num(c.Low), num(c.Close)}
			}
			return out, nil
		}},
	{name: "binance", tether: true, page: 7 * 24 * time.Hour,
		url: func(from, to int64) string {
			return fmt.Sprintf("https://fapi.binance.com/fapi/v1/indexPriceKlines?pair=XAUUSDT&interval=15m&startTime=%d&endTime=%d&limit=1500", from*1000, to*1000-1)
		},
		read: func(body []byte) (map[int64]bar, error) {
			var v [][]any
			if err := json.Unmarshal(body, &v); err != nil {
				return nil, err
			}
			return rows(v), nil
		}},
	{name: "bybit", tether: true, page: 7 * 24 * time.Hour,
		url: func(from, to int64) string {
			return fmt.Sprintf("https://api.bybit.com/v5/market/index-price-kline?category=linear&symbol=XAUUSDT&interval=15&start=%d&end=%d&limit=1000", from*1000, to*1000-1)
		},
		read: func(body []byte) (map[int64]bar, error) {
			var v struct{ Result struct{ List [][]any } }
			if err := json.Unmarshal(body, &v); err != nil {
				return nil, err
			}
			return rows(v.Result.List), nil
		}},
	{name: "okx", tether: true, page: 24 * time.Hour,
		url: func(from, to int64) string {
			return fmt.Sprintf("https://www.okx.com/api/v5/market/history-index-candles?instId=XAU-USDT&bar=15m&before=%d&after=%d&limit=100", from*1000-1, to*1000)
		},
		read: func(body []byte) (map[int64]bar, error) {
			var v struct{ Data [][]any }
			if err := json.Unmarshal(body, &v); err != nil {
				return nil, err
			}
			return rows(v.Data), nil
		}},
}

// tether is what a USDT is worth in dollars, on Coinbase: its bars are the time in
// seconds, then low, high, open and close.
var tether = index{name: "coinbase", page: 3 * 24 * time.Hour,
	url: func(from, to int64) string {
		return fmt.Sprintf("https://api.exchange.coinbase.com/products/USDT-USD/candles?granularity=900&start=%d&end=%d", from, to-1)
	},
	read: func(body []byte) (map[int64]bar, error) {
		var v [][]float64
		if err := json.Unmarshal(body, &v); err != nil {
			return nil, err
		}
		out := map[int64]bar{}
		for _, c := range v {
			if len(c) >= 5 {
				out[int64(c[0])] = bar{high: c[2], low: c[1], close: c[4]}
			}
		}
		return out, nil
	}}

// rows reads bars written as [time in ms, open, high, low, close, …], the figures
// in quotes or not.
func rows(v [][]any) map[int64]bar {
	out := map[int64]bar{}
	for _, c := range v {
		if len(c) >= 5 {
			out[int64(num(c[0]))/1000] = bar{num(c[2]), num(c[3]), num(c[4])}
		}
	}
	return out
}

func num(v any) float64 {
	switch v := v.(type) {
	case float64:
		return v
	case string:
		f, _ := strconv.ParseFloat(v, 64)
		return f
	}
	return 0
}

// fetch reads ix between from and to, page after page.
func (ix index) fetch(ctx context.Context, get func(context.Context, string) ([]byte, error), from, to time.Time) (map[int64]bar, error) {
	out := map[int64]bar{}
	for at := from; at.Before(to); at = at.Add(ix.page) {
		end := at.Add(ix.page)
		if end.After(to) {
			end = to
		}
		body, err := get(ctx, ix.url(at.Unix(), end.Unix()))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", ix.name, err)
		}
		bars, err := ix.read(body)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", ix.name, err)
		}
		for t, b := range bars {
			if b.close > 0 {
				out[t] = b
			}
		}
	}
	return out, nil
}

// factor is what the contract's prices are multiplied by on the day that opens at
// start, and how many indices it was read from. ours are the contract's own closes
// and usd what a USDT was worth, by the quarter hour.
func factor(start time.Time, ours map[int64]float64, idx map[string]map[int64]bar, inTether map[string]bool, usd map[int64]bar) (float64, int) {
	move := func(t int64) (float64, bool) {
		var ms []float64
		for _, bars := range idx {
			if b, ok := bars[t]; ok {
				ms = append(ms, (b.high-b.low)/b.close*1e4)
			}
		}
		return median(ms), len(ms) > 0
	}
	// Read with the quarter hours beside it, so that one odd print of a shut
	// market does not open it.
	open := func(t int64) bool {
		var ms []float64
		for _, at := range []int64{t - quarter, t, t + quarter} {
			if m, ok := move(at); ok {
				ms = append(ms, m)
			}
		}
		return len(ms) > 0 && median(ms) >= openMove
	}
	dollars := func(t int64) float64 {
		for at := t; at > t-2*3600; at -= quarter {
			if b, ok := usd[at]; ok {
				return b.close
			}
		}
		return 0
	}
	ratios := map[string][]float64{}
	for t, found := start.Unix()-quarter, 0; found < wanted && t > start.Add(-lookback).Unix(); t -= quarter {
		own := ours[t]
		if own <= 0 || keylevels.BrokerClosed(time.Unix(t, 0)) || !open(t) {
			continue
		}
		found++
		for name, bars := range idx {
			b, ok := bars[t]
			if !ok {
				continue
			}
			rate := 1.0
			if inTether[name] {
				rate = dollars(t)
			}
			if rate > 0 {
				ratios[name] = append(ratios[name], b.close*rate/own)
			}
		}
	}
	var ks []float64
	for _, rs := range ratios {
		if len(rs) >= enough {
			ks = append(ks, median(rs))
		}
	}
	return median(ks), len(ks)
}

// median is the middle of vs, the mean of the middle two when they are even; 0 of
// none.
func median(vs []float64) float64 {
	if len(vs) == 0 {
		return 0
	}
	s := slices.Sorted(slices.Values(vs))
	m := len(s) / 2
	if len(s)%2 == 0 {
		return (s[m-1] + s[m]) / 2
	}
	return s[m]
}

// Keeper keeps the days worked out since the release, so that a restart neither
// asks for them again nor gives one another factor than it had.
type Keeper interface {
	Levels(symbol string) (map[time.Time]float64, error)
	SaveLevel(symbol string, start time.Time, k float64, indices int) error
}

// Raw reads the contract's own quarter hours (feed.Raw).
type Raw func(ctx context.Context, from, to time.Time) ([]market.Candle, error)

// Load adds the days kept to those the release came with. A kept one is what its
// prices were shown at, and wins.
func (l *Levels) Load(keep Keeper) error {
	days, err := keep.Levels(Gold)
	for start, k := range days {
		l.Set(start, k)
	}
	return err
}

// Run works out each day's factor as it opens, and after a stop those missed,
// until ctx ends.
func (l *Levels) Run(ctx context.Context, raw Raw, keep Keeper) {
	run := runner{l: l, raw: raw, keep: keep, get: get, now: time.Now}
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		run.step(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

type runner struct {
	l     *Levels
	raw   Raw
	keep  Keeper
	get   func(context.Context, string) ([]byte, error)
	now   func() time.Time
	tries int
}

// The contract trades through the hour gold is shut every day, from 17:00 New York:
// the factor is worked out in it. patience is how many minutes in a row that may
// fail before the day before's stands in, for the whole day: one that came later
// would move the chart under its reader.
const patience = 50

// step works out the days that have opened and have no factor yet.
func (r *runner) step(ctx context.Context) {
	for {
		was, prev := r.l.last()
		start := after(was)
		// A minute past the opening, when the quarter hour before it is out.
		if r.now().Before(start.Add(time.Minute)) {
			return
		}
		k, n, err := r.day(ctx, start, prev)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if r.tries++; r.tries < patience {
				if r.tries == 1 {
					log.Printf("altın seviyesi: %s günü hesaplanamadı, yeniden denenecek: %v", start.Format(time.DateOnly), err)
				}
				return
			}
			log.Printf("altın seviyesi: %s günü için önceki günün çarpanı kullanılıyor: %v", start.Format(time.DateOnly), err)
			k, n = prev, 0
		}
		r.tries = 0
		r.l.Set(start, k)
		if err := r.keep.SaveLevel(Gold, start, k, n); err != nil {
			log.Printf("altın seviyesi yazılamadı: %v", err)
		}
		log.Printf("altın seviyesi: %s günü ×%.5f (%d endeks)", start.Format(time.DateOnly), k, n)
	}
}

// day works out one day's factor.
func (r *runner) day(ctx context.Context, start time.Time, prev float64) (float64, int, error) {
	from := start.Add(-lookback)
	own, err := r.raw(ctx, from, start)
	if err != nil {
		return 0, 0, err
	}
	ours := make(map[int64]float64, len(own))
	for _, c := range own {
		ours[c.Time.Unix()] = c.Close
	}
	usd, uerr := tether.fetch(ctx, r.get, from, start)
	idx, inTether, last := map[string]map[int64]bar{}, map[string]bool{}, uerr
	for _, ix := range indices {
		if ix.tether && uerr != nil {
			continue
		}
		bars, err := ix.fetch(ctx, r.get, from, start)
		if err != nil {
			last = err
			continue
		}
		idx[ix.name], inTether[ix.name] = bars, ix.tether
	}
	k, n := factor(start, ours, idx, inTether, usd)
	switch {
	case n < minIndices:
		return 0, n, fmt.Errorf("%d endeks yetmedi (son hata: %v)", n, last)
	case k < prev*(1-maxStep) || k > prev*(1+maxStep):
		return 0, n, fmt.Errorf("çarpan %.5f, önceki günün %.5f'inden inanılmayacak kadar uzak", k, prev)
	}
	return k, n, nil
}

var client = &http.Client{Timeout: 20 * time.Second}

// get reads one answer; none of them is near a megabyte.
func get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err == nil && res.StatusCode != http.StatusOK {
		err = fmt.Errorf("http %d", res.StatusCode)
	}
	return body, err
}
