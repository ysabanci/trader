package store

import (
	"path/filepath"
	"testing"
	"time"

	"trader/internal/market"
)

var base = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

func at(days int) time.Time { return base.AddDate(0, 0, days) }

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func candles(days ...int) []market.Candle {
	out := make([]market.Candle, len(days))
	for i, d := range days {
		out[i] = market.Candle{Time: at(d), Open: 10, High: 11, Low: 9, Close: 10.5, Volume: 1}
	}
	return out
}

func spanStrings(spans []Span) []string {
	out := make([]string, len(spans))
	for i, s := range spans {
		out[i] = s.Start.Format("01-02") + ".." + s.End.Format("01-02")
	}
	return out
}

func eq(t *testing.T, got []Span, want ...string) {
	t.Helper()
	gs := spanStrings(got)
	if len(gs) != len(want) {
		t.Fatalf("got %v, want %v", gs, want)
	}
	for i := range want {
		if gs[i] != want[i] {
			t.Fatalf("got %v, want %v", gs, want)
		}
	}
}

func TestCandleRoundTrip(t *testing.T) {
	s := open(t)
	if err := s.PutCandles("p", "SYM", market.Day1, candles(1, 2, 3)); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetCandles("p", "SYM", market.Day1, at(0), at(10))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 candles, got %d", len(got))
	}
	if !got[0].Time.Equal(at(1)) {
		t.Fatalf("candles must come back in order, got %v first", got[0].Time)
	}
}

func TestGetCandlesIsHalfOpen(t *testing.T) {
	s := open(t)
	if err := s.PutCandles("p", "SYM", market.Day1, candles(1, 2, 3)); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetCandles("p", "SYM", market.Day1, at(1), at(3))
	if len(got) != 2 {
		t.Fatalf("[1,3) must hold 2 bars, got %d", len(got))
	}
}

func TestPutCandlesUpserts(t *testing.T) {
	s := open(t)
	s.PutCandles("p", "SYM", market.Day1, candles(1))
	updated := candles(1)
	updated[0].Close = 99
	if err := s.PutCandles("p", "SYM", market.Day1, updated); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetCandles("p", "SYM", market.Day1, at(0), at(5))
	if len(got) != 1 || got[0].Close != 99 {
		t.Fatalf("want one bar updated to 99, got %+v", got)
	}
}

func TestSeriesAreIsolated(t *testing.T) {
	s := open(t)
	s.PutCandles("p", "A", market.Day1, candles(1, 2))
	s.PutCandles("p", "B", market.Day1, candles(3))
	s.PutCandles("q", "A", market.Day1, candles(4))
	s.PutCandles("p", "A", market.Hour1, candles(5))

	got, _ := s.GetCandles("p", "A", market.Day1, at(0), at(10))
	if len(got) != 2 {
		t.Fatalf("symbol/provider/interval must not bleed, got %d bars", len(got))
	}
}

func TestMissingOnEmptyCacheIsTheWholeWindow(t *testing.T) {
	s := open(t)
	got, err := s.Missing("p", "SYM", market.Day1, at(0), at(10))
	if err != nil {
		t.Fatal(err)
	}
	eq(t, got, "01-01..01-11")
}

func TestMarkCoveredThenNothingMissing(t *testing.T) {
	s := open(t)
	if err := s.MarkCovered("p", "SYM", market.Day1, at(0), at(10)); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Missing("p", "SYM", market.Day1, at(2), at(8))
	if len(got) != 0 {
		t.Fatalf("a fully covered window must report nothing missing, got %v", spanStrings(got))
	}
}

// The hole in the middle is the failure this table exists to prevent: knowing
// only the oldest and newest bar cannot distinguish it from a complete series.
func TestMissingFindsHoleInTheMiddle(t *testing.T) {
	s := open(t)
	s.MarkCovered("p", "SYM", market.Day1, at(0), at(3))
	s.MarkCovered("p", "SYM", market.Day1, at(7), at(10))

	got, _ := s.Missing("p", "SYM", market.Day1, at(0), at(10))
	eq(t, got, "01-04..01-08")
}

