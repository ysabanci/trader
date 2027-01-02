package prop

import (
	_ "embed"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Payout is how a funded account pays its trader: whose the profit is, and what has
// to have happened before some of it can be asked for. Its amounts are in money, for
// the one size it was made for.
type Payout struct {
	// SharePct is the trader's part of the profit. Steps are the shares of the first
	// payouts where they are others, one each, and Until the account's first profit
	// that is shared at UntilPct.
	SharePct float64   `json:"sharePct"`
	Steps    []float64 `json:"steps,omitempty"`
	Until    float64   `json:"until,omitempty"`
	UntilPct float64   `json:"untilPct,omitempty"`
	// CostPct and Cost are taken off the trader's part for sending it.
	CostPct float64 `json:"costPct,omitempty"`
	Cost    float64 `json:"cost,omitempty"`

	// Ask is what every payout waits for; First is what the first one does, or the
	// first Firsts of them, where that is something else.
	Ask
	First  *Ask `json:"first,omitempty"`
	Firsts int  `json:"firsts,omitempty"`

	// RefundOn is the payout the evaluation's fee comes back with, 0 for none, and
	// Refund that fee at its list price.
	RefundOn       int     `json:"refundOn,omitempty"`
	Refund         float64 `json:"refund,omitempty"`
	RefundCurrency string  `json:"refundCurrency,omitempty"`

	// Floor is what a payout does to the overall floor (FloorStart…); "" leaves it
	// where it is. FloorAt is the balance it then stands at, for FloorStart.
	Floor   string  `json:"floor,omitempty"`
	FloorAt float64 `json:"floorAt,omitempty"`

	// Note is what the terms leave out, Source the page they are from and Read when.
	Note   string `json:"note,omitempty"`
	Source string `json:"source,omitempty"`
	Read   string `json:"read,omitempty"`
	// Secondhand says the firm's own pages could not be read and others' were. Assumed
	// says the share is stated nowhere, and the usual one stands for it.
	Secondhand bool `json:"secondhand,omitempty"`
	Assumed    bool `json:"assumed,omitempty"`
}

// What a payout does to the overall floor.
const (
	FloorStart = "start" // it goes to the deposit, or a little above, and stays there
	FloorDown  = "down"  // it falls by as much as was taken
	FloorReset = "reset" // it is measured anew from what is left
)

// Ask is what one payout waits for, and how much it can be.
type Ask struct {
	// Days must have passed since the last payout, the first time since the first
	// trade: business days with Weekdays, since the account was opened with FromStart,
	// and with FromTrade since the first trade after a payout. 0 is at any time.
	Days      int  `json:"days,omitempty"`
	Weekdays  bool `json:"weekdays,omitempty"`
	FromStart bool `json:"fromStart,omitempty"`
	FromTrade bool `json:"fromTrade,omitempty"`
	// Traded and Won count days since the last payout: dealt on, and that made WonMin.
	Traded int     `json:"traded,omitempty"`
	Won    int     `json:"won,omitempty"`
	WonMin float64 `json:"wonMin,omitempty"`
	// Profit is what the account must stand above its deposit.
	Profit float64 `json:"profit,omitempty"`
	// BestPct is the most a single day may have made of the net profit since the last
	// payout, or with BestOfWins of what the winning days made.
	BestPct    float64 `json:"bestPct,omitempty"`
	BestOfWins bool    `json:"bestOfWins,omitempty"`
	// Buffer is profit that stays in the account, PartPct the share of the rest that
	// can be asked for where that is not all of it.
	Buffer  float64 `json:"buffer,omitempty"`
	PartPct float64 `json:"partPct,omitempty"`
	// Min is the least a payout can be, MinNet the least of it that reaches the trader,
	// and Max the most it can be, 0 where there is none.
	Min    float64 `json:"min,omitempty"`
	MinNet float64 `json:"minNet,omitempty"`
	Max    float64 `json:"max,omitempty"`
}

// payoutsRead is the day the rules were read.
const payoutsRead = "2027-01-02"

//go:embed payouts.txt
var payoutsText string

// payoutRow is the terms of some of a firm's programmes, as payouts.txt has them.
type payoutRow struct {
	programs     []string
	terms        string
	source, note string
}

var payoutRows = readPayouts(payoutsText)

func readPayouts(text string) map[string][]payoutRow {
	out, firm, source := map[string][]payoutRow{}, "", ""
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		rows := out[firm]
		switch {
		case strings.HasPrefix(line, "## "):
			firm, source = line[3:], ""
		case line == "" || line[0] == '#':
		case strings.HasPrefix(line, "https://"):
			source = line
		case line[0] == '>':
			rows[len(rows)-1].note = strings.TrimSpace(line[1:])
		default:
			names, terms, _ := strings.Cut(line, ": ")
			out[firm] = append(rows, payoutRow{programs: strings.Split(names, ", "), terms: terms, source: source})
		}
	}
	return out
}

