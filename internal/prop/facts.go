package prop

import (
	"cmp"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"slices"
	"strconv"
	"strings"
)

// What is known of a firm, kind by kind, and what was looked for and not found: the
// administrator goes over it by hand, page by page.

// Kinds is what is looked for on every firm's pages, in the order it is shown.
var Kinds = []string{"rules", "fees", "reset", "markets", "costs", "leverage", "swap", "payout"}

// How much of a kind was found.
const (
	Found   = "found"   // on the firm's own page
	Partly  = "partly"  // on somebody else's, or not all of it
	Missing = "missing" // nowhere
	NoNeed  = "none"    // such accounts have none of it
)

// Fact is one kind of what is known of a firm.
type Fact struct {
	Kind  string `json:"kind"`
	State string `json:"state"`
	// Why is what is missing and what stands in for it, where no note says so.
	Why string `json:"why,omitempty"`
	// Pages is where the firm says it, or a page of its to start looking from, and Read
	// the day it was looked at.
	Pages []string `json:"pages,omitempty"`
	Read  string   `json:"read,omitempty"`
	// Rates is the firm's own overnight rates, which no programme carries.
	Rates []SwapLine `json:"rates,omitempty"`
	// Print tells the value from another: what was looked at by hand was this one.
	Print string `json:"print"`
}

// Facts is what is known of a firm, by its programmes as they are offered. A kind is as
// good as in the programme it is worst in, and missing only where it is in all of them.
func Facts(list []Preset) []Fact {
	out := make([]Fact, 0, len(Kinds))
	for _, kind := range Kinds {
		whole := Fact{Kind: kind}
		var said []any
		var without []string
		for _, p := range list {
			f, value := p.fact(kind)
			if slices.Index(grades, f.State) > slices.Index(grades, whole.State) {
				whole.State, whole.Why = f.State, f.Why
			}
			if f.State == Missing {
				without = append(without, p.Program)
			}
			for _, page := range f.Pages {
				if page = cmp.Or(page, p.Source); !slices.Contains(whole.Pages, page) {
					whole.Pages = append(whole.Pages, page)
				}
			}
			whole.Read, whole.Rates = max(whole.Read, f.Read), f.Rates
			said = append(said, p.Program, f.State, value)
		}
		if whole.State == Missing && len(without) < len(list) {
			whole.State, whole.Why = Partly, strings.Join(without, ", ")+": "+whole.Why
		}
		whole.Print = printOf(said)
		out = append(out, whole)
	}
	return out
}

// grades is the states from the best to the worst.
var grades = []string{"", NoNeed, Found, Partly, Missing}

