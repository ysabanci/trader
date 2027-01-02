package prop

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// PresetsRead is the day the firms' pages were read.
const PresetsRead = "2026-12-23"

// readAgain is the day a firm's pages were held to its programmes once more, for a
// change the daily reading had told of.
var readAgain = map[string]string{
	"Audacity Capital": "2027-01-02", "Blue Guardian": "2027-01-02", "City Traders Imperium": "2027-01-02", "FundedNext": "2027-01-02",
	"Goat Funded Trader": "2027-01-02", "MyFundedFutures": "2027-01-02", "The5ers": "2027-01-02", "ThinkCapital": "2027-01-02",
	"TradeDay": "2027-01-02", "WSFunded": "2027-01-02",
}

// Preset is one programme of a firm as its own site sold it on PresetsRead:
// the rules every account of it shares, its phases, and the sizes it comes in
// with what each costs.
//
// It fills an editable profile and is never judged against itself: firms
// change these numbers, and whatever a preset says, the account's own
// dashboard is the authority. The page lays a phase and a size over Rules
// (their JSON names are Profile's), as At does here.
type Preset struct {
	Firm    string `json:"firm"`
	Program string `json:"program"`
	// Market is what the firm's accounts trade: "forex" (and the CFDs beside
	// it), "crypto" or "futures".
	Market string `json:"market"`
	// Source is the page the numbers were read on.
	Source string `json:"source"`
	// Copied says the firm's site turns automated readers away, so the numbers
	// come from a search engine's copy of that page.
	Copied bool `json:"copied,omitempty"`
	// Read is the day they were read (PresetsRead, or a correction's).
	Read string `json:"read"`
	// Checked is the last day the firm's pages were seen to say the same, when
	// that is later; Changed says they no longer do and nobody has looked yet.
	// The propwatch package fills both.
	Checked string `json:"checked,omitempty"`
	Changed bool   `json:"changed,omitempty"`
	// AssumedReset says the firm does not state when its day turns, and a forex
	// server's midnight stands in for it.
	AssumedReset bool `json:"assumedReset,omitempty"`
	// FeeCurrency and Monthly say how the sizes' fees are charged. The fee is
	// the list price: most firms run a discount most of the time.
	FeeCurrency string `json:"feeCurrency"`
	Monthly     bool   `json:"monthly,omitempty"`
	// DayHigher says the day's limit hangs from the better of the balance and
	// the equity the day opened with. The panel, which knows no equity but the
	// one now, says so in the note; the demo, which does, goes by it.
	DayHigher bool `json:"dayHigher,omitempty"`
	// Costs is what the firm takes for dealing, nil where that is not known.
	Costs *Costs `json:"costs,omitempty"`
	// Swap is what it says of positions held overnight.
	Swap *SwapPolicy `json:"swap,omitempty"`
	// Markets is what its accounts can deal in, nil where the firm does not say.
	Markets *Markets `json:"markets,omitempty"`
	// Leverage is how many times its margin a position may be worth, nil where the firm
	// does not say.
	Leverage *Leverage `json:"leverage,omitempty"`
	// Payout is how its funded account pays, in the money of its first size; a demo's
	// is made for its own (PayoutOf).
	Payout *Payout `json:"payout,omitempty"`

	Rules  Profile `json:"rules"`
	Phases []Phase `json:"phases"`
	Sizes  []Size  `json:"sizes"`
}

// Phase is one stage of a programme: what passes it.
type Phase struct {
	Name              string  `json:"phase"`
	ProfitTargetPct   float64 `json:"profitTargetPct"`
	MinTradingDays    int     `json:"minTradingDays"`
	MinProfitableDays int     `json:"minProfitableDays"`
	// What follows is the phase's own where the firm sets something else for it than
	// for the rest; left empty, the size's or the programme's holds.
	DailyLossPct    float64      `json:"dailyLossPct,omitempty"`
	DailyPauses     bool         `json:"dailyPauses,omitempty"`
	MaxLossPct      float64      `json:"maxLossPct,omitempty"`
	MaxLossMode     DrawdownMode `json:"maxLossMode,omitempty"`
	BestDaySharePct *float64     `json:"bestDaySharePct,omitempty"`
}

// Size is one account size. Its limits are the programme's unless the firm
// sets others for it. A Fee of 0 is one the firm shows only at its checkout.
type Size struct {
	InitialBalance float64 `json:"initialBalance"`
	Fee            float64 `json:"fee"`
	DailyLossPct   float64 `json:"dailyLossPct"`
	MaxLossPct     float64 `json:"maxLossPct"`
}

