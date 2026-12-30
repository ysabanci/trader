package server

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"trader/internal/journal"
	"trader/internal/lang"
	"trader/internal/store"
	"trader/internal/xlsx"
)

// Importing the trader's workbook (Trade_Journal_v2.xlsx): its Journal and
// Backtest sheets become trades, its Ayarlar sheet the Journal page's
// settings. The page first asks what the file holds — new rows, rows already
// in the journal, rows that cannot be read and why — and then sends it again
// to record it.

const (
	maxImportFile = 10 << 20
	maxImportRows = 5000
	maxRowErrors  = 50
)

// trOffset is Türkiye's clock: the workbook's dates and times are typed in
// it, as the page's are (bookmath.js fromTR).
const trOffset = 3 * time.Hour

type importRequest struct {
	File     string `json:"file"`     // the workbook, base64
	Commit   bool   `json:"commit"`   // false: only say what would happen
	Settings bool   `json:"settings"` // also replace the settings with Ayarlar
}

type rowIssue struct {
	Row int    `json:"row"`
	Msg string `json:"msg"`
}

type sheetReport struct {
	Name     string     `json:"name"`
	Found    bool       `json:"found"`
	New      int        `json:"new"`
	Dup      int        `json:"dup"`
	Sample   int        `json:"sample"` // the template's example rows, skipped
	Errors   []rowIssue `json:"errors"`
	Warnings []rowIssue `json:"warnings"`
	Failed   int        `json:"failed"` // rows not imported, all of them; Errors stops at maxRowErrors
	trades   []journal.Trade
}

type importReport struct {
	Sheets        []*sheetReport `json:"sheets"`
	Settings      *BookSettings  `json:"settings"`
	SettingsError string         `json:"settingsError,omitempty"`
	Committed     bool           `json:"committed"`
	Imported      int            `json:"imported"`
	SettingsSaved bool           `json:"settingsSaved"`
}

func (s *Server) bookImport(w http.ResponseWriter, r *http.Request) {
	var req importRequest
	// base64 is four bytes for every three.
	if err := decode(w, r, &req, maxImportFile/3*4+4096); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	data, err := base64.StdEncoding.DecodeString(req.File)
	if err != nil || len(data) == 0 {
		writeErr(w, http.StatusBadRequest, errors.New("dosya okunamadı"))
		return
	}
	if len(data) > maxImportFile {
		writeErr(w, http.StatusBadRequest, errors.New("dosya en fazla 10 MB olabilir"))
		return
	}
	book, err := xlsx.Read(data)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	existing, err := s.store.JournalTrades(owner(r), store.JournalQuery{})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	rep, err := readWorkbook(book, existing)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if !req.Commit {
		writeJSON(w, http.StatusOK, rep)
		return
	}

	var all []journal.Trade
	for _, sh := range rep.Sheets {
		all = append(all, sh.trades...)
	}
	if req.Settings && rep.Settings == nil {
		writeErr(w, http.StatusBadRequest, errors.New("dosyada okunabilir bir Ayarlar sayfası yok"))
		return
	}
	if len(all) == 0 && !req.Settings {
		writeErr(w, http.StatusBadRequest, errors.New("aktarılacak yeni işlem yok"))
		return
	}
	if err := s.store.ImportJournalTrades(owner(r), all); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	rep.Committed, rep.Imported = true, len(all)
	if req.Settings {
		if err := s.store.SetPref(owner(r), bookSettingsKey, *rep.Settings, time.Now()); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		rep.SettingsSaved = true
	}
	if len(all) > 0 {
		s.journalChanged(owner(r))
	}
	writeJSON(w, http.StatusOK, rep)
}

