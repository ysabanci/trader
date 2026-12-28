// Package instrument holds the contract specifications a position size is
// computed from, and the sizing arithmetic itself.
//
// A risk percentage is meaningless without them. "Risk 1%" only becomes a lot
// size once you know how much one price unit is worth, and that depends on the
// contract size, the tick, and the currency the instrument is quoted in.
//
// These specifications are broker-specific. The defaults here follow the
// conventions MT4/MT5/cTrader/MatchTrader brokers overwhelmingly share, but a
// broker is free to differ and its own contract specification is the authority.
// Treat what follows as a starting point to be checked against the account.
package instrument

import (
	"fmt"
	"math"
	"strings"
)

// Class groups instruments that share a contract convention.
type Class string

const (
	ClassForex    Class = "forex"
	ClassForexJPY Class = "forex_jpy"
	ClassMetal    Class = "metal"
	ClassIndex    Class = "index"
	ClassEnergy   Class = "energy"
	ClassCrypto   Class = "crypto"
)

// Spec is one instrument's contract terms.
type Spec struct {
	Symbol string `json:"symbol"`
	Class  Class  `json:"class"`

	// ContractSize is how many units of the instrument one lot controls:
	// 100,000 base-currency units for a standard forex lot, 100 ounces for gold,
	// 1 coin for crypto.
	ContractSize float64 `json:"contractSize"`
	// TickSize is the smallest price increment the instrument trades in.
	TickSize float64 `json:"tickSize"`
	// PipSize is the conventional "pip" — for most pairs a tenth of the last
	// digit quoted, which is why it is stated separately from the tick.
	PipSize float64 `json:"pipSize"`
	Digits  int     `json:"digits"`

	LotMin  float64 `json:"lotMin"`
	LotMax  float64 `json:"lotMax"`
	LotStep float64 `json:"lotStep"`

	// QuoteCurrency is what a price move pays out in, which is not always the
	// currency the account is denominated in.
	QuoteCurrency string `json:"quoteCurrency"`
	// Leverage is used only for the margin estimate; it never affects risk.
	Leverage float64 `json:"leverage"`
}

// PipValuePerLot is what one pip of movement pays on one lot, in the quote
// currency.
func (s Spec) PipValuePerLot() float64 { return s.ContractSize * s.PipSize }

// Validate reports why a spec cannot be used for sizing.
func (s Spec) Validate() error {
	if s.ContractSize <= 0 {
		return fmt.Errorf("sözleşme büyüklüğü pozitif olmalı")
	}
	if s.PipSize <= 0 {
		return fmt.Errorf("pip büyüklüğü pozitif olmalı")
	}
	if s.LotStep <= 0 {
		return fmt.Errorf("lot adımı pozitif olmalı")
	}
	if s.LotMin < 0 || (s.LotMax > 0 && s.LotMax < s.LotMin) {
		return fmt.Errorf("lot sınırları tutarsız")
	}
	return nil
}

/* ── inference ──────────────────────────────────────────────────────────── */

// jpyPairs is the reason forex needs two classes: a pair quoted in yen prices to
// two decimals, so its pip is 0.01 rather than 0.0001.
func isJPYQuote(sym string) bool { return strings.HasSuffix(sym, "JPY") }

var metalSymbols = map[string]bool{
	// PAXGUSDT is the real-time gold the panel charts; sized as XAUUSD, so a
	// position measured on it means what it would at the broker.
	"XAUUSD": true, "GC=F": true, "GOLD": true, "PAXGUSDT": true, "XAUUSDT": true,
	"XAGUSD": true, "SI=F": true, "SILVER": true, "XAGUSDT": true,
	"XPTUSD": true, "PL=F": true, "XPTUSDT": true,
	"COPPER": true, "HG=F": true, "COPPERUSDT": true,
}

var energySymbols = map[string]bool{
	"CL=F": true, "WTI": true, "USOIL": true, "BZ=F": true, "UKOIL": true, "NG=F": true,
	"CLUSDT": true, "BZUSDT": true, "NATGASUSDT": true,
}