// At is the profile of one phase at one size.
func (p Preset) At(phase int, balance float64) Profile {
	out, ph := p.Rules, p.Phases[phase]
	out.ProfitTargetPct, out.MinTradingDays, out.MinProfitableDays = ph.ProfitTargetPct, ph.MinTradingDays, ph.MinProfitableDays
	out.InitialBalance, out.Phase = balance, ph.Name
	for _, s := range p.Sizes {
		if s.InitialBalance == balance {
			out.DailyLossPct, out.MaxLossPct = s.DailyLossPct, s.MaxLossPct
		}
	}
	if ph.DailyLossPct > 0 {
		out.DailyLossPct = ph.DailyLossPct
	}
	if ph.MaxLossPct > 0 {
		out.MaxLossPct = ph.MaxLossPct
	}
	if ph.MaxLossMode != "" {
		out.MaxLossMode = ph.MaxLossMode
	}
	if ph.BestDaySharePct != nil {
		out.BestDaySharePct = *ph.BestDaySharePct
	}
	out.DailyPauses = out.DailyPauses || ph.DailyPauses
	out.Name = fmt.Sprintf("%s %s %s", p.Firm, p.Program, sizeLabel(balance))
	// The one test there is goes by the programme's name; so does an account with none.
	if tests := len(p.Phases) - 1; tests > 1 || tests == 1 && phase == tests {
		out.Name += " · " + ph.Name
	}
	return out
}

func sizeLabel(balance float64) string {
	return strconv.FormatFloat(balance/1000, 'f', -1, 64) + "K"
}

// The day's turn, as the firms state it. A forex server's midnight (GMT+2 in
// winter, GMT+3 in summer) is five in the afternoon in New York all year.
func reset(p Profile, hour, minute int, zone string) Profile {
	p.ResetHour, p.ResetMinute, p.ResetZone = hour, minute, zone
	return p
}

func server(p Profile) Profile { return reset(p, 17, 0, "America/New_York") }

// fees pairs sizes in thousands with their fees, at the programme's limits.
func fees(r Profile, pairs ...float64) []Size {
	out := make([]Size, 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, Size{InitialBalance: pairs[i] * 1000, Fee: pairs[i+1], DailyLossPct: r.DailyLossPct, MaxLossPct: r.MaxLossPct})
	}
	return out
}

// unpriced is the sizes of a firm that shows its fees only at the checkout.
func unpriced(r Profile, sizes ...float64) []Size {
	var pairs []float64
	for _, s := range sizes {
		pairs = append(pairs, s, 0)
	}
	return fees(r, pairs...)
}

// steps is a two-phase evaluation.
func steps(first, second float64, days, profitable int) []Phase {
	return []Phase{
		{Name: "Faz 1", ProfitTargetPct: first, MinTradingDays: days, MinProfitableDays: profitable},
		{Name: "Faz 2", ProfitTargetPct: second, MinTradingDays: days, MinProfitableDays: profitable},
	}
}

func three(first, second, third float64, days int) []Phase {
	return append(steps(first, second, days, 0), Phase{Name: "Faz 3", ProfitTargetPct: third, MinTradingDays: days})
}

func one(target float64, days, profitable int) []Phase {
	return []Phase{{Name: "Değerlendirme", ProfitTargetPct: target, MinTradingDays: days, MinProfitableDays: profitable}}
}

// FundedPhase names the stage after a firm's last test, and every programme ends in it:
// the limits stay and the target goes.
const FundedPhase = "Fonlanmış"

// Funded is phases with the account that follows the tests, own where they have none.
func Funded(phases []Phase, own Phase) []Phase {
	if n := len(phases); n > 0 && phases[n-1].Name == FundedPhase {
		return phases
	}
	return append(slices.Clip(phases), own)
}

// higher is said where the day's limit hangs from the better of two numbers, and
// dayEquity where it hangs from what the account was worth with its open positions.
const (
	higher    = "Günlük limit gün başındaki bakiyenin ya da net değerin yükseğinden ölçülür; gece açık kârla girdiysen gerçek taban daha yukarıdadır."
	dayEquity = "Günlük limit gün sonu net değerinden ölçülür."
)

// book collects the programmes; market is what the firms being added trade.
type book struct {
	market string
	out    []Preset
}

func (b *book) add(firm string, list ...Preset) {
	for _, p := range list {
		p.Firm, p.Read, p.Market, p.Rules.Firm, p.Rules.Program, p.Rules.Currency = firm, cmp.Or(readAgain[firm], PresetsRead), b.market, firm, p.Program, "USD"
		if p.Rules.MaxLossMode == "" {
			p.Rules.MaxLossMode = Static
		}
		if p.FeeCurrency == "" {
			p.FeeCurrency = "USD"
		}
		p.Costs, p.DayHigher = costsOf(firm, p.Program), strings.Contains(p.Rules.Note, higher)
		p.Markets, p.Swap, p.Leverage = markets[firm], SwapPolicyOf(firm), LeverageOf(firm, p.Program)
		p.Phases = Funded(p.Phases, Phase{Name: FundedPhase})
		// What a day may make of the profit holds up a payout there, not a pass.
		pays := PayoutOf(firm, p.Program, p.Sizes[0].InitialBalance)
		p.Payout, p.Phases[len(p.Phases)-1].BestDaySharePct = &pays, &pays.BestPct
		b.out = append(b.out, p)
	}
}