// readWorkbook reads the Journal and Backtest sheets into trades not already
// among existing, and Ayarlar into settings.
func readWorkbook(book *xlsx.Book, existing []journal.Trade) (*importReport, error) {
	seen := map[string]bool{}
	for _, t := range existing {
		seen[tradeKey(t)] = true
	}
	rep := &importReport{}
	total := 0
	for _, spec := range []struct{ name, book string }{{"Journal", ""}, {"Backtest", journal.BookBacktest}} {
		sh := &sheetReport{Name: spec.name, Errors: []rowIssue{}, Warnings: []rowIssue{}}
		rep.Sheets = append(rep.Sheets, sh)
		sheet := book.Sheet(spec.name)
		if sheet == nil {
			continue
		}
		sh.Found = true
		if err := readTrades(book, sheet, spec.book, sh, seen); err != nil {
			return nil, err
		}
		total += len(sh.trades)
	}
	if total > maxImportRows {
		return nil, fmt.Errorf("bir seferde en fazla %d işlem aktarılır", maxImportRows)
	}
	settings := book.Sheet("Ayarlar")
	if settings == nil {
		settings = book.Sheet(lang.Load(lang.English).Say("Ayarlar"))
	}
	if !rep.Sheets[0].Found && !rep.Sheets[1].Found && settings == nil {
		return nil, errors.New("dosyada Journal, Backtest ya da Ayarlar sayfası yok: Trade_Journal şablonu mu?")
	}
	if settings != nil {
		b, err := readSettings(settings)
		if err != nil {
			rep.SettingsError = err.Error()
		} else {
			rep.Settings = &b
		}
	}
	return rep, nil
}

// tradeKey tells the same trade imported twice: the same book, symbol,
// direction, minute and prices.
func tradeKey(t journal.Trade) string {
	mr := "-"
	if t.ManualR != nil {
		mr = strconv.FormatFloat(*t.ManualR, 'g', -1, 64)
	}
	return strings.Join([]string{t.Book, strings.ToUpper(t.Symbol), t.Side,
		strconv.FormatInt(t.EntryTime.Truncate(time.Minute).UnixMilli(), 10),
		strconv.FormatFloat(t.EntryPrice, 'g', -1, 64), strconv.FormatFloat(t.StopPrice, 'g', -1, 64),
		strconv.FormatFloat(t.ExitPrice, 'g', -1, 64), mr}, "|")
}

// norm is how a heading or a label is compared: lower case the Turkish way,
// first line only, single spaces.
func norm(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return strings.Join(strings.Fields(strings.ToLowerSpecial(unicode.TurkishCase, s)), " ")
}

// bookHeads are the workbook's headings and labels as the Turkish file has them.
// A file exported in English has them in English (bookexport.go), and either is
// read whatever language its reader has now.
var bookHeads = []string{
	"Tarih", "Giriş saati (TR)", "Saat (TR)", "Saat", "Hesap", "Parite", "Seans / KZ", "Seans", "Yön", "Setup", "Üst zaman yönü", "HTF Bias", "Lot", "Risk ($)",
	"Giriş", "Stop", "TP", "Çıkış", "Gece taşındı?", "K/Z ($)", "Kurallara uydum?", "Tüm kurallar sağlandı?", "Duygu", "Hata / Ders",
	"Ekran görüntüsü (link)", "Not", "Giriş TF", "Kural sürümü", "Örneklem", "Manuel R (fiyatsız)", "MFE (R)",
	"Başlangıç bakiyesi ($)", "İşlem başı risk hedefi", "Günlük maks. kayıp limiti", "Maks. toplam drawdown limiti", "Kâr hedefi",
	"Breakeven eşiği (R)", "Fiyatsız işlem maliyeti (R)", "Parite maliyetleri (Backtest net R için)", "Spread + komisyon",
}

var turkishHead = sync.OnceValue(func() map[string]string {
	m, d := map[string]string{}, lang.Load(lang.English)
	for _, h := range bookHeads {
		m[norm(d.Say(h))] = norm(h)
	}
	return m
})

// heading is norm for a heading in either language, as the Turkish one.
func heading(s string) string {
	s = norm(s)
	if tr, ok := turkishHead()[s]; ok {
		return tr
	}
	return s
}