var cryptoQuotes = []string{"USDT", "USDC", "FDUSD", "BUSD"}

// Infer guesses a contract specification from a symbol reference.
//
// It is a guess and is meant to be overridden: the panel shows every field so a
// figure that disagrees with the broker can be corrected before it is used.
func Infer(ref string) Spec {
	_, sym := split(ref)
	up := strings.ToUpper(sym)
	bare := strings.NewReplacer("=X", "", "^", "", "=F", "").Replace(up)

	switch {
	case metalSymbols[up] || strings.HasPrefix(bare, "XAU") || strings.HasPrefix(bare, "XAG"):
		return metal(ref, bare)

	case energySymbols[up]:
		return Spec{
			Symbol: ref, Class: ClassEnergy, ContractSize: 1000,
			TickSize: 0.01, PipSize: 0.01, Digits: 2,
			LotMin: 0.01, LotMax: 100, LotStep: 0.01,
			QuoteCurrency: "USD", Leverage: 100,
		}

	case strings.HasPrefix(up, "^") || isIndexName(bare):
		return Spec{
			Symbol: ref, Class: ClassIndex, ContractSize: 1,
			TickSize: 0.1, PipSize: 1, Digits: 2,
			LotMin: 0.01, LotMax: 500, LotStep: 0.01,
			QuoteCurrency: "USD", Leverage: 200,
		}

	case isCrypto(ref, up):
		return Spec{
			Symbol: ref, Class: ClassCrypto, ContractSize: 1,
			TickSize: 0.01, PipSize: 1, Digits: 2,
			LotMin: 0.01, LotMax: 100, LotStep: 0.01,
			QuoteCurrency: quoteOfCrypto(up), Leverage: 10,
		}

	case len(bare) == 6:
		if isJPYQuote(bare) {
			return Spec{
				Symbol: ref, Class: ClassForexJPY, ContractSize: 100_000,
				TickSize: 0.001, PipSize: 0.01, Digits: 3,
				LotMin: 0.01, LotMax: 100, LotStep: 0.01,
				QuoteCurrency: bare[3:], Leverage: 100,
			}
		}
		return Spec{
			Symbol: ref, Class: ClassForex, ContractSize: 100_000,
			TickSize: 0.00001, PipSize: 0.0001, Digits: 5,
			LotMin: 0.01, LotMax: 100, LotStep: 0.01,
			QuoteCurrency: bare[3:], Leverage: 100,
		}
	}

	// Anything unrecognised is treated as a single-unit contract, which is the
	// assumption least likely to silently inflate a position.
	return Spec{
		Symbol: ref, Class: ClassIndex, ContractSize: 1,
		TickSize: 0.01, PipSize: 0.01, Digits: 2,
		LotMin: 0.01, LotMax: 100, LotStep: 0.01,
		QuoteCurrency: "USD", Leverage: 100,
	}
}

// metal is a metal's contract: 100 oz of gold or platinum, 5,000 of silver, 25,000 lb
// of copper.
func metal(ref, bare string) Spec {
	switch {
	case strings.HasPrefix(bare, "COPPER") || bare == "HG":
		return Spec{
			Symbol: ref, Class: ClassMetal, ContractSize: 25_000,
			TickSize: 0.0001, PipSize: 0.001, Digits: 4,
			LotMin: 0.01, LotMax: 100, LotStep: 0.01,
			QuoteCurrency: "USD", Leverage: 100,
		}
	case strings.HasPrefix(bare, "XAG") || bare == "SI" || bare == "SILVER":
		return Spec{
			Symbol: ref, Class: ClassMetal, ContractSize: 5000,
			TickSize: 0.001, PipSize: 0.01, Digits: 3,
			LotMin: 0.01, LotMax: 100, LotStep: 0.01,
			QuoteCurrency: "USD", Leverage: 100,
		}
	}
	return Spec{
		Symbol: ref, Class: ClassMetal, ContractSize: 100,
		TickSize: 0.01, PipSize: 0.1, Digits: 2,
		LotMin: 0.01, LotMax: 100, LotStep: 0.01,
		QuoteCurrency: "USD", Leverage: 100,
	}
}

