package server

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"time"

	"trader/internal/journal"
	"trader/internal/lang"
	"trader/internal/store"
	"trader/internal/xlsx"
)

// The Journal page's workbook, written back out: the trader's Trade_Journal
// layout, the Journal and Backtest sheets with their headings and Ayarlar,
// so the file opens as their own workbook does and reads back in through the
// import (bookimport.go) without a row doubled.

func (s *Server) bookExport(w http.ResponseWriter, r *http.Request) {
	trades, err := s.store.JournalTrades(owner(r), store.JournalQuery{})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	b := defaultBookSettings()
	if err := s.store.Pref(owner(r), bookSettingsKey, &b); err != nil && !errors.Is(err, store.ErrNoPref) {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	var buf bytes.Buffer
	if err := xlsx.Write(&buf, workbookSheets(trades, b, lang.Load(s.langOf(r)))); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	name := fmt.Sprintf("Trade_Journal_%s.xlsx", time.Now().Add(trOffset).Format("2006-01-02"))
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	w.Header().Set("Cache-Control", "no-store")
	w.Write(buf.Bytes())
}

// journalR is the Journal sheet's Sonuç R (bookmath.js resultR): K/Z over
// Risk ($) when both are known, the price move over the stop otherwise.
func journalR(t journal.Trade) (float64, bool) {
	if t.PnL != nil && t.RiskUSD != nil {
		if *t.RiskUSD == 0 {
			return 0, false
		}
		return *t.PnL / *t.RiskUSD, true
	}
	if t.Scored && t.Closed() {
		return t.R, true
	}
	return 0, false
}

func resultWord(r, be float64) string {
	switch {
	case r > be:
		return "Win"
	case r < -be:
		return "Loss"
	default:
		return "BE"
	}
}

// biasShown is the higher timeframe's direction as it is read; the journal keeps
// the words it had first (journal.Trade.Bias).
func biasShown(kept string) string {
	switch kept {
	case "Bullish":
		return "Yükseliş"
	case "Bearish":
		return "Düşüş"
	case "Nötr":
		return "Yatay"
	}
	return kept
}

func workbookSheets(trades []journal.Trade, b BookSettings, d *lang.Dict) []xlsx.WSheet {
	sort.SliceStable(trades, func(i, j int) bool {
		if !trades[i].EntryTime.Equal(trades[j].EntryTime) {
			return trades[i].EntryTime.Before(trades[j].EntryTime)
		}
		return trades[i].ID < trades[j].ID
	})
	price := func(v float64) xlsx.WCell {
		if v == 0 {
			return xlsx.WCell{}
		}
		return xlsx.Num(v)
	}
	opt := func(v *float64) xlsx.WCell {
		if v == nil {
			return xlsx.WCell{}
		}
		return xlsx.Num(*v)
	}
	round := func(v float64) float64 { return math.Round(v*10000) / 10000 }
	side := func(s string) string {
		if s == "short" {
			return "Short"
		}
		return "Long"
	}
	when := func(t journal.Trade) (xlsx.WCell, xlsx.WCell) {
		tr := t.EntryTime.Add(trOffset)
		day := time.Date(tr.Year(), tr.Month(), tr.Day(), 0, 0, 0, 0, time.UTC)
		// The time is written whole: rounded to a few places, 09:30 came back
		// as 09:29:57 and the trade no longer matched itself on import.
		minutes := tr.Truncate(time.Minute).Sub(day).Minutes()
		return xlsx.Styled(xlsx.Num(xlsx.Serial(day)), xlsx.StyleDate),
			xlsx.Styled(xlsx.Num(minutes/1440), xlsx.StyleTime)
	}
	heads := func(names ...string) []xlsx.WCell {
		out := make([]xlsx.WCell, len(names))
		for i, n := range names {
			out[i] = xlsx.Head(d.Say(n))
		}
		return out
	}

	jr := [][]xlsx.WCell{heads("No", "Tarih", "Giriş saati (TR)", "Hesap", "Parite", "Seans / KZ", "Yön", "Setup", "Üst zaman yönü",
		"Lot", "Risk ($)", "Giriş", "Stop", "TP", "Çıkış", "Gece taşındı?", "K/Z ($)", "Plan R:R", "Sonuç R", "Sonuç",
		"Kurallara uydum?", "Duygu", "Hata / Ders", "Ekran görüntüsü (link)", "Not")}
	bt := [][]xlsx.WCell{heads("No", "Tarih", "Saat (TR)", "Parite", "Seans / KZ", "Yön", "Setup", "Üst zaman yönü", "Giriş TF",
		"Kural sürümü", "Örneklem", "Giriş", "Stop", "TP", "Çıkış", "Manuel R (fiyatsız)", "MFE (R)",
		"Tüm kurallar sağlandı?", "Ekran görüntüsü (link)", "Not")}
	for _, t := range trades {
		date, clock := when(t)
		session := t.SessionTag
		if session == "" {
			session = t.Session
		}
		exit := 0.0
		if t.Closed() {
			exit = t.ExitPrice
		}
		if t.Book == journal.BookBacktest {
			bt = append(bt, []xlsx.WCell{xlsx.Num(float64(len(bt))), date, clock, xlsx.Str(t.Symbol), xlsx.Str(d.Word(session)), xlsx.Str(side(t.Side)),
				xlsx.Str(d.Word(t.Setup)), xlsx.Str(d.Say(biasShown(t.Bias))), xlsx.Str(t.Interval), xlsx.Str(t.RuleVersion), xlsx.Str(d.Word(t.Sample)),
				price(t.EntryPrice), price(t.StopPrice), price(t.TargetPrice), price(exit), opt(t.ManualR), opt(t.MFER),
				xlsx.Str(d.Word(t.RulesOK)), xlsx.Str(t.Shot), xlsx.Str(t.Note)})
			continue
		}
		planRR, res, rCell := xlsx.WCell{}, xlsx.WCell{}, xlsx.WCell{}
		if t.PlannedR != 0 {
			planRR = xlsx.Num(round(math.Abs(t.PlannedR)))
		}
		if r, ok := journalR(t); ok {
			rCell, res = xlsx.Num(round(r)), xlsx.Str(resultWord(r, b.BreakevenR))
		}
		jr = append(jr, []xlsx.WCell{xlsx.Num(float64(len(jr))), date, clock, xlsx.Str(d.Word(t.Account)), xlsx.Str(t.Symbol), xlsx.Str(d.Word(session)),
			xlsx.Str(side(t.Side)), xlsx.Str(d.Word(t.Setup)), xlsx.Str(d.Say(biasShown(t.Bias))), price(t.Lots), opt(t.RiskUSD),
			price(t.EntryPrice), price(t.StopPrice), price(t.TargetPrice), price(exit), xlsx.Str(d.Word(t.Overnight)), opt(t.PnL),
			planRR, rCell, res, xlsx.Str(d.Word(t.RulesOK)), xlsx.Str(d.Word(t.Emotion)), xlsx.Str(t.Lesson), xlsx.Str(t.Shot), xlsx.Str(t.Note)})
	}

	// Ayarlar, as the import reads it: labels in A, figures in B; the lists
	// under their headings, Parite and Seans first; the costs under their
	// section's title.
	ay := [][]xlsx.WCell{
		{xlsx.Head(d.Say("Ayarlar"))}, {},
		{xlsx.Head(d.Say("Hesap ayarları"))},
		{xlsx.Str(d.Say("Başlangıç bakiyesi ($)")), xlsx.Num(b.StartBalance)},
		{xlsx.Str(d.Say("İşlem başı risk hedefi")), xlsx.Num(b.RiskTarget)},
		{xlsx.Str(d.Say("Günlük maks. kayıp limiti")), xlsx.Num(b.DailyLimit)},
		{xlsx.Str(d.Say("Maks. toplam drawdown limiti")), xlsx.Num(b.MaxDrawdown)},
		{xlsx.Str(d.Say("Kâr hedefi")), xlsx.Num(b.ProfitTarget)},
		{xlsx.Str(d.Say("Breakeven eşiği (R)")), xlsx.Num(b.BreakevenR)},
		{xlsx.Str(d.Say("Fiyatsız işlem maliyeti (R)")), xlsx.Num(b.PricelessCostR)},
		{},
		{xlsx.Head(d.Say("Açılır listeler"))},
	}
	listCols := []struct{ head, key string }{{"Parite", "symbol"}, {"Seans", "session"}, {"Setup", "setup"}, {"Hesap", "account"},
		{"Duygu", "emotion"}, {"Giriş TF", "tf"}, {"Kural sürümü", "version"}}
	head := make([]xlsx.WCell, len(listCols))
	longest := 0
	for i, c := range listCols {
		head[i] = xlsx.Head(d.Say(c.head))
		longest = max(longest, len(b.Lists[c.key]))
	}
	ay = append(ay, head)
	for i := 0; i < longest; i++ {
		row := make([]xlsx.WCell, len(listCols))
		for j, c := range listCols {
			if i < len(b.Lists[c.key]) {
				row[j] = xlsx.Str(d.Word(b.Lists[c.key][i]))
			}
		}
		ay = append(ay, row)
	}
	ay = append(ay, []xlsx.WCell{}, []xlsx.WCell{xlsx.Head(d.Say("Parite maliyetleri (Backtest net R için)"))},
		[]xlsx.WCell{xlsx.Head(d.Say("Parite")), xlsx.Head(d.Say("Spread + komisyon"))})
	syms := make([]string, 0, len(b.Costs))
	for k := range b.Costs {
		syms = append(syms, k)
	}
	sort.Strings(syms)
	for _, k := range syms {
		ay = append(ay, []xlsx.WCell{xlsx.Str(k), xlsx.Num(b.Costs[k])})
	}

	return []xlsx.WSheet{
		{Name: "Journal", Rows: jr, FreezeRows: 1, Widths: []float64{5, 11, 9, 15, 11, 13, 7, 20, 10, 7, 9, 11, 11, 11, 11, 9, 10, 8, 8, 7, 10, 11, 32, 22, 30}},
		{Name: "Backtest", Rows: bt, FreezeRows: 1, Widths: []float64{5, 11, 9, 11, 13, 7, 20, 10, 8, 9, 11, 11, 11, 11, 11, 10, 9, 10, 22, 30}},
		{Name: d.Say("Ayarlar"), Rows: ay, Widths: []float64{30, 16, 22, 16, 12, 9, 12}},
	}
}