func TestMissingFindsBothEnds(t *testing.T) {
	s := open(t)
	s.MarkCovered("p", "SYM", market.Day1, at(4), at(6))
	got, _ := s.Missing("p", "SYM", market.Day1, at(0), at(10))
	eq(t, got, "01-01..01-05", "01-07..01-11")
}

func TestMarkCoveredMergesTouchingSpans(t *testing.T) {
	s := open(t)
	s.MarkCovered("p", "SYM", market.Day1, at(0), at(5))
	s.MarkCovered("p", "SYM", market.Day1, at(5), at(9))
	s.MarkCovered("p", "SYM", market.Day1, at(3), at(4)) // fully inside

	got, err := s.Covered("p", "SYM", market.Day1)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, got, "01-01..01-10")
}

func TestMarkCoveredMergesOutOfOrder(t *testing.T) {
	s := open(t)
	s.MarkCovered("p", "SYM", market.Day1, at(8), at(10))
	s.MarkCovered("p", "SYM", market.Day1, at(0), at(2))
	s.MarkCovered("p", "SYM", market.Day1, at(1), at(9))

	got, _ := s.Covered("p", "SYM", market.Day1)
	eq(t, got, "01-01..01-11")
}

func TestMarkCoveredIgnoresEmptySpan(t *testing.T) {
	s := open(t)
	if err := s.MarkCovered("p", "SYM", market.Day1, at(5), at(5)); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Covered("p", "SYM", market.Day1)
	if len(got) != 0 {
		t.Fatalf("an empty span must not be stored, got %v", spanStrings(got))
	}
}

func TestCoverageIsPerSeries(t *testing.T) {
	s := open(t)
	s.MarkCovered("p", "A", market.Day1, at(0), at(10))
	got, _ := s.Missing("p", "A", market.Hour1, at(0), at(10))
	eq(t, got, "01-01..01-11")
}

func TestTradeLedger(t *testing.T) {
	s := open(t)
	id, err := s.AddTrade("u", Trade{Time: at(1), Symbol: "X", Side: "buy", Qty: 2, Price: 100, Fee: 1, Note: "n"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTrade("u", Trade{Time: at(2), Symbol: "X", Side: "sell", Qty: 1, Price: 120}); err != nil {
		t.Fatal(err)
	}
	ts, err := s.Trades("u")
	if err != nil {
		t.Fatal(err)
	}
	if len(ts) != 2 {
		t.Fatalf("want 2 trades, got %d", len(ts))
	}
	if ts[0].Time.After(ts[1].Time) {
		t.Fatal("trades must come back oldest first")
	}
	if ts[0].Note != "n" || ts[0].Fee != 1 {
		t.Fatalf("fields did not survive the round trip: %+v", ts[0])
	}
	if err := s.DeleteTrade("u", id); err != nil {
		t.Fatal(err)
	}
	if ts, _ = s.Trades("u"); len(ts) != 1 {
		t.Fatalf("want 1 trade left, got %d", len(ts))
	}
}

func TestDeleteMissingTradeErrors(t *testing.T) {
	s := open(t)
	if err := s.DeleteTrade("u", 4242); err == nil {
		t.Fatal("deleting an absent trade must report an error")
	}
}

func TestEmptyLedgerIsNotNil(t *testing.T) {
	s := open(t)
	ts, err := s.Trades("u")
	if err != nil {
		t.Fatal(err)
	}
	if ts == nil {
		t.Fatal("an empty ledger must marshal as [], not null")
	}
}

func TestSchemaSurvivesReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "reopen.db")
	s1, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s1.MarkCovered("p", "SYM", market.Day1, at(0), at(5))
	s1.Close()

	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	got, _ := s2.Covered("p", "SYM", market.Day1)
	eq(t, got, "01-01..01-06")
}