// fact is one kind of a programme's, and the value it stands for. A page left empty is
// the programme's own.
func (p Preset) fact(kind string) (f Fact, value any) {
	say := func(state, why string) { f.State, f.Why = state, why }
	at := func(page, read string) { f.Pages, f.Read = []string{page}, read }
	futures := p.Market == "futures"
	say(Found, "")
	at("", max(p.Checked, p.Read))
	switch kind {
	case "rules":
		p.sayOfPage(say)
		r, limits := p.Rules, slices.Clone(p.Sizes)
		r.Note, r.ResetHour, r.ResetMinute, r.ResetZone = "", 0, 0, ""
		for i := range limits {
			limits[i].Fee = 0
		}
		return f, []any{r, p.Phases, limits}

	case "fees":
		at(feePages[p.Firm], f.Read)
		fees, unsaid := map[string]float64{}, 0
		for _, s := range p.Sizes {
			if fees[sizeLabel(s.InitialBalance)] = s.Fee; s.Fee == 0 {
				unsaid++
			}
		}
		switch {
		case unsaid == len(p.Sizes):
			say(Missing, "Ücretini yalnız ödeme sayfasında gösteriyor.")
		case unsaid > 0:
			say(Partly, "Bazı boyutların ücretini yalnız ödeme sayfasında gösteriyor.")
		default:
			p.sayOfPage(say)
		}
		return f, []any{fees, p.FeeCurrency, p.Monthly}

	case "reset":
		at(resetPages[p.Firm], max(f.Read, resetRead))
		if p.AssumedReset {
			say(Missing, "Günün ne zaman döndüğünü yazmıyor; bu saat varsayılıyor.")
		}
		return f, []any{p.Rules.ResetHour, p.Rules.ResetMinute, p.Rules.ResetZone}

	case "markets":
		if p.Markets == nil {
			at("", marketsRead)
			say(Missing, "Neyle işlem yapılabildiğini yazmıyor; demoda hiçbir piyasa geri çevrilmiyor.")
			return f, nil
		}
		at(p.Markets.Page, p.Markets.Read)
		var unsaid []string
		for _, class := range classes {
			if _, said := p.Markets.Has[class]; !said {
				unsaid = append(unsaid, marketNames[class])
			}
		}
		if len(unsaid) > 0 {
			say(Partly, fmt.Sprintf("Yazmadığı piyasa: %s. Demoda geri çevrilmiyor.", strings.Join(unsaid, " · ")))
		}
		return f, p.Markets.Has

	case "costs":
		page := costPages[p.Firm]
		at(page.url, cmp.Or(page.read, costsAgain))
		if p.Costs == nil {
			say(Missing, "Komisyonunu yazmıyor; demoda kesilmiyor.")
			return f, nil
		}
		switch {
		case futures:
			say(NoNeed, "")
		case p.Costs.Secondhand:
			say(Partly, secondhand)
		case page.url == "":
			say(Partly, "Okunduğu sayfa artık yok; eski rakam duruyor.")
		case leavesOut(p.Costs.Note):
			say(Partly, "")
		}
		c := *p.Costs
		c.Note = ""
		return f, c

	case "leverage":
		l := p.Leverage
		if l == nil {
			at("", leverageRead)
			if futures {
				say(NoNeed, "Kaldıraç değil, kontrat sınırı var; demoda sayılmıyor.")
			} else {
				say(Missing, "Kaldıracını yazmıyor; demoda piyasanın alışıldık kaldıracı geçerli.")
			}
			return f, nil
		}
		at(l.Source, l.Read)
		switch {
		case l.Secondhand:
			say(Partly, secondhand)
		case leavesOut(l.Note):
			say(Partly, "")
		}
		return f, []any{l.Of, l.Where}

	case "swap":
		s, page, rates := *p.Swap, swapPages[p.Firm], map[string]SwapRate(nil)
		if t := swapTables[p.Firm]; t != nil {
			page, rates, f.Rates = cmp.Or(page, t.page), t.rates, t.lines
		}
		at(page, s.Read)
		switch {
		case futures:
			say(NoNeed, "")
		case s.Unsaid:
			say(Missing, "Gecelik ücretini yazmıyor; demoda kesilmiyor.")
		case page == "":
			say(Partly, secondhand)
		case s.Approx:
			say(Partly, "Aldığını yazıyor, oranını yazmıyor; FTMO'nun oranları sayılıyor.")
		case leavesOut(s.Note) || approximates(p.Firm):
			say(Partly, "")
		}
		s.Note, s.Read = "", ""
		return f, []any{s, rates}
	}

	// "payout"
	t := *p.Payout
	at(t.Source, t.Read)
	switch {
	case t.Secondhand:
		say(Partly, secondhand)
	case t.Assumed:
		say(Partly, "Kâr payını yazmıyor; çoğu firmanınki olan %80 sayılıyor.")
	}
	t.Note, t.Source, t.Read = "", "", ""
	return f, t
}

const secondhand = "Kendi sayfasında bulunamadı; firmayı inceleyen sitelerden."

// sayOfPage says what stands against the numbers of the programme's own page.
func (p Preset) sayOfPage(say func(state, why string)) {
	switch {
	case p.Changed:
		say(Partly, "Sayfası değişti, yenisine henüz bakılmadı.")
	case p.Copied:
		say(Partly, "Sitesi otomatik okumaya kapalı; rakamlar arama motorundaki kopyasından.")
	}
}

// classes is the kinds of instruments in the order they are named.
var classes = []string{"forex", "metals", "energy", "indices", "crypto"}

// leavesOut reports whether a note tells of something the firm does not say.
func leavesOut(note string) bool {
	return strings.Contains(note, "yazmıyor") || strings.Contains(note, "yazmadığı")
}

// approximates reports whether FTMO's rates stand for some of a firm's own.
func approximates(firm string) bool {
	for _, r := range SwapRates(firm) {
		if r.Approx {
			return true
		}
	}
	return false
}

// printOf is a short name for a value. A field the types in it get later has to be left
// out while it is empty, or every mark made by hand lapses with the release.
func printOf(said any) string {
	b, _ := json.Marshal(said) // numbers, words and maps of them: it cannot fail
	h := fnv.New64a()
	_, _ = h.Write(b)
	return strconv.FormatUint(h.Sum64(), 36)
}

// resetRead is the day the hour a firm's day turns at was looked for on its own pages.
const resetRead = "2027-01-02"

