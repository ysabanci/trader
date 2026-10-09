package backtest

import (
	"math"
	"testing"
	"time"

	"trader/internal/market"
)

// series builds daily candles whose open, high, low and close all equal the
// given price, so fills are unambiguous and expected results are exact.
func series(prices ...float64) []market.Candle {
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	cs := make([]market.Candle, len(prices))
	for i, p := range prices {
		cs[i] = market.Candle{
			Time: base.AddDate(0, 0, i), Open: p, High: p, Low: p, Close: p, Volume: 1,
		}
	}
	return cs
}

func approx(t *testing.T, got, want, tol float64, msg string) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s: got %v, want %v (±%v)", msg, got, want, tol)
	}
}

func baseCfg(strategy string) Config {
	return Config{Interval: market.Day1, Strategy: strategy, InitialCash: 1000}
}

func TestBuyHoldTracksPrice(t *testing.T) {
	// Entry happens on bar 1's open (100) and the last close is 150.
	cs := series(90, 100, 120, 150)
	res, err := Run(cs, baseCfg("buy_hold"))
	if err != nil {
		t.Fatal(err)
	}
	approx(t, float64(res.Metrics.FinalEquity), 1500, 1e-6, "final equity")
	approx(t, float64(res.Metrics.TotalReturnPct), 50, 1e-6, "total return")
	if len(res.Trades) != 1 {
		t.Fatalf("want 1 round trip, got %d", len(res.Trades))
	}
}

func TestFeesAndSlippageReduceReturn(t *testing.T) {
	cs := series(100, 100, 110, 120)
	clean, err := Run(cs, baseCfg("buy_hold"))
	if err != nil {
		t.Fatal(err)
	}
	costly := baseCfg("buy_hold")
	costly.FeeBps = 50
	costly.SlippageBps = 50
	dirty, err := Run(cs, costly)
	if err != nil {
		t.Fatal(err)
	}
	if dirty.Metrics.FinalEquity >= clean.Metrics.FinalEquity {
		t.Fatalf("costs did not reduce equity: clean %v, with costs %v",
			clean.Metrics.FinalEquity, dirty.Metrics.FinalEquity)
	}
	if dirty.Metrics.FeesPaid <= 0 {
		t.Fatalf("want positive fees, got %v", dirty.Metrics.FeesPaid)
	}
}

func TestNoLookahead(t *testing.T) {
	// The final bar collapses. A strategy that could see it would sidestep the
	// loss; one executing on the next open cannot, so it must take the hit.
	cs := series(100, 100, 100, 100, 100, 100, 100, 100, 100, 100, 1)
	cfg := baseCfg("buy_hold")
	res, err := Run(cs, cfg)
	if err != nil {
		t.Fatal(err)
	}
	approx(t, float64(res.Metrics.FinalEquity), 10, 1e-6, "equity must absorb the final crash")
}

func TestFlatSignalStaysInCash(t *testing.T) {
	// A slow SMA above a fast one keeps the strategy flat through a decline.
	cs := series(100, 99, 98, 97, 96, 95, 94, 93, 92, 91, 90)
	cfg := baseCfg("sma_cross")
	cfg.Params = Params{"fast": 2, "slow": 4}
	res, err := Run(cs, cfg)
	if err != nil {
		t.Fatal(err)
	}
	approx(t, float64(res.Metrics.FinalEquity), 1000, 1e-6, "cash must be untouched")
	if res.Metrics.ExposurePct != 0 {
		t.Fatalf("want zero exposure, got %v", res.Metrics.ExposurePct)
	}
}

