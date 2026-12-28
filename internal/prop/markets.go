package prop

import (
	"slices"
	"strings"

	"trader/internal/instrument"
)

// Markets is what a firm's accounts can deal in: the classes by the names Costs has
// for them, each with the only instruments of it the firm has (as the panel refers to
// them), or none where it has them all.
type Markets map[string][]string

// all stands for every instrument of a class.
var all = []string{}

// cfds are the markets of a firm with everything but coins.
var cfds = Markets{"forex": all, "metals": all, "energy": all, "indices": all}

// markets is kept for the firms that leave out something the demo account deals in,
// read on their own pages on 28 December 2026. A firm that is not here has all five
// classes, or does not say: what cannot be shown is not refused. A key may name one
// programme ("Firm/Program"), as in costs.
var markets = map[string]Markets{
	// "Forex, metals, indices, and commodities from one account."
	// https://alphacapitalgroup.uk/symbols
	"Alpha Capital": cfds,
	// "44 FX pairs, metals, energy and 10 index CFDs." https://www.atlasfunded.com/forex
	"Atlas Funded": cfds,
	// "We currently don't offer crypto or stock trading." https://www.fintokei.com/protrader/
	"Fintokei": cfds,
	// Besides coins: "XYZ100, S&P500, Crude Oil, Silver, Gold, Brent Oil, Copper, Natgas,
	// and single stocks". https://intercom.help/breakoutprop/en/articles/16003913
	"Breakout": {"crypto": all, "metals": {"binancef:XAUUSDT", "binancef:XAGUSDT", "binancef:COPPERUSDT"},
		"energy": {"binancef:CLUSDT", "binancef:BZUSDT", "binancef:NATGASUSDT"}, "indices": {"hl:XYZ100", "hl:SP500"}},
	// "700+ USDT perpetual pairs … Besides crypto, this includes tokenized stocks and
	// metals, for example … the S&P 500, gold and silver": the rest of those is not told.
	// https://www.hyrotrader.com/faq/hyro-platform/what-can-i-trade-on-hyro/
	"HyroTrader": {"crypto": all, "metals": all, "energy": all, "indices": all},
	// "Trade Bitcoin, Ethereum, Solana and more, on Bybit or Cleo." https://mubite.com/en
	"Mubite": {"crypto": all},
}

// marketsOf is a firm's markets, a programme's own where it has them; nil where
// nothing is known to be left out.
func marketsOf(firm, program string) Markets {
	if m, ok := markets[firm+"/"+program]; ok {
		return m
	}
	return markets[firm]
}

// MarketsFor is what an account held to p can deal in, nil when that is not limited.
func MarketsFor(p *Profile) Markets {
	if p == nil {
		return nil
	}
	return marketsOf(p.Firm, p.Program)
}

// classes are the instrument classes by Markets' names, with what each is called.
var classes = map[instrument.Class][2]string{
	instrument.ClassForex: {"forex", "forex"}, instrument.ClassForexJPY: {"forex", "forex"},
	instrument.ClassMetal: {"metals", "metal"}, instrument.ClassEnergy: {"energy", "enerji"},
	instrument.ClassIndex: {"indices", "endeks"}, instrument.ClassCrypto: {"crypto", "kripto"},
}

// Lacks is what m has not that symbol needs: its class, or the instrument alone; ""
// for one that can be dealt in. A single share is never refused: it is classed with the
// indices, and which shares a firm has is not kept here.
func (m Markets) Lacks(symbol string) string {
	c, known := classes[instrument.Infer(symbol).Class]
	if m == nil || !known {
		return ""
	}
	if c[0] == "indices" && !strings.HasPrefix(symbol, "hl:") && !strings.HasPrefix(symbol, "yahoo:^") {
		return ""
	}
	only, has := m[c[0]]
	switch {
	case !has:
		return c[1]
	case len(only) > 0 && !slices.Contains(only, symbol):
		return "bu sembol"
	}
	return ""
}
