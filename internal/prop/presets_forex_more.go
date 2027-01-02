package prop

// moreForexFirms adds the firms read for the traders of Turkey: the ones their
// own lists name that forexFirms does not hold.
func moreForexFirms(b *book) {
	utc := func(p Profile) Profile { return reset(p, 0, 0, "UTC") }

	const aqua = "https://www.aquafunded.com/cfds"
	aq := func(daily, most float64) Profile {
		return utc(Profile{DailyLossPct: daily, DailyOfDayStart: true, MaxLossPct: most, ProfitableDayPct: 0.5, Note: higher})
	}
	// The sales page does not say which floors trail; the help page of each programme does:
	// help.aquafunded.com/en/articles/15281183-1-step-standard and 15281229-2-step-pro.
	trails := func(p Profile) Profile { p.MaxLossMode = TrailingLive; return p }
	b.add("AquaFunded",
		with(Preset{Program: "One Step Standard", Source: aqua, Phases: one(9, 0, 3), Rules: trails(aq(3, 6))}, fees, 5, 57, 10, 96, 25, 194, 50, 281, 100, 453, 200, 875),
		with(Preset{Program: "One Step Flex", Source: aqua, Phases: one(10, 0, 0), Rules: aq(3, 12)}, fees, 5, 64, 10, 107, 25, 205, 50, 300, 100, 481),
		with(Preset{Program: "Two Step Standard", Source: aqua, Phases: steps(8, 5, 3, 0), Rules: aq(5, 8)}, fees, 5, 30, 10, 76, 25, 142, 50, 300, 100, 472, 200, 860),
		with(Preset{Program: "Two Step Elite", Source: aqua, Phases: steps(8, 5, 3, 0), Rules: aq(4, 12)}, fees, 5, 28, 10, 53, 25, 110, 50, 238, 100, 393),
		with(Preset{Program: "Two Step Pro", Source: aqua, Phases: steps(10, 5, 0, 0), Rules: trails(aq(5, 10))}, fees, 5, 23, 10, 39, 25, 71, 50, 143, 100, 279, 200, 559),
	)

	const atlas = "https://www.atlasfunded.com/forex"
	at := func(daily, most float64) Profile {
		return utc(Profile{DailyLossPct: daily, MaxLossPct: most, ProfitableDayPct: 0.5, Note: "Günlük limit gece yarısındaki net değerden ölçülür; gece açık kârla girdiysen gerçek taban daha yukarıdadır."})
	}
	b.add("Atlas Funded",
		with(Preset{Program: "1-Step", Source: atlas, Phases: one(10, 3, 0), Rules: at(4, 7)}, fees, 5, 61, 10, 97, 25, 186, 50, 284, 100, 478, 200, 867),
		with(Preset{Program: "1-Step Pro", Source: atlas, Phases: one(8, 0, 3), Rules: at(0, 6)}, fees, 5, 70, 10, 115, 25, 213, 50, 302, 100, 495, 200, 884),
		with(Preset{Program: "2-Step", Source: atlas, Phases: steps(8, 5, 3, 0), Rules: at(5, 10)}, fees, 5, 43, 10, 79, 25, 160, 50, 240, 100, 443, 200, 816),
		with(Preset{Program: "2-Step Pro", Source: atlas, Phases: steps(7, 4, 0, 2), Rules: at(0, 8)}, fees, 5, 52, 10, 88, 25, 177, 50, 257, 100, 460, 200, 833),
	)

	// The first phase of the Ability Challenge is let lose more than the rest.
	ability := funded(steps(10, 5, 4, 0))
	ability[0].DailyLossPct, ability[0].MaxLossPct = 7.5, 15
	b.add("Audacity Capital",
		with(Preset{Program: "Ability Challenge", Source: "https://audacity.capital/ability-challenge/", AssumedReset: true, Phases: ability,
			Rules: server(Profile{DailyLossPct: 5, MaxLossPct: 10})}, fees, 5, 49, 10, 79, 25, 195, 50, 329, 100, 549, 200, 1049),
		with(Preset{Program: "Ability One", Source: "https://audacity.capital/ability-one/", AssumedReset: true, Phases: funded(one(10, 0, 0)),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 6, Note: "Fonlanınca en iyi gün toplam kârın %50'sini geçemez."})}, fees, 5, 69, 10, 99, 25, 249, 50, 399, 100, 699),
	)

	const bem = "https://bemfunding.com/"
	ten := func(p Profile) Profile { return reset(p, 22, 0, "UTC") }
	b.add("BEM Funding",
		with(Preset{Program: "One", Source: bem, Phases: one(9, 0, 0),
			Rules: ten(Profile{DailyLossPct: 3, MaxLossPct: 6, MaxLossMode: TrailingBalance, TrailStopsAtInitial: true, Note: higher})},
			fees, 5, 47, 10, 89, 25, 194, 50, 285, 100, 520, 200, 790),
		with(Preset{Program: "Classic", Source: bem, Phases: steps(9, 4.5, 0, 3),
			Rules: ten(Profile{DailyLossPct: 4.5, MaxLossPct: 9, ProfitableDayPct: 0.5, Note: higher})},
			fees, 5, 39, 10, 99, 25, 211, 50, 321, 100, 519),
	)

	const guardian = "https://blueguardian.com/"
	b.add("Blue Guardian",
		with(Preset{Program: "1 Step Standard", Source: guardian, Phases: one(9, 3, 0),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 6, MaxLossMode: TrailingBalance, TrailStopsAtInitial: true, Note: higher})},
			fees, 5, 46.67, 10, 77, 25, 156.33, 50, 233.33, 100, 464.33, 200, 858.67),
		with(Preset{Program: "1 Step Nano", Source: guardian, Phases: one(10, 0, 0),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 6, MaxLossMode: TrailingBalance, TrailStopsAtInitial: true, BestDaySharePct: 50, Note: higher})},
			fees, 5, 31.1, 10, 45.1, 25, 91.77, 50, 186.67, 100, 373.33, 200, 682.5),
		with(Preset{Program: "2 Step Standard", Source: guardian, Phases: steps(8, 4, 0, 0),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 8, Note: higher})},
			fees, 5, 37.33, 10, 87.5, 25, 179.67, 50, 270.67, 100, 540.17, 200, 1085),
		with(Preset{Program: "2 Step Nano", Source: guardian, Phases: steps(8, 5, 0, 0),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 10, Note: higher})},
			fees, 25, 77.77, 50, 148.17, 100, 278.83, 200, 536.67),
	)

	const bright = "https://brightfunded.com/cfds/"
	rollover := func(p Profile) Profile { p.Note = higher; return reset(p, 23, 30, "Europe/Berlin") }
	b.add("BrightFunded",
		with(Preset{Program: "1-Step Daily", Source: bright + "1-step-daily", Phases: funded(one(10, 0, 0)),
			Rules: rollover(Profile{DailyLossPct: 3, MaxLossPct: 6, MaxLossMode: TrailingLive, TrailStopsAtInitial: true})},
			fees, 5, 53, 10, 104, 25, 211, 50, 319, 100, 533, 200, 1070),
		with(Preset{Program: "2-Step Bright", Source: bright + "2-step-bright", Phases: funded(steps(8, 5, 0, 3)),
			Rules: rollover(Profile{DailyLossPct: 4, MaxLossPct: 8, ProfitableDayPct: 0.5})},
			fees, 5, 50, 10, 93, 25, 201, 50, 297, 100, 512, 200, 1016),
	)

	fintokei := func(name, page string, phases []Phase, daily, most float64, note string, pairs ...float64) Preset {
		return with(Preset{Program: name, Source: "https://www.fintokei.com/" + page + "/", Phases: phases,
			Rules: utc(Profile{DailyLossPct: daily, DailyOfDayStart: true, MaxLossPct: most, Note: "Açık pozisyonların toplam riski %3'ü geçemez; bu profil onu izlemez." + note})}, fees, pairs...)
	}
	b.add("Fintokei",
		fintokei("ProTrader", "protrader", steps(8, 6, 3, 0), 5, 10, "", 5, 49, 10, 99, 20, 159, 50, 329, 100, 549, 200, 1249, 400, 2599),
		fintokei("SwiftTrader", "swifttrader", one(6, 3, 0), 2, 3, " Süre 60 gün.", 5, 44, 10, 89, 20, 144, 50, 299, 100, 499, 200, 1099),
	)

	const traders = "https://www.fortraders.com/challenges"
	b.add("For Traders",
		with(Preset{Program: "Fast (1-Step)", Source: traders, Phases: one(9, 0, 3),
			Rules: reset(Profile{DailyLossPct: 3, MaxLossPct: 6, MaxLossMode: TrailingBalance, TrailStopsAtInitial: true, ProfitableDayPct: 0.5, Note: higher}, 0, 0, "Europe/Berlin")},
			fees, 6, 49, 15, 99, 25, 179, 50, 249, 100, 469),
		with(Preset{Program: "Classic (2-Step)", Source: traders, Phases: steps(8, 5, 0, 3),
			Rules: reset(Profile{DailyLossPct: 4, MaxLossPct: 8, ProfitableDayPct: 0.5, Note: higher}, 0, 0, "Europe/Berlin")},
			fees, 6, 67, 15, 117, 25, 219, 50, 359, 100, 599),
	)

	const ftm = "https://fundedtradermarkets.com/"
	offer := "Sitesinde yıl boyu büyük indirim var; liste fiyatının dörtte birine kadar iniyor. "
	nitro := with(Preset{Program: "1-Step Nitro", Source: ftm, Phases: one(10, 0, 0),
		Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 6, MaxLossMode: TrailingBalance, TrailStopsAtInitial: true, BestDaySharePct: 50, Note: offer + higher})},
		fees, 5, 80, 10, 116, 25, 236, 50, 480, 100, 622, 200, 1096)
	nitro.Sizes = append(nitro.Sizes, Size{InitialBalance: 300000, Fee: 1622, DailyLossPct: 3, MaxLossPct: 6})
	instant := func(name string, most float64, locks bool, pairs ...float64) Preset {
		return with(Preset{Program: name, Source: ftm, Phases: []Phase{{Name: FundedPhase, MinTradingDays: 5}},
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: most, MaxLossMode: TrailingBalance, TrailStopsAtInitial: locks, BestDaySharePct: 15, Note: offer + higher})}, fees, pairs...)
	}
	b.add("Funded Trader Markets",
		nitro,
		with(Preset{Program: "2-Step Plus", Source: ftm, Phases: steps(8, 5, 3, 0),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 10, Note: offer + higher})},
			fees, 5, 100, 10, 152, 25, 392, 50, 784, 100, 997.5, 200, 1997.5),
		instant("Instant Standard", 5, false, 5, 52, 10, 70, 25, 176, 50, 360, 100, 723),
		instant("Instant Pro", 3, false, 5, 43, 10, 60, 25, 143, 50, 300, 100, 600),
		instant("Instant Plus", 6, true, 5, 62, 10, 98, 25, 228, 50, 456, 100, 884),
	)

	const pro = "https://funderpro.com/checkout/"
	b.add("FunderPro",
		with(Preset{Program: "Classic", Source: pro, Phases: funded(steps(10, 5, 4, 0)),
			Rules: server(Profile{DailyLossPct: 5, DailyOfDayStart: true, MaxLossPct: 10})}, fees, 1, 29, 5, 69, 10, 109, 25, 219, 50, 319, 100, 539, 150, 799, 200, 989),
		with(Preset{Program: "Pro", Source: pro, Phases: funded(steps(10, 8, 4, 0)),
			Rules: server(Profile{DailyLossPct: 5, DailyOfDayStart: true, MaxLossPct: 10})}, fees, 5, 75, 10, 129, 25, 239, 50, 419, 100, 659, 150, 979, 200, 1319),
		with(Preset{Program: "One Phase", Source: pro, Phases: funded(one(10, 0, 0)),
			Rules: server(Profile{DailyLossPct: 3, DailyOfDayStart: true, MaxLossPct: 6, BestDaySharePct: 40})}, fees, 5, 69, 10, 109, 25, 219, 50, 319, 100, 539, 150, 799, 200, 989),
	)

	const traderFund = "https://fundingtraders.com/"
	twoStep := func(name string, days int, pairs ...float64) Preset {
		return with(Preset{Program: name, Source: traderFund, AssumedReset: true, Phases: funded(steps(10, 5, days, 0)),
			Rules: server(Profile{DailyLossPct: 5, MaxLossPct: 10, Note: "Fonlanınca tek işlemde en çok %2 risk alınabilir; bu profil onu izlemez."})}, fees, pairs...)
	}
	b.add("Funding Traders",
		twoStep("2-Step Pro10", 4, 5, 90, 10, 150, 25, 290, 50, 430, 100, 750, 200, 1250),
		twoStep("2-Step Day", 0, 5, 79, 10, 129, 25, 259, 50, 379, 100, 669, 200, 1099, 500, 3297),
		twoStep("2-Step Swing", 4, 5, 108, 10, 180, 25, 348, 50, 516, 100, 900, 200, 1500, 500, 4497),
		with(Preset{Program: "1-Step", Source: traderFund, AssumedReset: true, Phases: funded(one(10, 4, 0)),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 10, MaxLossMode: TrailingBalance, BestDaySharePct: 50,
				Note: "Günlük limit gün başındaki net değerden ölçülür. Tek işlemde en çok %2 risk alınabilir; bu profil onu izlemez."})},
			fees, 5, 59, 10, 109, 25, 229, 50, 329, 100, 589, 200, 999, 500, 2997),
	)

	b.add("IC Funded",
		with(Preset{Program: "2 Steps", Source: "https://icfunded.com/", Phases: steps(10, 5, 3, 0),
			Rules: server(Profile{DailyLossPct: 5, DailyOfDayStart: true, MaxLossPct: 10, Note: "Günlük limit gün sonu net değerinden ölçülür."})},
			fees, 5, 74, 10, 125, 25, 249, 50, 449, 100, 689, 200, 1275),
		with(Preset{Program: "Instant Funding", Source: "https://icfunded.com/", Phases: []Phase{{Name: FundedPhase}},
			Rules: server(Profile{DailyLossPct: 3, DailyOfDayStart: true, MaxLossPct: 5, MaxLossMode: TrailingEOD, Note: "Günlük limit gün sonu net değerinden ölçülür."})},
			fees, 5, 109, 10, 164, 25, 339, 50, 519, 100, 879),
	)

	const phase = "https://instantfunding.com/one-phase-challenge/"
	b.add("Instant Funding",
		with(Preset{Program: "Two-Phase", Source: "https://instantfunding.com/", AssumedReset: true, Phases: steps(8, 5, 0, 0),
			Rules: server(Profile{DailyLossPct: 5, MaxLossPct: 10})}, fees, 5, 48, 10, 89, 25, 163, 50, 296, 100, 539, 200, 1078),
		with(Preset{Program: "One-Phase Pro", Source: phase, AssumedReset: true, Phases: one(10, 0, 0),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 8})}, fees, 5, 44, 10, 159, 25, 256, 50, 530, 100, 933, 200, 1379),
		with(Preset{Program: "One-Phase Lite", Source: phase, AssumedReset: true, Phases: one(9, 0, 0),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 6, MaxLossMode: TrailingBalance, TrailStopsAtInitial: true, Note: "Açık zarar %2'yi geçemez; bu profil onu izlemez."})},
			fees, 5, 57, 10, 100, 25, 185, 50, 284, 100, 500),
	)

	const lark = "https://larkfunding.com/"
	b.add("Lark Funding",
		with(Preset{Program: "1-Step", Source: lark, AssumedReset: true, Phases: one(10, 0, 0),
			Rules: server(Profile{DailyLossPct: 5, MaxLossPct: 7})}, fees, 10, 200, 25, 300, 50, 500, 100, 800),
		with(Preset{Program: "1-Step Max", Source: lark, AssumedReset: true, Phases: one(12, 0, 0),
			Rules: server(Profile{DailyLossPct: 5, MaxLossPct: 12, Note: "Tek sembolde açık zarar %1'i geçemez; bu profil onu izlemez."})}, fees, 10, 99, 25, 249, 50, 389, 100, 599),
		with(Preset{Program: "3-Step", Source: lark, AssumedReset: true, Phases: three(5, 4, 3, 0),
			Rules: server(Profile{MaxLossPct: 5, Note: "Günlük limit yok."})}, fees, 10, 105, 25, 175, 50, 280, 100, 370),
	)

	const lev = "https://getleveraged.com/"
	eleven := func(p Profile) Profile { p.Note = higher; return reset(p, 23, 0, "Europe/Istanbul") }
	b.add("Leveraged",
		with(Preset{Program: "Leveraged ONE", Source: lev, Phases: one(6, 0, 0),
			Rules: eleven(Profile{DailyLossPct: 3, MaxLossPct: 6, MaxLossMode: TrailingBalance})}, fees, 10, 29, 25, 49, 50, 99, 100, 188, 150, 299, 200, 399),
		with(Preset{Program: "Turbo", Source: lev, Phases: one(6, 0, 0),
			Rules: eleven(Profile{DailyLossPct: 3, MaxLossPct: 6, MaxLossMode: TrailingBalance})}, fees, 10, 85, 25, 189, 50, 349, 100, 549, 150, 825, 200, 1098),
		with(Preset{Program: "Sprint", Source: lev, Phases: one(2, 0, 0),
			Rules: eleven(Profile{DailyLossPct: 1, MaxLossPct: 1})}, fees, 10, 49, 25, 119, 50, 239, 100, 439),
		with(Preset{Program: "Executive", Source: lev, Phases: three(6, 8, 10, 0),
			Rules: eleven(Profile{DailyLossPct: 3, MaxLossPct: 6})}, fees, 250, 749, 500, 1499, 1000, 2999),
	)

	b.add("Ment Funding", with(Preset{Program: "One Step", Source: "https://mentfunding.com/", Phases: funded(one(10, 0, 0)),
		Rules: server(Profile{DailyLossPct: 5, DailyOfDayStart: true, MaxLossPct: 6, Note: "İlk ödemeden sonra taban başlangıç bakiyesine çıkar."})},
		fees, 25, 250, 50, 450, 100, 750, 200, 1500, 400, 3000))

	const nordic = "https://www.nordicfunder.com/programs/fx-cfd/"
	b.add("Nordic Funder",
		with(Preset{Program: "One-Step", Source: nordic, AssumedReset: true, Phases: one(10, 0, 0),
			Rules: server(Profile{DailyLossPct: 5, MaxLossPct: 6, MaxLossMode: TrailingLive, Note: higher})}, fees, 5, 42.5, 10, 85, 25, 212.5, 50, 425, 100, 850, 200, 1700),
		with(Preset{Program: "Two-Step", Source: nordic, AssumedReset: true, Phases: steps(10, 5, 0, 0),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 8, Note: higher})}, fees, 5, 60, 10, 110, 25, 250, 50, 345, 100, 525, 200, 1000),
		with(Preset{Program: "Three-Step", Source: nordic, AssumedReset: true, Phases: three(5, 5, 5, 0),
			Rules: server(Profile{MaxLossPct: 5, Note: "Günlük limit yok."})}, fees, 5, 42, 10, 77, 25, 175, 50, 241.5, 100, 367.5, 200, 700),
	)

	const onef = "https://onefunded.com/"
	b.add("OneFunded",
		with(Preset{Program: "Flash (1-step)", Source: onef, Phases: one(10, 1, 0),
			Rules: utc(Profile{DailyLossPct: 4, MaxLossPct: 8, BestDaySharePct: 50, Note: higher})}, fees, 5, 56, 10, 98, 25, 159, 50, 279, 100, 499),
		with(Preset{Program: "Core (2-step)", Source: onef, Phases: steps(8, 5, 3, 0),
			Rules: utc(Profile{DailyLossPct: 5, MaxLossPct: 10, Note: higher})}, fees, 5, 35, 10, 65, 25, 139, 50, 259, 100, 469),
		with(Preset{Program: "Value (2-step)", Source: onef, Phases: steps(8, 6, 4, 0),
			Rules: utc(Profile{DailyLossPct: 4, MaxLossPct: 8, Note: higher})}, fees, 5, 29, 10, 59, 25, 99, 50, 199, 100, 349),
	)

	const qt = "https://qtfunded.quanttekel.com/"
	b.add("QT Funded",
		with(Preset{Program: "QT One", Source: qt + "qt-one.html", AssumedReset: true, Phases: one(6, 0, 0),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 6, MaxLossMode: TrailingLive, Note: higher})}, fees, 5, 140, 10, 225, 25, 400, 50, 750, 100, 1200),
		with(Preset{Program: "QT Two", Source: qt + "qt-two.html", AssumedReset: true, Phases: steps(8, 5, 0, 0),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 8, Note: higher})}, fees, 5, 65, 10, 85, 25, 170, 50, 325, 100, 675, 200, 1200),
		with(Preset{Program: "QT Power", Source: qt + "qt-power.html", AssumedReset: true, Phases: steps(6, 6, 0, 0),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 8, Note: higher})}, fees, 5, 42, 10, 80, 25, 150, 50, 280, 100, 550),
	)

	const sfx = "https://sfxfunded.com/"
	b.add("SFX Funded",
		with(Preset{Program: "1-Step Pro", Source: sfx + "one-step-pro", AssumedReset: true, Phases: one(9, 0, 0),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 12})}, fees, 10, 79, 25, 179, 50, 299, 100, 539),
		with(Preset{Program: "1-Step Flex", Source: sfx + "one-step-pro", AssumedReset: true, Phases: one(9, 0, 0),
			Rules: server(Profile{MaxLossPct: 5, BestDaySharePct: 50, Note: "Günlük limit yok."})}, fees, 10, 99, 25, 169, 50, 279, 100, 499),
		with(Preset{Program: "2-Step Pro", Source: sfx + "2-step-challenge", AssumedReset: true, Phases: steps(7, 5, 0, 0),
			Rules: server(Profile{DailyLossPct: 3, MaxLossPct: 12})}, fees, 5, 29, 10, 69, 25, 139, 50, 259, 100, 439),
		with(Preset{Program: "2-Step Flex", Source: sfx + "2-step-challenge", AssumedReset: true, Phases: steps(8, 6, 0, 0),
			Rules: server(Profile{MaxLossPct: 5, BestDaySharePct: 50, Note: "Günlük limit yok."})}, fees, 10, 45, 25, 139, 50, 239, 100, 359),
	)

	// The Trading Pit's one phase widens its floor from 100K up, and hangs it
	// from the day's close.
	const pit = "https://www.thetradingpit.com/cfds-prop-trading"
	pitDay := func(p Profile) Profile { p.ProfitableDayPct = 0.5; return server(p) }
	b.add("The Trading Pit",
		with(Preset{Program: "Prime 1-Phase", Source: pit, AssumedReset: true, Phases: one(10, 0, 3),
			Rules: pitDay(Profile{DailyLossPct: 3, MaxLossPct: 6})}, fees, 5, 32, 10, 75, 25, 189, 50, 303),
		with(Preset{Program: "Prime 1-Phase 100K+", Source: pit, AssumedReset: true, Phases: one(10, 0, 3),
			Rules: pitDay(Profile{DailyLossPct: 3, MaxLossPct: 10, MaxLossMode: TrailingEOD, BestDaySharePct: 50})}, fees, 100, 474, 200, 949),
		with(Preset{Program: "Prime 2-Phase", Source: pit, AssumedReset: true, Phases: steps(10, 5, 0, 3),
			Rules: pitDay(Profile{DailyLossPct: 5, MaxLossPct: 10})}, fees, 5, 36, 10, 85, 25, 238, 50, 328, 100, 513),
	)

	const top = "https://www.toponetrader.com/"
	b.add("Top One Trader",
		with(Preset{Program: "One-Step", Source: top, AssumedReset: true, Phases: one(10, 0, 3),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 7, MaxLossMode: TrailingBalance, TrailStopsAtInitial: true, ProfitableDayPct: 0.5})},
			fees, 5, 64, 10, 107, 25, 215, 50, 286, 100, 575, 200, 1079),
		with(Preset{Program: "Two-Step", Source: top, AssumedReset: true, Phases: steps(8, 5, 0, 0),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 9})}, fees, 5, 69, 10, 162, 25, 209, 50, 435, 100, 541),
	)

	const wsf = "https://wsfunded.com/en"
	b.add("WSFunded",
		with(Preset{Program: "1 Step Rapid", Source: wsf, AssumedReset: true, Phases: one(10, 4, 0),
			Rules: server(Profile{DailyLossPct: 4, MaxLossPct: 6})}, fees, 2.5, 25, 5, 57, 10, 95, 25, 199, 50, 299, 100, 529),
		with(Preset{Program: "2 Step Classic", Source: wsf, AssumedReset: true, Phases: steps(8, 5, 4, 0),
			Rules: server(Profile{DailyLossPct: 5, MaxLossPct: 8})}, fees, 2.5, 27, 5, 55, 10, 87, 25, 193, 50, 319, 100, 563),
		with(Preset{Program: "2 Step Ultra", Source: wsf, AssumedReset: true, Phases: steps(10, 5, 4, 0),
			Rules: server(Profile{DailyLossPct: 5, MaxLossPct: 10})}, fees, 2.5, 23, 5, 49, 10, 79, 25, 189, 50, 299, 100, 529),
	)
}