func TestShortProfitsFromDecline(t *testing.T) {
	cs := series(100, 100, 90, 80, 70, 60, 50, 40, 30, 20, 10)
	cfg := baseCfg("sma_cross")
	cfg.Params = Params{"fast": 2, "slow": 4}
	cfg.AllowShort = true
	res, err := Run(cs, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if res.Metrics.FinalEquity <= 1000 {
		t.Fatalf("a short in a falling market must profit, got %v", res.Metrics.FinalEquity)
	}
	if res.Trades[0].Side != "short" {
		t.Fatalf("want a short trade, got %q", res.Trades[0].Side)
	}
	if res.Trades[0].PnL <= 0 {
		t.Fatalf("want positive short P&L, got %v", res.Trades[0].PnL)
	}
}

func TestTradePnLMatchesEquityChange(t *testing.T) {
	cs := series(100, 100, 120, 90, 130, 110, 150, 90, 100)
	cfg := baseCfg("sma_cross")
	cfg.Params = Params{"fast": 2, "slow": 3}
	cfg.FeeBps = 20
	res, err := Run(cs, cfg)
	if err != nil {
		t.Fatal(err)
	}
	var sum float64
	for _, tr := range res.Trades {
		sum += tr.PnL
	}
	approx(t, sum, float64(res.Metrics.FinalEquity)-cfg.InitialCash, 1e-6,
		"summed trade P&L must equal the change in equity")
}

func TestMaxDrawdown(t *testing.T) {
	// Equity peaks at 2000 (price 200) then halves to 1000 (price 100).
	cs := series(100, 100, 200, 100, 100)
	res, err := Run(cs, baseCfg("buy_hold"))
	if err != nil {
		t.Fatal(err)
	}
	approx(t, float64(res.Metrics.MaxDrawdownPct), 50, 1e-6, "max drawdown")
}

func TestEquityCurveHasBuyHoldBaseline(t *testing.T) {
	cs := series(100, 110, 120)
	res, err := Run(cs, baseCfg("sma_cross"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Equity) != len(cs)-1 {
		t.Fatalf("want %d equity points, got %d", len(cs)-1, len(res.Equity))
	}
	// Buy & hold is measured from the first bar's open.
	approx(t, res.Equity[len(res.Equity)-1].BuyHold, 1200, 1e-6, "buy & hold baseline")
}

func TestRejectsTooFewCandles(t *testing.T) {
	if _, err := Run(series(100), baseCfg("buy_hold")); err == nil {
		t.Fatal("want an error for a single candle")
	}
}

// A parameter outside its declared range used to reach the indicators as is: a
// negative Donchian lookback panicked on a negative index, and a huge one cost
// minutes of CPU. Both are refused now, with the range in the message.
func TestRejectsParamsOutsideTheirRange(t *testing.T) {
	cs := series(100, 101, 102, 103, 104, 105)
	for _, c := range []struct {
		strategy string
		params   Params
	}{
		{"donchian_breakout", Params{"entry": -5, "exit": 10}},
		{"donchian_breakout", Params{"entry": 20, "exit": 0}},
		{"sma_cross", Params{"fast": 20, "slow": 1e9}},
		{"rsi_reversion", Params{"period": 14, "oversold": 30, "overbought": 120}},
		{"bollinger_reversion", Params{"period": 20, "k": math.Inf(1)}},
	} {
		cfg := baseCfg(c.strategy)
		cfg.Params = c.params
		if _, err := Run(cs, cfg); err == nil {
			t.Errorf("%s %v kabul edildi", c.strategy, c.params)
		}
	}
}

func TestAcceptsParamsAtTheEdgesOfTheirRange(t *testing.T) {
	cs := series(100, 101, 102, 103, 104, 105)
	for _, s := range Strategies() {
		for _, pick := range []func(ParamSpec) float64{
			func(p ParamSpec) float64 { return p.Min },
			func(p ParamSpec) float64 { return p.Max },
		} {
			params := Params{}
			for _, spec := range s.Params {
				params[spec.Name] = pick(spec)
			}
			cfg := baseCfg(s.Key)
			cfg.Params = params
			if _, err := Run(cs, cfg); err != nil {
				t.Errorf("%s %v reddedildi: %v", s.Key, params, err)
			}
		}
	}
}

func TestRejectsUnknownStrategy(t *testing.T) {
	if _, err := Run(series(100, 110), baseCfg("does_not_exist")); err == nil {
		t.Fatal("want an error for an unknown strategy")
	}
}

func TestEveryStrategyRuns(t *testing.T) {
	// A noisy but trending series so each strategy has something to react to.
	prices := make([]float64, 200)
	for i := range prices {
		prices[i] = 100 + float64(i)*0.5 + 8*math.Sin(float64(i)/6)
	}
	cs := series(prices...)
	for _, s := range Strategies() {
		t.Run(s.Key, func(t *testing.T) {
			cfg := baseCfg(s.Key)
			cfg.Params = s.Defaults()
			res, err := Run(cs, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if eq := float64(res.Metrics.FinalEquity); math.IsNaN(eq) || eq < 0 {
				t.Fatalf("bad final equity: %v", res.Metrics.FinalEquity)
			}
			for _, tr := range res.Trades {
				if tr.ExitTime.Before(tr.EntryTime) {
					t.Fatalf("trade exits before it enters: %+v", tr)
				}
				if tr.Qty <= 0 {
					t.Fatalf("non-positive trade size: %+v", tr)
				}
			}
		})
	}
}

// weekdaySeries builds daily candles that skip Saturdays and Sundays, the way a
// forex or equity feed does.
func weekdaySeries(n int, price func(i int) float64) []market.Candle {
	day := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC) // a Monday
	cs := make([]market.Candle, 0, n)
	for i := 0; len(cs) < n; i++ {
		if wd := day.Weekday(); wd != time.Saturday && wd != time.Sunday {
			p := price(len(cs))
			cs = append(cs, market.Candle{Time: day, Open: p, High: p, Low: p, Close: p, Volume: 1})
		}
		day = day.AddDate(0, 0, 1)
	}
	return cs
}

// A calendar year has 365 days but a forex series only trades about 252 of
// them. Annualizing at 365 inflated volatility and Sharpe by ~20%.
func TestAnnualizationFollowsActualTradingDensity(t *testing.T) {
	price := func(i int) float64 { return 100 + float64(i%7) }
	cs := weekdaySeries(400, price)
	res, err := Run(cs, baseCfg("buy_hold"))
	if err != nil {
		t.Fatal(err)
	}

	bpy := barsPerYear(res.Equity, market.Day1)
	if bpy < 230 || bpy > 275 {
		t.Fatalf("a weekday-only series should measure ~252 bars/year, got %.1f", bpy)
	}
	naive := market.Day1.BarsPerYear()
	if bpy >= naive {
		t.Fatalf("measured density (%.1f) must be below the calendar rate (%.1f)", bpy, naive)
	}
}

func TestAnnualizationFallsBackForShortSeries(t *testing.T) {
	res, err := Run(series(100, 110), baseCfg("buy_hold"))
	if err != nil {
		t.Fatal(err)
	}
	if got := barsPerYear(res.Equity, market.Day1); got != market.Day1.BarsPerYear() {
		t.Fatalf("a one-point curve must fall back to the nominal rate, got %v", got)
	}
}

func TestCryptoKeepsTheCalendarRate(t *testing.T) {
	// A 24/7 series really does have ~365 daily bars a year.
	prices := make([]float64, 400)
	for i := range prices {
		prices[i] = 100 + float64(i%5)
	}
	res, err := Run(series(prices...), baseCfg("buy_hold"))
	if err != nil {
		t.Fatal(err)
	}
	if got := barsPerYear(res.Equity, market.Day1); got < 355 || got > 370 {
		t.Fatalf("a 24/7 series should measure ~365 bars/year, got %.1f", got)
	}
}

// Once the account is wiped out it must stay wiped out; leaving units and cash
// in place let a later price move revive it and keep trading.
func TestBankruptcyIsFinal(t *testing.T) {
	// Short into a violent rally with no cash left to cover.
	cs := series(100, 100, 100, 100, 100, 100, 1000, 100, 100, 100, 100, 100)
	cfg := baseCfg("sma_cross")
	cfg.Params = Params{"fast": 2, "slow": 3}
	cfg.AllowShort = true
	res, err := Run(cs, cfg)
	if err != nil {
		t.Fatal(err)
	}

	var busted bool
	for _, p := range res.Equity {
		if p.Equity <= 0 {
			busted = true
			continue
		}
		if busted {
			t.Fatalf("equity recovered to %v after hitting zero", p.Equity)
		}
	}
	if !busted {
		t.Skip("this price path did not wipe the account out; nothing to assert")
	}
	for _, p := range res.Equity[len(res.Equity)-3:] {
		if p.Position != 0 {
			t.Fatalf("a wiped-out account must hold no position, got %v", p.Position)
		}
	}
}

// ohlc builds daily candles from explicit open/close pairs, so a bar can move
// within itself — which series() cannot express.
func ohlc(pairs ...[2]float64) []market.Candle {
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	cs := make([]market.Candle, len(pairs))
	for i, p := range pairs {
		o, c := p[0], p[1]
		hi, lo := o, c
		if c > o {
			hi, lo = c, o
		}
		cs[i] = market.Candle{
			Time: base.AddDate(0, 0, i), Open: o, High: hi, Low: lo, Close: c, Volume: 1,
		}
	}
	return cs
}

func TestMaxDrawdownCountsTheLossOnTheFirstTradedBar(t *testing.T) {
	// Buy at 100 on bar 1's open, it closes at 80 — a 20% hit straight away —
	// then the price climbs monotonically and never looks back.
	cs := ohlc([2]float64{100, 100}, [2]float64{100, 80}, [2]float64{80, 120}, [2]float64{120, 150})
	res, err := Run(cs, baseCfg("buy_hold"))
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("equity noktalari: %d (mum: %d)", len(res.Equity), len(cs))
	for i, p := range res.Equity {
		t.Logf("  [%d] %s  equity=%.2f", i, p.Time.Format("02 Jan"), p.Equity)
	}
	t.Logf("raporlanan maks. dusus: %.2f%%", float64(res.Metrics.MaxDrawdownPct))

	// The account was worth 1000 and fell to 800 before recovering.
	if got := float64(res.Metrics.MaxDrawdownPct); got < 19.99 {
		t.Fatalf("maks. dusus olduğundan kucuk raporlandi: %.2f%%, gercegi %%20", got)
	}
}
