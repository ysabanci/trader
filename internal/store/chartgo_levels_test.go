package store

import (
	"path/filepath"
	"testing"
)

// TestChartGoLevelsRemovedOnce: the lines ChartGo's rebuild wrote are dropped
// on the first start after the button went; what a person drew in ChartGo,
// and anything on the chart drawn by hand, stays.
func TestChartGoLevelsRemovedOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "go.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM migrations WHERE name='chartgo-levels-removed'`); err != nil {
		t.Fatal(err)
	}
	const me = "sahip@example.com"
	for _, d := range []struct{ space, id, tool string }{
		{"go", "go:binance:BTCUSDT:pdh", "levelLine"}, // the detector's
		{"go", "elle-1", "trend"},                     // drawn in ChartGo by hand
		{"go", "go:binance:BTCUSDT:note", "text"},     // not a level line
		{"", "go:binance:BTCUSDT:pwh", "levelLine"},   // the live chart's
	} {
		if err := s.PutDrawing(me, d.space, Drawing{ID: d.id, Symbol: "binance:BTCUSDT", Tool: d.tool}); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()

	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	inGo, _ := s.Drawings(me, "go", "binance:BTCUSDT", "")
	live, _ := s.Drawings(me, "", "binance:BTCUSDT", "")
	if len(inGo) != 2 || len(live) != 1 {
		t.Fatalf("only the detector's level lines go: ChartGo %+v, chart %+v", inGo, live)
	}
	for _, d := range inGo {
		if d.Tool == "levelLine" {
			t.Errorf("a rebuilt level survived: %+v", d)
		}
	}
}
