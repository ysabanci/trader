package backtest

import (
	"fmt"
	"math"
	"time"

	"trader/internal/indicator"
	"trader/internal/market"
)

// Config holds the execution assumptions of a simulation.
//
// The risk fields are all optional, and with every one of them zero the
// simulation is the original one: the whole account in the signal's direction,
// out only when the signal changes. That mode answers whether a signal has an
// edge. The fields below answer the question a prop account asks instead —
// what the signal does to an account that risks a fixed slice per trade behind
// a stop — which is the only form in which a daily loss limit means anything.
type Config struct {
	Symbol      string          `json:"symbol"`
	Interval    market.Interval `json:"interval"`
	Strategy    string          `json:"strategy"`
	Params      Params          `json:"params"`
	InitialCash float64         `json:"initialCash"`
	FeeBps      float64         `json:"feeBps"`      // commission per side, basis points
	SlippageBps float64         `json:"slippageBps"` // adverse fill per side, basis points
	AllowShort  bool            `json:"allowShort"`

	// StopATR places a stop that many average true ranges from the entry fill.
	// The ATR is the one known at the signal bar's close, never a later one.
	StopATR   float64 `json:"stopAtr"`
	ATRPeriod int     `json:"atrPeriod"`
	// TakeProfitR places a target at that many stop distances from the entry.
	TakeProfitR float64 `json:"takeProfitR"`
	// RiskPct sizes each entry so that a stop-out loses this share of the
	// equity at entry (before fees and gaps). It needs a stop to measure from.
	RiskPct float64 `json:"riskPct"`
	// MaxLeverage caps position notional as a multiple of equity when sizing by
	// risk, so a quiet market's tiny ATR cannot ask for an absurd position.
	MaxLeverage float64 `json:"maxLeverage"`
	// TestPct holds back the last share of the bars as a test period and
	// reports it apart from the rest, so a parameter set that only fits the
	// past it was chosen on shows as what it is.
	TestPct float64 `json:"testPct"`
}

func (c *Config) applyDefaults() {
	if c.InitialCash <= 0 {
		c.InitialCash = 10000
	}
	if c.FeeBps < 0 {
		c.FeeBps = 0
	}
	if c.SlippageBps < 0 {
		c.SlippageBps = 0
	}
	if c.ATRPeriod <= 0 {
		c.ATRPeriod = 14
	}
	if c.MaxLeverage <= 0 {
		c.MaxLeverage = 30
	}
}

// check rejects execution settings that cannot describe a real account.
func (c *Config) check() error {
	for _, f := range []struct {
		name     string
		v, lo, h float64
	}{
		{"komisyon (bps)", c.FeeBps, 0, 1000},
		{"kayma (bps)", c.SlippageBps, 0, 1000},
		{"stop (ATR)", c.StopATR, 0, 20},
		{"ATR periyodu", float64(c.ATRPeriod), 1, 500},
		{"hedef (R)", c.TakeProfitR, 0, 50},
		{"işlem başı risk (%)", c.RiskPct, 0, 10},
		{"maks. kaldıraç", c.MaxLeverage, 0, 500},
		{"sınav dönemi (%)", c.TestPct, 0, 90},
	} {
		if math.IsNaN(f.v) || f.v < f.lo || f.v > f.h {
			return fmt.Errorf("%s %g ile %g arasında olmalı, %g verildi", f.name, f.lo, f.h, f.v)
		}
	}
	if c.RiskPct > 0 && c.StopATR == 0 {
		return fmt.Errorf("risk yüzdesiyle boyutlamak için stop (ATR) gerekli")
	}
	if c.TakeProfitR > 0 && c.StopATR == 0 {
		return fmt.Errorf("R cinsinden hedef için stop (ATR) gerekli")
	}
	return nil
}

// Exit reasons, carried on every trade.
const (
	ExitSignal = "signal" // the strategy changed its mind
	ExitStop   = "stop"
	ExitTarget = "target"
	ExitEnd    = "end"  // still open at the last bar; marked, not closed
	ExitBust   = "bust" // equity reached zero
)

// Trade is one completed round trip.
type Trade struct {
	Side       string    `json:"side"` // "long" or "short"
	EntryTime  time.Time `json:"entryTime"`
	ExitTime   time.Time `json:"exitTime"`
	EntryPrice float64   `json:"entryPrice"`
	ExitPrice  float64   `json:"exitPrice"`
	Qty        float64   `json:"qty"`
	PnL        float64   `json:"pnl"`       // net of fees and slippage
	ReturnPct  float64   `json:"returnPct"` // on the trade's notional
	Bars       int       `json:"bars"`
	Exit       string    `json:"exit"`
	// Risk is what the stop put at stake when the position was opened: size
	// times stop distance. R is the result in those units. Both are zero for a
	// trade taken without a stop, which has no unit to be measured in.
	Risk float64 `json:"risk"`
	R    float64 `json:"r"`
}

