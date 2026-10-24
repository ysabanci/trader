package prop

import (
	"math"
	"testing"
	"time"
)

var prague = mustLoad("Europe/Prague")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// at builds a point n hours after the given Prague-local midnight.
func at(day int, hour int, equity, balance float64) Point {
	return Point{
		Time:    time.Date(2026, 3, day, hour, 0, 0, 0, prague).UTC(),
		Equity:  equity,
		Balance: balance,
	}
}

func ftmo2Step() Profile {
	return Profile{
		Name: "test", InitialBalance: 100000,
		ProfitTargetPct: 10,
		DailyLossPct:    5, ResetHour: 0, ResetZone: "Europe/Prague",
		MaxLossPct: 10, MaxLossMode: Static,
	}
}

func TestDailyLossBreachesOnEquityNotBalance(t *testing.T) {
	p := ftmo2Step()
	// Balance never moves: the loss is entirely in an open position. The account
	// is still gone, which is the point of measuring the floor on equity.
	pts := []Point{
		at(2, 1, 100000, 100000),
		at(2, 12, 96000, 100000),
		at(2, 15, 94500, 100000),
	}
	rep, err := Evaluate(p, pts, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Passed {
		t.Fatal("hesap ihlal etmiş olmalıydı")
	}
	if rep.Breach == nil || rep.Breach.Rule != "daily_loss" {
		t.Fatalf("günlük zarar ihlali bekleniyordu, gelen: %+v", rep.Breach)
	}
}

func TestDailyLossResetsAtTheProfilesHourNotUTCMidnight(t *testing.T) {
	// Finotive resets at 23:00 Berlin. A loss taken at 23:30 belongs to the next
	// prop day and is measured against a fresh floor; under a UTC-midnight
	// reading it would be counted against the old one and breach.
	p := Profile{
		Name: "finotive", InitialBalance: 100000,
		DailyLossPct: 4, ResetHour: 23, ResetZone: "Europe/Berlin",
		MaxLossPct: 7.5, MaxLossMode: Static,
	}
	berlin := mustLoad("Europe/Berlin")
	mk := func(h, m int, eq, bal float64) Point {
		return Point{Time: time.Date(2026, 3, 2, h, m, 0, 0, berlin).UTC(), Equity: eq, Balance: bal}
	}
	// 22:00 down 3.5%, then after the 23:00 reset down another 3.5% from the new
	// reference. Neither day breaches on its own.
	pts := []Point{
		mk(20, 0, 100000, 100000),
		mk(22, 0, 96500, 96500),
		mk(23, 30, 93100, 93100),
	}
	rep, err := Evaluate(p, pts, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Breach != nil {
		t.Fatalf("sıfırlama saatinden sonraki zarar yeni güne ait olmalıydı: %+v", rep.Breach)
	}
	if len(rep.Days) != 2 {
		t.Fatalf("2 prop günü bekleniyordu, %d bulundu", len(rep.Days))
	}
}

func TestStaticMaxLossIgnoresProfit(t *testing.T) {
	p := ftmo2Step()
	p.DailyLossPct = 0 // isolate the overall floor
	pts := []Point{
		at(2, 1, 100000, 100000),
		at(3, 1, 120000, 120000), // up 20%
		at(4, 1, 90500, 90500),   // still above the fixed 90,000 floor
	}
	rep, err := Evaluate(p, pts, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Breach != nil {
		t.Fatalf("statik taban 90.000'de sabit kalmalıydı: %+v", rep.Breach)
	}
}

func TestTrailingEODFloorRatchetsUpWithProfit(t *testing.T) {
	p := ftmo2Step()
	p.DailyLossPct = 0
	p.MaxLossMode = TrailingEOD
	// Day 2 closes at 120,000, so the floor rises to 110,000. An equity of
	// 112,000 survives; 109,000 does not, even though both are far above the
	// original deposit.
	base := []Point{
		at(2, 1, 100000, 100000),
		at(2, 23, 120000, 120000),
	}
	survives, err := Evaluate(p, append(append([]Point{}, base...), at(3, 12, 112000, 112000)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if survives.Breach != nil {
		t.Fatalf("112.000 takipli tabanın üstünde: %+v", survives.Breach)
	}

	breaks, err := Evaluate(p, append(append([]Point{}, base...), at(3, 12, 109000, 109000)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if breaks.Breach == nil || breaks.Breach.Rule != "max_loss" {
		t.Fatalf("109.000 takipli tabanın altında olmalıydı: %+v", breaks.Breach)
	}
}

// The trail rises with the peak until the floor reaches the deposit, and
// stops there: the account doubles, the floor is 100,000 — not 190,000, and not
// the 90,000 it started at.
func TestTrailStopsAtInitialFreezesTheFloor(t *testing.T) {
	p := ftmo2Step()
	p.DailyLossPct = 0
	p.MaxLossMode = TrailingEOD
	p.TrailStopsAtInitial = true
	run := func(last float64) *Report {
		t.Helper()
		rep, err := Evaluate(p, []Point{
			at(2, 1, 100000, 100000),
			at(2, 23, 200000, 200000),
			at(3, 12, last, last),
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}
	if rep := run(101000); rep.Breach != nil {
		t.Fatalf("taban 100.000'de donmalıydı, 101.000 ihlal değil: %+v", rep.Breach)
	}
	rep := run(99000)
	if rep.Breach == nil || rep.Breach.Rule != "max_loss" {
		t.Fatalf("99.000 donmuş tabanın (100.000) altında, ihlal beklendi: %+v", rep.Breach)
	}
	if rep.Breach.Value != 11000 {
		t.Fatalf("ihlal değeri referanstan (110.000) ölçülmeli: %v", rep.Breach.Value)
	}
}

func TestMaxFloorByMode(t *testing.T) {
	p := ftmo2Step() // 100k, 10%
	cases := []struct {
		mode  DrawdownMode
		stop  bool
		peak  float64
		floor float64
	}{
		{Static, false, 150000, 90000},
		{TrailingEOD, false, 105000, 95000},
		{TrailingEOD, false, 150000, 140000},
		{TrailingEOD, true, 105000, 95000},  // still trailing below the deposit
		{TrailingEOD, true, 150000, 100000}, // frozen at the deposit
		{TrailingLive, false, 99000, 90000}, // a peak below the deposit is the deposit
	}
	for _, c := range cases {
		p.MaxLossMode, p.TrailStopsAtInitial = c.mode, c.stop
		if got := MaxFloor(p, c.peak); got != c.floor {
			t.Errorf("%s dur=%v zirve %.0f: taban %.0f, beklenen %.0f", c.mode, c.stop, c.peak, got, c.floor)
		}
	}
}

func TestTrailingLiveCountsUnbookedProfit(t *testing.T) {
	p := ftmo2Step()
	p.DailyLossPct = 0
	p.MaxLossMode = TrailingLive
	// Equity spikes intraday and comes back; balance never records it. Under an
	// end-of-day trail this is harmless, under a live trail it moves the floor.
	pts := []Point{
		at(2, 1, 100000, 100000),
		at(2, 12, 130000, 100000),
		at(2, 18, 119000, 100000),
	}
	live, err := Evaluate(p, pts, nil)
	if err != nil {
		t.Fatal(err)
	}
	if live.Breach == nil {
		t.Fatal("anlık takipte 119.000, 130.000 zirvesinin 10.000 altına düşer")
	}

	p.MaxLossMode = TrailingEOD
	eod, err := Evaluate(p, pts, nil)
	if err != nil {
		t.Fatal(err)
	}
	if eod.Breach != nil {
		t.Fatalf("gün sonu takibi kapanmamış kârı saymamalı: %+v", eod.Breach)
	}
}

func TestMinTradingDaysCountsDaysAPositionWasOpened(t *testing.T) {
	p := ftmo2Step()
	p.MinTradingDays = 4
	pts := []Point{
		at(2, 12, 100000, 100000),
		at(3, 12, 101000, 101000),
		at(4, 12, 102000, 102000),
		at(5, 12, 110000, 110000),
	}
	// Traded on only two of the four days.
	entries := []Entry{
		{Time: time.Date(2026, 3, 2, 10, 0, 0, 0, prague).UTC()},
		{Time: time.Date(2026, 3, 5, 10, 0, 0, 0, prague).UTC()},
	}
	rep, err := Evaluate(p, pts, entries)
	if err != nil {
		t.Fatal(err)
	}
	if rep.TradingDays != 2 {
		t.Fatalf("2 işlem günü bekleniyordu, %d bulundu", rep.TradingDays)
	}
	if rep.Passed {
		t.Fatal("asgari işlem günü sağlanmadan geçemez")
	}
}

func TestProfitableDayNeedsTheThresholdNotJustAGain(t *testing.T) {
	p := Profile{
		Name: "finotive", InitialBalance: 100000,
		DailyLossPct: 4, ResetHour: 23, ResetZone: "Europe/Berlin",
		MaxLossPct: 7.5, MaxLossMode: Static,
		MinProfitableDays: 1, ProfitableDayPct: 0.5,
	}
	berlin := mustLoad("Europe/Berlin")
	mk := func(d, h int, v float64) Point {
		return Point{Time: time.Date(2026, 3, d, h, 0, 0, 0, berlin).UTC(), Equity: v, Balance: v}
	}
	// A day that gains 0.2% is profitable but does not count.
	thin, err := Evaluate(p, []Point{mk(2, 0, 100000), mk(2, 20, 100200)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if thin.ProfitableDays != 0 {
		t.Fatalf("%%0,2 kazanç eşiği geçmemeli, %d sayıldı", thin.ProfitableDays)
	}
	fat, err := Evaluate(p, []Point{mk(2, 0, 100000), mk(2, 20, 100600)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if fat.ProfitableDays != 1 {
		t.Fatalf("%%0,6 kazanç eşiği geçmeli, %d sayıldı", fat.ProfitableDays)
	}
}

func TestConsistencyIsNotAHardBreach(t *testing.T) {
	p := ftmo2Step()
	p.ProfitTargetPct = 0
	p.BestDaySharePct = 50
	// One day supplies almost all the profit.
	pts := []Point{
		at(2, 12, 100000, 100000),
		at(3, 12, 109000, 109000),
		at(4, 12, 110000, 110000),
	}
	rep, err := Evaluate(p, pts, nil)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, o := range rep.Objectives {
		if o.Key == "consistency" {
			found = true
			if o.OK {
				t.Fatalf("en iyi gün payı %%%.1f, sınır %%50 — sağlanmamalıydı", o.Value)
			}
			if o.Hard {
				t.Fatal("tutarlılık kuralı hesabı kapatmaz")
			}
		}
	}
	if !found {
		t.Fatal("tutarlılık hedefi raporda yok")
	}
	if !rep.Passed {
		t.Fatal("tutarlılık ihlali hesabı düşürmemeli")
	}
}

func TestEvaluationStopsAtTheFirstBreach(t *testing.T) {
	p := ftmo2Step()
	pts := []Point{
		at(2, 1, 100000, 100000),
		at(2, 12, 94000, 94000), // daily floor is 95,000
		at(2, 13, 99000, 99000), // a recovery the closed account never sees
	}
	rep, err := Evaluate(p, pts, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Breach == nil {
		t.Fatal("ihlal bekleniyordu")
	}
	if rep.FinalBal != 94000 {
		t.Fatalf("ihlalden sonrası okunmamalı, son bakiye %.0f", rep.FinalBal)
	}
}

func TestProfitTargetUsesBalanceNotEquity(t *testing.T) {
	p := ftmo2Step()
	p.DailyLossPct, p.MaxLossPct = 0, 5
	// Equity is up 12% but none of it is booked; the target is not met.
	pts := []Point{at(2, 1, 100000, 100000), at(2, 12, 112000, 100000)}
	rep, err := Evaluate(p, pts, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range rep.Objectives {
		if o.Key == "profit_target" && o.OK {
			t.Fatal("kapanmamış kâr hedefi karşılamaz")
		}
	}
}

func TestValidateRejectsUnusableProfiles(t *testing.T) {
	for _, tc := range []struct {
		name string
		mut  func(*Profile)
	}{
		{"isimsiz", func(p *Profile) { p.Name = "" }},
		{"sıfır bakiye", func(p *Profile) { p.InitialBalance = 0 }},
		{"limitsiz", func(p *Profile) { p.DailyLossPct, p.MaxLossPct = 0, 0 }},
		{"saat aralık dışı", func(p *Profile) { p.ResetHour = 24 }},
		{"bilinmeyen dilim", func(p *Profile) { p.ResetZone = "Mars/Olympus" }},
		{"bilinmeyen mod", func(p *Profile) { p.MaxLossMode = "sürünen" }},
		{"yüzde 100 üstü", func(p *Profile) { p.DailyLossPct = 150 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := ftmo2Step()
			tc.mut(&p)
			if err := p.Validate(); err == nil {
				t.Fatal("geçersiz profil kabul edildi")
			}
		})
	}
}

func TestPresetsAreAllValid(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Presets() {
		if err := p.Validate(); err != nil {
			t.Fatalf("%s: %v", p.Name, err)
		}
		if seen[p.Name] {
			t.Fatalf("mükerrer hazır profil adı: %s", p.Name)
		}
		seen[p.Name] = true
		if p.Firm == "" {
			t.Fatalf("%s: firma adı boş", p.Name)
		}
	}
}

// TestEvaluateHandlesAnEmptyAccount checks the report is still shaped correctly
// before any trading has happened, since the panel renders it either way.
func TestEvaluateHandlesAnEmptyAccount(t *testing.T) {
	rep, err := Evaluate(ftmo2Step(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Passed || rep.Breach != nil {
		t.Fatal("boş hesap ihlal edemez")
	}
	if math.Abs(rep.FinalBal-100000) > 1e-9 {
		t.Fatalf("son bakiye başlangıç olmalı, %.2f", rep.FinalBal)
	}
}

// TestMaxLossObjectiveIsMeasuredAgainstItsOwnLimit guards a reporting bug: the
// figure shown beside the overall limit used to be the peak-to-trough drawdown,
// a different quantity entirely. An account that dipped from a high without ever
// approaching the floor displayed a loss far above the cap and still said it
// passed, which reads as a broken report.
func TestMaxLossObjectiveIsMeasuredAgainstItsOwnLimit(t *testing.T) {
	p := ftmo2Step()
	p.DailyLossPct, p.ProfitTargetPct = 0, 0
	// Rises to 120,000, falls to 98,000. Peak-to-trough is 22,000; the distance
	// below the static 100,000 reference is 2,000, and the limit is 10,000.
	pts := []Point{
		at(2, 1, 100000, 100000),
		at(3, 1, 120000, 120000),
		at(4, 1, 98000, 98000),
	}
	rep, err := Evaluate(p, pts, nil)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, o := range rep.Objectives {
		if o.Key != "max_loss" {
			continue
		}
		found = true
		if !o.OK {
			t.Fatal("98.000, 90.000 tabanının üstünde — ihlal yok")
		}
		if o.Value > o.Limit {
			t.Fatalf("gösterilen değer limiti aşıyor ama kural geçmiş: %.0f / %.0f", o.Value, o.Limit)
		}
		if math.Abs(o.Value-2000) > 1e-9 {
			t.Fatalf("statik referanstan uzaklık 2000 olmalı, %.2f bulundu", o.Value)
		}
	}
	if !found {
		t.Fatal("toplam zarar hedefi raporda yok")
	}
}

// TestTrailingMaxLossObjectiveTracksThePeak checks the same figure follows the
// ratchet when the limit does.
func TestTrailingMaxLossObjectiveTracksThePeak(t *testing.T) {
	p := ftmo2Step()
	p.DailyLossPct, p.ProfitTargetPct = 0, 0
	p.MaxLossMode = TrailingEOD
	pts := []Point{
		at(2, 1, 100000, 100000),
		at(2, 23, 120000, 120000), // peak closes the day at 120,000
		at(3, 1, 113000, 113000),  // 7,000 below the ratcheted reference
	}
	rep, err := Evaluate(p, pts, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range rep.Objectives {
		if o.Key == "max_loss" && math.Abs(o.Value-7000) > 1e-9 {
			t.Fatalf("takipli referanstan uzaklık 7000 olmalı, %.2f bulundu", o.Value)
		}
	}
}
