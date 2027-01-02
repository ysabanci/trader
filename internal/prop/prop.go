// Package prop models proprietary-trading-firm account rules and checks a
// simulated or journalled account against them.
//
// The rules are deliberately expressed as data rather than code per firm. Every
// firm writes the same handful of mechanisms with different numbers — a daily
// loss floor, an overall floor that is either fixed or trails, a profit target,
// day counts, a consistency ceiling — so a profile is those mechanisms with the
// numbers filled in, and a firm this package has never heard of is a profile the
// user types in rather than a code change.
package prop

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// DrawdownMode says what the overall loss floor is measured from.
type DrawdownMode string

const (
	// Static measures from the opening deposit and never moves.
	Static DrawdownMode = "static"
	// TrailingEOD measures from the highest end-of-day balance. It ratchets
	// upward as the account books profit and never falls back.
	TrailingEOD DrawdownMode = "trailing_eod"
	// TrailingBalance measures from the highest balance the account has closed
	// a trade at, and moves the moment it does rather than at the day's end.
	TrailingBalance DrawdownMode = "trailing_balance"
	// TrailingLive measures from the highest equity ever touched, including
	// profit that was never closed. It is the harshest of the four.
	TrailingLive DrawdownMode = "trailing_live"
)

// Profile is one firm's rule set for one account size.
type Profile struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Firm string `json:"firm"`
	Note string `json:"note"`
	// Program and Phase name the ready-made programme the rules came from and
	// the stage of it (Preset); empty for rules typed in by hand.
	Program string `json:"program"`
	Phase   string `json:"phase"`

	InitialBalance float64 `json:"initialBalance"`
	Currency       string  `json:"currency"`

	// ProfitTargetPct is the gain that passes the phase; 0 means no target,
	// which is how a funded account is usually configured.
	ProfitTargetPct float64 `json:"profitTargetPct"`

	// DailyLossPct is measured against the balance at the reset hour, but
	// breached on equity: an open position deep in loss ends the day even though
	// nothing has been booked yet.
	DailyLossPct float64 `json:"dailyLossPct"`
	// DailyOfDayStart takes that share of the balance the day opened with
	// rather than of the opening deposit: 4% of 90,000 on an account that fell
	// there, not 4% of the 100,000 it began with.
	DailyOfDayStart bool `json:"dailyOfDayStart"`
	// DailyPauses says the firm only stops the day's trading at the limit. The
	// account lives on, so reaching it is not a breach.
	DailyPauses bool `json:"dailyPauses"`
	// ResetHour, ResetMinute and ResetZone locate the daily boundary. Firms do not agree on
	// it — midnight in Prague and 23:00 in Berlin are different instants — and
	// the boundary decides which side of the limit a loss falls on.
	ResetHour   int    `json:"resetHour"`
	ResetMinute int    `json:"resetMinute"`
	ResetZone   string `json:"resetZone"`

	MaxLossPct  float64      `json:"maxLossPct"`
	MaxLossMode DrawdownMode `json:"maxLossMode"`
	// TrailStopsAtInitial freezes a trailing floor once it reaches the opening
	// deposit, so profit past that point is no longer at risk from the trail.
	// Several firms do this and several do not; it changes the outcome, so it is
	// stated rather than assumed. The floor still trails up to the deposit:
	// on 100k with a 10% limit it starts at 90k and stops at 100k.
	TrailStopsAtInitial bool `json:"trailStopsAtInitial"`

	// MinTradingDays counts days on which at least one position was opened.
	MinTradingDays int `json:"minTradingDays"`
	// MinProfitableDays counts days that made at least ProfitableDayPct of the
	// opening deposit. It is a different test from MinTradingDays:
	// a day can be traded and still not count.
	MinProfitableDays int     `json:"minProfitableDays"`
	ProfitableDayPct  float64 `json:"profitableDayPct"`

	// BestDaySharePct caps the share of total profit that may come from a single
	// day. It is not a breach — the account survives — but it withholds the
	// payout until further trading dilutes it.
	BestDaySharePct float64 `json:"bestDaySharePct"`
}