// usualShare is what most firms give, where one does not say.
const usualShare = 80

// PayoutOf is how a programme's funded account of this size pays. Rules typed by hand,
// and a firm nothing was read of, get the usual share with nothing to wait for.
func PayoutOf(firm, program string, size float64) Payout {
	for _, r := range payoutRows[firm] {
		if slices.Contains(r.programs, program) || r.programs[0] == "*" {
			if p, err := r.at(size); err == nil {
				return p
			}
		}
	}
	return Payout{SharePct: usualShare, Assumed: true}
}

// at reads the row's terms for one size.
func (r payoutRow) at(size float64) (Payout, error) {
	p := Payout{Source: r.source, Note: r.note, Read: payoutsRead}
	for term := range strings.SplitSeq(r.terms, ";") {
		word, rest, _ := strings.Cut(strings.TrimSpace(term), " ")
		var err error
		switch word {
		case "share":
			err = p.readShare(strings.Fields(rest))
		case "first:", "first":
			p.First = &Ask{}
			if word == "first" { // "first 2: …"
				var n string
				n, rest, _ = strings.Cut(rest, ":")
				p.Firsts, err = strconv.Atoi(n)
			}
			for part := range strings.SplitSeq(rest, ",") {
				if part = strings.TrimSpace(part); part != "" && err == nil {
					err = p.First.read(part, size)
				}
			}
		case "cost":
			if pct, ok := strings.CutSuffix(rest, "%"); ok {
				p.CostPct, err = strconv.ParseFloat(pct, 64)
			} else {
				p.Cost, err = strconv.ParseFloat(rest, 64)
			}
		case "refund":
			p.RefundOn, err = strconv.Atoi(rest)
		case "floor":
			p.Floor = rest
			if above, ok := strings.CutPrefix(rest, FloorStart); ok {
				p.Floor, p.FloorAt = FloorStart, size
				if above != "" {
					var v float64
					v, err = strconv.ParseFloat(above, 64)
					p.FloorAt += v
				}
			}
		case "secondhand":
			p.Secondhand = true
		case "assumed":
			p.Assumed = true
		default:
			err = p.Ask.read(strings.TrimSpace(term), size)
		}
		if err != nil {
			return p, fmt.Errorf("%q: %w", term, err)
		}
	}
	return p, nil
}

// readShare reads "80", "70 80 90" and "90 until 10000 then 80".
func (p *Payout) readShare(f []string) (err error) {
	var n []float64
	until := slices.Contains(f, "until")
	for _, s := range f {
		if s == "until" || s == "then" {
			continue
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return err
		}
		n = append(n, v)
	}
	switch {
	case until && len(n) == 3:
		p.UntilPct, p.Until, p.SharePct = n[0], n[1], n[2]
	case !until && len(n) > 0:
		p.Steps, p.SharePct = n[:len(n)-1], n[len(n)-1]
	default:
		return fmt.Errorf("pay okunamadı")
	}
	return nil
}

