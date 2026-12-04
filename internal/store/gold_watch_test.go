package store

import (
	"path/filepath"
	"testing"
)

// TestGoldBecomesXAUUSDTOnce: a list's PAXG row becomes XAUUSDT where it
// stood; a list that already has XAUUSDT keeps its PAXG; nothing else moves.
func TestGoldBecomesXAUUSDTOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gold.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM migrations WHERE name='gold-is-xauusdt'`); err != nil {
		t.Fatal(err)
	}
	const ali, veli = "user:1", "user:2"
	for _, w := range []struct{ owner, sym string }{
		{ali, "binance:BTCUSDT"}, {ali, "binance:PAXGUSDT"}, {ali, "yahoo:EURUSD=X"},
		{veli, "binancef:XAUUSDT"}, {veli, "binance:PAXGUSDT"},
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
	if got := syms(ali); len(got) != 3 || got[0] != "binance:BTCUSDT" || got[1] != "binancef:XAUUSDT" || got[2] != "yahoo:EURUSD=X" {
		t.Fatalf("PAXG yerinde XAUUSDT olmadı: %v", got)
	}
	if got := syms(veli); len(got) != 2 || got[0] != "binancef:XAUUSDT" || got[1] != "binance:PAXGUSDT" {
		t.Fatalf("XAUUSDT'si olan listenin PAXG'si gitti: %v", got)
	}
}
