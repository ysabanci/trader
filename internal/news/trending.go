package news

import (
	"sort"

	"trader/internal/store"
)

// Trend is one instrument mentioned often enough across the pooled headlines
// to be worth surfacing on its own, together with one headline as an example
// of why it is trending.
type Trend struct {
	Symbol string `json:"symbol"`
	Count  int    `json:"count"`
	Sample string `json:"sample"`
}

// Trending counts, across the given headlines, how many distinct ones mention
// each instrument and returns the ones at or above min, busiest first.
//
// It only ever counts the symbols detectSymbols already tagged onto a
// headline — it does not go looking for new tickers in free text. A cashtag
// scanner over arbitrary prose finds a lot of noise ("IT", "ALL", "ON" all
// read as valid-looking tickers); this instead inherits the same curated,
// word-bounded matching every other symbol tag in the panel already relies
// on, so a mention here is exactly as trustworthy as one anywhere else.
func Trending(items []store.NewsItem, min int) []Trend {
	counts := map[string]int{}
	samples := map[string]string{}
	for _, it := range items {
		seen := map[string]bool{} // one headline counts once per symbol
		for _, sym := range it.Symbols {
			if seen[sym] {
				continue
			}
			seen[sym] = true
			counts[sym]++
			if samples[sym] == "" {
				samples[sym] = it.Title
			}
		}
	}
	out := make([]Trend, 0, len(counts))
	for sym, n := range counts {
		if n < min {
			continue
		}
		out = append(out, Trend{Symbol: sym, Count: n, Sample: samples[sym]})
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Count != out[b].Count {
			return out[a].Count > out[b].Count
		}
		return out[a].Symbol < out[b].Symbol
	})
	return out
}