// EquityPoint is one row of the equity curve.
type EquityPoint struct {
	Time   time.Time `json:"time"`
	Equity float64   `json:"equity"`
	// Balance is the account without its open position — deposit plus the profit
	// and loss of round trips already closed. Prop firm rules are written against
	// both figures and mean different things by each: a daily loss limit is
	// measured from the balance at the reset hour but breached on equity, so a
	// curve that reports only one of them cannot answer the question.
	Balance  float64 `json:"balance"`
	Price    float64 `json:"price"`
	Position float64 `json:"position"` // signed units held after the bar's fill
	BuyHold  float64 `json:"buyHold"`
}

// Result is a finished simulation.
type Result struct {
	Config  Config          `json:"config"`
	Metrics Metrics         `json:"metrics"`
	Equity  []EquityPoint   `json:"equity"`
	Trades  []Trade         `json:"trades"`
	Candles []market.Candle `json:"candles"`
	// Split is set when a test period was held back: Dev covers the bars before
	// SplitTime, Test the bars from it. Trades belong to the period they were
	// entered in.
	Split *Split `json:"split,omitempty"`
}

// Split reports the two periods of a held-out test.
type Split struct {
	Time time.Time `json:"time"`
	Dev  Metrics   `json:"dev"`
	Test Metrics   `json:"test"`
}

// openPos tracks the round trip currently in progress. Fees are kept apart from
// the gross notional because they hurt a long and a short in the same direction,
// while the notional itself does not.
type openPos struct {
	side      string
	entryTime time.Time
	entryBar  int
	qty       float64 // absolute units
	gross     float64 // qty * average entry fill, fees excluded
	fees      float64 // commissions paid so far on this round trip
	risk      float64 // qty * stop distance at entry; 0 without a stop
	stop      float64 // exit levels set at entry; 0 = none
	take      float64
}