// read takes one term into a, for an account of this size.
func (a *Ask) read(term string, size float64) (err error) {
	word, rest, _ := strings.Cut(term, " ")
	f := strings.Fields(rest)
	if len(f) == 0 {
		return fmt.Errorf("eksik")
	}
	switch word {
	case "every":
		a.Days, err = strconv.Atoi(f[0])
		a.Weekdays = slices.Contains(f, "weekdays")
		a.FromStart, a.FromTrade = strings.HasSuffix(rest, "from start"), strings.HasSuffix(rest, "from trade")
	case "traded":
		a.Traded, err = strconv.Atoi(f[0])
	case "won": // "won 3 at 0.5%"
		if a.Won, err = strconv.Atoi(f[0]); err == nil && len(f) == 3 {
			a.WonMin, err = amount(f[2:], size)
		}
	case "profit":
		a.Profit, err = amount(f, size)
	case "best":
		a.BestPct, err = strconv.ParseFloat(strings.TrimSuffix(f[0], "%"), 64)
		a.BestOfWins = strings.HasSuffix(rest, "of wins")
	case "buffer":
		a.Buffer, err = amount(f, size)
	case "part":
		a.PartPct, err = strconv.ParseFloat(strings.TrimSuffix(f[0], "%"), 64)
	case "min":
		a.Min, err = amount(f, size)
	case "net":
		a.MinNet, err = amount(f, size)
	case "max":
		a.Max, err = amount(f, size)
	default:
		err = fmt.Errorf("bilinmeyen koşul")
	}
	return err
}

// amount is the least of the given ones: dollars, a share of the size, or what stands
// under this size (50K:2000), 0 when only others do.
func amount(f []string, size float64) (float64, error) {
	out := math.Inf(1)
	for _, s := range f {
		if of, v, ok := strings.Cut(s, ":"); ok {
			if of != sizeLabel(size) {
				continue
			}
			s = v
		}
		pct := strings.HasSuffix(s, "%")
		v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil {
			return 0, err
		}
		if pct {
			v = round(size * v / 100)
		}
		out = min(out, v)
	}
	if math.IsInf(out, 1) {
		return 0, nil
	}
	return out, nil
}

/* ── what is due ────────────────────────────────────────────────────────── */

// Paid is a payout that was taken: what left the account.
type Paid struct {
	At     time.Time
	Amount float64
}

// What a payout can still be waiting for (Due.Missing).
const (
	NeedTrade  = "trade"  // the days count from a trade, and there is none
	NeedDays   = "wait"   // they are not over
	NeedTraded = "traded" // days dealt on
	NeedWon    = "won"    // days that made enough
	NeedProfit = "profit" // the account has not made enough
	NeedRoom   = "room"   // it has, but too close above the floor it stands on
	NeedBest   = "best"   // one day made too much of it
)

// Due is where a funded account stands for its next payout.
type Due struct {
	// Nth is the payout it would be, the first being 1, and Ask what that one asks for.
	Nth int `json:"nth"`
	Ask
	// Made is the profit in the account and Need the least it has to be; Most is the
	// most of it that can be asked for and Least the least, both before the split.
	Made  float64 `json:"made"`
	Need  float64 `json:"need,omitempty"`
	Most  float64 `json:"most"`
	Least float64 `json:"least"`
	// Pays is what would reach the trader of the profit in the account now, were all of it
	// paid out but the buffer that stays.
	Pays float64 `json:"pays"`
	// From is when the days are over; nil where there are none, or they have not begun.
	From *time.Time `json:"from,omitempty"`
	// DaysTraded and DaysWon are what Traded and Won of the rule count, and BestDayPct
	// the best day's share, all since the last payout.
	DaysTraded int     `json:"daysTraded"`
	DaysWon    int     `json:"daysWon"`
	BestDayPct float64 `json:"bestDayPct"`
	// Missing is what it still waits for, empty when it can be asked for now.
	Missing []string `json:"missing,omitempty"`
}

// of is what the nth payout asks for.
func (p *Payout) of(nth int) Ask {
	if p.First != nil && nth <= max(p.Firsts, 1) {
		return *p.First
	}
	return p.Ask
}

// Split is what the trader gets of amount, asked for as the nth payout of an account
// that has paid taken out already, and what sending it costs of that.
func (p *Payout) Split(amount, taken float64, nth int) (pays, cost float64) {
	first := min(max(p.Until-taken, 0), amount)
	part := (first*p.UntilPct + (amount-first)*p.share(nth)) / 100
	cost = min(part*p.CostPct/100+p.Cost, part)
	return cents(part - cost), cents(cost)
}

func (p *Payout) share(nth int) float64 {
	if nth <= len(p.Steps) {
		return p.Steps[nth-1]
	}
	return p.SharePct
}

// gross is what has to leave the account for net to reach the trader.
func (p *Payout) gross(net, taken float64, nth int) float64 {
	pct := p.share(nth)
	if taken < p.Until {
		pct = p.UntilPct
	}
	return math.Ceil((net+p.Cost)/(pct/100*(1-p.CostPct/100))*100-1e-6) / 100
}

