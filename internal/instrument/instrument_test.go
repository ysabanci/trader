package instrument

import (
	"math"
	"testing"
)

func near(t *testing.T, got, want, tol float64, what string) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s: %.6f, beklenen %.6f", what, got, want)
	}
}

// TestPipValuesMatchTheIndustryFigures checks the numbers a trader already knows
// by heart. If one standard lot of EURUSD is not $10 a pip, everything sized
// from this package is wrong and nothing else in the file matters.
func TestPipValuesMatchTheIndustryFigures(t *testing.T) {
	for _, tc := range []struct {
		ref  string
		want float64 // per standard lot, in quote currency
	}{
		{"yahoo:EURUSD=X", 10},   // 100.000 × 0,0001
		{"yahoo:GBPUSD=X", 10},   //
		{"yahoo:USDJPY=X", 1000}, // 100.000 × 0,01, yen cinsinden
		{"XAUUSD", 10},           // 100 ons × 0,1
		{"XAGUSD", 50},           // 5.000 ons × 0,01
	} {
		t.Run(tc.ref, func(t *testing.T) {
			s := Infer(tc.ref)
			near(t, s.PipValuePerLot(), tc.want, 1e-9, "pip değeri")
		})
	}
}

func TestInferPicksTheRightClass(t *testing.T) {
	for _, tc := range []struct {
		ref   string
		class Class
		pip   float64
	}{
		{"yahoo:EURUSD=X", ClassForex, 0.0001},
		{"yahoo:USDTRY=X", ClassForex, 0.0001},
		{"yahoo:USDJPY=X", ClassForexJPY, 0.01},
		{"yahoo:GC=F", ClassMetal, 0.1},
		{"binance:PAXGUSDT", ClassMetal, 0.1}, // real-time gold, sized as XAUUSD
		{"yahoo:SI=F", ClassMetal, 0.01},
		{"binancef:XPTUSDT", ClassMetal, 0.1}, // Tether's in the name makes it no coin
		{"binancef:COPPERUSDT", ClassMetal, 0.001},
		{"yahoo:CL=F", ClassEnergy, 0.01},
		{"yahoo:^GSPC", ClassIndex, 1},
		{"binance:BTCUSDT", ClassCrypto, 1},
		{"ETHUSDT", ClassCrypto, 1},
	} {
		t.Run(tc.ref, func(t *testing.T) {
			s := Infer(tc.ref)
			if s.Class != tc.class {
				t.Fatalf("sınıf %q, beklenen %q", s.Class, tc.class)
			}
			near(t, s.PipSize, tc.pip, 1e-12, "pip büyüklüğü")
		})
	}
}

// TestJPYPairQuoteCurrency guards the case that makes conversion necessary.
func TestJPYPairQuoteCurrency(t *testing.T) {
	if q := Infer("yahoo:USDJPY=X").QuoteCurrency; q != "JPY" {
		t.Fatalf("kotasyon para birimi %q, JPY olmalı", q)
	}
	if q := Infer("yahoo:EURUSD=X").QuoteCurrency; q != "USD" {
		t.Fatalf("kotasyon para birimi %q, USD olmalı", q)
	}
}

/* ── sizing ─────────────────────────────────────────────────────────── */

func TestRiskSizingMatchesTheHandCalculation(t *testing.T) {
	// 100.000 hesap, %1 risk = 1.000 dolar. EURUSD'de 20 pip stop,
	// pip başına lot başına 10 dolar -> 1.000 / (20 × 10) = 5,00 lot.
	got, err := Calculate(SizeRequest{
		Spec: Infer("yahoo:EURUSD=X"), Balance: 100000, RiskPct: 1,
		EntryPrice: 1.1000, StopPrice: 1.0980, Side: "long",
	})
	if err != nil {
		t.Fatal(err)
	}
	near(t, got.StopPips, 20, 1e-6, "stop pip")
	near(t, got.PipValue, 10, 1e-9, "pip değeri")
	near(t, got.Lots, 5, 1e-9, "lot")
	near(t, got.RiskAmount, 1000, 1e-6, "risk tutarı")
	near(t, got.RiskPct, 1, 1e-9, "risk yüzdesi")
	// 5 lot × 100.000 birim × 1,10 = 550.000 nominal, 1:100 kaldıraçta 5.500 teminat.
	near(t, got.Notional, 550000, 1e-6, "nominal")
	near(t, got.Margin, 5500, 1e-6, "teminat")
}