// The columns read, by heading. A heading may be written more than one way;
// the grey columns are computed again by the page and not read.
var importColumns = func() map[string]string {
	m := map[string]string{}
	for field, heads := range map[string][]string{
		"date":        {"Tarih"},
		"time":        {"Giriş saati (TR)", "Saat (TR)", "Saat", "Giriş saati"},
		"account":     {"Hesap"},
		"symbol":      {"Parite", "Sembol"},
		"session":     {"Seans / KZ", "Seans"},
		"side":        {"Yön"},
		"setup":       {"Setup"},
		"bias":        {"Üst zaman yönü", "HTF Bias"},
		"lots":        {"Lot"},
		"riskUsd":     {"Risk ($)"},
		"entry":       {"Giriş"},
		"stop":        {"Stop"},
		"target":      {"TP"},
		"exit":        {"Çıkış"},
		"overnight":   {"Gece taşındı?"},
		"pnl":         {"K/Z ($)"},
		"rulesOk":     {"Kurallara uydum?", "Tüm kurallar sağlandı?"},
		"emotion":     {"Duygu"},
		"lesson":      {"Hata / Ders"},
		"shot":        {"Ekran görüntüsü (link)", "Ekran görüntüsü"},
		"note":        {"Not"},
		"interval":    {"Giriş TF"},
		"ruleVersion": {"Kural sürümü"},
		"sample":      {"Örneklem"},
		"manualR":     {"Manuel R (fiyatsız)", "Manuel R"},
		"mfeR":        {"MFE (R)"},
	} {
		for _, h := range heads {
			m[norm(h)] = field
		}
	}
	return m
}()

func readTrades(book *xlsx.Book, sheet *xlsx.Sheet, bookName string, rep *sheetReport, seen map[string]bool) error {
	// The heading row is the first that names both the date and the symbol;
	// the template has a title and two lines of help above it.
	head, cols := 0, map[string]int{}
	for r := 1; r <= 20 && r <= sheet.Rows() && head == 0; r++ {
		found := map[string]int{}
		for c := 1; c <= xlsx.MaxCols; c++ {
			if f, ok := importColumns[heading(sheet.Cell(r, c).Text)]; ok {
				if _, dup := found[f]; !dup {
					found[f] = c
				}
			}
		}
		if found["date"] > 0 && found["symbol"] > 0 {
			head, cols = r, found
		}
	}
	if head == 0 {
		rep.Errors = append(rep.Errors, rowIssue{0, "başlık satırı bulunamadı (Tarih ve Parite sütunları gerekli)"})
		return nil
	}
	if cols["side"] == 0 {
		rep.Errors = append(rep.Errors, rowIssue{head, "Yön sütunu yok"})
		return nil
	}

	for r := head + 1; r <= sheet.Rows(); r++ {
		row := importRow{book: book, sheet: sheet, r: r, cols: cols}
		if row.blank() {
			continue
		}
		// The template comes with an example row on each sheet.
		if strings.HasPrefix(norm(row.text("note")), "örnek satır") {
			rep.Sample++
			continue
		}
		t, warn, err := row.trade(bookName)
		if err != nil {
			rep.Failed++
			if len(rep.Errors) < maxRowErrors {
				rep.Errors = append(rep.Errors, rowIssue{r, err.Error()})
			}
			continue
		}
		if warn != "" && len(rep.Warnings) < maxRowErrors {
			rep.Warnings = append(rep.Warnings, rowIssue{r, warn})
		}
		key := tradeKey(t)
		if seen[key] {
			rep.Dup++
			continue
		}
		seen[key] = true
		rep.New++
		rep.trades = append(rep.trades, t)
	}
	return nil
}

type importRow struct {
	book  *xlsx.Book
	sheet *xlsx.Sheet
	r     int
	cols  map[string]int
}

// word is a cell whose words are data, as they are kept.
func (x importRow) word(field string) string { return keptAs(field, x.text(field)) }

// biasNames is the higher timeframe's direction as the journal keeps it, by every
// name a file may have it under: today's, those before them, the English.
var biasNames = func() map[string]string {
	m := map[string]string{}
	for kept, names := range map[string][]string{
		"Bullish": {"Yükseliş", "Bullish"}, "Bearish": {"Düşüş", "Bearish"}, "Nötr": {"Yatay", "Nötr", "Sideways", "Neutral"},
	} {
		for _, n := range names {
			m[norm(n)] = kept
		}
	}
	return m
}()

func biasKept(s string) string {
	if kept, ok := biasNames[norm(s)]; ok {
		return kept
	}
	return s
}

