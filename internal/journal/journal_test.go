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

// TestSessionFollowsNewYorkClock pins the killzones to New York time across
// both sides of daylight saving. Fixed UTC hours are right only in winter; the
// summer cases are the ones that used to come out an hour late.
func TestSessionFollowsNewYorkClock(t *testing.T) {
	winter := func(h, m int) time.Time { return time.Date(2026, 1, 14, h, m, 0, 0, time.UTC) } // EST, UTC-5
	summer := func(h, m int) time.Time { return time.Date(2026, 7, 15, h, m, 0, 0, time.UTC) } // EDT, UTC-4
	for _, tc := range []struct {
		at   time.Time
		want string
	}{
		// Winter: New York is UTC-5.
		{winter(1, 0), "Asya"}, {winter(4, 59), "Asya"}, {winter(5, 0), "seans dışı"},
		{winter(7, 0), "Londra"}, {winter(9, 59), "Londra"}, {winter(10, 0), "seans dışı"},
		{winter(14, 29), "seans dışı"}, {winter(14, 30), "NY AM"}, {winter(15, 59), "NY AM"},
		{winter(16, 0), "seans dışı"}, {winter(17, 0), "NY öğle"}, {winter(18, 0), "seans dışı"},
		{winter(18, 30), "NY PM"}, {winter(20, 59), "NY PM"}, {winter(21, 0), "seans dışı"},
		// Summer: every window one UTC hour earlier.
		{summer(0, 0), "Asya"}, {summer(3, 59), "Asya"}, {summer(4, 0), "seans dışı"},
		{summer(6, 0), "Londra"}, {summer(13, 30), "NY AM"}, {summer(16, 0), "NY öğle"},
		{summer(17, 30), "NY PM"}, {summer(20, 0), "seans dışı"},
	} {
		if got := SessionAt(tc.at); got != tc.want {
			t.Errorf("%s -> %q, beklenen %q", tc.at.Format(time.RFC3339), got, tc.want)
		}
	}
}

// TestSessionAcrossTheSwitch checks the hour either side of the March change,
// where a UTC table and the New York clock start to disagree.
func TestSessionAcrossTheSwitch(t *testing.T) {
	// 2026-03-08 02:00 EST -> 03:00 EDT, i.e. 07:00 UTC.
	before := time.Date(2026, 3, 7, 7, 30, 0, 0, time.UTC) // 02:30 EST
	after := time.Date(2026, 3, 9, 6, 30, 0, 0, time.UTC)  // 02:30 EDT
	if got := SessionAt(before); got != "Londra" {
		t.Fatalf("geçişten önce %q", got)
	}
	if got := SessionAt(after); got != "Londra" {
		t.Fatalf("geçişten sonra %q (06:30 UTC artık Londra açılışı)", got)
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
	ob.EntryTime = ts(1, 14) // 10:00 New York: NY AM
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

/* ── trades recorded without a stop ─────────────────────────────────────── */

// A stop is what makes a trade measurable, but demanding one on every record
// turns the journal into paperwork. A trade without one is kept and listed; it
// simply takes no part in any figure derived from R.

func TestATradeWithoutAStopIsAccepted(t *testing.T) {
	tr := Trade{
		Symbol: "BTCUSDT", Side: "long", EntryTime: ts(1, 8),
		EntryPrice: 100, ExitTime: ts(1, 12), ExitPrice: 120, Outcome: OutcomeManual,
	}
	if err := tr.Validate(); err != nil {
		t.Fatalf("stopsuz işlem reddedildi: %v", err)
	}
	tr.Enrich()
	if tr.Scored {
		t.Fatal("stopsuz işlem puanlanabilir görünüyor")
	}
	if tr.R != 0 || tr.RiskUnit != 0 {
		t.Fatalf("R %.4f, risk birimi %.4f — ikisi de 0 olmalı", tr.R, tr.RiskUnit)
	}
}

// TestAnUnscoredTradeIsNotCountedAsBreakeven is the whole point of the Scored
// flag. Filing a stopless trade as 0R would make it a breakeven, and every one
// of them would drag the expectancy of the journal towards zero without ever
// showing up as a mistake.
func TestAnUnscoredTradeIsNotCountedAsBreakeven(t *testing.T) {
	noStop := Trade{
		Symbol: "X", Side: "long", EntryTime: ts(1, 8),
		EntryPrice: 100, ExitTime: ts(1, 12), ExitPrice: 130, Outcome: OutcomeManual,
	}
	scored := Compute([]Trade{mk("long", 100, 90, 120)})
	mixed := Compute([]Trade{mk("long", 100, 90, 120), noStop})

	if mixed.Trades != 2 {
		t.Fatalf("2 işlem kayıtlı olmalı, %d", mixed.Trades)
	}
	if mixed.Unscored != 1 {
		t.Fatalf("1 puanlanmayan işlem bildirilmeliydi, %d", mixed.Unscored)
	}
	if mixed.Closed != scored.Closed {
		t.Fatalf("stopsuz işlem kapalı sayısına girmiş: %d != %d", mixed.Closed, scored.Closed)
	}
	if mixed.Breakeven != 0 {
		t.Fatalf("stopsuz işlem başabaş sayılmış: %d", mixed.Breakeven)
	}
	if math.Abs(mixed.Expectancy-scored.Expectancy) > 1e-9 {
		t.Fatalf("beklenti kaymış: %.4f, %.4f olmalıydı", mixed.Expectancy, scored.Expectancy)
	}
	if math.Abs(mixed.TotalR-scored.TotalR) > 1e-9 {
		t.Fatalf("toplam R kaymış: %.4f, %.4f olmalıydı", mixed.TotalR, scored.TotalR)
	}
}

// TestCurveSkipsUnscoredTrades keeps the prop simulation honest: a trade with
// no stop cannot be sized by risk, so there is no honest figure for what it did
// to the balance.
func TestCurveSkipsUnscoredTrades(t *testing.T) {
	noStop := Trade{
		Symbol: "X", Side: "long", EntryTime: ts(1, 8),
		EntryPrice: 100, ExitTime: ts(1, 14), ExitPrice: 130,
		Outcome: OutcomeManual, RiskPct: 1,
	}
	only, _ := Curve([]Trade{mk("long", 100, 90, 120)}, 10000, 1)
	both, entries := Curve([]Trade{mk("long", 100, 90, 120), noStop}, 10000, 1)

	if len(both) != len(only) {
		t.Fatalf("eğriye stopsuz işlem girmiş: %d nokta, %d olmalıydı", len(both), len(only))
	}
	if len(entries) != 1 {
		t.Fatalf("1 giriş bekleniyordu, %d", len(entries))
	}
	if both[len(both)-1].Balance != only[len(only)-1].Balance {
		t.Fatalf("son bakiye değişmiş: %.4f", both[len(both)-1].Balance)
	}
}

// A stop that is given still has to make sense; making it optional must not
// make it unchecked.
func TestAStopThatIsGivenIsStillValidated(t *testing.T) {
	tr := Trade{
		Symbol: "X", Side: "long", EntryTime: ts(1, 8),
		EntryPrice: 100, StopPrice: 110, Outcome: OutcomeOpen,
	}
	if err := tr.Validate(); err == nil {
		t.Fatal("long işlemde girişin üstündeki stop kabul edildi")
	}
	tr.StopPrice = -5
	if err := tr.Validate(); err == nil {
		t.Fatal("negatif stop kabul edildi")
	}
}
