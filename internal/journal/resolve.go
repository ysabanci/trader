package journal

import (
	"time"

	"trader/internal/market"
)

// Plan is a trade as it was placed: an entry, the level that invalidates it and,
// optionally, where it was meant to go.
type Plan struct {
	Side        string
	EntryTime   time.Time
	EntryPrice  float64
	StopPrice   float64
	TargetPrice float64
}

// Resolution is what the market did to a plan.
type Resolution struct {
	Outcome   string    `json:"outcome"`
	ExitTime  time.Time `json:"exitTime"`
	ExitPrice float64   `json:"exitPrice"`
	// MAEPrice and MFEPrice are the worst and best prices the trade lived
	// through. The worst is what a daily loss limit needs and what a person
	// remembers least accurately.
	MAEPrice float64 `json:"maePrice"`
	MFEPrice float64 `json:"mfePrice"`
	Bars     int     `json:"bars"`

	// Ambiguous marks a bar whose range covered both the stop and the target.
	// Which one traded first is unknowable at this resolution, so the stop is
	// assumed — the pessimistic reading, because a journal that flatters itself
	// is worse than no journal. AmbiguousAt says where, so it can be resolved on
	// a finer timeframe.
	Ambiguous   bool      `json:"ambiguous"`
	AmbiguousAt time.Time `json:"ambiguousAt"`
	// ResolvedOn names the interval that settled the outcome.
	ResolvedOn market.Interval `json:"resolvedOn"`
}

// Resolve walks the candles forward from the entry and reports what happened.
//
// The entry bar itself is included: a trade taken at a bar's close can still be
// stopped inside that same bar on a lower timeframe, and excluding it would
// quietly grant every trade one free bar of immunity.
func Resolve(cs []market.Candle, p Plan, iv market.Interval) Resolution {
	res := Resolution{Outcome: OutcomeOpen, ResolvedOn: iv}
	if p.EntryPrice <= 0 || p.StopPrice <= 0 {
		return res
	}
	long := p.Side != "short"
	res.MAEPrice, res.MFEPrice = p.EntryPrice, p.EntryPrice

	for _, c := range cs {
		if c.Time.Before(p.EntryTime) {
			continue
		}
		res.Bars++

		if long {
			res.MAEPrice = min(res.MAEPrice, c.Low)
			res.MFEPrice = max(res.MFEPrice, c.High)
		} else {
			res.MAEPrice = max(res.MAEPrice, c.High)
			res.MFEPrice = min(res.MFEPrice, c.Low)
		}

		hitStop := (long && c.Low <= p.StopPrice) || (!long && c.High >= p.StopPrice)
		hitTarget := p.TargetPrice > 0 &&
			((long && c.High >= p.TargetPrice) || (!long && c.Low <= p.TargetPrice))

		switch {
		case hitStop && hitTarget:
			res.Ambiguous, res.AmbiguousAt = true, c.Time
			res.Outcome, res.ExitPrice, res.ExitTime = OutcomeStop, p.StopPrice, c.Time
			return res
		case hitStop:
			res.Outcome, res.ExitPrice, res.ExitTime = OutcomeStop, p.StopPrice, c.Time
			return res
		case hitTarget:
			res.Outcome, res.ExitPrice, res.ExitTime = OutcomeTarget, p.TargetPrice, c.Time
			return res
		}
	}
	return res
}

// FinerInterval returns the next shorter bar size a provider offers, or an empty
// interval when there is nothing finer to look at. It is how an ambiguous bar
// gets a second, closer reading.
func FinerInterval(iv market.Interval, available []market.Interval) market.Interval {
	var best market.Interval
	for _, cand := range available {
		if cand.Duration() >= iv.Duration() {
			continue
		}
		if best == "" || cand.Duration() > best.Duration() {
			best = cand
		}
	}
	return best
}
