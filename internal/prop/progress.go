package prop

import (
	"math"
	"time"
)

// What a phase can still ask for before it is passed (Progress.Missing).
const (
	NeedTarget         = "target"
	NeedTradingDays    = "days"
	NeedProfitableDays = "profitable"
	NeedBestDay        = "best"
)

// Progress is how far an account has come towards passing its phase.
type Progress struct {
	Profit float64 `json:"profit"`
	// Target is the profit that passes the phase, 0 for one that has none:
	// a funded account is never passed.
	Target         float64 `json:"target"`
	TradingDays    int     `json:"tradingDays"`
	ProfitableDays int     `json:"profitableDays"`
	// BestDayPct is the best day's share of what the winning days made.
	BestDayPct float64  `json:"bestDayPct"`
	Missing    []string `json:"missing,omitempty"`
	Passed     bool     `json:"passed"`
}

// TargetMet says whether balance has made the phase's profit. It is a sum of
// cents and can come out a hair under them.
func (p *Profile) TargetMet(balance float64) bool {
	return p.ProfitTargetPct > 0 && balance-p.InitialBalance > p.InitialBalance*p.ProfitTargetPct/100-0.005
}

// Progress weighs closed trades against what the phase asks. entries are when
// positions were opened: a day is traded when one was.
func (p *Profile) Progress(balance float64, booked []Booked, entries []time.Time) (Progress, error) {
	loc, err := p.location()
	if err != nil {
		return Progress{}, err
	}
	out := Progress{Profit: balance - p.InitialBalance, Target: p.InitialBalance * p.ProfitTargetPct / 100}
	traded, made := map[string]bool{}, map[string]float64{}
	for _, t := range entries {
		traded[p.dayKey(t, loc)] = true
	}
	for _, b := range booked {
		made[p.dayKey(b.Exit, loc)] += b.PnL
	}
	out.TradingDays = len(traded)
	var best, won float64
	for _, v := range made {
		if v > 0 && v >= p.InitialBalance*p.ProfitableDayPct/100 {
			out.ProfitableDays++
		}
		if v > 0 {
			won += v
			best = math.Max(best, v)
		}
	}
	if won > 0 {
		out.BestDayPct = best / won * 100
	}
	if out.Target > 0 && !p.TargetMet(balance) {
		out.Missing = append(out.Missing, NeedTarget)
	}
	if out.TradingDays < p.MinTradingDays {
		out.Missing = append(out.Missing, NeedTradingDays)
	}
	if out.ProfitableDays < p.MinProfitableDays {
		out.Missing = append(out.Missing, NeedProfitableDays)
	}
	if p.BestDaySharePct > 0 && out.BestDayPct > p.BestDaySharePct {
		out.Missing = append(out.Missing, NeedBestDay)
	}
	out.Passed = out.Target > 0 && len(out.Missing) == 0
	return out, nil
}