func (x importRow) cell(field string) xlsx.Cell {
	if c := x.cols[field]; c > 0 {
		return x.sheet.Cell(x.r, c)
	}
	return xlsx.Cell{}
}

func (x importRow) text(field string) string { return strings.TrimSpace(x.cell(field).Text) }

// blank is a row with nothing typed into it: the template's rows carry their
// formulas all the way down, without values.
func (x importRow) blank() bool {
	for _, c := range x.cols {
		if !x.sheet.Cell(x.r, c).Empty() {
			return false
		}
	}
	return true
}

var headings = map[string]string{
	"lots": "Lot", "riskUsd": "Risk ($)", "entry": "Giriş", "stop": "Stop", "target": "TP", "exit": "Çıkış",
	"pnl": "K/Z ($)", "manualR": "Manuel R", "mfeR": "MFE (R)",
}

// number reads a figure typed as a number, or as text the Turkish way
// ("3718,5", "1.234,5") or the English one ("1,234.5"). Missing is nil.
func (x importRow) number(field string) (*float64, error) {
	c := x.cell(field)
	if c.IsNum {
		v := c.Num
		return &v, nil
	}
	s := strings.TrimSpace(c.Text)
	if s == "" {
		return nil, nil
	}
	s = strings.NewReplacer(" ", "", " ", "", "$", "", "%", "").Replace(s)
	if strings.Contains(s, ",") {
		if strings.LastIndex(s, ",") > strings.LastIndex(s, ".") {
			s = strings.ReplaceAll(strings.ReplaceAll(s, ".", ""), ",", ".")
		} else {
			s = strings.ReplaceAll(s, ",", "")
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, fmt.Errorf("%s sayı değil: %q", headings[field], c.Text)
	}
	return &v, nil
}

var (
	isoDate = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})`)
	trDate  = regexp.MustCompile(`^(\d{1,2})[./](\d{1,2})[./](\d{4})`)
	clock   = regexp.MustCompile(`^(\d{1,2})[:.](\d{2})`)
)

// entry reads the date and time columns, as typed in Türkiye, into an instant.
func (x importRow) entry() (time.Time, error) {
	dc := x.cell("date")
	var day time.Time
	var tod time.Duration
	switch s := strings.TrimSpace(dc.Text); {
	case dc.IsNum:
		wall := x.book.Clock(dc.Num)
		day = time.Date(wall.Year(), wall.Month(), wall.Day(), 0, 0, 0, 0, time.UTC)
		tod = wall.Sub(day) // a date typed with its time
	case isoDate.MatchString(s):
		m := isoDate.FindStringSubmatch(s)
		day = ymd(m[1], m[2], m[3])
	case trDate.MatchString(s):
		m := trDate.FindStringSubmatch(s)
		day = ymd(m[3], m[2], m[1])
	case s == "":
		return time.Time{}, errors.New("tarih yok")
	default:
		return time.Time{}, fmt.Errorf("tarih okunamadı: %q (gün.ay.yıl ya da yıl-ay-gün)", s)
	}
	if day.IsZero() || day.Year() < 1990 || day.Year() > 2100 {
		return time.Time{}, fmt.Errorf("tarih okunamadı: %q", dc.Text)
	}
	tc := x.cell("time")
	switch s := strings.TrimSpace(tc.Text); {
	case tc.IsNum:
		frac := tc.Num - math.Floor(tc.Num) // a full date and time in the time column
		tod = time.Duration(math.Round(frac*86400)) * time.Second
	case clock.MatchString(s):
		m := clock.FindStringSubmatch(s)
		h, _ := strconv.Atoi(m[1])
		mi, _ := strconv.Atoi(m[2])
		if h > 23 || mi > 59 {
			return time.Time{}, fmt.Errorf("saat okunamadı: %q", s)
		}
		tod = time.Duration(h)*time.Hour + time.Duration(mi)*time.Minute
	case s != "":
		return time.Time{}, fmt.Errorf("saat okunamadı: %q (ss:dd)", s)
	}
	return day.Add(tod).Truncate(time.Minute).Add(-trOffset), nil
}

func ymd(y, m, d string) time.Time {
	yi, _ := strconv.Atoi(y)
	mi, _ := strconv.Atoi(m)
	di, _ := strconv.Atoi(d)
	if mi < 1 || mi > 12 || di < 1 || di > 31 {
		return time.Time{}
	}
	t := time.Date(yi, time.Month(mi), di, 0, 0, 0, 0, time.UTC)
	if t.Day() != di {
		return time.Time{} // 31.02 rolled over
	}
	return t
}

// trade turns a row into a trade the way the page would record it, typed in
// cell by cell (book.js apply).
func (x importRow) trade(bookName string) (journal.Trade, string, error) {
	t := journal.Trade{Book: bookName}
	var err error
	if t.EntryTime, err = x.entry(); err != nil {
		return t, "", err
	}
	t.Symbol = strings.ToUpper(x.text("symbol"))
	if t.Symbol == "" {
		return t, "", errors.New("parite yok")
	}
	if len([]rune(t.Symbol)) > 40 {
		return t, "", errors.New("parite en fazla 40 karakter")
	}
	switch strings.ToLowerSpecial(unicode.TurkishCase, x.text("side")) {
	case "long", "buy", "al", "alış":
		t.Side = "long"
	case "short", "sell", "sat", "satış":
		t.Side = "short"
	case "":
		return t, "", errors.New("yön yok (Long ya da Short)")
	default:
		return t, "", fmt.Errorf("yön Long ya da Short olmalı: %q", x.text("side"))
	}

	nums := map[string]*float64{}
	for _, f := range []string{"lots", "riskUsd", "entry", "stop", "target", "exit", "pnl", "manualR", "mfeR"} {
		if nums[f], err = x.number(f); err != nil {
			return t, "", err
		}
	}
	val := func(f string) float64 {
		if nums[f] == nil {
			return 0
		}
		return *nums[f]
	}
	t.Lots, t.EntryPrice, t.StopPrice, t.TargetPrice, t.ExitPrice = val("lots"), val("entry"), val("stop"), val("target"), val("exit")
	if t.Lots < 0 || t.TargetPrice < 0 || t.ExitPrice < 0 {
		return t, "", errors.New("lot ve fiyatlar negatif olamaz")
	}
	t.PnL, t.RiskUSD = nums["pnl"], nums["riskUsd"]
	if bookName == journal.BookBacktest {
		t.ManualR, t.MFER = nums["manualR"], nums["mfeR"]
		t.Interval, t.RuleVersion, t.Sample = x.text("interval"), x.text("ruleVersion"), x.word("sample")
	}
	if t.ExitPrice > 0 {
		// How it ended, as the page names it; the workbook keeps no exit
		// time, so the exit is filed at the entry.
		switch t.ExitPrice {
		case t.TargetPrice:
			t.Outcome = journal.OutcomeTarget
		case t.StopPrice:
			t.Outcome = journal.OutcomeStop
		default:
			t.Outcome = journal.OutcomeManual
		}
		t.ExitTime = t.EntryTime
	}

	t.Account, t.SessionTag, t.Setup, t.Bias = x.word("account"), x.word("session"), x.word("setup"), biasKept(x.text("bias"))
	t.Overnight, t.RulesOK, t.Emotion = x.word("overnight"), x.word("rulesOk"), x.word("emotion")
	t.Lesson, t.Note = x.text("lesson"), x.text("note")
	if bookName == journal.BookBacktest {
		t.Account = ""
	}
	warn := ""
	if shot := x.text("shot"); shot != "" {
		low := strings.ToLower(shot)
		if strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "http://") {
			t.Shot = shot
		} else {
			warn = "ekran görüntüsü bir web bağlantısı değil, alınmadı"
		}
	}
	if err := t.Validate(); err != nil {
		return t, "", err
	}
	return t, warn, nil
}

/* ── Ayarlar ────────────────────────────────────────────────────────── */

var settingLabels = []struct {
	prefix string
	set    func(*BookSettings, float64)
}{
	{"başlangıç bakiyesi", func(b *BookSettings, v float64) { b.StartBalance = v }},
	{"işlem başı risk", func(b *BookSettings, v float64) { b.RiskTarget = v }},
	{"günlük maks", func(b *BookSettings, v float64) { b.DailyLimit = v }},
	{"maks. toplam drawdown", func(b *BookSettings, v float64) { b.MaxDrawdown = v }},
	{"kâr hedefi", func(b *BookSettings, v float64) { b.ProfitTarget = v }},
	{"kar hedefi", func(b *BookSettings, v float64) { b.ProfitTarget = v }},
	{"breakeven eşiği", func(b *BookSettings, v float64) { b.BreakevenR = v }},
	{"fiyatsız işlem maliyeti", func(b *BookSettings, v float64) { b.PricelessCostR = v }},
}

// The drop-down lists the page keeps, by their heading on Ayarlar. Yön, HTF
// Bias, Evet/Hayır, Gün and Örneklem are fixed: the arithmetic reads them.
var settingLists = map[string]string{
	"parite": "symbol", "seans": "session", "setup": "setup", "hesap": "account",
	"duygu": "emotion", "giriş tf": "tf", "kural sürümü": "version",
}

// A cost row's symbol is a formula repeating the list's, which a file the
// template's library wrote has no value for: it is followed by hand.
var refFormula = regexp.MustCompile(`^(?:IF\(\$?([A-Z]+)\$?(\d+)="","",)?\$?([A-Z]+)\$?(\d+)\)?$`)

func cellValue(sheet *xlsx.Sheet, r, c int) xlsx.Cell {
	cell := sheet.Cell(r, c)
	if cell.Empty() && cell.Formula != "" {
		if m := refFormula.FindStringSubmatch(cell.Formula); m != nil {
			row, _ := strconv.Atoi(m[4])
			return sheet.Cell(row, xlsx.ColIndex(m[3]))
		}
	}
	return cell
}

func readSettings(sheet *xlsx.Sheet) (BookSettings, error) {
	b := defaultBookSettings()
	found := 0
	listHead, costHead, costTitle := 0, 0, 0
	for r := 1; r <= sheet.Rows(); r++ {
		label := heading(sheet.Cell(r, 1).Text)
		for _, l := range settingLabels {
			if strings.HasPrefix(label, l.prefix) {
				c := sheet.Cell(r, 2)
				if !c.IsNum {
					return b, fmt.Errorf("Ayarlar %d. satır: %s sayı değil", r, sheet.Cell(r, 1).Text)
				}
				l.set(&b, c.Num)
				found++
			}
		}
		second := heading(sheet.Cell(r, 2).Text)
		if label == "parite" && second == "seans" && listHead == 0 {
			listHead = r
		}
		if label == "parite" && strings.HasPrefix(second, "spread") && costHead == 0 {
			costHead = r
		}
		// The cost section's title, above its headings: where the lists end.
		if strings.HasPrefix(label, "parite maliyet") && costTitle == 0 {
			costTitle = r
		}
	}
	if found == 0 {
		return b, errors.New("Ayarlar sayfasında hesap ayarları bulunamadı")
	}

	if listHead > 0 {
		end := sheet.Rows()
		for _, r := range []int{costTitle, costHead} {
			if r > listHead && r-1 < end {
				end = r - 1
			}
		}
		for c := 1; c <= xlsx.MaxCols; c++ {
			name, ok := settingLists[heading(sheet.Cell(listHead, c).Text)]
			if !ok {
				continue
			}
			var vals []string
			for r := listHead + 1; r <= end; r++ {
				v := strings.TrimSpace(sheet.Cell(r, c).Text)
				// The sheet's notes sit in the same columns below the lists.
				if v == "" || len([]rune(v)) > 60 {
					continue
				}
				vals = append(vals, keptAs(name, v))
			}
			b.Lists[name] = vals
		}
	}
	if costHead > 0 {
		b.Costs = map[string]float64{}
		for r := costHead + 1; r <= sheet.Rows(); r++ {
			sym := strings.ToUpper(strings.TrimSpace(cellValue(sheet, r, 1).Text))
			cost := sheet.Cell(r, 2)
			if sym == "" || !cost.IsNum {
				continue
			}
			b.Costs[sym] = cost.Num
		}
	}
	if err := b.validate(); err != nil {
		return b, fmt.Errorf("Ayarlar: %w", err)
	}
	return b, nil
}