// resetPages is where a firm says when its day turns, if not where its rules stand.
var resetPages = map[string]string{
	"AquaFunded":            "https://help.aquafunded.com/en/articles/15281183-1-step-standard",
	"Atlas Funded":          "https://help.atlasfunded.com/daily-loss",
	"Audacity Capital":      "https://audacity.capital/knowledge-center/ability-challenge/",
	"BEM Funding":           "https://bemfunding.com/faq/rewards",
	"Blue Guardian":         "https://blueguardian.com/faq/articles/18426741-cfd-trading-conditions-markets-commissions-and-leverage",
	"Blueberry Funded":      "https://help.blueberryfunded.com/en/articles/14070623-1-step-challenge-complete-guide",
	"Breakout":              "https://intercom.help/breakoutprop/en/articles/17230523-how-is-the-trailing-loss-limit-maximum-drawdown-calculated-for-a-spark001-funded-account",
	"City Traders Imperium": "https://citytradersimperium.com/helpcenter/articles/12878029-max-daily-drawdown-mdd/",
	"Crypto Fund Trader":    "https://cryptofundtrader.com/faq/",
	"For Traders":           "https://help.fortraders.com/en/articles/15360683-fast-account-forex",
	"Funded Trader Markets": "https://fundedtradermarkets.com/faq/is-there-a-rule-regarding-consistency-for-1-step-nitro-accounts/",
	"FXIFY":                 "https://fxify.com/faqs/all-faqs/educational-course/educational-course-what-is-the-daily-drawdown-limit/",
	"HyroTrader":            "https://www.hyrotrader.com/faq/rules/how-is-the-5-daily-drawdown-calculated/",
	"Instant Funding":       "https://instantfunding.com/help/how-daily-loss-is-calculated/",
	"Lark Funding":          "https://helpdesk.larkfunding.com/en/articles/12853883-1-step-career-evaluation-details",
	"Mubite":                "https://mubite.com/en/challengeRules",
	"MyFundedFutures":       "https://help.myfundedfutures.com/en/articles/18337038-rapid-eod-with-dll-a-detailed-look",
	"OneFunded":             "https://help.onefunded.com/daily-loss-explained/",
	"The Trading Pit":       "https://support.thetradingpit.com/en/articles/835084-cfd-prime-swing-rules",
	"ThinkCapital":          "https://www.thinkcapital.com/tc-faqs/lightning-program/how-is-the-daily-simulated-drawdown-calculated-in-the-lightning-challenge-funded/",
	"Top One Trader":        "https://help.toponetrader.com/en/articles/15164904-2-step-pro-v2-daily-loss-limit",
	"WSFunded":              "https://wsfunded.com/en/faq",
}

// swapPages is where a firm without rates of its own (swaps.txt) speaks of the night.
var swapPages = map[string]string{
	"Alpha Capital":         "https://help.alphacapitalgroup.uk/en/articles/15701381-can-i-hold-trades-overnight",
	"AquaFunded":            "https://www.aquafunded.com/help/cfds/trading-conditions/commissions",
	"Audacity Capital":      "https://audacity.capital/knowledge-center/ftp/",
	"BEM Funding":           "https://bemfunding.com/faq/bem-classic-swing",
	"Blueberry Funded":      "https://help.blueberryfunded.com/en/articles/9715159-trading-commissions",
	"City Traders Imperium": "https://citytradersimperium.com/helpcenter/articles/12877932-platforms-symbols-commissions-spreads-swaps/",
	"Crypto Fund Trader":    "https://cryptofundtrader.com/faq/",
	"E8 Markets":            "https://help.e8markets.com/en/articles/5514977-what-instruments-are-allowed-to-be-traded",
	"Finotive Funding":      "https://finotivefunding.com/trading-symbols",
	"Fintokei":              "https://intercom.help/fintokei/en/articles/8409194-what-is-swap",
	"FunderPro":             "https://support.funderpro.com/en/articles/376961",
	"Funded Trader Markets": "https://fundedtradermarkets.com/faq",
	"Funding Traders":       "https://fundingtraders.com/help/en/articles/13399206-2-step-pro",
	"FundingPips":           listing + "fundingpips",
	"FXIFY":                 "https://fxify.com/faqs/all-faqs/swap-free-accounts/",
	"Goat Funded Trader":    "https://help.goatfundedtrader.com/platforms.html",
	"Instant Funding":       "https://instantfunding.com/",
	"Lark Funding":          "https://helpdesk.larkfunding.com/en/articles/15157346-can-i-hold-trades-overnight",
	"Nordic Funder":         "https://www.nordicfunder.com/faq/",
	"OneFunded":             "https://help.onefunded.com/commissions-swaps-and-spreads/",
	"QT Funded":             "https://qtfunded.quanttekel.com/faq.html",
	"SFX Funded":            "https://sfxfunded.com/help/swap-free",
	"The5ers":               "https://the5ers.com/high-stakes/",
	"ThinkCapital":          "https://www.thinkcapital.com/tc-faqs/general-faqs/leverage-commission-and-swap-charges-structure/",
	"Top One Trader":        "https://help.toponetrader.com/en/articles/9941815-can-i-hold-positions-overnight",
}