// Validate reports why a profile cannot be evaluated.
func (p *Profile) Validate() error {
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("profil adı boş olamaz")
	}
	if len(p.Program) > 80 || len(p.Phase) > 80 {
		return fmt.Errorf("program ve aşama adı en fazla 80 karakter olabilir")
	}
	if p.InitialBalance <= 0 {
		return fmt.Errorf("başlangıç bakiyesi pozitif olmalı")
	}
	for _, f := range []struct {
		name string
		v    float64
	}{
		{"günlük zarar", p.DailyLossPct}, {"toplam zarar", p.MaxLossPct},
		{"kâr hedefi", p.ProfitTargetPct}, {"kârlı gün eşiği", p.ProfitableDayPct},
		{"en iyi gün payı", p.BestDaySharePct},
	} {
		if f.v < 0 || f.v > 100 {
			return fmt.Errorf("%s yüzdesi 0 ile 100 arasında olmalı", f.name)
		}
	}
	if p.MaxLossPct == 0 && p.DailyLossPct == 0 {
		return fmt.Errorf("en az bir zarar limiti tanımlanmalı")
	}
	if p.ResetHour < 0 || p.ResetHour > 23 {
		return fmt.Errorf("sıfırlama saati 0 ile 23 arasında olmalı")
	}
	if p.ResetMinute < 0 || p.ResetMinute > 59 {
		return fmt.Errorf("sıfırlama dakikası 0 ile 59 arasında olmalı")
	}
	switch p.MaxLossMode {
	case Static, TrailingEOD, TrailingBalance, TrailingLive, "":
	default:
		return fmt.Errorf("bilinmeyen düşüş türü %q", p.MaxLossMode)
	}
	if _, err := p.location(); err != nil {
		return err
	}
	if p.MinTradingDays < 0 || p.MinProfitableDays < 0 {
		return fmt.Errorf("gün sayısı negatif olamaz")
	}
	return nil
}

func (p *Profile) location() (*time.Location, error) {
	zone := p.ResetZone
	if zone == "" {
		zone = "UTC"
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return nil, fmt.Errorf("bilinmeyen saat dilimi %q", zone)
	}
	return loc, nil
}

/* ── input ──────────────────────────────────────────────────────────────── */

// Point is one observation of the account. Balance excludes open positions,
// Equity includes them.
type Point struct {
	Time    time.Time
	Equity  float64
	Balance float64
}

// Entry marks a moment a position was opened, which is what makes a day count
// as traded.
type Entry struct{ Time time.Time }

/* ── output ─────────────────────────────────────────────────────────────── */

// Breach is the rule that ended the account, and the first one to do so.
type Breach struct {
	Rule   string    `json:"rule"`
	Label  string    `json:"label"`
	Time   time.Time `json:"time"`
	Value  float64   `json:"value"`
	Limit  float64   `json:"limit"`
	Detail string    `json:"detail"`
}

// Objective is one rule and how the account stands against it.
type Objective struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Value  float64 `json:"value"`
	Limit  float64 `json:"limit"`
	OK     bool    `json:"ok"`
	Detail string  `json:"detail"`
	// Hard marks a rule that closes the account rather than merely withholding
	// the payout.
	Hard bool `json:"hard"`
}

// Day is one prop day as the firm counts it, not as the calendar does.
type Day struct {
	Date       string    `json:"date"`
	Start      time.Time `json:"start"`
	OpenBal    float64   `json:"openBalance"`
	CloseBal   float64   `json:"closeBalance"`
	LowEquity  float64   `json:"lowEquity"`
	PnL        float64   `json:"pnl"`
	LossFloor  float64   `json:"lossFloor"`
	Traded     bool      `json:"traded"`
	Profitable bool      `json:"profitable"`
	Breached   bool      `json:"breached"`
}