// Run simulates the strategy over the candles.
//
// Signals are read from the previous bar's close and filled at the current bar's
// open, so the simulation never trades on information it could not have had.
// Stops and targets are checked against each bar's range from the entry bar on;
// when one bar reaches both, the stop is assumed to have come first.
func Run(cs []market.Candle, cfg Config) (*Result, error) {
	cfg.applyDefaults()
	if err := cfg.check(); err != nil {
		return nil, err
	}
	strat, err := Get(cfg.Strategy)
	if err != nil {
		return nil, err
	}
	if len(cs) < 2 {
		return nil, fmt.Errorf("need at least 2 candles, got %d", len(cs))
	}
	if cfg.Params == nil {
		cfg.Params = strat.Defaults()
	}
	if err := strat.Check(cfg.Params); err != nil {
		return nil, err
	}

	signals := strat.Signals(cs, cfg.Params)
	if len(signals) != len(cs) {
		return nil, fmt.Errorf("strategy %s returned %d signals for %d candles", strat.Key, len(signals), len(cs))
	}
	var atr []float64
	if cfg.StopATR > 0 {
		h, l := highsLows(cs)
		atr = indicator.ATR(h, l, closes(cs), cfg.ATRPeriod)
	}

	fee := cfg.FeeBps / 10000
	slip := cfg.SlippageBps / 10000

	cash := cfg.InitialCash
	var units float64 // signed: positive long, negative short
	var open *openPos
	var trades []Trade
	// realized accumulates closed-trade profit so the balance can be reported
	// separately from the mark-to-market equity.
	var realized float64

	equity := make([]EquityPoint, 0, len(cs))
	buyHoldUnits := cfg.InitialCash / cs[0].Open
	held := math.NaN() // exposure currently held; NaN forces the first fill
	var bust bool      // set once equity hits zero; the account never trades again

	// wipeOut closes the book at px and flatlines the account from here on.
	// Leaving units and cash in place let a later price move revive it and carry
	// on trading.
	wipeOut := func(bar market.Candle, px float64, i int) {
		if open != nil {
			trades = append(trades, closeTrade(*open, px, 0, bar.Time, i, ExitBust))
			realized += trades[len(trades)-1].PnL
			open = nil
		}
		units, cash, held = 0, 0, 0
		equity = append(equity, EquityPoint{
			Time: bar.Time, Equity: 0, Balance: 0, Price: bar.Close,
			BuyHold: buyHoldUnits * bar.Close,
		})
		bust = true
	}

	for i := 1; i < len(cs); i++ {
		bar := cs[i]
		if bust {
			equity = append(equity, EquityPoint{
				Time: bar.Time, Equity: 0, Balance: 0, Price: bar.Close,
				BuyHold: buyHoldUnits * bar.Close,
			})
			continue
		}
		target := clampSignal(signals[i-1], cfg.AllowShort)

		// Mark to market on the open before deciding size, so the target weight
		// is a fraction of the equity actually available at fill time.
		equityAtOpen := cash + units*bar.Open
		if equityAtOpen <= 0 {
			wipeOut(bar, bar.Open, i)
			continue
		}

		// Trade only when the signal itself changes. Re-levering a held position
		// every bar would churn it against its own commission drag rather than
		// following the strategy. After a stop or target the signal that was
		// running is still the one held, so it does not re-enter until the
		// strategy changes its mind.
		if target != held {
			dist := 0.0
			if atr != nil && !math.IsNaN(atr[i-1]) {
				dist = cfg.StopATR * atr[i-1]
			}
			if targetUnits, ok := size(target, equityAtOpen, bar.Open, dist, cfg); ok {
				held = target
				if delta := targetUnits - units; math.Abs(delta*bar.Open) > equityAtOpen*1e-9 {
					// Buying lifts the fill price, selling lowers it.
					fillPrice := bar.Open * (1 + slip*sign(delta))
					commission := math.Abs(delta) * fillPrice * fee
					cash -= delta*fillPrice + commission
					prevUnits, before := units, open
					units = targetUnits

					n := len(trades)
					open, trades = recordFill(open, trades, prevUnits, units, delta, fillPrice, commission, bar, i)
					for _, t := range trades[n:] {
						realized += t.PnL
					}
					if open != nil && open != before && dist > 0 {
						open.setExits(fillPrice, dist, cfg.TakeProfitR)
					}
				}
			}
			// Not ok: a stop is part of the plan but the ATR is still warming
			// up. The signal stays unheld and is tried again on the next bar.
		}

		if open != nil {
			if px, why, hit := open.exitHit(bar, i); hit {
				delta := -units
				fillPrice := px * (1 + slip*sign(delta))
				commission := math.Abs(delta) * fillPrice * fee
				cash -= delta*fillPrice + commission
				trades = append(trades, closeTrade(*open, fillPrice, commission, bar.Time, i, why))
				realized += trades[len(trades)-1].PnL
				units, open = 0, nil
			}
		}

		eq := cash + units*bar.Close
		if eq <= 0 {
			// A short can lose more than the account inside one bar. The book is
			// closed at the bar's close and the account reported at zero, not
			// below it: a negative balance is not something a broker carries.
			wipeOut(bar, bar.Close, i)
			continue
		}
		equity = append(equity, EquityPoint{
			Time:   bar.Time,
			Equity: eq,
			// An open position has not settled, so it moves equity but not balance.
			Balance:  cfg.InitialCash + realized,
			Price:    bar.Close,
			Position: units,
			BuyHold:  buyHoldUnits * bar.Close,
		})
	}

	// Book any position still open at the end so trade stats cover every entry.
	// This is a mark to the final close, not a simulated exit: charging a fee
	// here would report costs the equity curve never paid, and the two would
	// stop reconciling.
	if open != nil {
		last := cs[len(cs)-1]
		trades = append(trades, closeTrade(*open, last.Close, 0, last.Time, len(cs)-1, ExitEnd))
	}

	res := &Result{
		Config:  cfg,
		Equity:  equity,
		Trades:  trades,
		Candles: cs,
	}
	res.Metrics = computeMetrics(equity, trades, cfg.InitialCash, cfg.InitialCash, cfg.Interval)
	if cfg.TestPct > 0 {
		res.Split = split(equity, trades, cfg)
	}
	return res, nil
}

// size turns a target exposure into units.
//
// Without a risk percentage the target is a share of equity, as it always was.
// With one, the position is whatever loses RiskPct of equity if the stop is
// hit, scaled by the signal's strength and capped by MaxLeverage. ok is false
// when a stop is part of the plan but there is no distance to measure yet.
func size(target, equity, price, dist float64, cfg Config) (units float64, ok bool) {
	if target == 0 {
		return 0, true
	}
	if cfg.StopATR > 0 && dist <= 0 {
		return 0, false
	}
	if cfg.RiskPct <= 0 {
		return target * equity / price, true
	}
	qty := equity * cfg.RiskPct / 100 * math.Abs(target) / dist
	if limit := equity * cfg.MaxLeverage / price; qty > limit {
		qty = limit
	}
	return sign(target) * qty, true
}

