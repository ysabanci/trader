package prop

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// PresetsRead is the day the firms' pages were read.
const PresetsRead = "2026-12-23"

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
	out.Name = fmt.Sprintf("%s %s %s", p.Firm, p.Program, sizeLabel(balance))
	if len(p.Phases) > 1 {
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

// steps is a two-phase evaluation; funded adds the account that follows it,
// where the limits stay and the target goes.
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

func funded(p []Phase) []Phase { return append(p, Phase{Name: "Fonlanmış"}) }

// Presets is every programme on offer, a firm's together.
func Presets() []Preset {
	var out []Preset
	add := func(firm string, list ...Preset) {
		for _, p := range list {
			p.Firm, p.Read, p.Rules.Firm, p.Rules.Program, p.Rules.Currency = firm, PresetsRead, firm, p.Program, "USD"
			if p.Market = markets[firm]; p.Market == "" {
				p.Market = "forex"
			}
			if p.Rules.MaxLossMode == "" {
				p.Rules.MaxLossMode = Static
			}
			if p.FeeCurrency == "" {
				p.FeeCurrency = "USD"
			}
			out = append(out, p)
		}
	}
	with := func(p Preset, sizes func(Profile, ...float64) []Size, pairs ...float64) Preset {
		p.Sizes = sizes(p.Rules, pairs...)
		return p
	}

	const ftmo = "https://ftmo.com/en/trading-objectives/"
	add("FTMO",
		with(Preset{
			Program: "2-Step", Source: ftmo, FeeCurrency: "EUR", Phases: funded(steps(10, 5, 4, 0)),
			Rules: reset(Profile{DailyLossPct: 5, MaxLossPct: 10,
				Note: "Swing hesabında (17 Aralık 2026'dan sonra, bazı ülkelerde) günlük limit %3, Faz 2 hedefi %6."}, 0, 0, "Europe/Prague"),
		}, fees, 10, 89, 25, 250, 50, 345, 100, 540, 200, 1080),
		with(Preset{
			Program: "1-Step", Source: ftmo, FeeCurrency: "EUR", Phases: funded(one(10, 0, 0)),
			Rules: reset(Profile{DailyLossPct: 3, MaxLossPct: 10, MaxLossMode: TrailingEOD, BestDaySharePct: 50,
				Note: "Taban en yüksek gün sonu bakiyesini izler ve başlangıçta durmaz. En iyi gün, toplam kârın %50'sini geçemez (12 Ekim 2026'dan sonraki hesaplar)."}, 0, 0, "Europe/Prague"),
		}, fees, 10, 79, 25, 199, 50, 319, 100, 499, 200, 999),
	)

	const fnext = "https://fundednext.com/cfds/"
	add("FundedNext",
		with(Preset{
			Program: "Stellar 2-Step", Source: fnext + "stellar-2-step", Phases: funded(steps(8, 5, 5, 0)),
			Rules: server(Profile{DailyLossPct: 5, MaxLossPct: 10}),
		}, fees, 6, 59.99, 15, 119.99, 25, 199.99, 50, 299.99, 100, 549.99, 200, 1099.99),
		with(Preset{
			Program: "Stellar 1-Step", Source: fnext + "stellar-1-step", Phases: funded(one(10, 2, 0)),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 6}),
		}, fees, 6, 65.99, 15, 129.99, 25, 219.99, 50, 329.99, 100, 569.99, 200, 1099.99),
		with(Preset{
			Program: "Stellar Lite", Source: fnext + "stellar-lite", Phases: funded(steps(8, 4, 2, 0)),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 8}),
		}, fees, 5, 32.99, 10, 59.99, 25, 139.99, 50, 229.99, 100, 399.99, 200, 798.99),
	)

	higher := "Günlük limit gün başındaki bakiyenin ya da net değerin yükseğinden ölçülür; gece açık kârla girdiysen gerçek taban daha yukarıdadır."

	// High Stakes tightens its limits from 50K up.
	highStakes := func(name string, target float64, small, large []float64) Preset {
		r := server(Profile{DailyLossPct: 5, MaxLossPct: 10, DailyOfDayStart: true, ProfitableDayPct: 0.5,
			Note: higher})
		tight := r
		tight.DailyLossPct, tight.MaxLossPct = 4, 8
		return Preset{
			Program: name, Source: "https://the5ers.com/high-stakes/", Rules: r,
			Phases: funded(steps(target, 5, 0, 3)), Sizes: append(fees(r, small...), fees(tight, large...)...),
		}
	}
	bootcamp := func(name string, fee float64, sizes ...float64) Preset {
		r := server(Profile{MaxLossPct: 5, Note: "Üç adım, her adımda hesap büyür; hedef ve limit aynıdır. Ücret ilk adımda bir kez ödenir. Fonlanınca toplam limit %4'e iner ve %3 günlük durdurma gelir."})
		p := Preset{Program: name, Source: "https://the5ers.com/bootcamp/", Rules: r, Phases: one(6, 0, 0)}
		for _, s := range sizes {
			p.Sizes = append(p.Sizes, fees(r, s, fee)...)
		}
		return p
	}
	const growth = "https://the5ers.com/hyper-growth/"
	add("The5ers",
		highStakes("High Stakes", 10, []float64{2.5, 19, 5, 35, 10, 69, 25, 176}, []float64{50, 249, 100, 405}),
		highStakes("High Stakes Classic", 8, []float64{2.5, 22, 5, 39, 10, 78, 25, 195}, []float64{50, 279, 100, 455}),
		with(Preset{
			Program: "Pro Growth", Source: growth, Phases: one(10, 0, 3),
			Rules: server(Profile{DailyLossPct: 3, DailyOfDayStart: true, MaxLossPct: 6, ProfitableDayPct: 0.5, Note: higher}),
		}, fees, 5, 52, 10, 98, 20, 189, 50, 329),
		with(Preset{
			Program: "Hyper Growth", Source: growth, Phases: one(10, 0, 0),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 6, DailyPauses: true}),
		}, fees, 5, 260, 10, 450, 20, 850),
		bootcamp("Bootcamp 20K", 22, 5, 10, 15),
		bootcamp("Bootcamp 100K", 95, 25, 50, 75),
		bootcamp("Bootcamp 250K", 225, 100, 150, 200),
	)

	const pips = "https://fundingpips.com/trading-objectives"
	add("FundingPips",
		with(Preset{
			Program: "2-Step Standard", Source: "https://fundingpips.com/2-step-standard", Copied: true, Phases: steps(8, 5, 3, 0),
			Rules: server(Profile{DailyLossPct: 5, MaxLossPct: 10, Note: "Satın alırken %3 günlük limit seçtiysen aşağıdan değiştir. " + higher}),
		}, fees, 5, 39, 10, 72, 25, 195, 50, 349, 100, 652),
		with(Preset{
			Program: "2-Step Pro", Source: "https://fundingpips.com/2-step-pro", Copied: true, Phases: steps(6, 6, 0, 0),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 6, Note: higher}),
		}, fees, 5, 29, 10, 55, 25, 145, 50, 249, 100, 466, 200, 919),
		with(Preset{
			Program: "2-Step Flex", Source: "https://fundingpips.com/2-step-flex", Copied: true, Phases: steps(10, 8, 1, 0),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 12, Note: higher}),
		}, fees, 5, 35, 10, 64, 25, 175, 50, 299, 100, 555),
		with(Preset{
			Program: "1-Step", Source: pips, Copied: true, Phases: one(10, 3, 0),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 6, Note: higher}),
		}, unpriced, 5, 10, 25, 50, 100),
		with(Preset{
			Program: "1-Step Flex", Source: "https://fundingpips.com/blog/fundingpips-1-step-flex", Copied: true, Phases: one(12, 1, 0),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 12, Note: higher}),
		}, fees, 5, 74, 10, 111, 25, 255, 50, 353, 100, 666),
	)

	const alpha = "https://alphacapitalgroup.uk/"
	alphaOne := func(name string, target, daily, most float64, pairs ...float64) Preset {
		return with(Preset{
			Program: name, Source: alpha, Phases: one(target, 1, 0),
			Rules: server(Profile{DailyLossPct: daily, DailyOfDayStart: true, MaxLossPct: most, MaxLossMode: TrailingBalance, TrailStopsAtInitial: true, Note: higher}),
		}, fees, pairs...)
	}
	add("Alpha Capital",
		with(Preset{
			Program: "Pro 6%", Source: alpha, Phases: steps(6, 6, 3, 0),
			Rules: server(Profile{DailyLossPct: 3, DailyOfDayStart: true, MaxLossPct: 6, Note: higher}),
		}, fees, 5, 27, 10, 47, 25, 117, 50, 217, 100, 397, 200, 797),
		with(Preset{
			Program: "Pro 8%", Source: alpha, Phases: steps(8, 5, 3, 0),
			Rules: server(Profile{DailyLossPct: 4, DailyOfDayStart: true, MaxLossPct: 8}),
		}, fees, 5, 37, 10, 57, 25, 177, 50, 297, 100, 527, 200, 997),
		with(Preset{
			Program: "Pro 10%", Source: alpha, Phases: steps(10, 5, 3, 0),
			Rules: server(Profile{DailyLossPct: 5, DailyOfDayStart: true, MaxLossPct: 10}),
		}, fees, 5, 33, 10, 77, 25, 177, 50, 267, 100, 447, 200, 897),
		with(Preset{
			Program: "Swing", Source: alpha, Phases: steps(10, 5, 3, 0),
			Rules: server(Profile{DailyLossPct: 5, DailyOfDayStart: true, MaxLossPct: 10}),
		}, fees, 5, 70, 10, 147, 25, 247, 50, 357, 100, 577, 200, 1097),
		alphaOne("One 6%", 6, 3, 4, 5, 37, 10, 67, 25, 157, 50, 237, 100, 397, 200, 647),
		alphaOne("One 10%", 10, 4, 6, 5, 47, 10, 87, 25, 187, 50, 277, 100, 477, 200, 947),
		alphaOne("One 12%", 12, 5, 8, 5, 57, 10, 107, 25, 217, 50, 347, 100, 587),
	)

	// E8 prices the set-ups it offers first; the article below lists them.
	const e8 = "https://help.e8markets.com/en/articles/8880316-what-is-the-custom-account"
	add("E8 Markets",
		with(Preset{
			Program: "One", Source: e8, Phases: one(9, 0, 0),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 6, MaxLossMode: TrailingBalance, TrailStopsAtInitial: true,
				Note: "Hazır ayar budur. Toplam limiti satın alırken değiştirdiysen günlük limit ve hedef de değişir: %4 ile %3 ve %6, %8 ile %5.3 ve %12, %10 ile %6.6 ve %15, %14 ile %9.2 ve %21."}),
		}, fees, 5, 48, 10, 88, 25, 188, 50, 288, 100, 488, 200, 798, 400, 1598, 500, 1998),
		with(Preset{
			Program: "Classic", Source: e8, Phases: one(8, 0, 0),
			Rules: server(Profile{DailyLossPct: 2, MaxLossPct: 4, Note: "Günlük limitsiz seçeneği de var (daha pahalı); onu aldıysan günlük limiti 0 yap. " + higher}),
		}, fees, 2, 29, 5, 59, 10, 119, 25, 229, 50, 449),
		with(Preset{
			Program: "Pro", Source: e8, Phases: one(8, 0, 0),
			Rules: server(Profile{DailyLossPct: 2.5, MaxLossPct: 8}),
		}, fees, 5, 32, 10, 68, 25, 148, 50, 228, 100, 488, 200, 998, 400, 2098, 500, 2598),
	)

	add("Goat Funded Trader",
		with(Preset{
			Program: "1 Step", Source: "https://help.goatfundedtrader.com/1-step.html", AssumedReset: true, Phases: one(10, 0, 3),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 6, ProfitableDayPct: 0.5, Note: "Ödeme sayfasında %2 günlük limit seçtiysen aşağıdan değiştir."}),
		}, fees, 5, 57, 10, 90, 25, 163, 50, 247, 100, 413, 200, 747),
		with(Preset{
			Program: "2 Step GOAT", Source: "https://help.goatfundedtrader.com/2-step-goat.html", AssumedReset: true, Phases: steps(8, 6, 0, 3),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 10, ProfitableDayPct: 0.5}),
		}, fees, 5, 37, 10, 78, 25, 176, 50, 346, 100, 521, 150, 842),
	)

	const blueberry = "https://blueberryfunded.com/"
	add("Blueberry Funded",
		with(Preset{
			Program: "Prime 2-Step", Source: blueberry, AssumedReset: true, Phases: steps(8, 6, 3, 0),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 10, Note: higher}),
		}, fees, 5, 69, 10, 112, 25, 206, 50, 434, 100, 893),
		with(Preset{
			Program: "1-Step", Source: blueberry, AssumedReset: true, Phases: one(10, 3, 0),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 6}),
		}, fees, 5, 44, 10, 82.5, 25, 202, 50, 340, 100, 605, 200, 1210),
		with(Preset{
			Program: "Flex 1 Step", Source: blueberry, AssumedReset: true, Phases: one(12, 0, 0),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 12, Note: "Tek fikirde en çok %1 risk kuralı var; bu profil onu izlemez. " + higher}),
		}, fees, 5, 105, 10, 155, 25, 330, 50, 490, 100, 835),
	)

	const maven = "https://maventrading.com/challenges/"
	utc := func(p Profile) Profile { p.Note = higher; return reset(p, 0, 0, "UTC") }
	add("Maven Trading",
		with(Preset{
			Program: "1-Step", Source: maven + "1-step", Phases: one(8, 0, 0),
			Rules: utc(Profile{DailyLossPct: 3, MaxLossPct: 5, MaxLossMode: TrailingLive}),
		}, fees, 2, 15, 5, 19, 10, 37, 20, 68, 50, 170, 100, 380),
		with(Preset{
			Program: "2-Step", Source: maven + "2-step", Phases: steps(8, 5, 0, 3),
			Rules: utc(Profile{DailyLossPct: 4, MaxLossPct: 8, ProfitableDayPct: 0.5}),
		}, fees, 2, 19, 5, 22, 10, 44, 20, 88, 50, 220, 100, 440),
		with(Preset{
			Program: "3-Step", Source: maven + "3-step", Phases: three(3, 3, 3, 0),
			Rules: utc(Profile{DailyLossPct: 2, MaxLossPct: 3}),
		}, fees, 2, 13, 5, 17, 10, 38, 20, 76, 50, 190, 100, 299),
		with(Preset{
			Program: "Omo 2-Step", Source: "https://maventrading.com/omo-2-step", Phases: steps(6, 8, 0, 4),
			Rules: utc(Profile{DailyLossPct: 4, MaxLossPct: 8, ProfitableDayPct: 0.5}),
		}, fees, 2, 19, 5, 32, 10, 62, 20, 122, 50, 238, 100, 472),
	)

	const fxify = "https://fxify.com/"
	add("FXIFY",
		with(Preset{
			Program: "One Phase", Source: fxify, Phases: one(10, 5, 0),
			Rules: server(Profile{DailyLossPct: 3, DailyOfDayStart: true, MaxLossPct: 6, MaxLossMode: TrailingBalance, TrailStopsAtInitial: true}),
		}, fees, 5, 59, 10, 89, 15, 119, 25, 199, 50, 379, 100, 549),
		with(Preset{
			Program: "Two Phase Classic", Source: fxify, Phases: steps(5, 10, 4, 0),
			Rules: server(Profile{DailyLossPct: 4, DailyOfDayStart: true, MaxLossPct: 10}),
		}, fees, 5, 59, 10, 89, 15, 119, 25, 199, 50, 379, 100, 549),
		with(Preset{
			Program: "Three Phase", Source: fxify, Phases: three(5, 5, 5, 5),
			Rules: server(Profile{DailyLossPct: 5, DailyOfDayStart: true, MaxLossPct: 5}),
		}, fees, 5, 39, 10, 59, 15, 79, 25, 149, 50, 249, 100, 399),
	)

	const cti = "https://citytradersimperium.com/"
	add("City Traders Imperium",
		with(Preset{
			Program: "1-Step", Source: cti + "1-step-challenge/", AssumedReset: true, Phases: one(8, 0, 3),
			Rules: server(Profile{MaxLossPct: 5, MaxLossMode: TrailingBalance, Note: "Günlük limit yok. Ödeme alınca taban da çekilen tutar kadar iner."}),
		}, fees, 2.5, 29, 5, 49, 10, 79, 25, 159, 50, 299, 100, 449),
		with(Preset{
			Program: "2-Step", Source: cti + "2-step-challenge/", AssumedReset: true, Phases: steps(10, 5, 0, 3),
			Rules: server(Profile{DailyLossPct: 5, MaxLossPct: 10}),
		}, fees, 2.5, 39, 5, 59, 10, 99, 25, 199, 50, 329, 100, 549),
	)

	const think = "https://www.thinkcapital.com/"
	add("ThinkCapital",
		with(Preset{
			Program: "One Step", Source: think + "lightning/", AssumedReset: true, Phases: one(10, 3, 0),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 6, MaxLossMode: TrailingBalance, TrailStopsAtInitial: true}),
		}, fees, 5, 59, 10, 99, 25, 199, 50, 299, 100, 499),
		with(Preset{
			Program: "Two Step", Source: think + "dual-step/", AssumedReset: true, Phases: steps(9, 5, 3, 0),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 7, Note: "Fonlanınca toplam limit %8 olur."}),
		}, fees, 5, 59, 10, 99, 25, 199, 50, 299, 100, 499),
		with(Preset{
			Program: "Three Step", Source: think + "nexus/", AssumedReset: true, Phases: three(7, 6, 5, 3),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 8}),
		}, fees, 5, 39, 10, 79, 25, 139, 50, 199, 100, 349),
	)

	const finotive = "https://finotivefunding.com/rules?plan="
	fin := func(daily, most float64) Profile {
		return server(Profile{DailyLossPct: daily, MaxLossPct: most, ProfitableDayPct: 0.5,
			Note: "Her sembolde açık zarar ayrıca sınırlıdır (%2, Instant'ta %1.5); bu profil onu izlemez."})
	}
	add("Finotive Funding",
		with(Preset{Program: "Challenge 1-Step", Source: finotive + "challenge-one-step", Phases: one(10, 0, 3), Rules: fin(4, 7.5)},
			fees, 2.5, 40, 5, 70, 10, 110, 25, 250, 50, 450, 100, 650, 200, 1160),
		with(Preset{Program: "Challenge 2-Step", Source: finotive + "challenge-two-step", Phases: steps(7.5, 5, 0, 2), Rules: fin(4.5, 9)},
			fees, 2.5, 30, 5, 55, 10, 100, 25, 225, 50, 440, 100, 595, 200, 995),
		with(Preset{Program: "Pro 1-Step", Source: finotive + "pro-one-step", Phases: one(10, 0, 3), Rules: fin(4, 8)},
			fees, 50, 514, 100, 914, 200, 1799),
		with(Preset{Program: "Pro 2-Step", Source: finotive + "pro-two-step", Phases: steps(7.5, 5, 0, 2), Rules: fin(5, 10)},
			fees, 50, 469, 100, 744, 200, 1484),
		with(Preset{Program: "Instant Standard", Source: finotive + "instant-standard", Phases: []Phase{{Name: "Fonlanmış"}}, Rules: fin(3.5, 7)},
			fees, 2.5, 150, 5, 275, 10, 500, 25, 1100, 50, 1900, 100, 3275),
		with(Preset{Program: "Instant Lite", Source: finotive + "instant-lite", Phases: []Phase{{Name: "Fonlanmış", MinProfitableDays: 5}}, Rules: fin(3, 6)},
			fees, 2.5, 75, 5, 139, 10, 250, 25, 550, 50, 950, 100, 1639),
	)

	const breakout = "https://www.breakoutprop.com/program-rules/"
	crypto := func(name string, target, most float64, pairs ...float64) Preset {
		return with(Preset{
			Program: name, Source: breakout, Copied: true, Phases: one(target, 0, 0),
			Rules: reset(Profile{DailyLossPct: 3, DailyOfDayStart: true, MaxLossPct: most}, 0, 30, "UTC"),
		}, fees, pairs...)
	}
	add("Breakout",
		crypto("1-Step Classic", 10, 6, 5, 45, 10, 85, 25, 215, 50, 400, 100, 800),
		crypto("1-Step Pro", 12, 5, 5, 33, 10, 65, 25, 150, 50, 280, 100, 545, 200, 1090),
		crypto("1-Step Turbo", 9, 3, 5, 20, 10, 40, 25, 95, 50, 180, 100, 330, 200, 660),
	)

	cft := func(name string, phases []Phase, daily, most float64, pairs ...float64) Preset {
		return with(Preset{
			Program: name, Source: "https://cryptofundtrader.com/", Phases: phases,
			Rules: reset(Profile{DailyLossPct: daily, DailyOfDayStart: true, MaxLossPct: most}, 0, 5, "UTC"),
		}, fees, pairs...)
	}
	add("Crypto Fund Trader",
		cft("1 Phase Classic", one(10, 0, 0), 3, 6, 5, 59, 10, 109, 25, 269, 50, 495, 100, 949, 200, 1999),
		cft("1 Phase Pro", one(12, 0, 0), 3, 5, 5, 39, 10, 79, 25, 179, 50, 349, 100, 689, 200, 1299),
		cft("1 Phase Turbo", one(9, 0, 0), 3, 3, 5, 25, 10, 49, 25, 119, 50, 249, 100, 449, 200, 849),
		cft("2 Phases", steps(8, 5, 0, 0), 5, 10, 5, 58, 10, 110, 25, 240, 50, 389, 100, 660, 200, 1250),
	)

	const hyro = "https://www.hyrotrader.com/trading-rules/"
	add("HyroTrader",
		with(Preset{
			Program: "One-Step", Source: hyro, AssumedReset: true, Phases: one(10, 3, 0),
			Rules: reset(Profile{DailyLossPct: 4, MaxLossPct: 8, Note: "Tek bir gün, kâr hedefinin en çok %40'ı kadar sayılır."}, 0, 0, "UTC"),
		}, unpriced, 100),
		with(Preset{
			Program: "Two-Step", Source: hyro, AssumedReset: true, Phases: steps(10, 5, 4, 0),
			Rules: reset(Profile{DailyLossPct: 5, MaxLossPct: 10, Note: "Tek bir gün, kâr hedefinin en çok %40'ı kadar sayılır."}, 0, 0, "UTC"),
		}, unpriced, 100),
	)

	// The futures firms state dollars, which are other shares at other sizes.
	future := func(size, fee, daily, most float64) Size {
		return Size{InitialBalance: size * 1000, Fee: fee, DailyLossPct: round(daily / size * 100 / 1000), MaxLossPct: round(most / size * 100 / 1000)}
	}
	add("Topstep", Preset{
		Program: "Trading Combine", Source: "https://help.topstep.com/en/articles/8284197-trading-combine-parameters", Monthly: true, Phases: one(6, 2, 0),
		Rules: reset(Profile{MaxLossPct: 3, MaxLossMode: TrailingEOD, TrailStopsAtInitial: true,
			Note: "Geçince $149 etkinleştirme ücreti var. En iyi gün kâr hedefinin %55'ini geçerse hedef büyür. Günlük limit isteğe bağlıdır ve yalnız o günü durdurur; aldıysan aşağıya ekle."}, 17, 0, "America/Chicago"),
		Sizes: []Size{future(50, 49, 0, 2000), future(100, 99, 0, 3000), future(150, 199, 0, 4500)},
	})
	const apex = "https://apextraderfunding.com/help-center/"
	add("Apex", Preset{
		Program: "EOD", Source: apex + "eod-trailing-drawdown-accounts/eod-evaluations/", Copied: true, Phases: one(6, 0, 0),
		Rules: server(Profile{DailyLossPct: 1.5, DailyPauses: true, MaxLossPct: 3, MaxLossMode: TrailingEOD, Note: "Tek ücret, 30 gün süre."}),
		Sizes: []Size{future(25, 0, 500, 1000), future(50, 0, 1000, 2000), future(100, 0, 1500, 3000), future(150, 0, 2000, 4000)},
	}, Preset{
		Program: "Intraday", Source: apex + "evaluation-accounts-ea/intraday-trailing-drawdown-evaluations/", Copied: true, Phases: one(6, 0, 0),
		Rules: server(Profile{MaxLossPct: 3, MaxLossMode: TrailingLive, Note: "Taban açık kârı da izler. Tek ücret, 30 gün süre."}),
		Sizes: []Size{future(25, 0, 0, 1000), future(50, 0, 0, 2000), future(100, 0, 0, 3000), future(150, 0, 0, 4000)},
	})

	const mff = "https://myfundedfutures.com/plans/"
	mffu := func(name, page string, phases []Phase, share float64, note string, sizes ...Size) Preset {
		return Preset{
			Program: name, Source: mff + page, AssumedReset: true, Phases: phases, Sizes: sizes,
			Rules: server(Profile{MaxLossPct: 4, MaxLossMode: TrailingEOD, BestDaySharePct: share, Note: note}),
		}
	}
	signature := mffu("Signature", "signature", one(10, 1, 0), 0, "Tek ücret.", future(5, 125, 0, 250), future(10, 233, 0, 500), future(20, 467, 0, 1000))
	signature.Rules.MaxLossMode = Static
	add("MyFundedFutures",
		mffu("Builder", "builder", one(6, 1, 0), 0, "Günlük limit (50K'da $1,000) hesabı kapatmaz, yalnız günü durdurur; istersen aşağıya ekle. 50K'da $1,500 düşüşlü seçenek de var.",
			future(25, 105, 0, 1000), future(50, 153, 0, 2000), future(100, 282, 0, 3000), future(150, 398, 0, 4500)),
		mffu("Rapid", "rapid", one(6, 2, 0), 50, "Fonlanınca düşüş gün içi takibe döner.",
			future(25, 145, 0, 1000), future(50, 209, 0, 2000), future(100, 356, 0, 3000), future(150, 463, 0, 4500)),
		mffu("Rapid EOD", "rapid-eod", one(6, 4, 0), 30, "", future(25, 162, 0, 1000), future(50, 275, 0, 2000)),
		mffu("Pro", "pro", one(6, 2, 0), 50, "", future(50, 265, 0, 2000), future(100, 401, 0, 3000), future(150, 557, 0, 4500)),
		signature,
	)

	day := func(name string, mode DrawdownMode, sizes ...Size) Preset {
		return Preset{
			Program: name, Source: "https://www.tradeday.com/rules-and-fees", AssumedReset: true, Phases: one(6, 5, 0), Sizes: sizes,
			Rules: server(Profile{MaxLossPct: 4, MaxLossMode: mode, TrailStopsAtInitial: true, BestDaySharePct: 30,
				Note: "Günlük limit yok. Daha pahalı Fast Pass'te 3 gün yeter ve en iyi gün payı %45'tir."}),
		}
	}
	add("TradeDay",
		day("Intraday", TrailingLive, future(25, 99, 0, 1000), future(50, 124, 0, 2000), future(100, 248, 0, 3000), future(150, 398, 0, 4500)),
		day("End of Day", TrailingEOD, future(25, 124, 0, 1000), future(50, 174, 0, 2000), future(100, 298, 0, 3000), future(150, 440, 0, 4500)),
	)
	return out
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
}

// markets is the firms whose accounts do not trade forex.
var markets = map[string]string{
	"Breakout": "crypto", "Crypto Fund Trader": "crypto", "HyroTrader": "crypto",
	"Topstep": "futures", "Apex": "futures", "MyFundedFutures": "futures", "TradeDay": "futures",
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

// Firms lists the presets' firms in their order.
func Firms() []Firm {
	var out []Firm
	at := map[string]int{}
	for _, p := range Presets() {
		i, ok := at[p.Firm]
		if !ok {
			i = len(out)
			at[p.Firm] = i
			f := Firm{Name: p.Firm}
			switch {
			case p.Copied:
				f.Manual = "site otomatik okumayı geri çeviriyor"
			case p.Firm == "Blueberry Funded":
				f.Manual = "sayfa ancak tarayıcıda açılıyor"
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