func isIndexName(bare string) bool {
	for _, n := range []string{"GSPC", "SPX", "NDX", "IXIC", "DJI", "US30", "US500",
		"NAS100", "GER40", "DAX", "UK100", "XU100", "FTSE", "N225",
		"SP500", "XYZ100"} { // Hyperliquid's US500 and NAS100
		if bare == n {
			return true
		}
	}
	return false
}

func isCrypto(ref, up string) bool {
	if strings.HasPrefix(strings.ToLower(ref), "binance:") {
		return true
	}
	for _, q := range cryptoQuotes {
		if strings.HasSuffix(up, q) {
			return true
		}
	}
	for _, c := range []string{"BTC", "ETH", "SOL", "XRP", "DOGE", "ADA"} {
		if strings.HasPrefix(up, c) {
			return true
		}
	}
	return false
}

func quoteOfCrypto(up string) string {
	for _, q := range cryptoQuotes {
		if strings.HasSuffix(up, q) {
			return q
		}
	}
	if strings.HasSuffix(up, "USD") {
		return "USD"
	}
	return "USD"
}

func split(ref string) (provider, symbol string) {
	if i := strings.Index(ref, ":"); i >= 0 {
		return ref[:i], ref[i+1:]
	}
	return "", ref
}

/* ── sizing ─────────────────────────────────────────────────────────────── */

// SizeRequest asks how large a position may be.
type SizeRequest struct {
	Spec       Spec    `json:"spec"`
	Balance    float64 `json:"balance"`
	RiskPct    float64 `json:"riskPct"`
	EntryPrice float64 `json:"entryPrice"`
	StopPrice  float64 `json:"stopPrice"`
	TakeProfit float64 `json:"takeProfit"`
	Side       string  `json:"side"`
	// Lots, when positive, sizes the other way round: the position is given and
	// the risk it carries is reported.
	Lots float64 `json:"lots"`
	// QuoteToAccount converts the quote currency into the account's. It is 1 for
	// a USD account trading a USD-quoted instrument, and must be supplied
	// otherwise or every figure below is wrong by that rate.
	QuoteToAccount float64 `json:"quoteToAccount"`
}

// Size is the answer: a position, and everything a ticket displays beside it.
type Size struct {
	Lots        float64 `json:"lots"`
	Units       float64 `json:"units"`
	StopPips    float64 `json:"stopPips"`
	StopPoints  float64 `json:"stopPoints"`
	PipValue    float64 `json:"pipValue"`    // per lot, in account currency
	RiskAmount  float64 `json:"riskAmount"`  // what the stop costs
	RiskPct     float64 `json:"riskPct"`     // of balance
	Reward      float64 `json:"reward"`      // what the target pays
	RewardRatio float64 `json:"rewardRatio"` // R:R
	Notional    float64 `json:"notional"`
	Margin      float64 `json:"margin"`
	// Rounded says the lot size was cut to the broker's step, so the realised
	// risk is the figure above and not exactly the percentage asked for.
	Rounded bool `json:"rounded"`
	// Warnings carry anything the trader should see before pressing the button.
	Warnings []string `json:"warnings"`
}

