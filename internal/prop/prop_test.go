package prop

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"trader/internal/instrument"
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
		if p.Firm == "" || p.Program == "" || len(p.Phases) == 0 || len(p.Sizes) == 0 || !strings.HasPrefix(p.Source, "https://") {
			t.Fatalf("eksik hazır profil: %+v", p)
		}
		for i := range p.Phases {
			for _, s := range p.Sizes {
				q := p.At(i, s.InitialBalance)
				if err := q.Validate(); err != nil {
					t.Fatalf("%s: %v", q.Name, err)
				}
				if seen[q.Name] || len(q.Name) > 80 {
					t.Fatalf("mükerrer ya da uzun ad: %s", q.Name)
				}
				seen[q.Name] = true
				// A size without its limits would read as an account with none.
				if q.MaxLossPct == 0 || (p.Rules.DailyLossPct+p.Phases[i].DailyLossPct > 0) != (q.DailyLossPct > 0) {
					t.Fatalf("%s: limitler eksik: günlük %v, toplam %v", q.Name, q.DailyLossPct, q.MaxLossPct)
				}
			}
		}
	}
}

func preset(t *testing.T, firm, program string, phase int, balance float64) Profile {
	t.Helper()
	for _, p := range Presets() {
		if p.Firm == firm && p.Program == program {
			return p.At(phase, balance)
		}
	}
	t.Fatalf("hazır profil yok: %s %s", firm, program)
	return Profile{}
}

