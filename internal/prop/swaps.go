package prop

import (
	_ "embed"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"

	"trader/internal/instrument"
)

// SwapRate is what a night takes from a position (below 0) or gives it, by its
// side: in the quote's currency for one unit of the instrument, or with Pct in
// percent of its price.
type SwapRate struct {
	Long  float64 `json:"long"`
	Short float64 `json:"short"`
	Pct   bool    `json:"pct,omitempty"`
	// Approx says the rate is not the firm's: FTMO's stands for one it does not
	// publish.
	Approx bool `json:"approx,omitempty"`
}

// Lot is what one lot pays or gets a night, in the account's currency: contract
// units opened at price, their quote currency worth rate.
func (r SwapRate) Lot(side string, price, contract, rate float64) float64 {
	v := r.Long
	if side == "short" {
		v = r.Short
	}
	if r.Pct {
		v *= price / 100
	}
	return v * contract * rate
}

// SwapPolicy is what a firm says of positions held overnight.
type SwapPolicy struct {
	// Takes says it charges, or pays, for the night; Unsaid that it says nothing of
	// it anywhere, and nothing is charged here.
	Takes  bool `json:"takes,omitempty"`
	Unsaid bool `json:"unsaid,omitempty"`
	// Approx says it does not publish its rates, so FTMO's are charged.
	Approx bool `json:"approx,omitempty"`
	// SellsFree says it sells an account free of swap.
	SellsFree bool   `json:"sellsFree,omitempty"`
	Note      string `json:"note,omitempty"`
	// Read is the day the firm's page was read (SwapsRead).
	Read string `json:"read"`
}

// SwapsRead is the day the rates were read.
const SwapsRead = "2026-12-29"

//go:embed swaps.txt
var swapsText string

var swapTables = parseSwaps(swapsText)

// swapTable is a firm's own rates: the page they stand on, each in the firm's figures,
// and what it comes to.
type swapTable struct {
	page  string
	lines []SwapLine
	rates map[string]SwapRate
}

// SwapLine is a rate in the firm's own figures, to be held to its page: points, or with a
// Unit a percentage of the price by the year ("year%") or the night ("day%").
type SwapLine struct {
	Name  string  `json:"name"`
	Unit  string  `json:"unit,omitempty"`
	Long  float64 `json:"long"`
	Short float64 `json:"short"`
}

// parseSwaps reads swaps.txt: a firm, its page, and a line to an instrument or class.
func parseSwaps(text string) map[string]*swapTable {
	out := map[string]*swapTable{}
	var table *swapTable
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if name, titled := strings.CutPrefix(line, "## "); titled {
			table = &swapTable{rates: map[string]SwapRate{}}
			out[name] = table
			continue
		}
		if strings.HasPrefix(line, "https://") {
			table.page = line
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 4 || table == nil {
			panic(fmt.Sprintf("prop: swaps.txt: %q", line)) // a release that cannot be read; swaps_test reads it
		}
		said := SwapLine{Name: f[0], Unit: f[1], Long: swapNumber(line, f[2]), Short: swapNumber(line, f[3])}
		point, pct := 1.0, true
		switch f[1] {
		case "day%":
		case "year%":
			point = 1.0 / 360
		default:
			point, pct, said.Unit = swapNumber(line, f[1]), false, ""
		}
		table.lines = append(table.lines, said)
		table.rates[f[0]] = SwapRate{Long: said.Long * point, Short: said.Short * point, Pct: pct}
	}
	return out
}

func swapNumber(line, s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		panic(fmt.Sprintf("prop: swaps.txt: %q: %v", line, err))
	}
	return v
}

const (
	swapNextDoor = "Kesin tutar platformda sembolün özelliklerinde yazar."
	noSwap       = "Vadeli sözleşmede gecelik swap olmaz; pozisyon gün sonunda kapanır."
)

var (
	broker     = SwapPolicy{Takes: true, Approx: true, Note: swapNextDoor}
	brokerFree = SwapPolicy{Takes: true, Approx: true, SellsFree: true, Note: swapNextDoor}
)

// swapPolicies is every firm's, read off its own pages where it says and off those
// who review it where it does not (IC Funded, WSFunded).
var swapPolicies = map[string]SwapPolicy{
	"Breakout":     {Takes: true, Note: "Açılıştan sonra her dört saatte bir, günde %0.033 alır; burada gecede bir kesilir."},
	"BrightFunded": {Takes: true, SellsFree: true, Note: "Oranlar kendi tablosundan; tablonun tarihi yok, eski olabilir."},
	"FTMO":         {Takes: true},
	"FundedNext":   {Takes: true, SellsFree: true, Note: "Endeks, enerji ve küçük coin'lerde lotunun büyüklüğünü yazmadığı için FTMO'nun oranları."},
	"For Traders":  {Takes: true, Note: "24/7 hesabının oranları; MT5 ve TradeLocker hesabında broker'ınki geçerli, onu yazmıyor."},
	"Ment Funding": {Takes: true, Note: "Yalnız kriptonunkini yazıyor (günde %0.083); gerisinde FTMO'nun oranları."},

	"Alpha Capital":         brokerFree,
	"AquaFunded":            brokerFree,
	"Atlas Funded":          brokerFree,
	"BEM Funding":           {Takes: true, Approx: true, SellsFree: true, Note: "Classic Swing hesabı baştan swapsız. " + swapNextDoor},
	"City Traders Imperium": brokerFree,
	"E8 Markets":            brokerFree,
	"Finotive Funding":      brokerFree,
	"Fintokei":              {Takes: true, Approx: true, SellsFree: true, Note: "ProTrader Swing hesabı baştan swapsız. " + swapNextDoor},
	"Funding Traders":       brokerFree,
	"FundingPips":           {Takes: true, Approx: true, SellsFree: true, Note: "Swapsız seçeneği yalnız forex ve metalde geçerli. " + swapNextDoor},
	"FXIFY":                 brokerFree,
	"Lark Funding":          brokerFree,
	"Audacity Capital":      broker,
	"Blue Guardian":         broker,
	"Blueberry Funded":      broker,
	"Crypto Fund Trader":    {Takes: true, Approx: true, Note: "MT5 ve Match-Trader hesabında; Bybit'te ve kendi terminalinde borsanın funding'i işler."},
	"FunderPro":             broker,
	"Goat Funded Trader":    broker,
	"IC Funded":             broker,
	"Instant Funding":       broker,
	"Nordic Funder":         broker,
	"OneFunded":             broker,
	"QT Funded":             broker,
	"SFX Funded":            broker,
	"The Trading Pit":       broker,
	"The5ers":               broker,
	"ThinkCapital":          broker,
	"Top One Trader":        broker,
	"WSFunded":              broker,
	"Funded Trader Markets": {},
	"Maven Trading":         {},
	"Apex":                  {Note: noSwap},
	"MyFundedFutures":       {Note: noSwap},
	"Topstep":               {Note: noSwap},
	"TradeDay":              {Note: noSwap},
	"HyroTrader":            {Unsaid: true, Note: "Bybit hesabında borsanın funding'i işler."},
	"Mubite":                {Unsaid: true, Note: "Bybit hesabında borsanın funding'i işler."},
	"Leveraged":             {Unsaid: true},
}

