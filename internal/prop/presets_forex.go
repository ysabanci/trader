package prop

// forexFirms adds the firms whose accounts trade forex and the CFDs beside it.
func forexFirms(b *book) {
	const ftmo = "https://ftmo.com/en/trading-objectives/"
	b.add("FTMO",
		with(Preset{
			Program: "2-Step", Source: ftmo, FeeCurrency: "EUR", Phases: steps(10, 5, 4, 0),
			Rules: reset(Profile{DailyLossPct: 5, MaxLossPct: 10,
				Note: "Swing hesabında (17 Aralık 2026'dan sonra, bazı ülkelerde) günlük limit %3, Faz 2 hedefi %6."}, 0, 0, "Europe/Prague"),
		}, fees, 10, 89, 25, 250, 50, 345, 100, 540, 200, 1080),
		with(Preset{
			Program: "1-Step", Source: ftmo, FeeCurrency: "EUR", Phases: one(10, 0, 0),
			Rules: reset(Profile{DailyLossPct: 3, MaxLossPct: 10, MaxLossMode: TrailingEOD, BestDaySharePct: 50,
				Note: "Taban en yüksek gün sonu bakiyesini izler ve başlangıçta durmaz. En iyi gün, toplam kârın %50'sini geçemez (12 Ekim 2026'dan sonraki hesaplar)."}, 0, 0, "Europe/Prague"),
		}, fees, 10, 79, 25, 199, 50, 319, 100, 499, 200, 999),
	)

	const fnext = "https://fundednext.com/cfds/"
	b.add("FundedNext",
		with(Preset{
			Program: "Stellar 2-Step", Source: fnext + "stellar-2-step", Phases: steps(8, 5, 5, 0),
			Rules: server(Profile{DailyLossPct: 5, MaxLossPct: 10}),
		}, fees, 6, 59.99, 15, 119.99, 25, 199.99, 50, 299.99, 100, 549.99, 200, 1099.99),
		with(Preset{
			Program: "Stellar 1-Step", Source: fnext + "stellar-1-step", Phases: one(10, 2, 0),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 6}),
		}, fees, 6, 65.99, 15, 129.99, 25, 219.99, 50, 329.99, 100, 569.99, 200, 1099.99),
		with(Preset{
			Program: "Stellar Lite", Source: fnext + "stellar-lite", Phases: steps(8, 4, 2, 0),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 8}),
		}, fees, 5, 32.99, 10, 59.99, 25, 139.99, 50, 229.99, 100, 399.99, 200, 798.99),
	)

	// High Stakes tightens its limits from 50K up.
	highStakes := func(name string, target float64, small, large []float64) Preset {
		r := server(Profile{DailyLossPct: 5, MaxLossPct: 10, DailyOfDayStart: true, ProfitableDayPct: 0.5,
			Note: higher})
		tight := r
		tight.DailyLossPct, tight.MaxLossPct = 4, 8
		return Preset{
			Program: name, Source: "https://the5ers.com/high-stakes/", Rules: r,
			Phases: steps(target, 5, 0, 3), Sizes: append(fees(r, small...), fees(tight, large...)...),
		}
	}
	bootcamp := func(name string, fee float64, sizes ...float64) Preset {
		r := server(Profile{MaxLossPct: 5, Note: "Üç adım, her adımda hesap büyür; hedef ve limit aynıdır. Ücret ilk adımda bir kez ödenir. Fonlanınca toplam limit %4'e iner ve %3 günlük durdurma gelir."})
		p := Preset{Program: name, Source: "https://the5ers.com/bootcamp/", Rules: r,
			Phases: Funded(one(6, 0, 0), Phase{Name: FundedPhase, DailyLossPct: 3, DailyPauses: true, MaxLossPct: 4})}
		for _, s := range sizes {
			p.Sizes = append(p.Sizes, fees(r, s, fee)...)
		}
		return p
	}
	const growth = "https://the5ers.com/hyper-growth/"
	b.add("The5ers",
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
	b.add("FundingPips",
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
	six := alphaOne("One 6%", 6, 3, 4, 5, 37, 10, 67, 25, 157, 50, 237, 100, 397, 200, 647)
	six.Phases = Funded(six.Phases, Phase{Name: FundedPhase, DailyLossPct: 4})
	b.add("Alpha Capital",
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
		six,
		alphaOne("One 10%", 10, 4, 6, 5, 47, 10, 87, 25, 187, 50, 277, 100, 477, 200, 947),
		alphaOne("One 12%", 12, 5, 8, 5, 57, 10, 107, 25, 217, 50, 347, 100, 587),
	)

	// E8 prices the set-ups it offers first; the article below lists them.
	const e8 = "https://help.e8markets.com/en/articles/8880316-what-is-the-custom-account"
	b.add("E8 Markets",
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

	b.add("Goat Funded Trader",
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
	b.add("Blueberry Funded",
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
	b.add("Maven Trading",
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
	b.add("FXIFY",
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
	b.add("City Traders Imperium",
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
	b.add("ThinkCapital",
		with(Preset{
			Program: "One Step", Source: think + "lightning/", AssumedReset: true, Phases: one(10, 3, 0),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 6, MaxLossMode: TrailingBalance, TrailStopsAtInitial: true}),
		}, fees, 5, 59, 10, 99, 25, 199, 50, 299, 100, 499),
		with(Preset{
			Program: "Two Step", Source: think + "dual-step/", AssumedReset: true, Phases: Funded(steps(9, 5, 3, 0), Phase{Name: FundedPhase, MaxLossPct: 8}),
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
	b.add("Finotive Funding",
		with(Preset{Program: "Challenge 1-Step", Source: finotive + "challenge-one-step", Phases: one(10, 0, 3), Rules: fin(4, 7.5)},
			fees, 2.5, 40, 5, 70, 10, 110, 25, 250, 50, 450, 100, 650, 200, 1160),
		with(Preset{Program: "Challenge 2-Step", Source: finotive + "challenge-two-step", Phases: steps(7.5, 5, 0, 2), Rules: fin(4.5, 9)},
			fees, 2.5, 30, 5, 55, 10, 100, 25, 225, 50, 440, 100, 595, 200, 995),
		with(Preset{Program: "Pro 1-Step", Source: finotive + "pro-one-step", Phases: one(10, 0, 3), Rules: fin(4, 8)},
			fees, 50, 514, 100, 914, 200, 1799),
		with(Preset{Program: "Pro 2-Step", Source: finotive + "pro-two-step", Phases: steps(7.5, 5, 0, 2), Rules: fin(5, 10)},
			fees, 50, 469, 100, 744, 200, 1484),
		with(Preset{Program: "Instant Standard", Source: finotive + "instant-standard", Phases: []Phase{{Name: FundedPhase}}, Rules: fin(3.5, 7)},
			fees, 2.5, 150, 5, 275, 10, 500, 25, 1100, 50, 1900, 100, 3275),
		with(Preset{Program: "Instant Lite", Source: finotive + "instant-lite", Phases: []Phase{{Name: FundedPhase}}, Rules: fin(3, 6)},
			fees, 2.5, 75, 5, 139, 10, 250, 25, 550, 50, 950, 100, 1639),
	)
}