// Report is the verdict on one account against one profile.
type Report struct {
	Profile    Profile     `json:"profile"`
	Passed     bool        `json:"passed"`
	Breach     *Breach     `json:"breach"`
	Objectives []Objective `json:"objectives"`
	Days       []Day       `json:"days"`
	PeakEquity float64     `json:"peakEquity"`
	FinalBal   float64     `json:"finalBalance"`
	// TradingDays and ProfitableDays are reported even when the profile asks for
	// no minimum, because they are what a trader checks before requesting one.
	TradingDays    int `json:"tradingDays"`
	ProfitableDays int `json:"profitableDays"`

	// worstMaxLoss is how close the account ever came to the overall floor,
	// measured against the same reference the rule uses. A peak-to-trough
	// drawdown would be a different quantity and reporting it beside this limit
	// read as an 18k loss against a 10k cap that somehow passed.
	worstMaxLoss float64
}

/* ── evaluation ─────────────────────────────────────────────────────────── */

// Evaluate walks the account chronologically and stops at the first hard
// breach, because a closed account cannot go on to satisfy anything else.
//
// points must be in ascending time order.
func Evaluate(p Profile, points []Point, entries []Entry) (*Report, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	loc, err := p.location()
	if err != nil {
		return nil, err
	}
	rep := &Report{Profile: p, Passed: true, FinalBal: p.InitialBalance}
	if len(points) == 0 {
		rep.Objectives = objectives(p, rep, 0, 0, 0)
		return rep, nil
	}

	entryDays := map[string]bool{}
	for _, e := range entries {
		entryDays[p.dayKey(e.Time, loc)] = true
	}

	maxLimit := p.InitialBalance * p.MaxLossPct / 100

	// peak is what a trailing floor hangs from; it never decreases.
	peak := p.InitialBalance
	rep.PeakEquity = points[0].Equity

	var cur *Day
	var curKey string
	openBal := p.InitialBalance

	for _, pt := range points {
		key := p.dayKey(pt.Time, loc)
		if cur == nil || key != curKey {
			if cur != nil {
				closeDay(cur, p)
				rep.Days = append(rep.Days, *cur)
				openBal = cur.CloseBal
				if p.MaxLossMode == TrailingEOD {
					peak = math.Max(peak, cur.CloseBal)
				}
			}
			curKey = key
			cur = &Day{
				Date: key, Start: pt.Time, OpenBal: openBal,
				CloseBal: openBal, LowEquity: pt.Equity,
				Traded: entryDays[key],
			}
			if p.DailyLossPct > 0 {
				cur.LossFloor = openBal - p.DailyLimit(openBal)
			}
		}

		cur.CloseBal = pt.Balance
		cur.LowEquity = math.Min(cur.LowEquity, pt.Equity)
		rep.PeakEquity = math.Max(rep.PeakEquity, pt.Equity)
		rep.FinalBal = pt.Balance
		if p.MaxLossMode == TrailingLive {
			peak = math.Max(peak, pt.Equity)
		}
		if p.MaxLossMode == TrailingBalance {
			peak = math.Max(peak, pt.Balance)
		}

		if p.MaxLossPct > 0 {
			rep.worstMaxLoss = math.Max(rep.worstMaxLoss, MaxFloor(p, peak)+maxLimit-pt.Equity)
		}

		if b := checkFloors(p, pt, cur, maxLimit, peak); b != nil {
			cur.Breached = true
			rep.Breach = b
			rep.Passed = false
			break
		}
	}
	if cur != nil {
		closeDay(cur, p)
		rep.Days = append(rep.Days, *cur)
	}

	var best, positive float64
	for _, d := range rep.Days {
		if d.Traded {
			rep.TradingDays++
		}
		if d.Profitable {
			rep.ProfitableDays++
		}
		if d.PnL > 0 {
			positive += d.PnL
			best = math.Max(best, d.PnL)
		}
	}

	rep.Objectives = objectives(p, rep, best, positive, MaxFloor(p, peak))
	for _, o := range rep.Objectives {
		if !o.OK && o.Hard {
			rep.Passed = false
		}
	}
	if rep.Breach != nil {
		rep.Passed = false
	}
	return rep, nil
}

