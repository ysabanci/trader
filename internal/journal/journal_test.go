package journal

import (
	"math"
	"testing"
	"time"
)

func ts(day, hour int) time.Time {
	return time.Date(2026, 4, day, hour, 0, 0, 0, time.UTC)
}

// mk builds a closed trade whose stop sits one unit away, so R reads directly
// off the exit price.
func mk(side string, entry, stop, exit float64) Trade {
	t := Trade{
		Symbol: "BTCUSDT", Interval: "15m", Side: side,
		EntryTime: ts(1, 8), EntryPrice: entry, StopPrice: stop,
		ExitTime: ts(1, 12), ExitPrice: exit, Outcome: OutcomeManual,
		RiskPct: 1,
	}
	t.Enrich()
	return t
}

func TestRIsTheMultipleOfTheRiskedDistance(t *testing.T) {
	for _, tc := range []struct {
		name              string
		side              string
		entry, stop, exit float64
		wantR             float64
	}{
		{"long kazanan 2R", "long", 100, 90, 120, 2},
		{"long stop -1R", "long", 100, 90, 90, -1},
		{"long yarım kayıp", "long", 100, 90, 95, -0.5},
		{"short kazanan 2R", "short", 100, 110, 80, 2},
		{"short stop -1R", "short", 100, 110, 110, -1},
		{"short kısmi kâr", "short", 100, 110, 95, 0.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := mk(tc.side, tc.entry, tc.stop, tc.exit)
			if math.Abs(got.R-tc.wantR) > 1e-9 {
				t.Fatalf("R %.4f, beklenen %.4f", got.R, tc.wantR)
			}
		})
	}
}

func TestPlannedRReadsTheTarget(t *testing.T) {
	tr := Trade{
		Symbol: "X", Side: "long", EntryTime: ts(1, 8),
		EntryPrice: 100, StopPrice: 95, TargetPrice: 115,
	}
	tr.Enrich()
	if math.Abs(tr.PlannedR-3) > 1e-9 {
		t.Fatalf("planlanan R %.4f, beklenen 3", tr.PlannedR)
	}
	// An open trade has a plan but no result.
	if tr.R != 0 {
		t.Fatalf("açık işlemin gerçekleşen R'si olmamalı, %.4f", tr.R)
	}
}

func TestValidateRejectsAStopOnTheWrongSide(t *testing.T) {
	long := Trade{Symbol: "X", Side: "long", EntryTime: ts(1, 8), EntryPrice: 100, StopPrice: 105}
	if err := long.Validate(); err == nil {
		t.Fatal("long işlemde girişin üstünde stop kabul edildi")
	}
	short := Trade{Symbol: "X", Side: "short", EntryTime: ts(1, 8), EntryPrice: 100, StopPrice: 95}
	if err := short.Validate(); err == nil {
		t.Fatal("short işlemde girişin altında stop kabul edildi")
	}
}

func TestValidateRejectsIncompleteExits(t *testing.T) {
	base := func() Trade {
		return Trade{
			Symbol: "X", Side: "long", EntryTime: ts(1, 8),
			EntryPrice: 100, StopPrice: 95, Outcome: OutcomeTarget,
		}
	}
	noPrice := base()
	noPrice.ExitTime = ts(1, 9)
	if err := noPrice.Validate(); err == nil {
		t.Fatal("çıkış fiyatı olmadan kapanmış işlem kabul edildi")
	}
	backwards := base()
	backwards.ExitPrice = 110
	backwards.ExitTime = ts(1, 7)
	if err := backwards.Validate(); err == nil {
		t.Fatal("girişten önce kapanan işlem kabul edildi")
	}
}

func TestSessionMatchesTheKillzoneWindows(t *testing.T) {
	for _, tc := range []struct {
		hour int
		want string
	}{
		{2, "Asya"}, {8, "Londra"}, {13, "NY AM"}, {16, "Londra kapanış"},
		{6, "seans dışı"}, {11, "seans dışı"}, {22, "seans dışı"},
	} {
		if got := SessionAt(ts(1, tc.hour)); got != tc.want {
			t.Fatalf("saat %02d -> %q, beklenen %q", tc.hour, got, tc.want)
		}
	}
}

