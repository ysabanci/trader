package backtest

import (
	"math"
	"testing"
	"time"

	"trader/internal/market"
)

// The risk layer: stops and targets from the ATR, sizing by a fixed share of
// equity, the signal lock after an exit, and the held-out test period. Every
// series here is built so the expected fills can be worked out by hand.

// testSignals drives the "test_signals" strategy: entry i is the signal at bar
// i, and bars past its end repeat the last value.
var testSignals []float64

func init() {
	register(Strategy{
		Key: "test_signals", Label: "test", Desc: "yalnız testler için",
		Signals: func(cs []market.Candle, _ Params) []float64 {
			out := make([]float64, len(cs))
			for i := range out {
				switch {
				case len(testSignals) == 0:
				case i < len(testSignals):
					out[i] = testSignals[i]
				default:
					out[i] = testSignals[len(testSignals)-1]
				}
			}
			return out
		},
	})
}

// bars builds daily candles from open, high, low, close quadruples.
func bars(ohlc ...[4]float64) []market.Candle {
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	cs := make([]market.Candle, len(ohlc))
	for i, b := range ohlc {
		cs[i] = market.Candle{Time: base.AddDate(0, 0, i), Open: b[0], High: b[1], Low: b[2], Close: b[3], Volume: 1}
	}
	return cs
}

// calm is a bar at 100 with a true range of 2, so with a 2-bar ATR the stop
// distance is exactly 2 per ATR from the third bar on.
var calm = [4]float64{100, 101, 99, 100}

func riskCfg(signals ...float64) Config {
	testSignals = signals
	return Config{
		Interval: market.Day1, Strategy: "test_signals", InitialCash: 10000,
		StopATR: 1, ATRPeriod: 2, RiskPct: 1,
	}
}

func onlyTrade(t *testing.T, res *Result) Trade {
	t.Helper()
	if len(res.Trades) != 1 {
		t.Fatalf("tek işlem bekleniyordu, %d var: %+v", len(res.Trades), res.Trades)
	}
	return res.Trades[0]
}

func TestStopExitLosesTheRiskedShare(t *testing.T) {
	// ATR(2) is first known at bar 2, so the long enters at bar 3's open (100)
	// with a stop at 98 and 1% of 10 000 at risk: 50 units. Bar 4 trades down
	// to 97 and the stop fills at 98.
	res, err := Run(bars(calm, calm, calm, calm, [4]float64{100, 100.5, 97, 97.5}, calm), riskCfg(1))
	if err != nil {
		t.Fatal(err)
	}
	tr := onlyTrade(t, res)
	if !tr.EntryTime.Equal(res.Candles[3].Time) {
		t.Fatalf("giriş ATR ısınmadan sonra, bar 3'te olmalı: %v", tr.EntryTime)
	}
	if tr.Exit != ExitStop {
		t.Fatalf("stop ile çıkmalıydı: %q", tr.Exit)
	}
	approx(t, tr.Qty, 50, 1e-9, "risk %1 / stop 2 → 50 birim")
	approx(t, tr.ExitPrice, 98, 1e-9, "stop fiyatından dolum")
	approx(t, tr.PnL, -100, 1e-9, "sermayenin %1'i")
	approx(t, tr.R, -1, 1e-9, "R")
	// The signal is still long after the stop, so no new entry follows.
	if last := res.Equity[len(res.Equity)-1]; last.Position != 0 {
		t.Fatalf("aynı sinyalle yeniden girildi: %+v", last)
	}
}

func TestTargetExitIsWorthItsMultipleOfRisk(t *testing.T) {
	cfg := riskCfg(1)
	cfg.TakeProfitR = 2
	res, err := Run(bars(calm, calm, calm, calm, [4]float64{100, 105, 99.5, 104.5}, calm), cfg)
	if err != nil {
		t.Fatal(err)
	}
	tr := onlyTrade(t, res)
	if tr.Exit != ExitTarget {
		t.Fatalf("hedeften çıkmalıydı: %q", tr.Exit)
	}
	approx(t, tr.ExitPrice, 104, 1e-9, "hedef = giriş + 2 × stop mesafesi")
	approx(t, tr.R, 2, 1e-9, "R")
}