// SwapPolicyOf is what firm says of the night, nil for one that is not known.
func SwapPolicyOf(firm string) *SwapPolicy {
	if p, ok := swapPolicies[firm]; ok {
		p.Read = SwapsRead
		return &p
	}
	return nil
}

// SwapRates is what firm takes for a night by the broker's name of an instrument, and
// by a class for the rest of it: its own figures, and FTMO's for what it does not
// publish. nil for a firm that takes nothing, or does not say.
func SwapRates(firm string) map[string]SwapRate {
	p, ok := swapPolicies[firm]
	if !ok || !p.Takes {
		return nil
	}
	own, theirs := map[string]SwapRate(nil), swapTables[ftmo].rates
	if t := swapTables[firm]; t != nil {
		own = t.rates
	}
	out := make(map[string]SwapRate, len(theirs))
	// A class of the firm's own covers all of it.
	covered := func(name string) bool {
		_, whole := own[classOfListed(name)]
		return whole
	}
	for name, r := range theirs {
		if firm != ftmo && covered(name) {
			continue
		}
		r.Approx = firm != ftmo
		out[name] = r
	}
	maps.Copy(out, own)
	return out
}

const ftmo = "FTMO"

// classOfListed is the class a broker's name belongs to, by the names of FTMO's table.
func classOfListed(name string) string {
	switch {
	case name == "crypto":
		return name
	case strings.HasPrefix(name, "XA") || strings.HasPrefix(name, "XP"):
		return "metals"
	case strings.HasSuffix(name, "OIL") || name == "NATGAS":
		return "energy"
	case len(name) == 6 && name == strings.ToUpper(name) && !strings.ContainsAny(name, "0123456789"):
		return "forex"
	}
	return "indices"
}

// SwapRateIn finds the rate of the instrument symbol refers to in a firm's rates.
func SwapRateIn(rates map[string]SwapRate, symbol string) (SwapRate, bool) {
	return listedIn(rates, symbol)
}

/* ── the nights ─────────────────────────────────────────────────────────── */

// rollHour is when the broker's day turns, on New York's clock: midnight on the
// server of a MetaTrader broker.
const rollHour = 17

var newYork = func() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err) // built with its own zones (main's time/tzdata)
	}
	return loc
}()

// weigh is how many nights the turn at the end of a day counts for. A market that
// rests at the weekend is charged for it within the week: with Wednesday's night in
// currencies and metals, with Friday's in indices and energy. Coins trade through it.
func weigh(class instrument.Class, day time.Weekday) int {
	three := time.Friday
	switch class {
	case instrument.ClassCrypto:
		return 1
	case instrument.ClassForex, instrument.ClassForexJPY, instrument.ClassMetal:
		three = time.Wednesday
	}
	switch day {
	case time.Saturday, time.Sunday:
		return 0
	case three:
		return 3
	}
	return 1
}

// dayOf numbers the broker's day t falls in, by the date it ends on.
func dayOf(t time.Time) int {
	local := t.In(newYork)
	y, m, d := local.Date()
	if local.Hour() >= rollHour {
		d++
	}
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// weekday of the day numbered n; day 0 was a Thursday.
func weekday(n int) time.Weekday { return time.Weekday(((n+4)%7 + 7) % 7) }

// Nights is how many nights a position of class held from from to to has been charged
// for: the turns of the broker's day in between, a weekend's two with the night that
// carries them. A position opened and closed in one day pays none.
func Nights(class instrument.Class, from, to time.Time) int {
	a, b := dayOf(from), dayOf(to)
	if b <= a {
		return 0
	}
	n := 0
	if weeks := (b - a) / 7; weeks > 0 {
		n, a = weeks*7, a+weeks*7 // every class pays for seven nights a week
	}
	for ; a < b; a++ {
		n += weigh(class, weekday(a))
	}
	return n
}

// NextNight is the next turn that charges class after t, and for how many nights.
func NextNight(class instrument.Class, t time.Time) (at time.Time, nights int) {
	for n := dayOf(t); ; n++ {
		if nights = weigh(class, weekday(n)); nights > 0 {
			y, m, d := time.Unix(int64(n)*86400, 0).UTC().Date()
			return time.Date(y, m, d, rollHour, 0, 0, 0, newYork), nights
		}
	}
}