func TestComputeScoresTheSet(t *testing.T) {
	trades := []Trade{
		mk("long", 100, 90, 120), // +2R
		mk("long", 100, 90, 90),  // -1R
		mk("long", 100, 90, 110), // +1R
		mk("long", 100, 90, 90),  // -1R
		mk("long", 100, 90, 100), // 0R, breakeven
	}
	st := Compute(trades)
	if st.Closed != 5 {
		t.Fatalf("5 kapalı işlem bekleniyordu, %d", st.Closed)
	}
	if st.Wins != 2 || st.Losses != 2 || st.Breakeven != 1 {
		t.Fatalf("kazanan/kaybeden/başabaş: %d/%d/%d", st.Wins, st.Losses, st.Breakeven)
	}
	if math.Abs(st.TotalR-1) > 1e-9 {
		t.Fatalf("toplam R %.4f, beklenen 1", st.TotalR)
	}
	if math.Abs(st.Expectancy-0.2) > 1e-9 {
		t.Fatalf("beklenti %.4f, beklenen 0,2", st.Expectancy)
	}
	if math.Abs(st.WinRatePct-40) > 1e-9 {
		t.Fatalf("kazanma oranı %.2f, beklenen 40", st.WinRatePct)
	}
	if math.Abs(st.ProfitFactorR-1.5) > 1e-9 {
		t.Fatalf("kâr faktörü %.4f, beklenen 1,5", st.ProfitFactorR)
	}
	if st.BestR != 2 || st.WorstR != -1 {
		t.Fatalf("en iyi/en kötü R: %.2f/%.2f", st.BestR, st.WorstR)
	}
}

// TestProfitFactorIsAbsentRatherThanInfinite keeps a set with no losing trade
// from reporting a ratio it does not have.
func TestProfitFactorIsAbsentRatherThanInfinite(t *testing.T) {
	st := Compute([]Trade{mk("long", 100, 90, 120), mk("long", 100, 90, 110)})
	if st.HasProfitFactor {
		t.Fatal("kaybeden işlem yokken kâr faktörü raporlanmamalı")
	}
}

func TestMaxLossStreakCountsConsecutiveLosses(t *testing.T) {
	st := Compute([]Trade{
		mk("long", 100, 90, 90),  // -1
		mk("long", 100, 90, 90),  // -1
		mk("long", 100, 90, 120), // +2 breaks the run
		mk("long", 100, 90, 90),  // -1
		mk("long", 100, 90, 90),  // -1
		mk("long", 100, 90, 90),  // -1
	})
	if st.MaxLossStreak != 3 {
		t.Fatalf("en uzun kayıp serisi 3 olmalı, %d bulundu", st.MaxLossStreak)
	}
}

func TestOpenTradesAreCountedButNotScored(t *testing.T) {
	open := Trade{
		Symbol: "X", Side: "long", EntryTime: ts(1, 8),
		EntryPrice: 100, StopPrice: 95, Outcome: OutcomeOpen,
	}
	st := Compute([]Trade{mk("long", 100, 90, 120), open})
	if st.Trades != 2 {
		t.Fatalf("2 işlem bekleniyordu, %d", st.Trades)
	}
	if st.Closed != 1 {
		t.Fatalf("1 kapalı işlem bekleniyordu, %d", st.Closed)
	}
	if math.Abs(st.TotalR-2) > 1e-9 {
		t.Fatalf("açık işlem toplam R'yi etkilememeli: %.4f", st.TotalR)
	}
}

