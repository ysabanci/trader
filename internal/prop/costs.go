package prop

import "trader/internal/instrument"

// Cost is what a round turn, in and out together, takes: dollars for each lot
// and a share of what the lot is worth when it is opened.
type Cost struct {
	Lot float64 `json:"lot,omitempty"`
	Pct float64 `json:"pct,omitempty"`
}

// On is the cost of one lot worth value dollars.
func (c Cost) On(value float64) float64 { return c.Lot + value*c.Pct/100 }

// Costs is what a firm takes for dealing, by the class of the instrument. A
// lot is the one the demo account deals in: 100,000 units of a currency, 100
// oz of gold, 1,000 barrels, one dollar a point on an index, one coin.
//
// Where a firm's own lot is of another size, or it charges by the lot for
// coins that cost a cent and coins that cost a fortune alike, the number would
// be wrong here; it stands in Note instead and is not charged.
type Costs struct {
	Forex   Cost `json:"forex"`
	Metals  Cost `json:"metals"`
	Energy  Cost `json:"energy"`
	Indices Cost `json:"indices"`
	Crypto  Cost `json:"crypto"`
	// FundedOnly says the evaluation is free of it.
	FundedOnly bool   `json:"fundedOnly,omitempty"`
	Note       string `json:"note,omitempty"`
	// Secondhand says the firm does not state it on a page a program can
	// open: it comes from what others write about the firm.
	Secondhand bool `json:"secondhand,omitempty"`
}

// Of is the cost for one class of instrument.
func (c Costs) Of(class instrument.Class) Cost {
	switch class {
	case instrument.ClassForex, instrument.ClassForexJPY:
		return c.Forex
	case instrument.ClassMetal:
		return c.Metals
	case instrument.ClassEnergy:
		return c.Energy
	case instrument.ClassCrypto:
		return c.Crypto
	}
	return c.Indices
}

func perLot(v float64) Cost { return Cost{Lot: v} }
func share(v float64) Cost  { return Cost{Pct: v} }

// costsOf is the firm's costs, the programme's own where it has them; nil
// where they are not known.
func costsOf(firm, program string) *Costs {
	if c, ok := costs[firm+"/"+program]; ok {
		return &c
	}
	if c, ok := costs[firm]; ok {
		return &c
	}
	return nil
}

const (
	rawAccount = "Raw (ham spread) hesabın komisyonu; Standard hesapta komisyon yok, spread daha geniştir."
	contracts  = "Komisyon kontrat başına alınır; demo hesap kontratla değil lotla işlem yaptığı için burada sayılmaz."
)