// The firms' own worked examples, as their pages gave them.
func TestPresetsFollowTheFirmsExamples(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	// stand is an account whose balance was typed the day before, at 100,000,
	// and that closed trades since.
	stand := func(p Profile, now string, booked ...Booked) Standing {
		a, err := Anchor(p, nil, 100000, 0, 0, at("2026-11-02T12:00:00Z"))
		if err != nil {
			t.Fatal(err)
		}
		_, st, err := Stand(p, a, booked, at(now))
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	near := func(what string, got *float64, want float64) {
		t.Helper()
		if got == nil || math.Abs(*got-want) > 0.01 {
			t.Errorf("%s: istenen %.2f, bulunan %v", what, want, got)
		}
	}

	// FTMO 1-Step: at 115,000 the floor is 105,000. It does not stop at the
	// deposit, which the preset once said and the page never did.
	st := stand(preset(t, "FTMO", "1-Step", 0, 100000), "2026-11-04T12:00:00Z", Booked{at("2026-11-03T12:00:00Z"), 15000})
	near("FTMO 1-Step toplam taban", st.MaxFloor, 105000)
	near("FTMO 1-Step günlük taban", st.DailyFloor, 112000)

	// Alpha One 10%: 102,000 reached moves the floor to 96,000 at once, and
	// past 106,000 it stays at the deposit.
	one := preset(t, "Alpha Capital", "One 10%", 0, 100000)
	near("Alpha One taban", stand(one, "2026-11-02T14:00:00Z", Booked{at("2026-11-02T13:00:00Z"), 2000}).MaxFloor, 96000)
	near("Alpha One taban, kilitli", stand(one, "2026-11-02T14:00:00Z", Booked{at("2026-11-02T13:00:00Z"), 9000}).MaxFloor, 100000)

	// Breakout: the day's balance less 3%, taken at 00:30 UTC. 101,000 gives
	// 97,970. A minute before the turn the old day still holds.
	brk := preset(t, "Breakout", "1-Step Classic", 0, 100000)
	won := Booked{at("2026-11-02T13:00:00Z"), 1000}
	near("Breakout günlük taban", stand(brk, "2026-11-03T00:31:00Z", won).DailyFloor, 97970)
	near("Breakout, 00:29", stand(brk, "2026-11-03T00:29:00Z", won).DailyFloor, 97000)

	// The5ers tightens High Stakes from 50K up.
	if p := preset(t, "The5ers", "High Stakes", 0, 25000); p.DailyLossPct != 5 || p.MaxLossPct != 10 {
		t.Errorf("High Stakes 25K: %v / %v", p.DailyLossPct, p.MaxLossPct)
	}
	if p := preset(t, "The5ers", "High Stakes", 0, 50000); p.DailyLossPct != 4 || p.MaxLossPct != 8 {
		t.Errorf("High Stakes 50K: %v / %v", p.DailyLossPct, p.MaxLossPct)
	}

	// Topstep's 50K starts with its floor at 48,000 and locks at 50,000.
	top := preset(t, "Topstep", "Trading Combine", 0, 50000)
	if f := MaxFloor(top, 50000); f != 48000 {
		t.Errorf("Topstep ilk taban %.2f", f)
	}
	if f := MaxFloor(top, 50500); f != 48500 {
		t.Errorf("Topstep 50,500 sonrası taban %.2f", f)
	}
	if f := MaxFloor(top, 55000); f != 50000 {
		t.Errorf("Topstep kilitli taban %.2f", f)
	}
}

// A limit that only pauses the day is passed over by the verdict and still
// reported, against the day it was crossed.
func TestADailyPauseIsNotABreach(t *testing.T) {
	p := preset(t, "The5ers", "Hyper Growth", 0, 10000)
	day := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	points := []Point{{day, 10000, 10000}, {day.Add(time.Hour), 9650, 9650}, {day.Add(24 * time.Hour), 11050, 11050}}
	rep, err := Evaluate(p, points, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Breach != nil || !rep.Passed {
		t.Fatalf("durdurma ihlal sayıldı: %+v", rep.Breach)
	}
	for _, o := range rep.Objectives {
		if o.Key == "daily_loss" && (o.OK || o.Hard || o.Value != 350 || o.Limit != 300) {
			t.Fatalf("günlük durdurma raporu: %+v", o)
		}
	}
	p.DailyPauses = false
	if rep, _ = Evaluate(p, points, nil); rep.Breach == nil || rep.Breach.Rule != "daily_loss" {
		t.Fatal("durdurmayan limit ihlal olmalı")
	}
}

// Finotive and The5ers count a day's half per cent on the opening deposit.
func TestAProfitableDayIsMeasuredOnTheDeposit(t *testing.T) {
	p := preset(t, "Finotive Funding", "Challenge 1-Step", 0, 100000)
	day := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	rep, err := Evaluate(p, []Point{{day, 108000, 108000}, {day.Add(24 * time.Hour), 108510, 108510}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ProfitableDays != 2 {
		t.Fatalf("510 dolar, 100,000'in %%0.5'ini geçer; sayılan gün %d", rep.ProfitableDays)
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

// The firms stand by name, each one's programmes together, and every one says
// what it takes for dealing or is known not to be known.
func TestPresetsByFirm(t *testing.T) {
	unknown := map[string]bool{"Ment Funding": true, "Mubite": true}
	last, seen := "", map[string]bool{}
	for _, p := range Presets() {
		if p.Firm != last {
			if seen[p.Firm] {
				t.Errorf("%s stands in two places", p.Firm)
			}
			if strings.ToLower(p.Firm) < strings.ToLower(last) {
				t.Errorf("%s after %s", p.Firm, last)
			}
			last, seen[p.Firm] = p.Firm, true
		}
		if (p.Costs == nil) != unknown[p.Firm] {
			t.Errorf("%s %s: costs %+v", p.Firm, p.Program, p.Costs)
		}
		if p.Market == "" {
			t.Errorf("%s has no market", p.Firm)
		}
	}
	for name := range costs {
		firm, program, one := strings.Cut(name, "/")
		if !slices.ContainsFunc(Presets(), func(p Preset) bool { return p.Firm == firm && (!one || p.Program == program) }) {
			t.Errorf("costs for %s, which is not offered", name)
		}
	}
	for firm := range browserOnly {
		if !seen[firm] {
			t.Errorf("browserOnly names %s, which is not offered", firm)
		}
	}
}

func TestPhaseLimits(t *testing.T) {
	for _, p := range Presets() {
		if p.Firm != "Audacity Capital" || p.Program != "Ability Challenge" {
			continue
		}
		if a := p.At(0, 100000); a.DailyLossPct != 7.5 || a.MaxLossPct != 15 {
			t.Errorf("phase 1: %v/%v", a.DailyLossPct, a.MaxLossPct)
		}
		if a := p.At(1, 100000); a.DailyLossPct != 5 || a.MaxLossPct != 10 {
			t.Errorf("phase 2: %v/%v", a.DailyLossPct, a.MaxLossPct)
		}
		return
	}
	t.Error("not on offer")
}

func TestCostsByClass(t *testing.T) {
	c := costs["FTMO"]
	gold := c.Of(instrument.Infer("binance:XAUUSDT").Class).On(400000) // 100 oz at 4,000
	if math.Abs(gold-5.6) > 1e-9 {
		t.Errorf("a lot of gold pays %v, want 5.6", gold)
	}
	for symbol, want := range map[string]float64{"yahoo:EURUSD=X": 5, "yahoo:USDJPY=X": 5, "hl:XYZ100": 0, "hl:SP500": 0} {
		if got := c.Of(instrument.Infer(symbol).Class).On(100000); got != want {
			t.Errorf("%s pays %v, want %v", symbol, got, want)
		}
	}
}