// with gives p its sizes, at its own limits.
func with(p Preset, sizes func(Profile, ...float64) []Size, pairs ...float64) Preset {
	p.Sizes = sizes(p.Rules, pairs...)
	return p
}

// Presets is every programme on offer: the firms by name, each one's
// programmes together.
func Presets() []Preset {
	var b book
	b.market = "forex"
	forexFirms(&b)
	moreForexFirms(&b)
	b.market = "crypto"
	cryptoFirms(&b)
	b.market = "futures"
	futuresFirms(&b)
	slices.SortStableFunc(b.out, func(x, y Preset) int {
		return strings.Compare(strings.ToLower(x.Firm), strings.ToLower(y.Firm))
	})
	return b.out
}

// round keeps a share to four places: 2,000 of 150,000 is 1.3333%.
func round(v float64) float64 {
	f, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'f', 4, 64), 64)
	return f
}

/* ── where the numbers are read ─────────────────────────────────────────── */

// Firm is one firm of the presets and the pages its numbers stand on, which
// the propwatch package reads once a day.
type Firm struct {
	Name string
	// Pages is the programmes' own pages and, where the fees stand elsewhere,
	// that one as well.
	Pages []string
	// Manual says why no program can read them; an administrator does.
	Manual string
	// CostPage is where the firm states its commission, and CostSays what it
	// says there: Costs holds only while it goes on saying it.
	CostPage string
	CostSays []string
}

// feePages is where a firm sells what its rules pages only describe.
var feePages = map[string]string{
	"FTMO":               "https://ftmo.com/en/",
	"Topstep":            "https://help.topstep.com/en/articles/14289835-topstep-pricing-and-payment-questions",
	"MyFundedFutures":    "https://myfundedfutures.com/",
	"TradeDay":           "https://www.tradeday.com/",
	"Goat Funded Trader": "https://www.goatfundedtrader.com/",
	"ThinkCapital":       "https://www.thinkcapital.com/",
	"Finotive Funding":   "https://finotivefunding.com/",
}

// browserOnly is the firms whose prices a page's own scripts draw: a program
// that fetches the page never sees them.
var browserOnly = map[string]bool{
	"AquaFunded": true, "Atlas Funded": true, "Blueberry Funded": true, "BrightFunded": true, "IC Funded": true,
	"Lark Funding": true, "Ment Funding": true, "OneFunded": true, "QT Funded": true, "SFX Funded": true,
}

// Firms lists the presets' firms in their order.
func Firms() []Firm {
	var out []Firm
	at := map[string]int{}
	for _, p := range Presets() {
		i, ok := at[p.Firm]
		if !ok {
			i = len(out)
			at[p.Firm] = i
			f := Firm{Name: p.Firm, CostPage: costPages[p.Firm].url, CostSays: costPages[p.Firm].says}
			switch {
			case p.Copied:
				f.Manual = "site otomatik okumayı geri çeviriyor"
			case browserOnly[p.Firm]:
				f.Manual = "fiyatları ancak tarayıcıda çıkıyor"
			}
			out = append(out, f)
		}
		if !slices.Contains(out[i].Pages, p.Source) {
			out[i].Pages = append(out[i].Pages, p.Source)
		}
	}
	for i := range out {
		if page := feePages[out[i].Name]; page != "" && !slices.Contains(out[i].Pages, page) {
			out[i].Pages = append(out[i].Pages, page)
		}
	}
	return out
}

// Validate reports why a corrected programme cannot be offered.
func (p Preset) Validate() error {
	if len(p.Phases) == 0 || len(p.Sizes) == 0 {
		return errors.New("en az bir aşama ve bir boyut gerekli")
	}
	seen := map[float64]bool{}
	for _, s := range p.Sizes {
		if seen[s.InitialBalance] {
			return fmt.Errorf("%s iki kez yazılmış", sizeLabel(s.InitialBalance))
		}
		seen[s.InitialBalance] = true
		if s.Fee < 0 {
			return errors.New("ücret negatif olamaz")
		}
	}
	for i, ph := range p.Phases {
		if strings.TrimSpace(ph.Name) == "" {
			return errors.New("aşamanın adı boş olamaz")
		}
		for _, s := range p.Sizes {
			q := p.At(i, s.InitialBalance)
			if err := q.Validate(); err != nil {
				return fmt.Errorf("%s: %w", q.Name, err)
			}
		}
	}
	return nil
}