func TestGoldSizing(t *testing.T) {
	// 100.000 hesap, %1 = 1.000 dolar. Altında 5 dolarlık stop = 50 pip,
	// pip başına 10 dolar -> 1.000 / 500 = 2,00 lot.
	got, err := Calculate(SizeRequest{
		Spec: Infer("XAUUSD"), Balance: 100000, RiskPct: 1,
		EntryPrice: 2400, StopPrice: 2395, Side: "long",
	})
	if err != nil {
		t.Fatal(err)
	}
	near(t, got.StopPips, 50, 1e-6, "stop pip")
	near(t, got.Lots, 2, 1e-9, "lot")
	near(t, got.RiskAmount, 1000, 1e-6, "risk tutarı")
}

// TestQuoteConversionChangesTheSize is the JPY case: without the rate every
// figure is wrong by exactly that rate.
func TestQuoteConversionChangesTheSize(t *testing.T) {
	req := SizeRequest{
		Spec: Infer("yahoo:USDJPY=X"), Balance: 100000, RiskPct: 1,
		EntryPrice: 150.00, StopPrice: 149.70, Side: "long",
	}
	// 30 pip stop. Pip değeri lot başına 1000 JPY; 150 kurunda 6,667 dolar.
	req.QuoteToAccount = 1 / 150.0
	got, err := Calculate(req)
	if err != nil {
		t.Fatal(err)
	}
	near(t, got.StopPips, 30, 1e-6, "stop pip")
	near(t, got.PipValue, 1000.0/150.0, 1e-9, "dolara çevrilmiş pip değeri")
	// 1.000 / (30 × 6,6667) = 5,00 lot
	near(t, got.Lots, 5, 1e-6, "lot")

	// Çevrimsiz hâli pip değerini yen sanır ve pozisyonu 150 kat küçültür.
	req.QuoteToAccount = 1
	raw, err := Calculate(req)
	if err != nil {
		t.Fatal(err)
	}
	if raw.Lots >= got.Lots {
		t.Fatalf("çevrimsiz lot daha küçük olmalıydı: %.4f vs %.4f", raw.Lots, got.Lots)
	}
}

// TestLotsAreRoundedDownNeverUp keeps a position from spending more than the
// risk that was authorised.
func TestLotsAreRoundedDownNeverUp(t *testing.T) {
	got, err := Calculate(SizeRequest{
		Spec: Infer("yahoo:EURUSD=X"), Balance: 10000, RiskPct: 1,
		EntryPrice: 1.1000, StopPrice: 1.0977, Side: "long", // 23 pip
	})
	if err != nil {
		t.Fatal(err)
	}
	// 100 / (23 × 10) = 0,4348 -> 0,43
	near(t, got.Lots, 0.43, 1e-9, "lot")
	if got.RiskAmount > 100 {
		t.Fatalf("gerçekleşen risk izin verileni aşamaz: %.4f", got.RiskAmount)
	}
}

