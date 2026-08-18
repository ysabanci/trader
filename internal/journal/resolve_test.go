package journal

import (
	"math"
	"testing"
	"time"

	"trader/internal/market"
)

// bar builds one candle at hour h of 1 June 2026.
func bar(h int, o, hi, lo, c float64) market.Candle {
	return market.Candle{
		Time: time.Date(2026, 6, 1, h, 0, 0, 0, time.UTC),
		Open: o, High: hi, Low: lo, Close: c, Volume: 1,
	}
}

func longPlan() Plan {
	return Plan{
		Side: "long", EntryTime: time.Date(2026, 6, 1, 8, 0, 0, 0, time.UTC),
		EntryPrice: 100, StopPrice: 95, TargetPrice: 115,
	}
}

func TestResolveFindsTheTarget(t *testing.T) {
	cs := []market.Candle{
		bar(8, 100, 102, 99, 101),
		bar(9, 101, 108, 100, 107),
		bar(10, 107, 116, 106, 115), // target 115 touched
		bar(11, 115, 120, 114, 119),
	}
	r := Resolve(cs, longPlan(), market.Hour1)
	if r.Outcome != OutcomeTarget {
		t.Fatalf("hedef bekleniyordu, %q geldi", r.Outcome)
	}
	if r.ExitPrice != 115 {
		t.Fatalf("çıkış hedef fiyatı olmalı, %.2f", r.ExitPrice)
	}
	if r.ExitTime.Hour() != 10 {
		t.Fatalf("çıkış saati 10 olmalı, %d", r.ExitTime.Hour())
	}
	if r.Bars != 3 {
		t.Fatalf("3 bar sürmeliydi, %d", r.Bars)
	}
	if r.Ambiguous {
		t.Fatal("belirsizlik yok")
	}
}

func TestResolveFindsTheStop(t *testing.T) {
	cs := []market.Candle{
		bar(8, 100, 102, 99, 101),
		bar(9, 101, 103, 94, 96), // stop 95 delindi
		bar(10, 96, 120, 95, 119),
	}
	r := Resolve(cs, longPlan(), market.Hour1)
	if r.Outcome != OutcomeStop || r.ExitPrice != 95 {
		t.Fatalf("stop bekleniyordu: %+v", r)
	}
}

// TestResolveAssumesTheStopWhenOneBarHoldsBoth is the intra-bar blindness the
// engine cannot see past on its own. The pessimistic reading is taken and the
// bar is flagged so a finer timeframe can settle it.
func TestResolveAssumesTheStopWhenOneBarHoldsBoth(t *testing.T) {
	cs := []market.Candle{
		bar(8, 100, 101, 99, 100),
		bar(9, 100, 116, 94, 110), // hem 95 hem 115 bu barın içinde
	}
	r := Resolve(cs, longPlan(), market.Hour1)
	if !r.Ambiguous {
		t.Fatal("bar hem stop hem hedefi içeriyor, belirsiz işaretlenmeliydi")
	}
	if r.Outcome != OutcomeStop {
		t.Fatalf("belirsizlikte stop varsayılmalı, %q", r.Outcome)
	}
	if r.AmbiguousAt.Hour() != 9 {
		t.Fatalf("belirsiz bar saati 9 olmalı, %d", r.AmbiguousAt.Hour())
	}
}

func TestResolveRecordsExcursions(t *testing.T) {
	cs := []market.Candle{
		bar(8, 100, 103, 97, 102),
		bar(9, 102, 112, 96, 110), // en kötü 96, en iyi 112
		bar(10, 110, 116, 109, 115),
	}
	r := Resolve(cs, longPlan(), market.Hour1)
	if math.Abs(r.MAEPrice-96) > 1e-9 {
		t.Fatalf("MAE 96 olmalı, %.2f", r.MAEPrice)
	}
	if math.Abs(r.MFEPrice-116) > 1e-9 {
		t.Fatalf("MFE 116 olmalı, %.2f", r.MFEPrice)
	}
}

