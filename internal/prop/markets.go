package prop

import (
	"cmp"
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"trader/internal/instrument"
)

// Markets is what a firm's accounts can deal in: by the name Costs has for a class,
// the instruments of it by their brokers' names, Every alone where the firm has more
// of them than it lists, and none where it has none. A class that is not there is one
// the firm says nothing of.
type Markets struct {
	Has map[string][]string `json:"has"`
	// Page is where the firm says so, and Read when it did.
	Page string `json:"page"`
	Read string `json:"-"`
}

// Every stands for all of a class.
const Every = "*"

// marketsRead is the day the pages that have no day of their own were read.
const marketsRead = "2026-12-28"

//go:embed markets.txt
var marketsText string

var markets = parseMarkets(marketsText)

// parseMarkets reads markets.txt: a firm, its page with the day it was read on, and a
// line to a class.
func parseMarkets(text string) map[string]*Markets {
	out, firm := map[string]*Markets{}, (*Markets)(nil)
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		name, titled := strings.CutPrefix(line, "## ")
		class, what, _ := strings.Cut(line, " ")
		switch {
		case titled:
			firm = &Markets{Has: map[string][]string{}}
			out[name] = firm
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "https://"):
			firm.Page, firm.Read = class, cmp.Or(what, marketsRead)
		case marketNames[class] == "":
			panic(fmt.Sprintf("prop: markets.txt: %q", line)) // a release that cannot be read; markets_test reads it
		case what == "-":
			firm.Has[class] = []string{}
		default:
			firm.Has[class] = strings.Fields(what)
		}
	}
	return out
}

// MarketsFor is what an account held to p can deal in, nil for one held to nobody's
// rules, or to those of a firm that does not say.
func MarketsFor(p *Profile) *Markets {
	if p == nil {
		return nil
	}
	return markets[p.Firm]
}

// marketNames is what each class is called where a firm has none of it.
var marketNames = map[string]string{"forex": "forex", "metals": "metal", "energy": "enerji", "indices": "endeks", "crypto": "kripto"}

// Lacks is what m has not that symbol needs: the class where the firm has none of it,
// else the instrument by its broker's name; "" for one that can be dealt in, and for one
// nothing is known of.
func (m *Markets) Lacks(symbol string) string {
	if m == nil {
		return ""
	}
	class, name := Listed(symbol)
	has, said := m.Has[class]
	switch {
	case !said || slices.Contains(has, Every):
		return ""
	case len(has) == 0:
		return marketNames[class]
	case name == "" || slices.Contains(has, name):
		return ""
	}
	return name
}

// Listed is the class of the instrument symbol refers to and what a broker lists it as;
// no name for one a firm's list would not have by a name of ours (a single share), whose
// class is then none either. The futures and the tokens the panel has beside gold stand
// for what they follow.
func Listed(symbol string) (class, name string) {
	_, sym, _ := strings.Cut(strings.ToUpper(symbol), ":")
	if at, ok := listed[sym]; ok {
		return at[0], at[1]
	}
	if pair, ok := strings.CutSuffix(sym, "=X"); ok { // Yahoo's
		if len(pair) == 3 { // JPY=X is the dollar's
			pair = "USD" + pair
		}
		return "forex", pair
	}
	switch instrument.Infer(symbol).Class {
	case instrument.ClassForex, instrument.ClassForexJPY:
		return "forex", sym
	case instrument.ClassMetal:
		return "metals", sym
	case instrument.ClassEnergy:
		return "energy", sym
	case instrument.ClassIndex:
		if strings.HasPrefix(sym, "^") {
			return "indices", sym
		}
	case instrument.ClassCrypto:
		for _, quote := range []string{"USDT", "USDC", "FDUSD", "BUSD", "USD", "TRY", "EUR"} {
			if base, ok := strings.CutSuffix(sym, quote); ok && base != "" {
				return "crypto", strings.TrimPrefix(base, "1000")
			}
		}
		return "crypto", sym
	}
	return "", ""
}

// listed are the instruments whose name here is not the one a broker lists.
var listed = map[string][2]string{
	"XAUUSDT": {"metals", "XAUUSD"}, "PAXGUSDT": {"metals", "XAUUSD"}, "GC=F": {"metals", "XAUUSD"},
	"XAGUSDT": {"metals", "XAGUSD"}, "SI=F": {"metals", "XAGUSD"},
	"XPTUSDT": {"metals", "XPTUSD"}, "PL=F": {"metals", "XPTUSD"},
	"COPPERUSDT": {"metals", "COPPER"}, "HG=F": {"metals", "COPPER"},
	"CLUSDT": {"energy", "USOIL"}, "CL=F": {"energy", "USOIL"},
	"BZUSDT": {"energy", "UKOIL"}, "BZ=F": {"energy", "UKOIL"},
	"NATGASUSDT": {"energy", "NATGAS"}, "NG=F": {"energy", "NATGAS"},
	"SP500": {"indices", "US500"}, "^GSPC": {"indices", "US500"}, "ES=F": {"indices", "US500"},
	"XYZ100": {"indices", "NAS100"}, "^NDX": {"indices", "NAS100"}, "NQ=F": {"indices", "NAS100"},
	"^DJI": {"indices", "US30"}, "YM=F": {"indices", "US30"}, "^RUT": {"indices", "US2000"}, "RTY=F": {"indices", "US2000"},
	"^GDAXI": {"indices", "GER40"}, "^FTSE": {"indices", "UK100"}, "^FCHI": {"indices", "FRA40"}, "^STOXX50E": {"indices", "EU50"},
	"^IBEX": {"indices", "ES35"}, "^N225": {"indices", "JP225"}, "^HSI": {"indices", "HK50"}, "^AXJO": {"indices", "AUS200"},
	"^XU100.IS": {"indices", "TR100"}, "DX-Y.NYB": {"indices", "DXY"}, "^VIX": {"indices", "VIX"}, "^TNX": {"indices", "US10Y"},
}
