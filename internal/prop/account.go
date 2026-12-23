package prop

import (
	"errors"
	"math"
	"time"
)

// DayOf names the prop day t falls in, when that day began and when the next
// one begins — on the firm's clock, at its reset hour, across clock changes.
func (p *Profile) DayOf(t time.Time) (key string, start, next time.Time, err error) {
	loc, err := p.location()
	if err != nil {
		return "", time.Time{}, time.Time{}, err
	}
	local := t.In(loc)
	start = time.Date(local.Year(), local.Month(), local.Day(), p.ResetHour, p.ResetMinute, 0, 0, loc)
	if start.After(local) {
		start = time.Date(local.Year(), local.Month(), local.Day()-1, p.ResetHour, p.ResetMinute, 0, 0, loc)
	}
	next = time.Date(start.Year(), start.Month(), start.Day()+1, p.ResetHour, p.ResetMinute, 0, 0, loc)
	// The key is read off the reset itself rather than by shifting t back by
	// the reset hour, which lands an hour out on the days the clock changes.
	return start.Format("2006-01-02"), start.UTC(), next.UTC(), nil
}

// Account is a live prop account as far as the terminal can know it without a
// broker connection: the rules it is held to, and the last balance its owner
// read off the platform. Everything else is derived from that anchor and the
// trades journalled after it.
type Account struct {
	ProfileID int64 `json:"profileId"`
	// Balance and BalanceAt are the anchor: what the platform showed, and
	// when it was typed in. Trades closed before BalanceAt are already in it.
	Balance   float64   `json:"balance"`
	BalanceAt time.Time `json:"balanceAt"`
	// DayKey and DayStart are the balance the current prop day opened with,
	// which the daily limit is measured from.
	DayKey   string  `json:"dayKey"`
	DayStart float64 `json:"dayStart"`
	// Peak is what a trailing floor hangs from: the highest end-of-day balance
	// (or, for a live or a balance trail, the highest balance seen).
	Peak float64 `json:"peak"`
}

// Booked is a closed trade's effect on the balance.
type Booked struct {
	Exit time.Time
	PnL  float64
}

// Standing is where an account is right now against its rules. Equity is
// not here: it moves with every tick, and the page adds the open positions to
// Balance itself.
type Standing struct {
	DayKey    string    `json:"dayKey"`
	DayStart  float64   `json:"dayStart"`
	DayBegan  time.Time `json:"dayBegan"`
	NextReset time.Time `json:"nextReset"`

	Balance float64 `json:"balance"`
	// SinceAnchor is the P&L of the trades booked on top of the anchor, and
	// Booked how many there were.
	SinceAnchor float64 `json:"sinceAnchor"`
	Booked      int     `json:"booked"`
	// Today is the P&L of trades closed in the current prop day.
	Today float64 `json:"today"`

	// Floors are nil when the profile sets no such limit.
	DailyLimit float64  `json:"dailyLimit"`
	DailyFloor *float64 `json:"dailyFloor"`
	MaxLimit   float64  `json:"maxLimit"`
	MaxFloor   *float64 `json:"maxFloor"`
	Peak       float64  `json:"peak"`
	Target     *float64 `json:"target"`
}

// Stand brings an account up to now: it books the trades closed since the
// anchor, opens a new prop day when the firm's reset has passed — the new
// day's opening balance is the balance at that instant, and an end-of-day
// trail moves up to it — and says where the account stands. The returned
// Account carries those advances and is what should be stored.
func Stand(p Profile, acct Account, booked []Booked, now time.Time) (Account, Standing, error) {
	if err := p.Validate(); err != nil {
		return acct, Standing{}, err
	}
	if acct.Balance <= 0 {
		return acct, Standing{}, errors.New("bakiye girilmemiş")
	}
	key, began, next, err := p.DayOf(now)
	if err != nil {
		return acct, Standing{}, err
	}
	st := Standing{DayKey: key, DayBegan: began, NextReset: next}

	balanceAt := func(t time.Time) float64 {
		b := acct.Balance
		for _, x := range booked {
			if x.Exit.After(acct.BalanceAt) && !x.Exit.After(t) {
				b += x.PnL
			}
		}
		return b
	}
	for _, x := range booked {
		if x.Exit.After(acct.BalanceAt) && !x.Exit.After(now) {
			st.SinceAnchor += x.PnL
			st.Booked++
		}
		if x.Exit.After(began) && !x.Exit.After(now) {
			st.Today += x.PnL
		}
	}
	st.Balance = acct.Balance + st.SinceAnchor

	if acct.DayKey != key {
		// The day turned over since the account was last looked at. Its
		// opening balance is the balance at the reset; an anchor typed after
		// the reset already is today's figure.
		open := acct.Balance
		if acct.BalanceAt.Before(began) {
			open = balanceAt(began)
		}
		acct.DayKey, acct.DayStart = key, open
		if p.MaxLossMode == TrailingEOD {
			acct.Peak = math.Max(acct.Peak, open)
		}
	}
	if p.MaxLossMode == TrailingLive || p.MaxLossMode == TrailingBalance {
		acct.Peak = math.Max(acct.Peak, st.Balance)
	}
	acct.Peak = math.Max(acct.Peak, p.InitialBalance)
	st.DayStart, st.Peak = acct.DayStart, acct.Peak

	if p.DailyLossPct > 0 {
		st.DailyLimit = p.DailyLimit(acct.DayStart)
		f := acct.DayStart - st.DailyLimit
		st.DailyFloor = &f
	}
	if p.MaxLossPct > 0 {
		st.MaxLimit = p.InitialBalance * p.MaxLossPct / 100
		f := MaxFloor(p, acct.Peak)
		st.MaxFloor = &f
	}
	if p.ProfitTargetPct > 0 {
		t := p.InitialBalance + p.InitialBalance*p.ProfitTargetPct/100
		st.Target = &t
	}
	return acct, st, nil
}

// Anchor records a balance read off the platform. A balance typed for the
// first time, or on a new day, or for another profile, opens the day with it
// unless the opening balance is given; within the same day the day's opening
// balance stays where it was. peak, when positive, is taken as stated — the
// only way to start tracking an account whose trail already moved.
func Anchor(p Profile, prev *Account, balance, dayStart, peak float64, now time.Time) (Account, error) {
	if balance <= 0 {
		return Account{}, errors.New("bakiye pozitif olmalı")
	}
	if dayStart < 0 || peak < 0 {
		return Account{}, errors.New("gün başı bakiyesi ve zirve negatif olamaz")
	}
	key, _, _, err := p.DayOf(now)
	if err != nil {
		return Account{}, err
	}
	fresh := prev == nil || prev.ProfileID != p.ID
	a := Account{ProfileID: p.ID, Balance: balance, BalanceAt: now.UTC()}
	switch {
	case dayStart > 0:
		a.DayKey, a.DayStart = key, dayStart
	case fresh || prev.DayKey != key:
		a.DayKey, a.DayStart = key, balance
	default:
		a.DayKey, a.DayStart = prev.DayKey, prev.DayStart
	}
	switch {
	case peak > 0:
		a.Peak = peak
	case fresh:
		a.Peak = math.Max(p.InitialBalance, balance)
	default:
		a.Peak = prev.Peak
		if p.MaxLossMode == TrailingLive || p.MaxLossMode == TrailingBalance {
			a.Peak = math.Max(a.Peak, balance)
		}
	}
	return a, nil
}
