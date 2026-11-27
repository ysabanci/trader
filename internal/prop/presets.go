package prop

// Presets are starting points transcribed from each firm's published rules on
// 18 August 2026:
//
//	FTMO      https://ftmo.com/en/trading-objectives/
//	Finotive  https://finotivefunding.com/rules
//
// They are copied into an editable profile rather than used directly, because
// firms change these numbers and a stale constant compiled into a binary is
// worse than no preset at all. Whatever a preset says, the account's own
// dashboard is the authority.
func Presets() []Profile {
	return []Profile{
		{
			Name: "FTMO 2 Adım — Faz 1", Firm: "FTMO",
			InitialBalance: 100000, Currency: "USD",
			ProfitTargetPct: 10,
			DailyLossPct:    5, ResetHour: 0, ResetZone: "Europe/Prague",
			MaxLossPct: 10, MaxLossMode: Static,
			MinTradingDays: 4,
			Note:           "Günlük limit 00:00 CE(S)T bakiyesinden ölçülür; toplam limit sabittir.",
		},
		{
			Name: "FTMO 2 Adım — Faz 2 (Doğrulama)", Firm: "FTMO",
			InitialBalance: 100000, Currency: "USD",
			ProfitTargetPct: 5,
			DailyLossPct:    5, ResetHour: 0, ResetZone: "Europe/Prague",
			MaxLossPct: 10, MaxLossMode: Static,
			MinTradingDays: 4,
		},
		{
			Name: "FTMO 1 Adım", Firm: "FTMO",
			InitialBalance: 100000, Currency: "USD",
			ProfitTargetPct: 10,
			DailyLossPct:    3, ResetHour: 0, ResetZone: "Europe/Prague",
			MaxLossPct: 10, MaxLossMode: TrailingEOD, TrailStopsAtInitial: true,
			BestDaySharePct: 50,
			Note: "Toplam limit en yüksek gün sonu bakiyesini takip eder ve yalnızca yükselir. " +
				"En iyi gün, kârlı günler toplamının %50'sini aşamaz — ihlal değildir ama ödemeyi bekletir. " +
				"Takibin başlangıç bakiyesinde durup durmadığını kendi paneline karşı doğrula.",
		},
		{
			Name: "FTMO Fonlanmış Hesap", Firm: "FTMO",
			InitialBalance: 100000, Currency: "USD",
			DailyLossPct: 5, ResetHour: 0, ResetZone: "Europe/Prague",
			MaxLossPct: 10, MaxLossMode: Static,
			Note: "Kâr hedefi yok; sadece zarar limitleri işler.",
		},
		{
			Name: "Finotive Challenge", Firm: "Finotive Funding",
			InitialBalance: 100000, Currency: "USD",
			DailyLossPct: 4, ResetHour: 23, ResetZone: "Europe/Berlin",
			MaxLossPct: 7.5, MaxLossMode: Static,
			MinProfitableDays: 3, ProfitableDayPct: 0.5,
			Note: "Günlük limit bir önceki günün 23:00 CET kapanış bakiyesinden ölçülür. " +
				"Kârlı gün, açılış bakiyesinin 0.5% üzerinde kapanan gündür.",
		},
		{
			Name: "Finotive Instant — Standard", Firm: "Finotive Funding",
			InitialBalance: 100000, Currency: "USD",
			DailyLossPct: 3.5, ResetHour: 23, ResetZone: "Europe/Berlin",
			MaxLossPct: 7, MaxLossMode: Static,
			Note: "Sembol başına 1.5% dalgalanma eşiği ayrıca uygulanır; bu profil onu modellemez.",
		},
		{
			Name: "Finotive Instant — Lite", Firm: "Finotive Funding",
			InitialBalance: 100000, Currency: "USD",
			DailyLossPct: 3, ResetHour: 23, ResetZone: "Europe/Berlin",
			MaxLossPct: 6, MaxLossMode: Static,
			MinProfitableDays: 5, ProfitableDayPct: 0.5,
		},
		{
			Name: "Finotive Pro", Firm: "Finotive Funding",
			InitialBalance: 100000, Currency: "USD",
			ProfitTargetPct: 5,
			DailyLossPct:    5, ResetHour: 23, ResetZone: "Europe/Berlin",
			MaxLossPct: 10, MaxLossMode: Static,
			MinProfitableDays: 2, ProfitableDayPct: 0.5,
			Note: "Kâr hedefi üç aylıktır. Haftalık işlem sayısı ve hacmi ortalamanın ±%25'i " +
				"içinde kalmalıdır; bu profil o kuralı modellemez.",
		},
	}
}
