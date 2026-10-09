package backtest

import (
	"fmt"
	"math"
	"time"

	"trader/internal/market"
)

// Config holds the execution assumptions of a simulation.
type Config struct {
	Symbol      string          `json:"symbol"`
	Interval    market.Interval `json:"interval"`
	Strategy    string          `json:"strategy"`
	Params      Params          `json:"params"`
	InitialCash float64         `json:"initialCash"`
	FeeBps      float64         `json:"feeBps"`      // commission per side, basis points
	SlippageBps float64         `json:"slippageBps"` // adverse fill per side, basis points
	AllowShort  bool            `json:"allowShort"`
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
}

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
}

// Run simulates the strategy over the candles.
//
// Signals are read from the previous bar's close and filled at the current bar's
// open, so the simulation never trades on information it could not have had.
func Run(cs []market.Candle, cfg Config) (*Result, error) {
	cfg.applyDefaults()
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
			// Wiped out. Zero the book so the curve genuinely flatlines: leaving
			// units and cash in place let a later price move revive the account
			// and carry on trading, which the comment promised it would not do.
			if open != nil {
				trades = append(trades, closeTrade(*open, bar.Open, 0, bar.Time, i))
				realized += trades[len(trades)-1].PnL
				open = nil
			}
			units, cash, held = 0, 0, 0
			equity = append(equity, EquityPoint{
				Time: bar.Time, Equity: 0, Balance: 0, Price: bar.Close,
				BuyHold: buyHoldUnits * bar.Close,
			})
			bust = true
			continue
		}

		// Trade only when the signal itself changes. Re-levering a held position
		// every bar would churn it against its own commission drag rather than
		// following the strategy.
		targetUnits := target * equityAtOpen / bar.Open
		delta := targetUnits - units
		if target != held && math.Abs(delta*bar.Open) > equityAtOpen*1e-9 {
			held = target
			// Buying lifts the fill price, selling lowers it.
			fillPrice := bar.Open * (1 + slip*sign(delta))
			notional := math.Abs(delta) * fillPrice
			commission := notional * fee
			cash -= delta*fillPrice + commission
			prevUnits := units
			units = targetUnits

			before := len(trades)
			open, trades = recordFill(open, trades, prevUnits, units, delta, fillPrice, commission, bar, i)
			for _, t := range trades[before:] {
				realized += t.PnL
			}
		}

		eq := cash + units*bar.Close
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
		trades = append(trades, closeTrade(*open, last.Close, 0, last.Time, len(cs)-1))
	}

	res := &Result{
		Config:  cfg,
		Equity:  equity,
		Trades:  trades,
		Candles: cs,
	}
	res.Metrics = computeMetrics(res, cfg)
	return res, nil
}

// recordFill updates the open round trip after a fill. A position that crosses
// through zero is booked as a close followed by a fresh entry.
func recordFill(open *openPos, trades []Trade, prevUnits, newUnits, delta, fillPrice, commission float64, bar market.Candle, i int) (*openPos, []Trade) {
	closing := open != nil && (newUnits == 0 || sign(newUnits) != sign(prevUnits))
	if closing {
		// Only the part that offsets the old position pays the exit commission.
		closedQty := math.Abs(prevUnits)
		exitFee := commission * closedQty / math.Abs(delta)
		trades = append(trades, closeTrade(*open, fillPrice, exitFee, bar.Time, i))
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

func closeTrade(op openPos, exitPrice, exitFee float64, exitTime time.Time, exitBar int) Trade {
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
	}
	if notional := op.qty * entryPrice; notional > 0 {
		t.ReturnPct = pnl / notional * 100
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
