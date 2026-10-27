package ict

import "testing"

// TestLiveSetupsSeeNoFuture: what the live reader found by a close is the same
// whether the series ends there or runs on — nothing it shows was decided by
// a later bar, and nothing it showed is taken back.
func TestLiveSetupsSeeNoFuture(t *testing.T) {
	cs := walk(2900, 11)
	full := LiveSetups(cs, m15, 0, LiveContext{}, false, false)
	if len(full) == 0 {
		t.Fatal("a random walk of 2900 bars should show some formations")
	}
	for _, cut := range []int{2050, 2400, 2700} {
		part := LiveSetups(cs[:cut], m15, 0, LiveContext{}, false, false)
		end := cs[cut-1].Time.Add(m15).Unix()
		var seen []Setup
		for _, s := range full {
			if s.Known <= end {
				seen = append(seen, s)
			}
		}
		if len(part) != len(seen) {
			t.Fatalf("cut at %d: %d formations there, %d in the full read by then", cut, len(part), len(seen))
		}
		for i := range part {
			if part[i] != seen[i] {
				t.Fatalf("cut at %d: formation %d differs:\n %+v\n %+v", cut, i, part[i], seen[i])
			}
		}
	}
}
