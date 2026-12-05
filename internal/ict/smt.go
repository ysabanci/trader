package ict

import (
	"strings"
	"time"

	"trader/internal/market"
)

// SMT divergence compares the chart with an instrument that should move with
// it — ETH with BTC, GBPUSD with EURUSD — or against it, as the dollar index
// does with EURUSD. When one of the two makes a new high and the other fails
// to, the move lacks agreement, and the high just made is read as liquidity
// being taken rather than strength.

// Divergence is one such disagreement at two consecutive swings of the chart.
type Divergence struct {
	// Dir is the read: down for a disagreement at highs, up at lows.
	Dir  Dir    `json:"dir"`
	With string `json:"with"`
	// From and To are the chart's two swings, with its prices there.
	From      int64   `json:"from"`
	To        int64   `json:"to"`
	PriceFrom float64 `json:"priceFrom"`
	PriceTo   float64 `json:"priceTo"`
	// Other is the paired instrument's extreme around each swing.
	OtherFrom float64 `json:"otherFrom"`
	OtherTo   float64 `json:"otherTo"`
	Known     int64   `json:"known"`
	Tag       *Tag    `json:"tag,omitempty"`
}

// Pair is the instrument SMT is read against by default, and whether it
// moves against the chart. A symbol with no natural partner has none; one can
// still be named by hand.
func Pair(canon string) (other string, inverse bool) {
	_, sym, _ := strings.Cut(canon, ":")
	sym = strings.ToUpper(sym)
	switch sym {
	case "BTCUSDT":
		return "binance:ETHUSDT", false
	case "XAUUSDT":
		return "binancef:XAGUSDT", false
	case "XAGUSDT":
		return "binancef:XAUUSDT", false
	case "PAXGUSDT", "GC=F":
		return "yahoo:SI=F", false
	case "SI=F":
		return "yahoo:GC=F", false
	case "EURUSD=X":
		return "yahoo:GBPUSD=X", false
	case "GBPUSD=X":
		return "yahoo:EURUSD=X", false
	case "AUDUSD=X":
		return "yahoo:NZDUSD=X", false
	case "NZDUSD=X":
		return "yahoo:AUDUSD=X", false
	case "USDJPY=X", "USDCHF=X", "USDCAD=X":
		return "yahoo:DX-Y.NYB", false
	case "SP500":
		return "hl:XYZ100", false
	case "XYZ100":
		return "hl:SP500", false
	case "^GSPC":
		return "yahoo:^NDX", false
	case "^NDX", "^DJI":
		return "yahoo:^GSPC", false
	case "ES=F":
		return "yahoo:NQ=F", false
	case "NQ=F", "YM=F":
		return "yahoo:ES=F", false
	}
	if strings.HasPrefix(canon, "binance:") && strings.HasSuffix(sym, "USDT") {
		return "binance:BTCUSDT", false
	}
	return "", false
}

// smtWindow is how many bars either side of a swing the paired instrument's
// extreme is looked for in: two markets rarely turn on the same bar.
const smtWindow = 2

// FindSMT reads divergences between a (the chart) and b on the same closed
// bars of length d. b's bars are matched to a's by time; a swing where b has
// no bars nearby is skipped. inverse compares a's highs with b's lows.
func FindSMT(a, b []market.Candle, d time.Duration, o Options, with string, inverse bool) []Divergence {
	o = o.Clamp()
	out := []Divergence{}
	if len(a) < 2*o.Swing+1 || len(b) == 0 {
		return out
	}
	at := make(map[int64]int, len(b))
	for i, c := range b {
		at[c.Time.Unix()] = i
	}
	// other is b's extreme near a's bar i: its high (or, inverted, its low)
	// when looking at highs.
	other := func(i int, high bool) (float64, bool) {
		useHigh := high != inverse
		var v float64
		found := false
		for j := max(0, i-smtWindow); j <= min(len(a)-1, i+smtWindow); j++ {
			k, ok := at[a[j].Time.Unix()]
			if !ok {
				continue
			}
			x := b[k].Low
			if useHigh {
				x = b[k].High
			}
			if !found || (useHigh && x > v) || (!useHigh && x < v) {
				v, found = x, true
			}
		}
		return v, found
	}

	prevHigh, prevLow := -1, -1
	for i := o.Swing; i+o.Swing < len(a); i++ {
		known := a[i+o.Swing].Time.Add(d).Unix()
		if isSwingHigh(a, i, o.Swing) {
			if p := prevHigh; p >= 0 {
				if div, ok := compare(a, p, i, true, other, inverse); ok {
					div.With, div.Known = with, known
					out = append(out, div)
				}
			}
			prevHigh = i
		}
		if isSwingLow(a, i, o.Swing) {
			if p := prevLow; p >= 0 {
				if div, ok := compare(a, p, i, false, other, inverse); ok {
					div.With, div.Known = with, known
					out = append(out, div)
				}
			}
			prevLow = i
		}
	}
	return out
}

// compare decides whether the chart and its pair disagree between swings p
// and i: one made a new extreme, the other did not. For an inverse pair, a
// new high on the chart should come with a new low on the other.
func compare(a []market.Candle, p, i int, high bool, other func(int, bool) (float64, bool), inverse bool) (Divergence, bool) {
	op, ok1 := other(p, high)
	oi, ok2 := other(i, high)
	if !ok1 || !ok2 {
		return Divergence{}, false
	}
	var ap, ai float64
	var aNew, bNew bool
	if high {
		ap, ai = a[p].High, a[i].High
		aNew = ai > ap
	} else {
		ap, ai = a[p].Low, a[i].Low
		aNew = ai < ap
	}
	// What a new extreme means for the pair: in step, the same side; against
	// it, the opposite one.
	if high != inverse {
		bNew = oi > op
	} else {
		bNew = oi < op
	}
	if aNew == bNew {
		return Divergence{}, false
	}
	dir := Down
	if !high {
		dir = Up
	}
	return Divergence{
		Dir: dir, From: a[p].Time.Unix(), To: a[i].Time.Unix(),
		PriceFrom: ap, PriceTo: ai, OtherFrom: op, OtherTo: oi,
	}, true
}