// checkFloors tests the two floors that close an account outright.
func checkFloors(p Profile, pt Point, cur *Day, maxLimit, peak float64) *Breach {
	dailyLimit := p.DailyLimit(cur.OpenBal)
	if p.DailyLossPct > 0 && !p.DailyPauses && pt.Equity < cur.OpenBal-dailyLimit {
		return &Breach{
			Rule: "daily_loss", Label: "Günlük zarar limiti",
			Time: pt.Time, Value: cur.OpenBal - pt.Equity, Limit: dailyLimit,
			Detail: fmt.Sprintf("%s günü %.2f açıldı, net değer %.2f'ye indi (taban %.2f)",
				cur.Date, cur.OpenBal, pt.Equity, cur.OpenBal-dailyLimit),
		}
	}
	if p.MaxLossPct > 0 {
		floor := MaxFloor(p, peak)
		if pt.Equity < floor {
			return &Breach{
				Rule: "max_loss", Label: "Toplam zarar limiti",
				Time: pt.Time, Value: floor + maxLimit - pt.Equity, Limit: maxLimit,
				Detail: fmt.Sprintf("net değer %.2f, taban %.2f (%s)",
					pt.Equity, floor, modeLabel(p.MaxLossMode)),
			}
		}
	}
	return nil
}

// Funded is the account that follows the test p is, where its programme does not say:
// the same limits with nothing left to reach.
func (p Profile) Funded() Profile {
	p.Name += " · " + FundedPhase
	p.Phase, p.ID = FundedPhase, 0
	p.ProfitTargetPct, p.MinTradingDays, p.MinProfitableDays, p.BestDaySharePct = 0, 0, 0, 0
	return p
}

// MaxFloor is the equity below which the overall limit closes the account,
// given the highest balance (or equity, for a live trail) the account reached.
//
// A static limit hangs from the deposit. A trailing one hangs from the peak and
// only ever rises; with TrailStopsAtInitial it rises no further than the
// deposit itself. It used to cap the peak at the deposit instead, which left
// the floor at deposit minus limit for good — a trailing rule that never
// trailed, and an account the firm had already closed reported as alive.
func MaxFloor(p Profile, peak float64) float64 {
	if p.MaxLossPct == 0 {
		return math.Inf(-1)
	}
	limit := p.InitialBalance * p.MaxLossPct / 100
	if p.MaxLossMode == Static || p.MaxLossMode == "" {
		return p.InitialBalance - limit
	}
	floor := math.Max(peak, p.InitialBalance) - limit
	if p.TrailStopsAtInitial {
		floor = math.Min(floor, p.InitialBalance)
	}
	return floor
}

func closeDay(d *Day, p Profile) {
	d.PnL = d.CloseBal - d.OpenBal
	threshold := p.InitialBalance * p.ProfitableDayPct / 100
	d.Profitable = d.PnL > 0 && d.PnL >= threshold
}