func TestABarReachingBothLevelsCountsAsTheStop(t *testing.T) {
	cfg := riskCfg(1)
	cfg.TakeProfitR = 2
	res, err := Run(bars(calm, calm, calm, calm, [4]float64{100, 105, 97, 103}, calm), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if tr := onlyTrade(t, res); tr.Exit != ExitStop {
		t.Fatalf("iki seviye birden: stop varsayılmalı, %q", tr.Exit)
	}
}

func TestAGapThroughTheStopFillsAtTheOpen(t *testing.T) {
	res, err := Run(bars(calm, calm, calm, calm, [4]float64{95, 96, 94, 95}, calm), riskCfg(1))
	if err != nil {
		t.Fatal(err)
	}
	tr := onlyTrade(t, res)
	approx(t, tr.ExitPrice, 95, 1e-9, "boşluklu açılış")
	approx(t, tr.R, -2.5, 1e-9, "boşluk riskin ötesine taşır")
}

func TestShortStopsAboveAndTargetsBelow(t *testing.T) {
	cfg := riskCfg(-1)
	cfg.AllowShort = true
	cfg.TakeProfitR = 1
	res, err := Run(bars(calm, calm, calm, calm, [4]float64{100, 100.5, 97.5, 98}, calm), cfg)
	if err != nil {
		t.Fatal(err)
	}
	tr := onlyTrade(t, res)
	if tr.Side != "short" || tr.Exit != ExitTarget {
		t.Fatalf("short hedeften çıkmalıydı: %+v", tr)
	}
	approx(t, tr.ExitPrice, 98, 1e-9, "hedef girişin bir stop mesafesi altında")
	approx(t, tr.R, 1, 1e-9, "R")
}

func TestReentryWaitsForTheSignalToChange(t *testing.T) {
	// Long from the start; stopped on bar 4; the signal goes flat at bar 5 and
	// long again at bar 6, so the second entry fills at bar 7.
	cs := bars(calm, calm, calm, calm, [4]float64{100, 100.5, 97, 97.5}, calm, calm, calm, calm)
	res, err := Run(cs, riskCfg(1, 1, 1, 1, 1, 0, 1))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Trades) != 2 {
		t.Fatalf("iki işlem bekleniyordu: %+v", res.Trades)
	}
	if got := res.Trades[1].EntryTime; !got.Equal(cs[7].Time) {
		t.Fatalf("ikinci giriş sinyal değişince, bar 7'de olmalı: %v", got)
	}
}

func TestRiskSizingIsCappedByLeverage(t *testing.T) {
	// A range of 0.02 makes the stop distance tiny: 1% risk would ask for
	// 5 000 units (50× the account). The cap holds it to 2× equity.
	quiet := [4]float64{100, 100.01, 99.99, 100}
	cfg := riskCfg(1)
	cfg.MaxLeverage = 2
	res, err := Run(bars(quiet, quiet, quiet, quiet, quiet), cfg)
	if err != nil {
		t.Fatal(err)
	}
	tr := onlyTrade(t, res)
	approx(t, tr.Qty, 200, 1e-6, "2 × 10 000 / 100")
	if tr.Exit != ExitEnd {
		t.Fatalf("açık kalıp sonda işaretlenmeliydi: %q", tr.Exit)
	}
}