// costs is read off the firms' own help pages and off the listing they keep
// with their platform (ctrader.com/prop-firms) on PresetsRead.
var costs = map[string]Costs{
	"Alpha Capital":           {Forex: perLot(5), Metals: perLot(5), Energy: perLot(5), Note: rawAccount},
	"AquaFunded":              {Forex: perLot(5), Metals: perLot(5), Energy: perLot(5), Secondhand: true},
	"Atlas Funded":            {Forex: perLot(6), Metals: perLot(6), Secondhand: true},
	"Audacity Capital":        {Forex: perLot(6), Metals: perLot(6), Energy: perLot(6), Secondhand: true, Note: "Endekste de lot başına komisyon alıyor; lotunun büyüklüğünü yazmadığı için burada sayılmaz."},
	"BEM Funding":             {Forex: perLot(4), Metals: share(0.0007), Crypto: share(0.025)},
	"Blue Guardian":           {Forex: perLot(5), Metals: perLot(5), Energy: perLot(5), Secondhand: true},
	"Blueberry Funded":        {Forex: perLot(7), Metals: perLot(7), Secondhand: true},
	"Breakout":                {Metals: share(0.04), Energy: share(0.04), Indices: share(0.04), Crypto: share(0.08), Note: "Açık pozisyondan ayrıca günde %0.033 swap alır; burada sayılmaz."},
	"BrightFunded":            {Forex: perLot(3), Metals: share(0.001), Energy: share(0.001), Crypto: share(0.024)},
	"City Traders Imperium":   {Forex: perLot(5), Metals: perLot(5), Indices: perLot(0.5), Secondhand: true},
	"Crypto Fund Trader":      {Forex: perLot(5), Metals: share(0.001), Energy: share(0.001), Indices: share(0.01), Crypto: share(0.065), Note: "Match-Trader, MT5 ve kendi terminalinde; Bybit hesabında Bybit'in komisyonu geçerli."},
	"E8 Markets":              {Forex: perLot(5), Metals: perLot(6), Secondhand: true, Note: rawAccount + " Kriptoda coin başına komisyonu burada sayılmaz."},
	"Finotive Funding":        {Forex: perLot(5), Metals: perLot(6), Energy: perLot(6), Crypto: share(0.06), Secondhand: true},
	"Fintokei":                {Forex: perLot(6), Metals: perLot(6)},
	"For Traders":             {Forex: perLot(3), Metals: perLot(3), Energy: perLot(3), Crypto: share(0.01)},
	"FTMO":                    {Forex: perLot(5), Metals: share(0.0014), Crypto: share(0.065)},
	"Funded Trader Markets":   {Forex: perLot(7), Metals: perLot(7), Energy: perLot(7), Note: "Gecelik swap almıyor."},
	"FundedNext":              {Forex: perLot(5), Metals: share(0.0016), Energy: perLot(5), Crypto: share(0.04)},
	"FundedNext/Stellar Lite": {Forex: perLot(7), Metals: share(0.0016), Energy: perLot(7), Crypto: share(0.04)},
	"FunderPro":               {Forex: perLot(5), Metals: perLot(7), FundedOnly: true, Note: "Endeks ve kriptoda da lot başına 7 $ alıyor; lotunun büyüklüğünü yazmadığı için burada sayılmaz."},
	"Funding Traders":         {Forex: perLot(3), Metals: perLot(3), Energy: perLot(3), FundedOnly: true},
	"FundingPips":             {Forex: perLot(5), Metals: perLot(5), Crypto: share(0.04), Note: "Swing ya da swapsız ek seçeneğinde forex ve metal 10 $."},
	"FXIFY":                   {Forex: perLot(6), Metals: perLot(6), Energy: perLot(6), Secondhand: true, Note: "Raw hesabın komisyonu; All-In hesapta yok. Endekste de lot başına 6 $ alıyor; lotunun büyüklüğünü yazmadığı için burada sayılmaz."},
	"Goat Funded Trader":      {Forex: perLot(5), Metals: perLot(5), Secondhand: true},
	"HyroTrader":              {Crypto: share(0.11), Secondhand: true, Note: "Bybit'in piyasa emri komisyonunu benzetiyor (her yönde %0.055)."},
	"IC Funded":               {Forex: perLot(3.5), Metals: perLot(3.5)},
	"Instant Funding":         {Forex: perLot(5), Metals: perLot(5), Energy: perLot(2), Note: "RAW hesabın komisyonu; komisyonsuz hesapta yok. Endekste lot başına 2 $ alıyor; lotunun büyüklüğünü yazmadığı için burada sayılmaz."},
	"Lark Funding":            {Forex: perLot(7), Metals: perLot(7), Secondhand: true},
	"Leveraged":               {Forex: perLot(4), Metals: perLot(4)},
	"Maven Trading":           {Forex: perLot(4), Metals: perLot(6), Energy: perLot(6)},
	"Nordic Funder":           {Forex: perLot(7), Metals: perLot(7)},
	"OneFunded":               {Forex: perLot(4), Secondhand: true},
	"QT Funded":               {Forex: perLot(4), Metals: perLot(4), Energy: perLot(4), Note: "Endeks ve kriptoda da lot başına 4 $ alıyor; lotunun büyüklüğünü yazmadığı için burada sayılmaz."},
	"SFX Funded":              {Forex: perLot(4), Metals: perLot(4), Energy: perLot(4), Indices: perLot(0.4)},
	"The Trading Pit":         {Forex: perLot(4), Metals: share(0.0014), Crypto: share(0.05)},
	"The5ers":                 {Forex: perLot(4), Metals: share(0.0008), Energy: share(0.03), Crypto: share(0.03)},
	"ThinkCapital":            {Secondhand: true, Note: "ThinkTrader'da komisyon almıyor, payını spread'den alıyor."},
	"Top One Trader":          {Forex: perLot(4), Metals: perLot(4), Note: "Endekste de lot başına 4 $ alıyor; lotunun büyüklüğünü yazmadığı için burada sayılmaz."},
	"WSFunded":                {Forex: perLot(3), Metals: perLot(3), Energy: perLot(3)},

	"Apex":            {Note: contracts},
	"MyFundedFutures": {Note: contracts},
	"Topstep":         {Note: contracts},
	"TradeDay":        {Note: contracts},
}