// Calculate sizes a position from risk, or measures the risk of a given one.
func Calculate(req SizeRequest) (Size, error) {
	s := req.Spec
	if err := s.Validate(); err != nil {
		return Size{}, err
	}
	if req.EntryPrice <= 0 || req.StopPrice <= 0 {
		return Size{}, fmt.Errorf("giriş ve stop fiyatı gerekli")
	}
	if req.EntryPrice == req.StopPrice {
		return Size{}, fmt.Errorf("stop giriş fiyatına eşit olamaz")
	}
	long := req.Side != "short"
	if long && req.StopPrice >= req.EntryPrice {
		return Size{}, fmt.Errorf("long işlemde stop girişin altında olmalı")
	}
	if !long && req.StopPrice <= req.EntryPrice {
		return Size{}, fmt.Errorf("short işlemde stop girişin üstünde olmalı")
	}

	rate := req.QuoteToAccount
	if rate <= 0 {
		rate = 1
	}

	out := Size{}
	// Snapped to the tick grid first. Prices only exist on that grid, but binary
	// floating point does not: 1.1000 - 1.0980 comes out as 0.00200000000000009,
	// a 20-pip stop reads as 20.0000000000009 pips, and the lot size rounds down
	// a whole step. Quantising here keeps a round number of pips round.
	distance := quantise(math.Abs(req.EntryPrice-req.StopPrice), s.TickSize)
	out.StopPips = distance / s.PipSize
	if s.TickSize > 0 {
		out.StopPoints = distance / s.TickSize
	}
	out.PipValue = s.PipValuePerLot() * rate
	riskPerLot := out.StopPips * out.PipValue
	if riskPerLot <= 0 {
		return Size{}, fmt.Errorf("stop mesafesi hesaplanamadı")
	}

	switch {
	case req.Lots > 0:
		out.Lots = req.Lots
	case req.Balance > 0 && req.RiskPct > 0:
		out.Lots = req.Balance * req.RiskPct / 100 / riskPerLot
		// Down to the step, never up: rounding a position up spends more than
		// the risk that was authorised. The epsilon absorbs the last unit in the
		// last place, so a lot that is exactly on a step is not pushed below it.
		out.Lots = math.Floor(out.Lots/s.LotStep+1e-9) * s.LotStep
		out.Rounded = true
	default:
		return Size{}, fmt.Errorf("ya lot ya da bakiye ve risk yüzdesi gerekli")
	}

	if s.LotMax > 0 && out.Lots > s.LotMax {
		out.Lots = s.LotMax
		out.Warnings = append(out.Warnings,
			fmt.Sprintf("Lot üst sınıra indirildi (%.2f)", s.LotMax))
	}
	if out.Lots < s.LotMin {
		out.Warnings = append(out.Warnings, fmt.Sprintf(
			"Hesaplanan lot asgari lotun (%.2f) altında — bu stop mesafesinde bu risk yüzdesi taşınamıyor",
			s.LotMin))
		out.Lots = 0
	}
	// Floating point leaves 0.29999999 where 0.30 was meant; the step decides
	// how many decimals are real.
	out.Lots = roundTo(out.Lots, s.LotStep)

	out.Units = out.Lots * s.ContractSize
	out.RiskAmount = out.Lots * riskPerLot
	if req.Balance > 0 {
		out.RiskPct = out.RiskAmount / req.Balance * 100
	}
	out.Notional = out.Units * req.EntryPrice * rate
	if s.Leverage > 0 {
		out.Margin = out.Notional / s.Leverage
	}

	if req.TakeProfit > 0 {
		rewardDist := quantise(math.Abs(req.TakeProfit-req.EntryPrice), s.TickSize)
		wrongSide := (long && req.TakeProfit <= req.EntryPrice) ||
			(!long && req.TakeProfit >= req.EntryPrice)
		if wrongSide {
			out.Warnings = append(out.Warnings, "Hedef, işlemin kâr yönünde değil")
		} else {
			out.Reward = rewardDist / s.PipSize * out.PipValue * out.Lots
			out.RewardRatio = rewardDist / distance
		}
	}
	if req.Balance > 0 && out.Margin > req.Balance {
		out.Warnings = append(out.Warnings, "Gereken teminat bakiyeyi aşıyor")
	}
	return out, nil
}

// roundTo snaps v to the nearest multiple of step.
func roundTo(v, step float64) float64 {
	if step <= 0 {
		return v
	}
	return math.Round(v/step) * step
}

// quantise puts a price distance back on the instrument's tick grid.
func quantise(v, tick float64) float64 {
	if tick <= 0 {
		return v
	}
	return math.Round(v/tick) * tick
}