func TestFeesAndStopsStillReconcileWithEquity(t *testing.T) {
	cfg := riskCfg(1, 1, 1, 1, 1, 0, 1)
	cfg.TakeProfitR = 3
	cfg.FeeBps, cfg.SlippageBps = 10, 5
	// The wide bar 4 lifts the ATR to about 2.56 by bar 6, so the second
	// entry's 3R target sits near 107.7; bar 7 reaches 110.
	cs := bars(calm, calm, calm, calm, [4]float64{100, 100.5, 97, 97.5}, calm, calm,
		[4]float64{100, 110, 99.5, 108}, calm)
	res, err := Run(cs, cfg)
	if err != nil {
		t.Fatal(err)
	}
	var sum float64
	for _, tr := range res.Trades {
		sum += tr.PnL
	}
	approx(t, sum, float64(res.Metrics.FinalEquity)-cfg.InitialCash, 1e-6,
		"işlemlerin K/Z toplamı sermaye değişimine eşit olmalı")
	if res.Metrics.StopExits != 1 || res.Metrics.TargetExits != 1 {
		t.Fatalf("bir stop bir hedef: %+v", res.Metrics)
	}
}

// Before, a short that lost more than the account inside one bar left the
// equity curve negative and the drawdown above 100%.
func TestAShortCannotTakeTheAccountBelowZero(t *testing.T) {
	testSignals = []float64{-1}
	cfg := Config{Interval: market.Day1, Strategy: "test_signals", InitialCash: 1000, AllowShort: true}
	res, err := Run(bars(calm, calm, [4]float64{100, 350, 100, 340}, calm), cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.Equity {
		if p.Equity < 0 || p.Balance < 0 {
			t.Fatalf("hesap sıfırın altına indi: %+v", p)
		}
	}
	if dd := float64(res.Metrics.MaxDrawdownPct); dd > 100 {
		t.Fatalf("düşüş %%100'ü aştı: %v", dd)
	}
	if last := res.Trades[len(res.Trades)-1]; last.Exit != ExitBust {
		t.Fatalf("hesap batmış olarak kapanmalıydı: %+v", last)
	}
}

func TestATestPeriodIsScoredFromWhereItStarts(t *testing.T) {
	prices := make([]float64, 100)
	for i := range prices {
		prices[i] = 100 + float64(i)
	}
	cfg := baseCfg("buy_hold")
	cfg.TestPct = 30
	res, err := Run(series(prices...), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if res.Split == nil {
		t.Fatal("ayrım yok")
	}
	s := res.Split
	if s.Dev.Bars+s.Test.Bars != len(res.Equity) {
		t.Fatalf("dönemler eğriyi bölmeli: %d + %d ≠ %d", s.Dev.Bars, s.Test.Bars, len(res.Equity))
	}
	if !s.Test.StartTime.Equal(s.Time) {
		t.Fatalf("sınav ayrım anında başlamalı: %v / %v", s.Test.StartTime, s.Time)
	}
	// Buy and hold in a straight line: the test period's return is the price
	// change inside it, not the change since the deposit.
	k := s.Dev.Bars
	want := (res.Equity[len(res.Equity)-1].Equity/res.Equity[k-1].Equity - 1) * 100
	approx(t, float64(s.Test.TotalReturnPct), want, 1e-9, "sınav getirisi kendi başlangıcından")
	approx(t, float64(s.Test.BuyHoldPct), want, 1e-9, "al-tut da kendi başlangıcından")
	// The single buy-and-hold entry happened in the development period.
	if s.Dev.Trades != 1 || s.Test.Trades != 0 {
		t.Fatalf("işlem girildiği döneme ait olmalı: dev %d, test %d", s.Dev.Trades, s.Test.Trades)
	}
}

func TestRiskSettingsThatCannotWorkAreRefused(t *testing.T) {
	for _, mod := range []func(*Config){
		func(c *Config) { c.StopATR = 0 },                                  // risk without a stop
		func(c *Config) { c.StopATR, c.RiskPct = 0, 0; c.TakeProfitR = 2 }, // target without a stop
		func(c *Config) { c.RiskPct = 50 },
		func(c *Config) { c.StopATR = -1 },
		func(c *Config) { c.TestPct = 95 },
		func(c *Config) { c.FeeBps = math.NaN() },
	} {
		cfg := riskCfg(1)
		mod(&cfg)
		if _, err := Run(bars(calm, calm, calm, calm), cfg); err == nil {
			t.Errorf("kabul edilmemeliydi: %+v", cfg)
		}
	}
}