// TestYahooSessionBarsPurgedOnce: the first start after the fix drops cached
// Yahoo daily and weekly bars, which were misplaced, and nothing else; later
// starts leave the freshly downloaded ones alone.
func TestYahooSessionBarsPurgedOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "once.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// Stand in for a database from before the migration existed.
	if _, err := s.db.Exec(`DELETE FROM migrations`); err != nil {
		t.Fatal(err)
	}
	type series struct {
		provider string
		iv       market.Interval
		purged   bool
	}
	all := []series{
		{"yahoo", market.Day1, true},
		{"yahoo", market.Week1, true},
		{"yahoo", market.Hour1, false},
		{"binance", market.Day1, false},
	}
	fill := func(s *Store) {
		t.Helper()
		for _, x := range all {
			if err := s.PutCandles(x.provider, "SYM", x.iv, candles(1, 2)); err != nil {
				t.Fatal(err)
			}
			if err := s.MarkCovered(x.provider, "SYM", x.iv, at(0), at(3)); err != nil {
				t.Fatal(err)
			}
		}
	}
	fill(s)
	if err := s.PutDrawing("sahip@example.com", "", Drawing{ID: "d1", Symbol: "yahoo:SYM", Interval: "1d", Tool: "line"}); err != nil {
		t.Fatal(err)
	}
	s.Close()

	reopen := func() *Store {
		t.Helper()
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	check := func(s *Store, afterPurge bool) {
		t.Helper()
		for _, x := range all {
			cs, _ := s.GetCandles(x.provider, "SYM", x.iv, at(0), at(10))
			cov, _ := s.Covered(x.provider, "SYM", x.iv)
			gone := len(cs) == 0 && len(cov) == 0
			if want := afterPurge && x.purged; gone != want {
				t.Errorf("%s %s: silindi=%v, beklenen %v (bar %d, aralık %d)",
					x.provider, x.iv, gone, want, len(cs), len(cov))
			}
		}
		ds, err := s.Drawings("sahip@example.com", "", "yahoo:SYM", "1d")
		if err != nil || len(ds) != 1 {
			t.Errorf("sahip verisine dokunuldu: %v %v", ds, err)
		}
	}

	s = reopen()
	check(s, true)
	fill(s) // downloaded again, now correctly placed
	s.Close()

	s = reopen()
	defer s.Close()
	check(s, false)
}

// TestYahooIntradayHolesForgottenOnce: short top-ups of Yahoo intraday series
// came back empty and were still recorded as downloaded. The first start after
// the fix forgets that coverage so the holes are fetched again, keeps the bars
// themselves, leaves other providers alone and does not repeat on later starts.
func TestYahooIntradayHolesForgottenOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "holes.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM migrations WHERE name='yahoo-intraday-holes'`); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"yahoo", "binance"} {
		if err := s.PutCandles(p, "SYM", market.Min1, candles(1, 2)); err != nil {
			t.Fatal(err)
		}
		if err := s.MarkCovered(p, "SYM", market.Min1, at(0), at(3)); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()

	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if cov, _ := s.Covered("yahoo", "SYM", market.Min1); len(cov) != 0 {
		t.Errorf("Yahoo 1m kapsamı unutulmadı: %v", cov)
	}
	if cs, _ := s.GetCandles("yahoo", "SYM", market.Min1, at(0), at(10)); len(cs) != 2 {
		t.Errorf("Yahoo 1m barları silindi: %d kaldı", len(cs))
	}
	if cov, _ := s.Covered("binance", "SYM", market.Min1); len(cov) != 1 {
		t.Errorf("Binance kapsamına dokunuldu: %v", cov)
	}
	if err := s.MarkCovered("yahoo", "SYM", market.Min1, at(0), at(3)); err != nil {
		t.Fatal(err)
	}
	s.Close()

	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if cov, _ := s.Covered("yahoo", "SYM", market.Min1); len(cov) != 1 {
		t.Errorf("göç ikinci açılışta yeniden çalıştı: %v", cov)
	}
}