// setExits places the stop and target of a position just opened at fill.
func (p *openPos) setExits(fill, dist, takeR float64) {
	dir := 1.0
	if p.side == "short" {
		dir = -1
	}
	p.stop = fill - dir*dist
	if takeR > 0 {
		p.take = fill + dir*takeR*dist
	}
	p.risk = p.qty * dist
}

// exitHit reports whether bar i reaches the position's stop or target, and the
// price it fills at. A bar that opens beyond a level fills at its open — the
// gap is the trader's loss or gain, not the level's. On the entry bar the open
// is the entry itself, so only the range after it counts. When the range
// covers both levels the order inside the bar is unknowable; the stop is
// assumed, because a backtest that flatters itself is worse than none.
func (p *openPos) exitHit(bar market.Candle, i int) (px float64, why string, hit bool) {
	if p.stop == 0 && p.take == 0 {
		return 0, "", false
	}
	long := p.side == "long"
	beyond := func(price, level float64, above bool) bool {
		if level == 0 {
			return false
		}
		if above {
			return price >= level
		}
		return price <= level
	}
	if i > p.entryBar {
		if beyond(bar.Open, p.stop, !long) {
			return bar.Open, ExitStop, true
		}
		if beyond(bar.Open, p.take, long) {
			return bar.Open, ExitTarget, true
		}
	}
	stopPx, takePx := bar.Low, bar.High
	if !long {
		stopPx, takePx = bar.High, bar.Low
	}
	if beyond(stopPx, p.stop, !long) {
		return p.stop, ExitStop, true
	}
	if beyond(takePx, p.take, long) {
		return p.take, ExitTarget, true
	}
	return 0, "", false
}

// recordFill updates the open round trip after a fill. A position that crosses
// through zero is booked as a close followed by a fresh entry.
func recordFill(open *openPos, trades []Trade, prevUnits, newUnits, delta, fillPrice, commission float64, bar market.Candle, i int) (*openPos, []Trade) {
	closing := open != nil && (newUnits == 0 || sign(newUnits) != sign(prevUnits))
	if closing {
		// Only the part that offsets the old position pays the exit commission.
		closedQty := math.Abs(prevUnits)
		exitFee := commission * closedQty / math.Abs(delta)
		trades = append(trades, closeTrade(*open, fillPrice, exitFee, bar.Time, i, ExitSignal))
		commission -= exitFee
		open = nil
	}

	if newUnits == 0 {
		return nil, trades
	}
	if open == nil {
		side := "long"
		if newUnits < 0 {
			side = "short"
		}
		return &openPos{
			side:      side,
			entryTime: bar.Time,
			entryBar:  i,
			qty:       math.Abs(newUnits),
			gross:     math.Abs(newUnits) * fillPrice,
			fees:      commission,
		}, trades
	}
	// Same-direction resize. Adding folds the new units into the average entry;
	// scaling out keeps the average and shrinks the basis pro rata, so the round
	// trip still reports the price it was actually entered at.
	if math.Abs(newUnits) > math.Abs(prevUnits) {
		open.gross += math.Abs(delta) * fillPrice
	} else {
		open.gross *= math.Abs(newUnits) / math.Abs(prevUnits)
	}
	open.fees += commission
	open.qty = math.Abs(newUnits)
	return open, trades
}

func closeTrade(op openPos, exitPrice, exitFee float64, exitTime time.Time, exitBar int, why string) Trade {
	exitValue := op.qty * exitPrice
	pnl := exitValue - op.gross
	if op.side == "short" {
		pnl = op.gross - exitValue
	}
	pnl -= op.fees + exitFee
	entryPrice := op.gross / op.qty
	t := Trade{
		Side:       op.side,
		EntryTime:  op.entryTime,
		ExitTime:   exitTime,
		EntryPrice: entryPrice,
		ExitPrice:  exitPrice,
		Qty:        op.qty,
		PnL:        pnl,
		Bars:       exitBar - op.entryBar,
		Exit:       why,
		Risk:       op.risk,
	}
	if notional := op.qty * entryPrice; notional > 0 {
		t.ReturnPct = pnl / notional * 100
	}
	if op.risk > 0 {
		t.R = pnl / op.risk
	}
	return t
}

func clampSignal(s float64, allowShort bool) float64 {
	if math.IsNaN(s) {
		return 0
	}
	s = math.Max(-1, math.Min(1, s))
	if !allowShort && s < 0 {
		return 0
	}
	return s
}

func sign(x float64) float64 {
	switch {
	case x > 0:
		return 1
	case x < 0:
		return -1
	}
	return 0
}
