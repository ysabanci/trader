package prop

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"
)

// Every row of payouts.txt reads at every size of its programme, names one that is
// offered and says where it was read; and every programme offered has one.
func TestPayoutsAreWhole(t *testing.T) {
	offered := map[string][]string{}
	for _, p := range Presets() {
		offered[p.Firm] = append(offered[p.Firm], p.Program)
		last := p.Phases[len(p.Phases)-1]
		if last.Name != FundedPhase || p.Payout == nil || last.ProfitTargetPct != 0 {
			t.Errorf("%s %s: fonlanmış aşaması eksik", p.Firm, p.Program)
		}
		for _, s := range p.Sizes {
			got := PayoutOf(p.Firm, p.Program, s.InitialBalance)
			if mode := p.At(len(p.Phases)-1, s.InitialBalance).MaxLossMode; (got.Floor == FloorDown || got.Floor == FloorReset) && mode != TrailingEOD && mode != TrailingLive && mode != TrailingBalance {
				t.Errorf("%s %s: sabit tabanı ödeme oynatmaz", p.Firm, p.Program)
			}
			if got.SharePct < 50 || got.SharePct > 100 || got.Source == "" {
				t.Errorf("%s %s: %+v", p.Firm, p.Program, got)
			}
			for _, a := range []*Ask{&got.Ask, got.First} {
				if a == nil {
					continue
				}
				if room := s.InitialBalance * 0.1; a.Min > room || a.MinNet > room || a.Buffer > room || a.Profit > room || a.Max > 0 && a.Max < a.Min {
					t.Errorf("%s %s %v: %+v", p.Firm, p.Program, s.InitialBalance, *a)
				}
				if a.BestPct > 0 && a.BestPct < 15 || a.PartPct > 0 && a.PartPct != 50 {
					t.Errorf("%s %s: %+v", p.Firm, p.Program, *a)
				}
			}
		}
	}
	for firm, rows := range payoutRows {
		if offered[firm] == nil {
			t.Errorf("%s satışta değil", firm)
		}
		seen := map[string]bool{}
		for _, r := range rows {
			if !strings.HasPrefix(r.source, "https://") {
				t.Errorf("%s: kaynak yok", firm)
			}
			for _, name := range r.programs {
				if seen[name] || name != "*" && !slices.Contains(offered[firm], name) {
					t.Errorf("%s %q: iki kez ya da hiç", firm, name)
				}
				seen[name] = true
			}
			for _, size := range []float64{5000, 50000, 200000} {
				if _, err := r.at(size); err != nil {
					t.Errorf("%s: %v", firm, err)
				}
			}
		}
	}
}

func TestPayoutsAsTheFirmsHaveThem(t *testing.T) {
	top := PayoutOf("Topstep", "Trading Combine", 100000)
	if top.SharePct != 90 || top.Won != 5 || top.WonMin != 150 || top.PartPct != 50 || top.Max != 3000 || top.Min != 125 || top.Floor != FloorStart || top.FloorAt != 100000 {
		t.Errorf("Topstep: %+v", top)
	}
	if p := PayoutOf("MyFundedFutures", "Pro", 50000); p.Buffer != 2100 || p.FloorAt != 50100 || p.Days != 14 {
		t.Errorf("MyFundedFutures: %+v", p)
	}
	if p := PayoutOf("Goat Funded Trader", "1 Step", 200000); p.First == nil || p.First.Max != 10000 || p.Firsts != 2 || p.Max != 0 || p.Won != 4 || p.WonMin != 1000 {
		t.Errorf("Goat: %+v %+v", p, p.First)
	}
	if p := PayoutOf("FundedNext", "Stellar Lite", 5000); !p.Weekdays || p.Days != 10 || p.RefundOn != 3 {
		t.Errorf("FundedNext: %+v", p)
	}
	if p := PayoutOf("Nordic Funder", "One-Step", 5000); p.First == nil || p.First.Days != 0 || p.Days != 14 {
		t.Errorf("Nordic: %+v", p)
	}
	if p := PayoutOf("Kendi kurallarım", "", 5000); p.SharePct != 80 || !p.Assumed || p.Days != 0 {
		t.Errorf("elle yazılan kurallar: %+v", p)
	}
}

