package store

import (
	"sort"
	"testing"
)

// TestDrawingsWithoutIntervalReturnEveryTimeframe: the panel now asks for a
// symbol's drawings without naming a timeframe and decides per object where it
// is shown. A trend line drawn on the hourly has to come back while the chart
// is on the five-minute; before, only the timeframe's own objects and the
// all-timeframe ones did.
func TestDrawingsWithoutIntervalReturnEveryTimeframe(t *testing.T) {
	s := open(t)
	const me = "sahip@example.com"
	put := func(space, id, symbol, interval string) {
		t.Helper()
		if err := s.PutDrawing(me, space, Drawing{ID: id, Symbol: symbol, Interval: interval, Tool: "trend"}); err != nil {
			t.Fatal(err)
		}
	}
	put("", "saatlik", "X", "1h")
	put("", "bes", "X", "5m")
	put("", "hepsi", "X", "")
	put("", "baska-sembol", "Y", "1h")
	put("go", "dedektor", "X", "")
	if err := s.PutDrawing("baskasi@example.com", "", Drawing{ID: "yabanci", Symbol: "X", Interval: "1h", Tool: "trend"}); err != nil {
		t.Fatal(err)
	}

	ids := func(ds []Drawing) []string {
		out := make([]string, 0, len(ds))
		for _, d := range ds {
			out = append(out, d.ID)
		}
		sort.Strings(out)
		return out
	}
	eqIDs := func(what string, got []Drawing, want ...string) {
		t.Helper()
		sort.Strings(want)
		g := ids(got)
		if len(g) != len(want) {
			t.Fatalf("%s: %v, beklenen %v", what, g, want)
		}
		for i := range g {
			if g[i] != want[i] {
				t.Fatalf("%s: %v, beklenen %v", what, g, want)
			}
		}
	}

	all, err := s.Drawings(me, "", "X", "")
	if err != nil {
		t.Fatal(err)
	}
	eqIDs("periyotsuz", all, "saatlik", "bes", "hepsi")

	// The named-interval answer is unchanged.
	five, err := s.Drawings(me, "", "X", "5m")
	if err != nil {
		t.Fatal(err)
	}
	eqIDs("5m", five, "bes", "hepsi")

	// Clearing without an interval takes the whole symbol, and nothing beyond
	// it: not another symbol, not the detector's space, not another account.
	n, err := s.ClearDrawings(me, "", "X", "")
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("%d çizim silindi, 3 bekleniyordu", n)
	}
	if left, _ := s.Drawings(me, "", "X", ""); len(left) != 0 {
		t.Fatalf("temizlikten sonra kaldı: %v", ids(left))
	}
	if other, _ := s.Drawings(me, "", "Y", ""); len(other) != 1 {
		t.Fatal("başka sembolün çizimi silindi")
	}
	if gen, _ := s.Drawings(me, "go", "X", ""); len(gen) != 1 {
		t.Fatal("dedektör alanı silindi")
	}
	if theirs, _ := s.Drawings("baskasi@example.com", "", "X", ""); len(theirs) != 1 {
		t.Fatal("başka hesabın çizimi silindi")
	}
}