func TestResolveShortMirrorsLong(t *testing.T) {
	p := Plan{
		Side: "short", EntryTime: time.Date(2026, 6, 1, 8, 0, 0, 0, time.UTC),
		EntryPrice: 100, StopPrice: 105, TargetPrice: 90,
	}
	cs := []market.Candle{
		bar(8, 100, 102, 98, 99),
		bar(9, 99, 101, 89, 91), // hedef 90 görüldü
	}
	r := Resolve(cs, p, market.Hour1)
	if r.Outcome != OutcomeTarget || r.ExitPrice != 90 {
		t.Fatalf("short hedefi bekleniyordu: %+v", r)
	}
	// Short'ta en kötü fiyat en yüksek olan.
	if math.Abs(r.MAEPrice-102) > 1e-9 {
		t.Fatalf("short MAE 102 olmalı, %.2f", r.MAEPrice)
	}
}

// TestResolveIncludesTheEntryBar keeps a trade from getting one bar of immunity
// just because it was taken at that bar's close.
func TestResolveIncludesTheEntryBar(t *testing.T) {
	cs := []market.Candle{bar(8, 100, 101, 94, 96)}
	r := Resolve(cs, longPlan(), market.Hour1)
	if r.Outcome != OutcomeStop {
		t.Fatalf("giriş barı da taranmalı: %+v", r)
	}
}

func TestResolveSkipsBarsBeforeTheEntry(t *testing.T) {
	cs := []market.Candle{
		bar(6, 100, 101, 90, 95), // girişten önce, stop seviyesinden geçiyor
		bar(7, 95, 101, 91, 100),
		bar(8, 100, 102, 99, 101),
		bar(9, 101, 116, 100, 115),
	}
	r := Resolve(cs, longPlan(), market.Hour1)
	if r.Outcome != OutcomeTarget {
		t.Fatalf("girişten önceki barlar sayılmamalı: %+v", r)
	}
	if r.Bars != 2 {
		t.Fatalf("2 bar sayılmalıydı, %d", r.Bars)
	}
}

func TestResolveLeavesUnfinishedTradesOpen(t *testing.T) {
	cs := []market.Candle{
		bar(8, 100, 102, 99, 101),
		bar(9, 101, 108, 98, 107),
	}
	r := Resolve(cs, longPlan(), market.Hour1)
	if r.Outcome != OutcomeOpen {
		t.Fatalf("ne stop ne hedef görüldü, açık kalmalı: %+v", r)
	}
	if !r.ExitTime.IsZero() || r.ExitPrice != 0 {
		t.Fatal("açık işlemin çıkışı olmamalı")
	}
	// Excursions are still useful on an open trade.
	if math.Abs(r.MAEPrice-98) > 1e-9 {
		t.Fatalf("açık işlemde de MAE ölçülmeli: %.2f", r.MAEPrice)
	}
}

func TestResolveWithoutATargetOnlyLooksForTheStop(t *testing.T) {
	p := longPlan()
	p.TargetPrice = 0
	cs := []market.Candle{
		bar(8, 100, 200, 99, 199), // hedef olsa çoktan vurulurdu
		bar(9, 199, 200, 94, 95),
	}
	r := Resolve(cs, p, market.Hour1)
	if r.Outcome != OutcomeStop {
		t.Fatalf("hedefsiz planda yalnız stop aranmalı: %+v", r)
	}
}

func TestFinerIntervalPicksTheNextShortestAvailable(t *testing.T) {
	avail := []market.Interval{market.Min1, market.Min5, market.Min15, market.Hour1, market.Day1}
	if got := FinerInterval(market.Hour1, avail); got != market.Min15 {
		t.Fatalf("1h altında 15m beklenirdi, %q", got)
	}
	if got := FinerInterval(market.Min5, avail); got != market.Min1 {
		t.Fatalf("5m altında 1m beklenirdi, %q", got)
	}
	if got := FinerInterval(market.Min1, avail); got != "" {
		t.Fatalf("1m altında bir şey yok, %q döndü", got)
	}
}