func TestSplit(t *testing.T) {
	for _, c := range []struct {
		firm, program       string
		amount, taken       float64
		nth                 int
		pays, cost, needNet float64
	}{
		{"Breakout", "1-Step Turbo", 450, 0, 1, 360, 0, 62.5},              // 80%, at least 50 after it
		{"TradeDay", "Intraday", 5000, 0, 1, 2800, 0, 0},                   // 4,000 at 50%, 1,000 at 80%
		{"TradeDay", "Intraday", 1000, 3500, 2, 650, 0, 0},                 // 500 of each
		{"Funding Traders", "2-Step Swing", 1000, 0, 1, 700, 0, 0},         // 70, 80, then 90%
		{"Funding Traders", "2-Step Swing", 1000, 3000, 4, 900, 0, 0},      //
		{"AquaFunded", "Two Step Elite", 1000, 0, 1, 873, 27, 0},           // 90% less 3%
		{"Lark Funding", "1-Step", 30, 0, 1, 0, 24, 0},                     // the fee takes all of it
		{"BEM Funding", "One", 1000, 0, 1, 784, 16, 191.33},                // 150 net of 80% and 2%
		{"Funded Trader Markets", "1-Step Nitro", 100, 0, 1, 88.2, 1.8, 0}, //
	} {
		p := PayoutOf(c.firm, c.program, 100000)
		if pays, cost := p.Split(c.amount, c.taken, c.nth); pays != c.pays || cost != c.cost {
			t.Errorf("%s %s, %v: %v ve %v; %v ve %v olmalıydı", c.firm, c.program, c.amount, pays, cost, c.pays, c.cost)
		}
		if c.needNet > 0 {
			gross := p.gross(p.MinNet, c.taken, c.nth)
			if pays, _ := p.Split(gross, c.taken, c.nth); gross != c.needNet || pays < p.MinNet {
				t.Errorf("%s: en az %v, eline %v; %v olmalıydı", c.firm, gross, pays, c.needNet)
			}
		}
	}
}

