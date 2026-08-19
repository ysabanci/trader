package news

import (
	"testing"

	"trader/internal/store"
)

func newsItem(title string, symbols ...string) store.NewsItem {
	return store.NewsItem{Title: title, Symbols: symbols}
}

func TestTrendingCountsDistinctHeadlinesPerSymbol(t *testing.T) {
	items := []store.NewsItem{
		newsItem("BTC 1", "binance:BTCUSDT"),
		newsItem("BTC 2", "binance:BTCUSDT"),
		newsItem("BTC 3", "binance:BTCUSDT"),
		newsItem("ETH 1", "binance:ETHUSDT"),
	}
	trends := Trending(items, 3)
	if len(trends) != 1 {
		t.Fatalf("1 trend bekleniyordu (eşik altındaki ETH elenmeli), %d geldi: %+v", len(trends), trends)
	}
	if trends[0].Symbol != "binance:BTCUSDT" || trends[0].Count != 3 {
		t.Fatalf("beklenmeyen trend: %+v", trends[0])
	}
	if trends[0].Sample != "BTC 1" {
		t.Fatalf("örnek başlık ilk görülen olmalı: %q", trends[0].Sample)
	}
}

// TestTrendingCountsASymbolOnceEvenIfATitleMentionsItTwice guards the
// dedup: a single sensational headline should never be able to fake volume
// by tagging the same symbol more than once.
func TestTrendingCountsASymbolOnceEvenIfATitleMentionsItTwice(t *testing.T) {
	items := []store.NewsItem{
		{Title: "BTC ve BTC", Symbols: []string{"binance:BTCUSDT", "binance:BTCUSDT"}},
	}
	trends := Trending(items, 1)
	if len(trends) != 1 || trends[0].Count != 1 {
		t.Fatalf("mükerrer sembol tek sayılmalıydı: %+v", trends)
	}
}

func TestTrendingSortsBusiestFirstThenAlphabetically(t *testing.T) {
	items := []store.NewsItem{
		newsItem("a", "yahoo:GC=F"),
		newsItem("b", "yahoo:GC=F"),
		newsItem("c", "binance:ETHUSDT"),
		newsItem("d", "binance:ETHUSDT"),
		newsItem("e", "binance:BTCUSDT"),
		newsItem("f", "binance:BTCUSDT"),
	}
	trends := Trending(items, 2)
	if len(trends) != 3 {
		t.Fatalf("3 trend bekleniyordu, %d geldi", len(trends))
	}
	// All tied at 2: alphabetical tiebreak.
	if trends[0].Symbol != "binance:BTCUSDT" || trends[1].Symbol != "binance:ETHUSDT" || trends[2].Symbol != "yahoo:GC=F" {
		t.Fatalf("sıralama yanlış: %+v", trends)
	}
}

func TestTrendingIgnoresUntaggedHeadlines(t *testing.T) {
	items := []store.NewsItem{
		newsItem("etiketsiz haber"),
		newsItem("etiketsiz haber 2"),
	}
	if trends := Trending(items, 1); len(trends) != 0 {
		t.Fatalf("hiç sembolü olmayan haberlerden trend çıkmamalı: %+v", trends)
	}
}