func objectives(p Profile, rep *Report, bestDay, positiveTotal, floor float64) []Objective {
	var out []Objective
	add := func(o Objective) { out = append(out, o) }

	if p.ProfitTargetPct > 0 {
		target := p.InitialBalance * (1 + p.ProfitTargetPct/100)
		gain := (rep.FinalBal/p.InitialBalance - 1) * 100
		add(Objective{
			Key: "profit_target", Label: "Kâr hedefi",
			Value: gain, Limit: p.ProfitTargetPct, OK: rep.FinalBal >= target,
			Detail: fmt.Sprintf("bakiye %.2f / hedef %.2f", rep.FinalBal, target),
		})
	}
	if p.DailyLossPct > 0 {
		loss, limit := worstDayLoss(p, rep.Days)
		ok := rep.Breach == nil || rep.Breach.Rule != "daily_loss"
		detail := fmt.Sprintf("%%%.2f, sıfırlama %02d:%02d %s", p.DailyLossPct, p.ResetHour, p.ResetMinute, zoneName(p))
		if p.DailyPauses {
			ok = loss <= limit
			detail += "; aşılan gün işlem durur, hesap kapanmaz"
		}
		add(Objective{
			Key: "daily_loss", Label: "Günlük zarar limiti", Hard: !p.DailyPauses,
			Value: loss, Limit: limit, OK: ok, Detail: detail,
		})
	}
	if p.MaxLossPct > 0 {
		ok := rep.Breach == nil || rep.Breach.Rule != "max_loss"
		add(Objective{
			Key: "max_loss", Label: "Toplam zarar limiti", Hard: true,
			Value: math.Max(rep.worstMaxLoss, 0), Limit: p.InitialBalance * p.MaxLossPct / 100, OK: ok,
			Detail: fmt.Sprintf("%s, güncel taban %.2f", modeLabel(p.MaxLossMode), floor),
		})
	}
	if p.MinTradingDays > 0 {
		add(Objective{
			Key: "min_trading_days", Label: "Asgari işlem günü", Hard: true,
			Value: float64(rep.TradingDays), Limit: float64(p.MinTradingDays),
			OK:     rep.TradingDays >= p.MinTradingDays,
			Detail: "pozisyon açılan gün sayısı",
		})
	}
	if p.MinProfitableDays > 0 {
		add(Objective{
			Key: "min_profitable_days", Label: "Asgari kârlı gün", Hard: true,
			Value: float64(rep.ProfitableDays), Limit: float64(p.MinProfitableDays),
			OK:     rep.ProfitableDays >= p.MinProfitableDays,
			Detail: fmt.Sprintf("gün başına en az %%%.2f kazanç", p.ProfitableDayPct),
		})
	}
	if p.BestDaySharePct > 0 {
		share := 0.0
		if positiveTotal > 0 {
			share = bestDay / positiveTotal * 100
		}
		add(Objective{
			Key: "consistency", Label: "Tutarlılık (en iyi gün payı)",
			Value: share, Limit: p.BestDaySharePct, OK: positiveTotal == 0 || share <= p.BestDaySharePct,
			Detail: "ihlal değil; sağlanana kadar ödeme bekler",
		})
	}
	return out
}

// worstDayLoss is the day that came nearest its limit: what it lost and what
// it was allowed to, which differ by day when the limit follows the balance.
func worstDayLoss(p Profile, days []Day) (loss, limit float64) {
	limit = p.DailyLimit(p.InitialBalance)
	for _, d := range days {
		l, lim := d.OpenBal-d.LowEquity, p.DailyLimit(d.OpenBal)
		if l > 0 && l*limit > loss*lim {
			loss, limit = l, lim
		}
	}
	return loss, limit
}

// DailyLimit is what a day that opened at open may lose.
func (p *Profile) DailyLimit(open float64) float64 {
	if p.DailyOfDayStart {
		return open * p.DailyLossPct / 100
	}
	return p.InitialBalance * p.DailyLossPct / 100
}

func modeLabel(m DrawdownMode) string {
	switch m {
	case TrailingEOD:
		return "gün sonu takipli"
	case TrailingBalance:
		return "bakiye takipli"
	case TrailingLive:
		return "anlık takipli"
	default:
		return "statik"
	}
}

func zoneName(p Profile) string {
	if p.ResetZone == "" {
		return "UTC"
	}
	return p.ResetZone
}

// dayKey names the prop day a moment belongs to. A reset after midnight means
// the firm's day runs ahead of the calendar's, so it is subtracted before the
// date is read off.
func (p *Profile) dayKey(t time.Time, loc *time.Location) string {
	local := t.In(loc).Add(-time.Duration(p.ResetHour)*time.Hour - time.Duration(p.ResetMinute)*time.Minute)
	return local.Format("2006-01-02")
}
