// Package backtest turns a strategy's signals into a simulated equity curve.
package backtest

import (
	"fmt"
	"math"
	"sort"

	"trader/internal/indicator"
	"trader/internal/market"
)

// Params holds strategy inputs keyed by parameter name.
type Params map[string]float64

// Get returns the parameter value, or def when it is absent or non-finite.
func (p Params) Get(name string, def float64) float64 {
	v, ok := p[name]
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
		return def
	}
	return v
}

// Int returns a parameter rounded to the nearest whole number.
func (p Params) Int(name string, def int) int {
	return int(math.Round(p.Get(name, float64(def))))
}

// ParamSpec describes one strategy input so the UI can render a form for it.
type ParamSpec struct {
	Name    string  `json:"name"`
	Label   string  `json:"label"`
	Default float64 `json:"default"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	Step    float64 `json:"step"`
}

// Strategy converts candles into a target exposure per bar, where 1 is fully
// long, 0 flat and -1 fully short. The value at index i may only use data up to
// and including bar i; the engine executes it on bar i+1.
type Strategy struct {
	Key     string                                       `json:"key"`
	Label   string                                       `json:"label"`
	Desc    string                                       `json:"desc"`
	Params  []ParamSpec                                  `json:"params"`
	Signals func(cs []market.Candle, p Params) []float64 `json:"-"`
}

// Check rejects a parameter outside the range its spec declares.
//
// The ranges were only ever enforced by the panel's form, and the API accepted
// anything: a negative lookback indexed before the start of the series and
// panicked, and an enormous one turned the O(bars × period) rolling windows
// into minutes of CPU per request. A value left out is fine — Get falls back to
// the default — but one that is sent has to be finite and inside its range.
func (s Strategy) Check(p Params) error {
	for _, spec := range s.Params {
		v, ok := p[spec.Name]
		if !ok {
			continue
		}
		if math.IsNaN(v) || math.IsInf(v, 0) || v < spec.Min || v > spec.Max {
			return fmt.Errorf("%s (%s) %g ile %g arasında olmalı, %g verildi",
				spec.Label, spec.Name, spec.Min, spec.Max, v)
		}
	}
	return nil
}

// Defaults returns the strategy's default parameter set.
func (s Strategy) Defaults() Params {
	p := Params{}
	for _, spec := range s.Params {
		p[spec.Name] = spec.Default
	}
	return p
}

var registry = map[string]Strategy{}

func register(s Strategy) { registry[s.Key] = s }

// Get looks up a strategy by key.
func Get(key string) (Strategy, error) {
	s, ok := registry[key]
	if !ok {
		return Strategy{}, fmt.Errorf("unknown strategy %q", key)
	}
	return s, nil
}

// Strategies lists every registered strategy, ordered by key.
func Strategies() []Strategy {
	out := make([]Strategy, 0, len(registry))
	for _, s := range registry {
		out = append(out, s)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Key < out[b].Key })
	return out
}

func closes(cs []market.Candle) []float64 {
	out := make([]float64, len(cs))
	for i, c := range cs {
		out[i] = c.Close
	}
	return out
}

func highsLows(cs []market.Candle) (h, l []float64) {
	h, l = make([]float64, len(cs)), make([]float64, len(cs))
	for i, c := range cs {
		h[i], l[i] = c.High, c.Low
	}
	return h, l
}

func init() {
	register(Strategy{
		Key:   "buy_hold",
		Label: "Al ve Tut",
		Desc:  "İlk bardan itibaren tam pozisyon. Diğer stratejiler için referans çizgisi.",
		Signals: func(cs []market.Candle, _ Params) []float64 {
			sig := make([]float64, len(cs))
			for i := range sig {
				sig[i] = 1
			}
			return sig
		},
	})

	register(Strategy{
		Key:   "sma_cross",
		Label: "SMA Kesişimi",
		Desc:  "Hızlı SMA yavaş SMA'nın üstündeyken long, altındayken flat (veya short).",
		Params: []ParamSpec{
			{Name: "fast", Label: "Hızlı periyot", Default: 20, Min: 2, Max: 200, Step: 1},
			{Name: "slow", Label: "Yavaş periyot", Default: 50, Min: 3, Max: 400, Step: 1},
		},
		Signals: func(cs []market.Candle, p Params) []float64 {
			fast := indicator.SMA(closes(cs), p.Int("fast", 20))
			slow := indicator.SMA(closes(cs), p.Int("slow", 50))
			return crossSignals(fast, slow)
		},
	})

	register(Strategy{
		Key:   "ema_cross",
		Label: "EMA Kesişimi",
		Desc:  "SMA kesişiminin üssel hareketli ortalama ile daha tepkili hâli.",
		Params: []ParamSpec{
			{Name: "fast", Label: "Hızlı periyot", Default: 12, Min: 2, Max: 200, Step: 1},
			{Name: "slow", Label: "Yavaş periyot", Default: 26, Min: 3, Max: 400, Step: 1},
		},
		Signals: func(cs []market.Candle, p Params) []float64 {
			fast := indicator.EMA(closes(cs), p.Int("fast", 12))
			slow := indicator.EMA(closes(cs), p.Int("slow", 26))
			return crossSignals(fast, slow)
		},
	})

	register(Strategy{
		Key:   "rsi_reversion",
		Label: "RSI Ortalamaya Dönüş",
		Desc:  "RSI aşırı satım eşiğinin altına inince long açar, aşırı alım eşiğini geçince kapatır.",
		Params: []ParamSpec{
			{Name: "period", Label: "RSI periyodu", Default: 14, Min: 2, Max: 100, Step: 1},
			{Name: "oversold", Label: "Aşırı satım", Default: 30, Min: 5, Max: 50, Step: 1},
			{Name: "overbought", Label: "Aşırı alım", Default: 70, Min: 50, Max: 95, Step: 1},
		},
		Signals: func(cs []market.Candle, p Params) []float64 {
			rsi := indicator.RSI(closes(cs), p.Int("period", 14))
			lo, hi := p.Get("oversold", 30), p.Get("overbought", 70)
			sig := make([]float64, len(cs))
			var pos float64
			for i, v := range rsi {
				switch {
				case math.IsNaN(v):
					pos = 0
				case v < lo:
					pos = 1
				case v > hi:
					pos = 0
				}
				sig[i] = pos
			}
			return sig
		},
	})

	register(Strategy{
		Key:   "donchian_breakout",
		Label: "Donchian Kırılımı",
		Desc:  "Fiyat son N barın en yükseğini aşınca long, son M barın en düşüğüne inince çıkar.",
		Params: []ParamSpec{
			{Name: "entry", Label: "Giriş periyodu", Default: 20, Min: 2, Max: 300, Step: 1},
			{Name: "exit", Label: "Çıkış periyodu", Default: 10, Min: 2, Max: 300, Step: 1},
		},
		Signals: func(cs []market.Candle, p Params) []float64 {
			h, l := highsLows(cs)
			up := indicator.Highest(h, p.Int("entry", 20))
			down := indicator.Lowest(l, p.Int("exit", 10))
			sig := make([]float64, len(cs))
			var pos float64
			for i, c := range cs {
				switch {
				case !math.IsNaN(up[i]) && c.Close > up[i]:
					pos = 1
				case !math.IsNaN(down[i]) && c.Close < down[i]:
					pos = 0
				}
				sig[i] = pos
			}
			return sig
		},
	})

	register(Strategy{
		Key:   "bollinger_reversion",
		Label: "Bollinger Bandı Dönüşü",
		Desc:  "Fiyat alt bandın altına sarkınca long, orta banda (SMA) dönünce kapatır.",
		Params: []ParamSpec{
			{Name: "period", Label: "Periyot", Default: 20, Min: 3, Max: 200, Step: 1},
			{Name: "k", Label: "Std sapma katsayısı", Default: 2, Min: 0.5, Max: 5, Step: 0.1},
		},
		Signals: func(cs []market.Candle, p Params) []float64 {
			px := closes(cs)
			n := p.Int("period", 20)
			mid := indicator.SMA(px, n)
			sd := indicator.Stdev(px, n)
			k := p.Get("k", 2)
			sig := make([]float64, len(cs))
			var pos float64
			for i := range px {
				if math.IsNaN(mid[i]) || math.IsNaN(sd[i]) {
					sig[i] = 0
					continue
				}
				switch {
				case px[i] < mid[i]-k*sd[i]:
					pos = 1
				case px[i] >= mid[i]:
					pos = 0
				}
				sig[i] = pos
			}
			return sig
		},
	})
}

// crossSignals goes long while fast is above slow and flat otherwise. The engine
// turns a flat signal into a short when short selling is enabled.
func crossSignals(fast, slow []float64) []float64 {
	sig := make([]float64, len(fast))
	for i := range fast {
		if math.IsNaN(fast[i]) || math.IsNaN(slow[i]) {
			continue
		}
		if fast[i] > slow[i] {
			sig[i] = 1
		} else {
			sig[i] = -1 // engine clamps to 0 unless shorting is allowed
		}
	}
	return sig
}
