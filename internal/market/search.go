package market

import (
	"sort"
	"strings"
)

// Match is one search hit the panel can offer as a symbol suggestion.
type Match struct {
	Symbol   string `json:"symbol"` // canonical provider:symbol
	Label    string `json:"label"`
	Provider string `json:"provider"`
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
	{Symbol: "yahoo:GC=F", Label: "Altın (XAU vadeli)"},
	{Symbol: "yahoo:SI=F", Label: "Gümüş (XAG vadeli)"},
	{Symbol: "yahoo:CL=F", Label: "Ham petrol WTI"},
	{Symbol: "yahoo:BZ=F", Label: "Brent petrol"},
	{Symbol: "yahoo:NG=F", Label: "Doğalgaz"},
	{Symbol: "yahoo:HG=F", Label: "Bakır"},
	{Symbol: "yahoo:^GSPC", Label: "S&P 500"},
	{Symbol: "yahoo:^NDX", Label: "Nasdaq 100"},
	{Symbol: "yahoo:^DJI", Label: "Dow Jones"},
	{Symbol: "yahoo:^GDAXI", Label: "DAX"},
	{Symbol: "yahoo:^FTSE", Label: "FTSE 100"},
	{Symbol: "yahoo:^N225", Label: "Nikkei 225"},
	{Symbol: "yahoo:^XU100.IS", Label: "BIST 100"},
	{Symbol: "yahoo:DX-Y.NYB", Label: "Dolar endeksi (DXY)"},
	{Symbol: "yahoo:^VIX", Label: "VIX"},
	{Symbol: "yahoo:^TNX", Label: "ABD 10 yıllık tahvil"},
}

// Search returns symbol suggestions across every provider.
func (r *Registry) Search(q string, limit int) []Match {
	q = strings.TrimSpace(q)
	upper := strings.ToUpper(q)
	out := []Match{}

	// Forex, metals and indices first: the list is short and curated, so an
	// exact intent like "eur" should not be buried under crypto pairs.
	for _, m := range forexCatalogue {
		if q == "" ||
			strings.Contains(strings.ToUpper(m.Symbol), upper) ||
			strings.Contains(strings.ToUpper(m.Label), upper) {
			m.Provider = "yahoo"
			out = append(out, m)
		}
	}

	for _, p := range r.providers {
		bn, ok := p.(*Binance)
		if !ok {
			continue
		}
		for _, sym := range bn.Search(q, limit) {
			out = append(out, Match{
				Symbol:   "binance:" + sym,
				Label:    sym,
				Provider: "binance",
			})
		}
	}

	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
