package ict

import (
	"math"
	"testing"
	"time"

	"trader/internal/market"
)

// A whole model A story, swing 2: a down break sets the trend, the decline
// runs the stops under a swing low, the bar after turns, and a close through
// the last swing high is an MSS whose leg leaves a gap. The entry fills on
// the retrace and the old high is the target.
func storyA() []market.Candle {
	return bars(
		[4]float64{103, 104, 102.5, 103.5},     // 0
		[4]float64{103.5, 104, 102, 102.5},     // 1
		[4]float64{102.5, 103, 101, 101.8},     // 2: swing low 101
		[4]float64{101.8, 104.5, 101.5, 104.2}, // 3
		[4]float64{104.2, 106, 104, 105.8},     // 4: swing high 106
		[4]float64{104, 105, 103.5, 104},       // 5
		[4]float64{104, 106, 103.8, 105.5},     // 6
		[4]float64{105.5, 108, 105, 107},       // 7: swing high 108 — the target
		[4]float64{107, 107.5, 104, 104.5},     // 8
		[4]float64{104.5, 105, 101, 101.5},     // 9
		[4]float64{101.5, 102, 99, 99.5},       // 10: closes under 101, a down break
		[4]float64{99.5, 100, 98, 99},          // 11: swing low 98
		[4]float64{99, 101, 98.5, 100.5},       // 12
		[4]float64{100.5, 103, 100, 102.5},     // 13
		[4]float64{102.5, 103.5, 102, 103},     // 14: swing high 103.5
		[4]float64{103, 103.2, 100, 100.5},     // 15
		[4]float64{100.5, 101, 97.5, 98.2},     // 16: runs the stops under 98 — the extreme
		[4]float64{98.2, 99.5, 97.8, 99.3},     // 17
		[4]float64{99.3, 101.5, 99.2, 101.3},   // 18
		[4]float64{101.3, 104.5, 101.4, 104.2}, // 19: closes over 103.5 — MSS; gap 99.5–101.4
		[4]float64{104.2, 104.8, 100.3, 100.8}, // 20: back into the gap, fills at its middle
		[4]float64{100.8, 105, 100.6, 104.8},   // 21
		[4]float64{104.8, 108.5, 104.5, 108.2}, // 22: through 108
	)
}

func TestModelAStory(t *testing.T) {
	cs := storyA()
	res := Find(cs, m15, Options{Swing: 2})
	ss := FindSetupsA(cs, m15, res, SetupDefaults)
	if len(ss) != 1 {
		t.Fatalf("one formation, got %d: %+v (breaks %+v)", len(ss), ss, res.Breaks)
	}
	s := ss[0]
	if s.Model != "A" || s.Dir != Up || s.Sweep != at(16) || s.SweepPx != 97.5 || s.Shift != at(19) || s.ShiftPx != 103.5 {
		t.Errorf("the story: %+v", s)
	}
	if s.Top != 101.4 || s.Bottom != 99.5 || s.Entry != (101.4+99.5)/2 || s.Known != at(20) {
		t.Errorf("entry at the middle of the 99.5–101.4 gap, known at the break's close: %+v", s)
	}
	if !(s.Stop < 97.5) || s.Target != 108 || s.Aim != "BSL" || math.Abs(s.R-(108-s.Entry)/(s.Entry-s.Stop)) > 1e-9 || s.R < 2 {
		t.Errorf("stop under the sweep, target the 108 highs: %+v", s)
	}
	Follow(ss, cs, m15, SetupDefaults)
	if ss[0].State != "won" || ss[0].Filled != at(20) || ss[0].Closed != at(22) || ss[0].Result != ss[0].R {
		t.Errorf("filled on bar 20, target on bar 22: %+v", ss[0])
	}
}

func TestModelANoSetupWithoutTheSweep(t *testing.T) {
	cs := storyA()
	// The decline stops short of the 98 lows: no stops were run.
	cs[16].Low, cs[17].Low = 98.2, 98.3
	res := Find(cs, m15, Options{Swing: 2})
	if ss := FindSetupsA(cs, m15, res, SetupDefaults); len(ss) != 0 {
		t.Fatalf("no liquidity taken, no formation: %+v", ss)
	}
}

// trade is a long from 100 with its stop at 98 and target at 104 (2R),
// known at bar 0's open.
func trade() Setup {
	return Setup{Model: "A", Dir: Up, Known: at(0), Entry: 100, Stop: 98, Target: 104, R: 2}
}

