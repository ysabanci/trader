package market

import (
	"sort"
	"strings"
	"unicode"
)

// Match is one search hit the panel can offer as a symbol suggestion.
type Match struct {
	Symbol   string `json:"symbol"` // canonical provider:symbol
	Label    string `json:"label"`
	Provider string `json:"provider"`
	// Alias is the industry symbol a MatchTrader/MT5 Market Watch would show
	// (XAUUSD, US500…) for an instrument Yahoo only carries as a futures
	// contract or an index proxy. It is matched against a search query but not
	// sent as the ref: the provider still needs GC=F, not XAUUSD, to fetch it.
	Alias string `json:"alias,omitempty"`
	// English is what the instrument is called in English, to be found by.
	English string `json:"-"`
}

// Search returns spot pairs matching q, best first: an exact hit, then symbols
// that start with the query, then ones that merely contain it. It answers from
// the pair list loaded by Warm; before that it returns nothing, because a
// guessed symbol is exactly what that list exists to prevent.
func (b *Binance) Search(q string, limit int) []string {
	q = strings.ToUpper(strings.TrimSpace(q))
	b.mu.RLock()
	defer b.mu.RUnlock()
	if len(b.pairs) == 0 {
		return nil
	}
	var exact, prefix, contains []string
	for sym := range b.pairs {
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

// quoteRank orders pairs by how likely the quote asset is the one being looked
// for. Plain alphabetical order buries BTCUSDT under BTCARS, BTCBRL and a dozen
// other local-currency listings, so searching "btc" would not surface the pair
// almost everyone means.
var quoteRank = []string{"USDT", "USDC", "FDUSD", "BTC", "ETH", "BNB", "EUR", "TRY"}

func quoteScore(sym string) int {
	for i, q := range quoteRank {
		if strings.HasSuffix(sym, q) {
			return i
		}
	}
	return len(quoteRank)
}

// rankPair reports whether a sorts before b: better quote asset first, then
// shorter (a base symbol beats a longer one sharing its prefix), then by name.
func rankPair(a, b string) bool {
	qa, qb := quoteScore(a), quoteScore(b)
	if qa != qb {
		return qa < qb
	}
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

// forexCatalogue is the non-crypto side of the search. Yahoo has no listing
// endpoint we can enumerate, so the instruments a trader actually reaches for
// are named here rather than left to be typed from memory.
var forexCatalogue = []Match{
	{Symbol: "yahoo:EURUSD=X", Label: "EUR/USD"},
	{Symbol: "yahoo:GBPUSD=X", Label: "GBP/USD"},
	{Symbol: "yahoo:USDJPY=X", Label: "USD/JPY"},
	{Symbol: "yahoo:USDCHF=X", Label: "USD/CHF"},
	{Symbol: "yahoo:USDCAD=X", Label: "USD/CAD"},
	{Symbol: "yahoo:AUDUSD=X", Label: "AUD/USD"},
	{Symbol: "yahoo:NZDUSD=X", Label: "NZD/USD"},
	{Symbol: "yahoo:EURGBP=X", Label: "EUR/GBP"},
	{Symbol: "yahoo:EURJPY=X", Label: "EUR/JPY"},
	{Symbol: "yahoo:GBPJPY=X", Label: "GBP/JPY"},
	{Symbol: "yahoo:AUDJPY=X", Label: "AUD/JPY"},
	{Symbol: "yahoo:EURCHF=X", Label: "EUR/CHF"},
	{Symbol: "yahoo:USDTRY=X", Label: "USD/TRY"},
	{Symbol: "yahoo:EURTRY=X", Label: "EUR/TRY"},
	// Metals and energy in real time: Binance's perpetuals on the spot price
	// (see NewBinanceFutures), under the names a broker's Market Watch uses.
	// "xauusd" finds gold the way a trader expects to search for it.
	{Symbol: "binancef:XAUUSDT", Label: "Altın (XAUUSD)", Alias: "XAUUSD", English: "GOLD"},
	{Symbol: "binancef:XAGUSDT", Label: "Gümüş (XAGUSD)", Alias: "XAGUSD", English: "SILVER"},
	{Symbol: "binancef:CLUSDT", Label: "Ham petrol WTI (USOIL)", Alias: "USOIL", English: "CRUDE OIL"},
	{Symbol: "binancef:BZUSDT", Label: "Brent petrol (UKOIL)", Alias: "UKOIL", English: "OIL"},
	{Symbol: "binancef:NATGASUSDT", Label: "Doğalgaz (NATGAS)", Alias: "NATGAS", English: "NATURAL GAS"},
	{Symbol: "binancef:COPPERUSDT", Label: "Bakır (COPPER)", Alias: "COPPER"},
	{Symbol: "binancef:XPTUSDT", Label: "Platin (XPTUSD)", Alias: "XPTUSD", English: "PLATINUM"},
	// The exchange futures themselves stay, by their own names: a percent
	// off spot in contango and, on the public feed, ten minutes late.
	{Symbol: "yahoo:GC=F", Label: "Altın vadeli COMEX (GC=F)", English: "GOLD FUTURES"},
	{Symbol: "yahoo:SI=F", Label: "Gümüş vadeli COMEX (SI=F)", English: "SILVER FUTURES"},
	{Symbol: "yahoo:CL=F", Label: "WTI vadeli NYMEX (CL=F)", English: "CRUDE OIL FUTURES"},
	{Symbol: "yahoo:BZ=F", Label: "Brent vadeli (BZ=F)", English: "OIL FUTURES"},
	{Symbol: "yahoo:NG=F", Label: "Doğalgaz vadeli (NG=F)", English: "NATURAL GAS FUTURES"},
	{Symbol: "yahoo:HG=F", Label: "Bakır vadeli (HG=F)", English: "COPPER FUTURES"},
	// US indices as a broker's US500 and NAS100: Hyperliquid's perpetuals at
	// the cash level, around the clock, in real time (see NewHyperliquid).
	// The cash indices themselves stay under their exchange names.
	{Symbol: "hl:SP500", Label: "S&P 500 (US500)", Alias: "US500"},
	{Symbol: "hl:XYZ100", Label: "Nasdaq 100 (NAS100)", Alias: "NAS100"},
	{Symbol: "yahoo:^GSPC", Label: "S&P 500 nakit endeks (SPX)", Alias: "SPX"},
	{Symbol: "yahoo:^NDX", Label: "Nasdaq 100 nakit endeks (NDX)", Alias: "NDX"},
	{Symbol: "yahoo:^DJI", Label: "Dow Jones (US30)", Alias: "US30"},
	{Symbol: "yahoo:^GDAXI", Label: "DAX (GER40)", Alias: "GER40"},
	{Symbol: "yahoo:^FTSE", Label: "FTSE 100 (UK100)", Alias: "UK100"},
	{Symbol: "yahoo:^N225", Label: "Nikkei 225 (JP225)", Alias: "JP225"},
	{Symbol: "yahoo:^XU100.IS", Label: "BIST 100 (TR100)", Alias: "TR100"},
	{Symbol: "yahoo:DX-Y.NYB", Label: "Dolar endeksi (DXY)", Alias: "DXY", English: "DOLLAR INDEX"},
	{Symbol: "yahoo:^VIX", Label: "VIX"},
	{Symbol: "yahoo:^TNX", Label: "ABD 10 yıllık tahvil (US10Y)", Alias: "US10Y", English: "TREASURY YIELD"},
}

// begins reports whether one of the instrument's names — its ticker, the
// name traders use for it, a word of its label — starts with q.
func begins(m Match, q string) bool {
	_, sym, _ := strings.Cut(strings.ToUpper(m.Symbol), ":")
	if strings.HasPrefix(strings.TrimLeft(sym, "^"), q) || strings.HasPrefix(strings.ToUpper(m.Symbol), q) || (m.Alias != "" && strings.HasPrefix(m.Alias, q)) {
		return true
	}
	for _, w := range strings.FieldsFunc(strings.ToUpper(m.Label+" "+m.English), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if strings.HasPrefix(w, q) {
			return true
		}
	}
	return false
}

// Search returns symbol suggestions across every provider.
func (r *Registry) Search(q string, limit int) []Match {
	q = strings.TrimSpace(q)
	upper := strings.ToUpper(q)
	out := []Match{}

	// Forex, metals and indices first: the list is short and curated, so an
	// exact intent like "eur" should not be buried under crypto pairs. That
	// holds where a name begins with what was typed; one that only has it
	// somewhere inside waits behind the pairs that begin with it ("et" on the
	// way to "eth" put oil, "petrol", before ETHUSDT).
	var inside, pairsInside []Match
	for _, m := range forexCatalogue {
		m.Provider, _, _ = strings.Cut(m.Symbol, ":")
		switch {
		case begins(m, upper):
			out = append(out, m)
		case strings.Contains(strings.ToUpper(m.Symbol), upper),
			strings.Contains(strings.ToUpper(m.Label), upper),
			strings.Contains(m.Alias, upper), strings.Contains(m.English, upper):
			inside = append(inside, m)
		}
	}

	for _, p := range r.providers {
		var found []string
		switch v := p.(type) {
		case *Binance:
			if v.Futures() { // the futures worth offering are in the catalogue
				continue
			}
			found = v.Search(q, limit)
		case *Synthetic:
			found = v.Search(q, limit)
		}
		for _, sym := range found {
			m := Match{Symbol: "binance:" + sym, Label: sym, Provider: "binance"}
			if strings.HasPrefix(sym, upper) {
				out = append(out, m)
			} else {
				pairsInside = append(pairsInside, m)
			}
		}
	}
	out = append(append(out, inside...), pairsInside...)

	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
