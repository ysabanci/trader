package prop

import (
	"math"
	"testing"
	"time"

	"trader/internal/instrument"
)

func ny(day string, hour, minute int) time.Time {
	d, err := time.ParseInLocation("2006-01-02", day, newYork)
	if err != nil {
		panic(err)
	}
	return time.Date(d.Year(), d.Month(), d.Day(), hour, minute, 0, 0, newYork)
}

// A week from a Monday: a night a turn, Wednesday's three for currencies and metals,
// Friday's for indices and energy, one a day for coins.
func TestNights(t *testing.T) {
	const fx, idx, coin = instrument.ClassForex, instrument.ClassIndex, instrument.ClassCrypto
	for _, c := range []struct {
		name              string
		from, to          time.Time
		forex, index, btc int
	}{
		{"aynı gün", ny("2026-12-07", 9, 0), ny("2026-12-07", 16, 59), 0, 0, 0},
		{"dönüşün tam üstü", ny("2026-12-07", 9, 0), ny("2026-12-07", 17, 0), 1, 1, 1},
		{"dönüşte açılan", ny("2026-12-07", 17, 0), ny("2026-12-08", 16, 0), 0, 0, 0},
		{"çarşamba gecesi", ny("2026-12-09", 12, 0), ny("2026-12-10", 9, 0), 3, 1, 1},
		{"cuma gecesi, hafta sonu", ny("2026-12-11", 12, 0), ny("2026-12-13", 18, 0), 1, 3, 3},
		{"pazar akşamı açılan", ny("2026-12-13", 18, 0), ny("2026-12-14", 18, 0), 1, 1, 1},
		{"tam hafta", ny("2026-12-07", 9, 0), ny("2026-12-14", 9, 0), 7, 7, 7},
		{"on gün", ny("2026-12-07", 9, 0), ny("2026-12-17", 9, 0), 7 + 1 + 1 + 3, 7 + 1 + 1 + 1, 10},
		{"kapanış açılıştan önce", ny("2026-12-09", 12, 0), ny("2026-12-07", 9, 0), 0, 0, 0},
		// The clocks go forward on Sunday 14 March 2027: the turn stays at 17:00 there.
		{"saatlerin ileri alındığı hafta sonu", ny("2027-03-12", 16, 0), ny("2027-03-15", 17, 0), 2, 4, 4},
		{"saatlerin geri alındığı hafta sonu", ny("2026-10-30", 16, 30), ny("2026-11-02", 16, 59), 1, 3, 3},
	} {
		if f, i, b := Nights(fx, c.from, c.to), Nights(idx, c.from, c.to), Nights(coin, c.from, c.to); f != c.forex || i != c.index || b != c.btc {
			t.Errorf("%s: forex %d, endeks %d, kripto %d; %d, %d, %d olmalıydı", c.name, f, i, b, c.forex, c.index, c.btc)
		}
	}
	if Nights(instrument.ClassMetal, ny("2026-12-09", 12, 0), ny("2026-12-10", 9, 0)) != 3 || Nights(instrument.ClassEnergy, ny("2026-12-11", 12, 0), ny("2026-12-14", 9, 0)) != 3 {
		t.Error("metal çarşamba, enerji cuma üç kat olmalı")
	}
}

func TestNextNight(t *testing.T) {
	for _, c := range []struct {
		class  instrument.Class
		now    time.Time
		at     time.Time
		nights int
	}{
		{instrument.ClassForex, ny("2026-12-09", 12, 0), ny("2026-12-09", 17, 0), 3},
		{instrument.ClassForex, ny("2026-12-09", 17, 0), ny("2026-12-10", 17, 0), 1},
		{instrument.ClassIndex, ny("2026-12-09", 12, 0), ny("2026-12-09", 17, 0), 1},
		{instrument.ClassForex, ny("2026-12-12", 12, 0), ny("2026-12-14", 17, 0), 1},
		{instrument.ClassCrypto, ny("2026-12-12", 12, 0), ny("2026-12-12", 17, 0), 1},
	} {
		if at, n := NextNight(c.class, c.now); !at.Equal(c.at) || n != c.nights {
			t.Errorf("%s %v: %v (%d); %v (%d) olmalıydı", c.class, c.now, at, n, c.at, c.nights)
		}
	}
}