func TestDue(t *testing.T) {
	day := func(d, hour int) time.Time { return time.Date(2027, 1, d, hour, 0, 0, 0, time.UTC) }
	rules := func(firm, program string, size float64) (Profile, Payout) {
		p := preset(t, firm, program, 0, size)
		p.ProfitTargetPct = 0
		return p, PayoutOf(firm, program, size)
	}
	due := func(firm, program string, size, balance, floor float64, made map[int]float64, paid []Paid, now time.Time) Due {
		t.Helper()
		p, pay := rules(firm, program, size)
		var booked []Booked
		var entries []time.Time
		for d, v := range made {
			entries = append(entries, day(d, 10))
			booked = append(booked, Booked{day(d, 11), v})
		}
		got, err := pay.Due(&p, balance, floor, booked, entries, paid, day(1, 9), now)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	miss := func(what string, got Due, want ...string) {
		t.Helper()
		if !slices.Equal(got.Missing, want) {
			t.Errorf("%s: eksik %v, %v olmalıydı (%+v)", what, got.Missing, want, got)
		}
	}

	// Breakout pays at any time, from 50 dollars after the split.
	got := due("Breakout", "1-Step Turbo", 5000, 5450, 4850, map[int]float64{4: 450}, nil, day(4, 12))
	if miss("Breakout", got); got.Most != 450 || got.Pays != 360 || got.Least != 62.5 || got.From != nil || got.Nth != 1 {
		t.Errorf("Breakout: %+v", got)
	}
	miss("Breakout, az kâr", due("Breakout", "1-Step Turbo", 5000, 5060, 4850, map[int]float64{4: 60}, nil, day(4, 12)), NeedProfit)
	miss("Breakout, zarar", due("Breakout", "1-Step Turbo", 5000, 4900, 4850, map[int]float64{4: -100}, nil, day(4, 12)), NeedProfit)

	// FTMO counts fourteen days from the first trade, then from the payout.
	got = due("FTMO", "2-Step", 10000, 10300, 9000, map[int]float64{3: 300}, nil, day(10, 12))
	if miss("FTMO", got, NeedDays); got.From == nil || !got.From.Equal(day(17, 10)) {
		t.Errorf("FTMO: %+v", got)
	}
	miss("FTMO, işlem yok", due("FTMO", "2-Step", 10000, 10000, 9000, nil, nil, day(10, 12)), NeedTrade, NeedProfit)
	got = due("FTMO", "2-Step", 10000, 10100, 9000, map[int]float64{3: 300, 20: 100}, []Paid{{day(18, 9), 300}}, day(25, 12))
	if miss("FTMO, ikinci", got, NeedDays); got.Nth != 2 || !got.From.Equal(time.Date(2027, 2, 1, 9, 0, 0, 0, time.UTC)) || got.Made != 100 {
		t.Errorf("FTMO, ikinci: %+v", got)
	}

	// Five business days from Monday the 4th end on Monday the 11th.
	if got = due("FundedNext", "Stellar 1-Step", 15000, 15400, 14100, map[int]float64{4: 400}, nil, day(9, 12)); !got.From.Equal(day(11, 10)) {
		t.Errorf("iş günü: %v", got.From)
	}

	// The best day is weighed against the net profit, for FTMO against the winning days'.
	days := map[int]float64{4: 500, 5: -300, 6: 500}
	got = due("Alpha Capital", "One 10%", 10000, 10700, 9400, days, nil, day(8, 12))
	if miss("Alpha", got, NeedBest); math.Abs(got.BestDayPct-500.0/700*100) > 1e-9 {
		t.Errorf("Alpha: %v", got.BestDayPct)
	}
	if got = due("FTMO", "1-Step", 10000, 10700, 9000, days, nil, day(28, 12)); got.BestDayPct != 50 || len(got.Missing) > 0 {
		t.Errorf("FTMO 1-Step: %+v", got)
	}

	// Topstep gives half of it, up to the cap, after five days of 150 dollars.
	five := map[int]float64{4: 200, 5: 200, 6: 150, 7: 100, 8: 200, 11: 200}
	got = due("Topstep", "Trading Combine", 50000, 51050, 50000, five, nil, day(12, 12))
	if miss("Topstep", got); got.DaysWon != 5 || got.Most != 525 || got.Need != 250 {
		t.Errorf("Topstep: %+v", got)
	}
	// A floor that has risen keeps some of the profit out of reach.
	if got = due("QT Funded", "QT One", 10000, 11000, 10400, map[int]float64{4: 250, 5: 250, 6: 250, 7: 250}, nil, day(12, 12)); got.Most != 600 || len(got.Missing) > 0 {
		t.Errorf("QT: %+v", got)
	}
	miss("tabana yakın", due("Breakout", "1-Step Turbo", 5000, 5450, 5400, map[int]float64{4: 450}, nil, day(4, 12)), NeedRoom)
	// MyFundedFutures' buffer stays, and the days before a payout count no more.
	got = due("MyFundedFutures", "Pro", 50000, 54000, 50000, map[int]float64{4: 2000, 5: 2000}, nil, day(20, 12))
	if miss("MFF", got); got.Most != 1900 || got.Need != 3100 || got.Pays != 1520 {
		t.Errorf("MFF: %+v", got)
	}
	got = due("Goat Funded Trader", "1 Step", 10000, 10100, 9400, map[int]float64{4: 100, 5: 100, 6: 100, 7: 100, 20: 100}, []Paid{{day(19, 9), 400}}, day(21, 12))
	if miss("Goat", got, NeedDays, NeedWon); got.DaysWon != 1 || got.Max != 600 {
		t.Errorf("Goat: %+v", got)
	}
}