func TestSummariseGroupsBySetupAndSession(t *testing.T) {
	fvg := mk("long", 100, 90, 120)
	fvg.Setup = "FVG"
	ob := mk("long", 100, 90, 90)
	ob.Setup = "Order block"
	ob.EntryTime = ts(1, 13) // NY AM
	ob.Enrich()

	sum := Summarise([]Trade{fvg, ob})
	if len(sum.BySetup) != 2 {
		t.Fatalf("2 setup grubu bekleniyordu, %d", len(sum.BySetup))
	}
	// Ranked by total R, so the winning setup leads.
	if sum.BySetup[0].Key != "FVG" {
		t.Fatalf("en kârlı setup başta olmalı, başta %q var", sum.BySetup[0].Key)
	}
	names := map[string]bool{}
	for _, b := range sum.BySession {
		names[b.Key] = true
	}
	if !names["Londra"] || !names["NY AM"] {
		t.Fatalf("seans grupları eksik: %v", names)
	}
}

/* ── account curve ──────────────────────────────────────────────────── */

func TestCurveCompoundsRiskOffTheRunningBalance(t *testing.T) {
	// Two winners at 1% risk and 2R each: 100,000 -> 102,000 -> 104,040.
	a := mk("long", 100, 90, 120)
	a.ExitTime = ts(1, 12)
	b := mk("long", 100, 90, 120)
	b.EntryTime, b.ExitTime = ts(2, 8), ts(2, 12)

	points, _ := Curve([]Trade{a, b}, 100000, 1)
	last := points[len(points)-1]
	if math.Abs(last.Balance-104040) > 1e-6 {
		t.Fatalf("bileşik bakiye 104.040 olmalı, %.2f bulundu", last.Balance)
	}
}

func TestCurveOrdersByExitNotEntry(t *testing.T) {
	// Recorded out of order: the second trade exits first.
	late := mk("long", 100, 90, 90) // -1R
	late.EntryTime, late.ExitTime = ts(1, 8), ts(5, 12)
	early := mk("long", 100, 90, 120) // +2R
	early.EntryTime, early.ExitTime = ts(2, 8), ts(2, 12)

	points, _ := Curve([]Trade{late, early}, 100000, 1)
	// The balance must move on the early exit first.
	var seen []float64
	for _, p := range points {
		if len(seen) == 0 || p.Balance != seen[len(seen)-1] {
			seen = append(seen, p.Balance)
		}
	}
	if len(seen) < 3 || seen[1] <= seen[0] {
		t.Fatalf("önce kazanan işlem işlenmeliydi: %v", seen)
	}
}

// TestCurveEmitsTheAdverseExcursion is what lets a daily loss limit see a
// floating loss the account carried and recovered from.
func TestCurveEmitsTheAdverseExcursion(t *testing.T) {
	win := mk("long", 100, 90, 120) // ends +2R
	win.MAEPrice = 92               // but first went to -0.8R
	win.Enrich()

	points, _ := Curve([]Trade{win}, 100000, 1)
	var low float64 = math.Inf(1)
	for _, p := range points {
		low = math.Min(low, p.Equity)
	}
	if math.Abs(low-99200) > 1e-6 {
		t.Fatalf("dip özsermaye 99.200 olmalı, %.2f bulundu", low)
	}
	// The balance never records the excursion; only equity does.
	for _, p := range points {
		if p.Balance < 100000-1e-9 {
			t.Fatalf("bakiye dalgalanmayı kaydetmemeli: %.2f", p.Balance)
		}
	}
}

func TestCurveIgnoresOpenTrades(t *testing.T) {
	open := Trade{
		Symbol: "X", Side: "long", EntryTime: ts(1, 8),
		EntryPrice: 100, StopPrice: 95, Outcome: OutcomeOpen, RiskPct: 1,
	}
	points, entries := Curve([]Trade{open}, 100000, 1)
	if len(points) != 0 || len(entries) != 0 {
		t.Fatalf("açık işlem eğriye girmemeli: %d nokta, %d giriş", len(points), len(entries))
	}
}

func TestCurveFallsBackToTheDefaultRisk(t *testing.T) {
	t0 := mk("long", 100, 90, 120)
	t0.RiskPct = 0 // not recorded on the trade
	points, _ := Curve([]Trade{t0}, 100000, 2)
	last := points[len(points)-1]
	// 2% risk, +2R -> +4%.
	if math.Abs(last.Balance-104000) > 1e-6 {
		t.Fatalf("varsayılan risk uygulanmalıydı: %.2f", last.Balance)
	}
}
