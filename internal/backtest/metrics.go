package backtest

import (
	"encoding/json"
	"math"
	"time"
)

// Num is a float64 that serializes NaN and ±Inf as null. JSON cannot represent
// them and encoding/json fails the whole response if one slips through, so the
// undefined cases (profit factor with no losing trade, ratios with no variance)
// travel as null and the panel renders them as "∞" or "—".
type Num float64

// MarshalJSON implements json.Marshaler.
func (n Num) MarshalJSON() ([]byte, error) {
	f := float64(n)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return []byte("null"), nil
	}
	return json.Marshal(f)
}

// Metrics summarizes a simulation. Percentages are whole numbers (12.5 = 12.5%).
type Metrics struct {
	StartTime      time.Time `json:"startTime"`
	EndTime        time.Time `json:"endTime"`
	Bars           int       `json:"bars"`
	FinalEquity    Num       `json:"finalEquity"`
	TotalReturnPct Num       `json:"totalReturnPct"`
	BuyHoldPct     Num       `json:"buyHoldPct"`
	CAGRPct        Num       `json:"cagrPct"`
	MaxDrawdownPct Num       `json:"maxDrawdownPct"`
	Sharpe         Num       `json:"sharpe"`
	Sortino        Num       `json:"sortino"`
	VolatilityPct  Num       `json:"volatilityPct"` // annualized
	ExposurePct    Num       `json:"exposurePct"`   // share of bars holding a position
	Trades         int       `json:"trades"`
	WinRatePct     Num       `json:"winRatePct"`
	ProfitFactor   Num       `json:"profitFactor"` // null when nothing lost
	AvgWin         Num       `json:"avgWin"`
	AvgLoss        Num       `json:"avgLoss"`
	BestTradePct   Num       `json:"bestTradePct"`
	WorstTradePct  Num       `json:"worstTradePct"`
	AvgBarsInTrade Num       `json:"avgBarsInTrade"`
	FeesPaid       Num       `json:"feesPaid"`
}

func computeMetrics(r *Result, cfg Config) Metrics {
	m := Metrics{Bars: len(r.Equity), Trades: len(r.Trades)}
	if len(r.Equity) == 0 {
		return m
	}
	first, last := r.Equity[0], r.Equity[len(r.Equity)-1]
	m.StartTime, m.EndTime = first.Time, last.Time
	m.FinalEquity = Num(last.Equity)
	m.TotalReturnPct = Num((last.Equity/cfg.InitialCash - 1) * 100)
	m.BuyHoldPct = Num((last.BuyHold/cfg.InitialCash - 1) * 100)

	// Bar-to-bar returns drive the risk metrics.
	rets := make([]float64, 0, len(r.Equity))
	prev := cfg.InitialCash
	var peak, maxDD float64
	var held int
	for _, p := range r.Equity {
		if prev > 0 {
			rets = append(rets, p.Equity/prev-1)
		}
		prev = p.Equity
		peak = math.Max(peak, p.Equity)
		if peak > 0 {
			maxDD = math.Max(maxDD, 1-p.Equity/peak)
		}
		if p.Position != 0 {
			held++
		}
	}
	m.MaxDrawdownPct = Num(maxDD * 100)
	m.ExposurePct = Num(float64(held) / float64(len(r.Equity)) * 100)

	bpy := cfg.Interval.BarsPerYear()
	mean, sd := meanStdev(rets)
	m.VolatilityPct = Num(sd * math.Sqrt(bpy) * 100)
	if sd > 0 {
		m.Sharpe = Num(mean / sd * math.Sqrt(bpy))
	}
	if dd := downsideDev(rets); dd > 0 {
		m.Sortino = Num(mean / dd * math.Sqrt(bpy))
	}

	// Annualize over elapsed wall-clock time rather than bar count, so gaps in
	// the data (weekends, market holidays) do not inflate the growth rate.
	if years := m.EndTime.Sub(m.StartTime).Hours() / (365 * 24); years > 0 && last.Equity > 0 {
		m.CAGRPct = Num((math.Pow(last.Equity/cfg.InitialCash, 1/years) - 1) * 100)
	}

	var wins, grossWin, grossLoss, barsSum float64
	best, worst := math.Inf(-1), math.Inf(1)
	for _, t := range r.Trades {
		if t.PnL > 0 {
			wins++
			grossWin += t.PnL
		} else {
			grossLoss += -t.PnL
		}
		barsSum += float64(t.Bars)
		best = math.Max(best, t.ReturnPct)
		worst = math.Min(worst, t.ReturnPct)
	}
	if n := float64(len(r.Trades)); n > 0 {
		m.WinRatePct = Num(wins / n * 100)
		m.AvgBarsInTrade = Num(barsSum / n)
		m.BestTradePct, m.WorstTradePct = Num(best), Num(worst)
		if wins > 0 {
			m.AvgWin = Num(grossWin / wins)
		}
		if losses := n - wins; losses > 0 {
			m.AvgLoss = Num(grossLoss / losses)
		}
	}
	switch {
	case grossLoss > 0:
		m.ProfitFactor = Num(grossWin / grossLoss)
	case grossWin > 0:
		m.ProfitFactor = Num(math.Inf(1)) // every trade won; serialized as null
	}

	m.FeesPaid = Num(r.feesPaid())
	return m
}

// feesPaid re-derives total commission from the gap between gross trade results
// and the net P&L recorded on each round trip.
func (r *Result) feesPaid() float64 {
	var total float64
	for _, t := range r.Trades {
		gross := (t.ExitPrice - t.EntryPrice) * t.Qty
		if t.Side == "short" {
			gross = -gross
		}
		total += gross - t.PnL
	}
	return math.Max(0, total)
}

func meanStdev(xs []float64) (mean, sd float64) {
	if len(xs) == 0 {
		return 0, 0
	}
	for _, x := range xs {
		mean += x
	}
	mean /= float64(len(xs))
	if len(xs) < 2 {
		return mean, 0
	}
	var ss float64
	for _, x := range xs {
		d := x - mean
		ss += d * d
	}
	return mean, math.Sqrt(ss / float64(len(xs)-1))
}

func downsideDev(xs []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	var ss float64
	for _, x := range xs {
		if x < 0 {
			ss += x * x
		}
	}
	return math.Sqrt(ss / float64(len(xs)-1))
}