// listing is a firm's page in the directory cTrader keeps with the firms.
const listing = "https://ctrader.com/prop-firms/"

// costPages is where each firm states its commission, word for word as the
// page had it on PresetsRead.
var costPages = map[string]struct {
	url  string
	says []string
}{
	"Alpha Capital":         {"https://help.alphacapitalgroup.uk/en/articles/8420066-are-there-commission-fees", []string{"$2.5 per lot"}},
	"BEM Funding":           {listing + "bemfunding", []string{"$4 per lot round turn on FX; 0.0007% on metals; none on indices and energy; 0.025% on crypto"}},
	"Crypto Fund Trader":    {"https://cryptofundtrader.com/faq/", []string{"0.0325% per side", "0.0005% per side", "$2.5 per lot per side", "0.005% per lot per side"}},
	"Fintokei":              {"https://www.fintokei.com/symbols", []string{"6$"}},
	"For Traders":           {"https://help.fortraders.com/en/articles/8075316-what-s-the-commission-at-for-traders", []string{"$3 per lot", "0.005%"}},
	"FTMO":                  {listing + "ftmo", []string{"$5 per lot on FX; 0.0014% per volume on metals", "0.0650% per volume on crypto"}},
	"Funded Trader Markets": {"https://intercom.help/fundedtradermarkets/en/articles/9999550-what-is-the-commission-fee-per-position", []string{"$7 per lot (round turn)"}},
	"FundedNext":            {listing + "fundednext", []string{"$5 per lot on FX and energy (1 Step and 2 Steps), $7 per lot on 2 Steps Lite; 0.0016%"}},
	"FunderPro":             {"https://support.funderpro.com/en/articles/378183-where-to-view-live-spreads-commissions-per-lot", []string{"$5/lot", "$7/lot"}},
	"Funding Traders":       {"https://fundingtraders.com/help/en/articles/13399206-2-step-pro", []string{"$3/lot"}},
	"Instant Funding":       {listing + "instantfunding", []string{"none or $5 per lot on FX and metals; none or $2 per lot on indices and energy"}},
	"Leveraged":             {listing + "leveraged", []string{"$4 per lot round trip on FX and metals; none on indices, energy, crypto and stocks"}},
	"Nordic Funder":         {"https://www.nordicfunder.com/", []string{"$7 round turn"}},
	"The Trading Pit":       {listing + "thetradingpit", []string{"$4 per 1 lot on FX; 0.0014% on metals; none on indices, energy and stocks; 0.05% on crypto"}},
	"The5ers":               {listing + "the5ers", []string{"$4 per lot on FX; 0.0008% per lot on metals; none on indices; 0.03% per lot on energy and crypto"}},
	"Top One Trader":        {listing + "topone", []string{"$2 per lot per side"}},
	"WSFunded":              {listing + "wsfunded", []string{"$3 per lot on FX, metals and energy; no commission on indices and crypto"}},
}
