package prop

// cryptoFirms adds the firms whose accounts trade coins.
func cryptoFirms(b *book) {
	const breakout = "https://www.breakoutprop.com/program-rules/"
	crypto := func(name string, target, most float64, pairs ...float64) Preset {
		return with(Preset{
			Program: name, Source: breakout, Copied: true, Phases: one(target, 0, 0),
			Rules: reset(Profile{DailyLossPct: 3, DailyOfDayStart: true, MaxLossPct: most}, 0, 30, "UTC"),
		}, fees, pairs...)
	}
	b.add("Breakout",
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
	b.add("Crypto Fund Trader",
		cft("1 Phase Classic", one(10, 0, 0), 3, 6, 5, 59, 10, 109, 25, 269, 50, 495, 100, 949, 200, 1999),
		cft("1 Phase Pro", one(12, 0, 0), 3, 5, 5, 39, 10, 79, 25, 179, 50, 349, 100, 689, 200, 1299),
		cft("1 Phase Turbo", one(9, 0, 0), 3, 3, 5, 25, 10, 49, 25, 119, 50, 249, 100, 449, 200, 849),
		cft("2 Phases", steps(8, 5, 0, 0), 5, 10, 5, 58, 10, 110, 25, 240, 50, 389, 100, 660, 200, 1250),
	)

	const hyro = "https://www.hyrotrader.com/trading-rules/"
	b.add("HyroTrader",
		with(Preset{
			Program: "One-Step", Source: hyro, Phases: one(10, 3, 0),
			Rules: reset(Profile{DailyLossPct: 4, MaxLossPct: 8, Note: "Günlük limit gece yarısındaki net değerden ölçülür. Tek bir gün, kâr hedefinin en çok %40'ı kadar sayılır."}, 0, 0, "UTC"),
		}, unpriced, 100),
		with(Preset{
			Program: "Two-Step", Source: hyro, Phases: steps(10, 5, 4, 0),
			Rules: reset(Profile{DailyLossPct: 5, MaxLossPct: 10, Note: "Günlük limit gece yarısındaki net değerden ölçülür. Tek bir gün, kâr hedefinin en çok %40'ı kadar sayılır."}, 0, 0, "UTC"),
		}, unpriced, 100),
	)

	const mubite = "https://mubite.com/en/challenge-prices"
	equityDay := func(daily, most float64, note string) Profile {
		return reset(Profile{DailyLossPct: daily, DailyOfDayStart: true, MaxLossPct: most, Note: "Günlük limit gece yarısındaki net değerden ölçülür." + note}, 0, 0, "UTC")
	}
	b.add("Mubite",
		with(Preset{Program: "One-Step Pro", Source: mubite, Phases: one(10, 0, 0), Rules: equityDay(3, 6, "")},
			fees, 5, 89, 10, 129, 25, 289, 50, 519, 100, 819, 200, 1199),
		with(Preset{Program: "One-Step Lite", Source: mubite, Phases: one(8, 0, 0), Rules: equityDay(3, 4, "")},
			fees, 5, 49, 10, 79, 25, 159, 50, 289, 100, 459, 200, 669),
		with(Preset{Program: "Two-Step Pro", Source: mubite, Phases: steps(10, 5, 0, 0), Rules: equityDay(5, 8, " Toplam limiti %10'a çıkaran ek seçeneği aldıysan aşağıdan değiştir.")},
			fees, 5, 65, 10, 110, 25, 249, 50, 419, 100, 729, 200, 1099),
	)
}

// futuresFirms adds the firms whose accounts trade exchange contracts.
func futuresFirms(b *book) {
	// The futures firms state dollars, which are other shares at other sizes.
	future := func(size, fee, daily, most float64) Size {
		return Size{InitialBalance: size * 1000, Fee: fee, DailyLossPct: round(daily / size * 100 / 1000), MaxLossPct: round(most / size * 100 / 1000)}
	}
	b.add("Topstep", Preset{
		Program: "Trading Combine", Source: "https://help.topstep.com/en/articles/8284197-trading-combine-parameters", Monthly: true, Phases: one(6, 2, 0),
		Rules: reset(Profile{MaxLossPct: 3, MaxLossMode: TrailingEOD, TrailStopsAtInitial: true,
			Note: "Geçince $149 etkinleştirme ücreti var. En iyi gün kâr hedefinin %55'ini geçerse hedef büyür. Günlük limit isteğe bağlıdır ve yalnız o günü durdurur; aldıysan aşağıya ekle."}, 17, 0, "America/Chicago"),
		Sizes: []Size{future(50, 49, 0, 2000), future(100, 99, 0, 3000), future(150, 199, 0, 4500)},
	})
	const apex = "https://apextraderfunding.com/help-center/"
	b.add("Apex", Preset{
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
			Program: name, Source: mff + page, Phases: phases, Sizes: sizes,
			Rules: reset(Profile{MaxLossPct: 4, MaxLossMode: TrailingEOD, BestDaySharePct: share, Note: note}, 18, 0, "America/New_York"),
		}
	}
	// The floor these two hang from the day's close follows the open profit too, once funded.
	live := func(tests []Phase) []Phase {
		return Funded(tests, Phase{Name: FundedPhase, MaxLossMode: TrailingLive})
	}
	signature := mffu("Signature", "signature", one(10, 1, 0), 0, "Tek ücret.", future(5, 125, 0, 250), future(10, 233, 0, 500), future(20, 467, 0, 1000))
	signature.Rules.MaxLossMode = Static
	b.add("MyFundedFutures",
		mffu("Builder", "builder", one(6, 1, 0), 0, "Günlük limit (50K'da $1,000) hesabı kapatmaz, yalnız günü durdurur; istersen aşağıya ekle. 50K'da $1,500 düşüşlü seçenek de var.",
			future(25, 105, 0, 1000), future(50, 153, 0, 2000), future(100, 282, 0, 3000), future(150, 398, 0, 4500)),
		mffu("Rapid", "rapid", live(one(6, 2, 0)), 50, "Fonlanınca düşüş gün içi takibe döner.",
			future(25, 145, 0, 1000), future(50, 209, 0, 2000), future(100, 356, 0, 3000), future(150, 463, 0, 4500)),
		mffu("Rapid EOD", "rapid-eod", one(6, 4, 0), 30, "", future(25, 162, 0, 1000), future(50, 275, 0, 2000)),
		mffu("Pro", "pro", one(6, 2, 0), 50, "", future(50, 265, 0, 2000), future(100, 401, 0, 3000), future(150, 557, 0, 4500)),
		signature,
	)

	day := func(name string, mode DrawdownMode, sizes ...Size) Preset {
		return Preset{
			Program: name, Source: "https://www.tradeday.com/rules-and-fees", AssumedReset: true, Phases: live(one(6, 5, 0)), Sizes: sizes,
			Rules: server(Profile{MaxLossPct: 4, MaxLossMode: mode, TrailStopsAtInitial: true, BestDaySharePct: 30,
				Note: "Günlük limit yok. Daha pahalı Fast Pass'te 3 gün yeter ve en iyi gün payı %45'tir."}),
		}
	}
	b.add("TradeDay",
		day("Intraday", TrailingLive, future(25, 99, 0, 1000), future(50, 124, 0, 2000), future(100, 248, 0, 3000), future(150, 398, 0, 4500)),
		day("End of Day", TrailingEOD, future(25, 124, 0, 1000), future(50, 174, 0, 2000), future(100, 298, 0, 3000), future(150, 440, 0, 4500)),
	)
}