// Due weighs a funded account against what its next payout asks for. rules are the
// account's, balance what it holds, floor the equity its overall limit ends it at (0 for
// none), booked and entries its closed trades and when positions were opened, paid the
// payouts taken so far, oldest first, and opened when it began.
func (p *Payout) Due(rules *Profile, balance, floor float64, booked []Booked, entries []time.Time, paid []Paid, opened, now time.Time) (Due, error) {
	loc, err := rules.location()
	if err != nil {
		return Due{}, err
	}
	since, taken := opened, 0.0
	for _, x := range paid {
		since, taken = x.At, taken+x.Amount
	}
	ask := p.of(len(paid) + 1)
	out := Due{Nth: len(paid) + 1, Ask: ask, Made: cents(balance - rules.InitialBalance)}

	days, made := map[string]bool{}, map[string]float64{}
	first := time.Time{}
	for _, t := range entries {
		if t.Before(since) {
			continue
		}
		days[rules.dayKey(t, loc)] = true
		if first.IsZero() || t.Before(first) {
			first = t
		}
	}
	for _, b := range booked {
		if b.Exit.After(since) {
			made[rules.dayKey(b.Exit, loc)] += b.PnL
		}
	}
	out.DaysTraded = len(days)
	var best, won, net float64
	for _, v := range made {
		net += v
		if v > 0 {
			won, best = won+v, max(best, v)
			if v >= ask.WonMin-0.005 {
				out.DaysWon++
			}
		}
	}
	if !ask.BestOfWins {
		won = net
	}
	if best > 0 && won > 0 {
		out.BestDayPct = best / won * 100
	} else if best > 0 {
		out.BestDayPct = 100
	}

	out.Most = max(out.Made-ask.Buffer, 0)
	if ask.PartPct > 0 {
		out.Most = out.Most * ask.PartPct / 100
	}
	if ask.Max > 0 {
		out.Most = min(out.Most, ask.Max)
	}
	// What is taken must not put the account through the floor it stands on.
	if p.Floor == FloorStart {
		floor = p.FloorAt
	}
	if floor > 0 && (p.Floor == "" || p.Floor == FloorStart) {
		out.Most = min(out.Most, max(balance-floor, 0))
	}
	out.Most = math.Floor(out.Most*100+1e-6) / 100
	out.Least = ask.Min
	if ask.MinNet > 0 {
		out.Least = max(out.Least, p.gross(ask.MinNet, taken, out.Nth))
	}
	out.Pays, _ = p.Split(max(out.Made-ask.Buffer, 0), taken, out.Nth)
	out.Need = out.Least
	if ask.PartPct > 0 {
		out.Need = out.Need / ask.PartPct * 100
	}
	out.Need = cents(max(ask.Profit, ask.Buffer+out.Need))

	need := func(what string, missing bool) {
		if missing {
			out.Missing = append(out.Missing, what)
		}
	}
	if ask.Days > 0 {
		began := since
		if ask.FromTrade || len(paid) == 0 && !ask.FromStart {
			began = first
		}
		need(NeedTrade, began.IsZero())
		if !began.IsZero() {
			from := began.AddDate(0, 0, ask.Days)
			if ask.Weekdays {
				from = afterWeekdays(began, ask.Days)
			}
			from = from.UTC()
			out.From = &from
			need(NeedDays, now.Before(from))
		}
	}
	need(NeedTraded, out.DaysTraded < ask.Traded)
	need(NeedWon, out.DaysWon < ask.Won)
	poor := out.Made <= 0 || out.Made < out.Need-0.005
	need(NeedProfit, poor)
	need(NeedRoom, !poor && (out.Most <= 0 || out.Most < out.Least))
	need(NeedBest, ask.BestPct > 0 && out.BestDayPct > ask.BestPct)
	return out, nil
}

// afterWeekdays is t moved on by n days from Monday to Friday.
func afterWeekdays(t time.Time, n int) time.Time {
	for n > 0 {
		t = t.AddDate(0, 0, 1)
		if d := t.Weekday(); d != time.Saturday && d != time.Sunday {
			n--
		}
	}
	return t
}

func cents(v float64) float64 { return math.Round(v*100) / 100 }