func TestGivenLotsReportsTheRiskItCarries(t *testing.T) {
	got, err := Calculate(SizeRequest{
		Spec: Infer("yahoo:EURUSD=X"), Balance: 100000,
		EntryPrice: 1.1000, StopPrice: 1.0950, Side: "long", Lots: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	// 50 pip × 10 dolar × 2 lot = 1.000 dolar = %1
	near(t, got.RiskAmount, 1000, 1e-6, "risk tutarı")
	near(t, got.RiskPct, 1, 1e-9, "risk yüzdesi")
}

func TestRewardRatio(t *testing.T) {
	got, err := Calculate(SizeRequest{
		Spec: Infer("yahoo:EURUSD=X"), Balance: 100000, RiskPct: 1,
		EntryPrice: 1.1000, StopPrice: 1.0980, TakeProfit: 1.1060, Side: "long",
	})
	if err != nil {
		t.Fatal(err)
	}
	near(t, got.RewardRatio, 3, 1e-9, "R:R")
	near(t, got.Reward, 3000, 1e-6, "kâr tutarı")
}

func TestTooTightAnAccountWarnsInsteadOfSizingBelowTheMinimum(t *testing.T) {
	// 200 dolarlık hesapta %1 = 2 dolar; 50 pip stopta 0,004 lot gerekir,
	// asgari 0,01'in altında.
	got, err := Calculate(SizeRequest{
		Spec: Infer("yahoo:EURUSD=X"), Balance: 200, RiskPct: 1,
		EntryPrice: 1.1000, StopPrice: 1.0950, Side: "long",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Lots != 0 {
		t.Fatalf("asgari lotun altında pozisyon önerilmemeli: %.4f", got.Lots)
	}
	if len(got.Warnings) == 0 {
		t.Fatal("uyarı bekleniyordu")
	}
}

func TestCalculateRejectsAStopOnTheWrongSide(t *testing.T) {
	for _, tc := range []struct {
		name        string
		side        string
		entry, stop float64
	}{
		{"long stop üstte", "long", 1.10, 1.11},
		{"short stop altta", "short", 1.10, 1.09},
		{"stop girişe eşit", "long", 1.10, 1.10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Calculate(SizeRequest{
				Spec: Infer("yahoo:EURUSD=X"), Balance: 1000, RiskPct: 1,
				EntryPrice: tc.entry, StopPrice: tc.stop, Side: tc.side,
			})
			if err == nil {
				t.Fatal("kabul edilmemeliydi")
			}
		})
	}
}

func TestTakeProfitOnTheWrongSideWarns(t *testing.T) {
	got, err := Calculate(SizeRequest{
		Spec: Infer("yahoo:EURUSD=X"), Balance: 100000, RiskPct: 1,
		EntryPrice: 1.1000, StopPrice: 1.0980, TakeProfit: 1.0900, Side: "long",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.RewardRatio != 0 {
		t.Fatal("yanlış yöndeki hedef için oran hesaplanmamalı")
	}
	if len(got.Warnings) == 0 {
		t.Fatal("uyarı bekleniyordu")
	}
}

func TestSpecValidateRejectsUnusableContracts(t *testing.T) {
	base := Infer("yahoo:EURUSD=X")
	for _, mut := range []func(*Spec){
		func(s *Spec) { s.ContractSize = 0 },
		func(s *Spec) { s.PipSize = 0 },
		func(s *Spec) { s.LotStep = 0 },
		func(s *Spec) { s.LotMin, s.LotMax = 10, 1 },
	} {
		s := base
		mut(&s)
		if err := s.Validate(); err == nil {
			t.Fatalf("geçersiz sözleşme kabul edildi: %+v", s)
		}
	}
}

// TestRoundStopDistancesStayRound is the regression guard for binary floating
// point. A 20-pip stop on EURUSD subtracts to 0.00200000000000009, which reads
// as 20.0000000000009 pips and used to knock the position down a whole lot step
// — a quiet, permanent tax on every correctly sized trade.
func TestRoundStopDistancesStayRound(t *testing.T) {
	for _, tc := range []struct {
		name        string
		ref         string
		entry, stop float64
		rate        float64
		wantPips    float64
	}{
		{"eurusd 20", "yahoo:EURUSD=X", 1.1000, 1.0980, 1, 20},
		{"eurusd 50", "yahoo:EURUSD=X", 1.2345, 1.2295, 1, 50},
		{"gbpusd 10", "yahoo:GBPUSD=X", 1.3000, 1.2990, 1, 10},
		{"usdjpy 30", "yahoo:USDJPY=X", 150.00, 149.70, 1 / 150.0, 30},
		{"altın 50", "XAUUSD", 2400, 2395, 1, 50},
		{"altın 43", "XAUUSD", 1987.40, 1983.10, 1, 43},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := Infer(tc.ref)
			got, err := Calculate(SizeRequest{
				Spec: spec, Balance: 100000, RiskPct: 1, QuoteToAccount: tc.rate,
				EntryPrice: tc.entry, StopPrice: tc.stop, Side: "long",
			})
			if err != nil {
				t.Fatal(err)
			}
			if math.Abs(got.StopPips-tc.wantPips) > 1e-9 {
				t.Fatalf("stop %.10f pip, tam %.0f olmalı", got.StopPips, tc.wantPips)
			}
			// Sizing rounds down to the lot step, so the realised risk sits at or
			// just under the request — never above it, and never a whole step
			// under, which is what the floating-point bug produced.
			if got.RiskPct > 1+1e-9 {
				t.Fatalf("gerçekleşen risk izin verileni aştı: %%%.6f", got.RiskPct)
			}
			stepRisk := got.StopPips * got.PipValue * spec.LotStep / 100000 * 100
			if got.RiskPct < 1-stepRisk-1e-9 {
				t.Fatalf("risk bir lot adımından fazla düştü: %%%.6f (adım %%%.6f)",
					got.RiskPct, stepRisk)
			}
		})
	}
}