func followOne(s Setup, o SetupOptions, rows ...[4]float64) Setup {
	ss := []Setup{s}
	Follow(ss, bars(rows...), m15, o)
	return ss[0]
}

func TestFollow(t *testing.T) {
	o := SetupDefaults
	cases := []struct {
		name  string
		rows  [][4]float64
		state string
		res   float64
	}{
		{"fills, then the target", [][4]float64{{101, 101.5, 100.5, 101}, {101, 101, 99.8, 100.2}, {100.2, 104.2, 100, 104}}, "won", 2},
		{"the fill bar takes the stop", [][4]float64{{101, 101, 97.9, 98.5}}, "lost", -1},
		{"the target before any fill", [][4]float64{{101, 104.5, 100.5, 104}}, "missed", 0},
		{"a bar that could do both counts the stop", [][4]float64{{101, 101, 99.5, 100}, {100, 104.5, 97.5, 103}}, "lost", -1},
	}
	for _, c := range cases {
		got := followOne(trade(), o, c.rows...)
		if got.State != c.state || got.Result != c.res {
			t.Errorf("%s: %s %+.2f, want %s %+.2f", c.name, got.State, got.Result, c.state, c.res)
		}
	}
	// No fill within Fill bars: expired; held past Hold: closed at the close.
	var quiet [][4]float64
	for range 13 {
		quiet = append(quiet, [4]float64{101, 101.5, 100.5, 101})
	}
	if got := followOne(trade(), o, quiet...); got.State != "expired" {
		t.Errorf("never touched in 12 bars: %s", got.State)
	}
	short := o
	short.Hold = 2
	got := followOne(trade(), short, [4]float64{101, 101, 99.9, 100.5}, [4]float64{100.5, 101, 100, 100.8}, [4]float64{100.8, 101.5, 100.4, 101})
	if got.State != "closed" || got.Result != 0.5 {
		t.Errorf("held two bars, closed at 101: %s %+.2f", got.State, got.Result)
	}
	// Entering at the completing close: every bar after it counts whole, the
	// target included.
	now := o
	now.Entry = "close"
	got = followOne(trade(), now, [4]float64{100, 104.5, 99.5, 104})
	if got.State != "won" || got.Filled != at(0) {
		t.Errorf("a market entry wins on its first bar: %+v", got)
	}
}

func TestTrendAtAndQualify(t *testing.T) {
	var days []HTF
	for i := range 4 {
		days = append(days, dayHTF(i, 100, 110, 90, 100))
	}
	// A down break on day 2's candle: known when day 2 closes.
	res := Result{Breaks: []Break{{Kind: "mss", Dir: Down, At: days[2].Time.Unix()}}}
	trend := TrendAt(days, res)
	if trend(days[2].Time.Unix()+3600) != "" || trend(days[2].End.Unix()) != Down {
		t.Fatalf("the trend turns at day 2's close, not its open")
	}
	known := days[3].Time.Add(14*time.Hour + 30*time.Minute).Unix() // 10:30 New York, NY AM
	base := Setup{Model: "A", Dir: Down, Shift: known - 900, Known: known, Entry: 105}
	cases := []struct {
		name string
		s    Setup
		keep bool
	}{
		{"short above yesterday's middle, with the bias, in NY AM", base, true},
		{"in the wrong half", func() Setup { s := base; s.Entry = 95; return s }(), false},
		{"against the bias", func() Setup { s := base; s.Dir = Up; s.Entry = 95; return s }(), false},
		{"outside a killzone", func() Setup { s := base; s.Shift = days[3].Time.Add(17 * time.Hour).Unix(); return s }(), false},
		{"model B", func() Setup { s := base; s.Model = "B"; return s }(), false},
	}
	for _, c := range cases {
		got := Qualify([]Setup{c.s}, days, trend)
		if (len(got) == 1) != c.keep {
			t.Errorf("%s: kept %v, want %v (%+v)", c.name, len(got) == 1, c.keep, got)
		}
	}
}

func TestTally(t *testing.T) {
	ss := []Setup{
		{State: "won", Result: 3, Closed: 1}, {State: "lost", Result: -1, Closed: 2}, {State: "lost", Result: -1, Closed: 3},
		{State: "closed", Result: 0.5, Closed: 4}, {State: "expired"}, {State: "missed"},
	}
	r := Tally(ss)
	if r.Setups != 6 || r.Filled != 4 || r.Won != 1 || r.Lost != 2 || r.SumR != 1.5 || r.AvgR != 0.375 || r.WinRate != 0.25 || r.MaxDD != 2 {
		t.Fatalf("tally: %+v", r)
	}
}