// Every firm whose programmes are sold here says something of the night.
func TestEveryFirmHasASwapPolicy(t *testing.T) {
	firms := map[string]bool{}
	for _, p := range Presets() {
		firms[p.Firm] = true
		if p.Swap == nil {
			t.Errorf("%s %s: swap bilgisi yok", p.Firm, p.Program)
		}
	}
	if len(firms) != len(swapPolicies) {
		t.Errorf("%d firma, %d swap bilgisi", len(firms), len(swapPolicies))
	}
	free, takes, unsaid := 0, 0, 0
	for firm, p := range swapPolicies {
		if !firms[firm] {
			t.Errorf("%s: böyle bir firma yok", firm)
		}
		rates := SwapRates(firm)
		if p.Takes != (rates != nil) || p.Takes && p.Unsaid || p.SellsFree && !p.Takes {
			t.Errorf("%s: %+v, %d oran", firm, p, len(rates))
		}
		_, own := swapTables[firm]
		if p.Takes && p.Approx == own {
			t.Errorf("%s: yaklaşık %v ama tablosu %v", firm, p.Approx, own)
		}
		if p.SellsFree {
			free++
		}
		if p.Takes {
			takes++
		}
		if p.Unsaid {
			unsaid++
		}
	}
	if free != 14 || takes != 35 || unsaid != 3 {
		t.Errorf("swapsız satan %d, alan %d, yazmayan %d", free, takes, unsaid)
	}
	if SwapPolicyOf("Bilinmeyen") != nil || SwapRates("Bilinmeyen") != nil {
		t.Error("bilinmeyen firmaya oran uyduruldu")
	}
}

// What a lot costs a night, against the figures the firms show.
func TestSwapRates(t *testing.T) {
	for _, c := range []struct {
		firm, symbol, side    string
		price, contract, rate float64
		want                  float64
		approx                bool
	}{
		{"FTMO", "binancef:XAUUSDT", "long", 3607.6, 100, 1, -75, false},
		{"FTMO", "binancef:XAUUSDT", "short", 3607.6, 100, 1, -42, false},
		{"FTMO", "yahoo:EURUSD=X", "long", 1.067, 100000, 1, -8.16, false},
		{"FTMO", "yahoo:USDJPY=X", "short", 162.739, 100000, 1 / 162.739, -11.669, false},
		{"FTMO", "hl:XYZ100", "long", 27924, 1, 1, -7.1021, false},
		{"FTMO", "binance:BTCUSDT", "short", 48000, 1, 1, -40, false}, // 30 % a year of 360 days
		{"FTMO", "yahoo:USDTRY=X", "long", 43, 100000, 1.0 / 43, 0, false},
		{"FundedNext", "yahoo:EURUSD=X", "short", 1.067, 100000, 1, -32.1, false},
		{"FundedNext", "binancef:XAGUSDT", "long", 42, 5000, 1, -2.5, false},
		{"FundedNext", "binance:BTCUSDT", "short", 48000, 1, 1, -126, false},
		{"FundedNext", "hl:SP500", "long", 7400, 1, 1, -1.8806, true},
		{"BrightFunded", "yahoo:EURUSD=X", "long", 1.067, 100000, 1, -10.33, false},
		{"BrightFunded", "binancef:XAUUSDT", "short", 3607.6, 100, 1, -71.18, false},
		{"BrightFunded", "binancef:CLUSDT", "short", 80, 1000, 1, -23.27, true},
		{"Breakout", "binance:BTCUSDT", "long", 48000, 1, 1, -15.84, false},
		{"Breakout", "binancef:XAUUSDT", "short", 3600, 100, 1, -118.8, false},
		{"For Traders", "yahoo:EURUSD=X", "short", 1.06, 100000, 1, -5.3, false},
		{"The5ers", "binancef:XAUUSDT", "long", 3607.6, 100, 1, -75, true},
	} {
		r, ok := SwapRateIn(SwapRates(c.firm), c.symbol)
		if got := r.Lot(c.side, c.price, c.contract, c.rate); math.Abs(got-c.want) > 0.002 || ok && r.Approx != c.approx {
			t.Errorf("%s %s %s: %.4f (yaklaşık %v); %.4f (%v) olmalıydı", c.firm, c.symbol, c.side, got, r.Approx, c.want, c.approx)
		}
	}
	for _, firm := range []string{"Maven Trading", "Apex", "HyroTrader"} {
		if _, ok := SwapRateIn(SwapRates(firm), "binance:BTCUSDT"); ok {
			t.Errorf("%s swap kesiyor", firm)
		}
	}
}
