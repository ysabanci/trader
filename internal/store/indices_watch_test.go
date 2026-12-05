package store

import (
	"path/filepath"
	"testing"
)

// TestIndicesMoveToHyperliquidOnce: a list's cash S&P 500 and Nasdaq 100
// become Hyperliquid's perpetuals where they stood; a list that already has
// the perpetual keeps its cash index; nothing else moves.
func TestIndicesMoveToHyperliquidOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "indices.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM migrations WHERE name='indices-on-hyperliquid'`); err != nil {
		t.Fatal(err)
	}
	const ali, veli = "user:1", "user:2"
	for _, w := range []struct{ owner, sym string }{
		{ali, "binance:BTCUSDT"}, {ali, "yahoo:^GSPC"}, {ali, "yahoo:^NDX"}, {ali, "yahoo:^DJI"},
		{veli, "hl:SP500"}, {veli, "yahoo:^GSPC"},
	} {
		if err := s.AddWatch(w.owner, w.sym); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()

	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	syms := func(owner string) []string {
		items, err := s.Watchlist(owner)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, it := range items {
			out = append(out, it.Symbol)
		}
		return out
	}
	if got := syms(ali); len(got) != 4 || got[0] != "binance:BTCUSDT" || got[1] != "hl:SP500" ||
		got[2] != "hl:XYZ100" || got[3] != "yahoo:^DJI" {
		t.Fatalf("nakit endeksler yerinde Hyperliquid olmadı: %v", got)
	}
	if got := syms(veli); len(got) != 2 || got[0] != "hl:SP500" || got[1] != "yahoo:^GSPC" {
		t.Fatalf("SP500'ü olan listenin nakit endeksi gitti: %v", got)
	}
}
