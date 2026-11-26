package server

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"trader/internal/xlsx"
)

// sheetXML writes cells given as "B5": value. A float64 is a number, a string
// starting with "=" a formula without a cached value, as the template's
// library writes them; any other string inline text.
func sheetXML(cells map[string]any) string {
	rows := map[int][]string{}
	for ref, v := range cells {
		i := strings.IndexAny(ref, "0123456789")
		var r int
		fmt.Sscanf(ref[i:], "%d", &r)
		var c string
		switch v := v.(type) {
		case float64:
			c = fmt.Sprintf(`<c r="%s"><v>%v</v></c>`, ref, v)
		case string:
			if strings.HasPrefix(v, "=") {
				c = fmt.Sprintf(`<c r="%s"><f>%s</f></c>`, ref, xmlEscape(v[1:]))
			} else {
				c = fmt.Sprintf(`<c r="%s" t="inlineStr"><is><t>%s</t></is></c>`, ref, xmlEscape(v))
			}
		}
		rows[r] = append(rows[r], c)
	}
	var keys []int
	for r := range rows {
		keys = append(keys, r)
	}
	sort.Ints(keys)
	var b strings.Builder
	for _, r := range keys {
		cs := rows[r]
		sort.Slice(cs, func(i, j int) bool { return cellCol(cs[i]) < cellCol(cs[j]) })
		fmt.Fprintf(&b, `<row r="%d">%s</row>`, r, strings.Join(cs, ""))
	}
	return b.String()
}

func cellCol(c string) int {
	ref := c[strings.Index(c, `r="`)+3:]
	i := strings.IndexAny(ref, "0123456789")
	return xlsx.ColIndex(ref[:i])
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

func workbookFile(t *testing.T, sheets map[string]map[string]any) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	put := func(name, body string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	const ns = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	var wb, rels strings.Builder
	wb.WriteString(`<workbook ` + ns + `><sheets>`)
	rels.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	names := make([]string, 0, len(sheets))
	for n := range sheets {
		names = append(names, n)
	}
	sort.Strings(names)
	for i, n := range names {
		fmt.Fprintf(&wb, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, n, i+1, i+1)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Target="worksheets/sheet%d.xml"/>`, i+1, i+1)
		put(fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), `<worksheet `+ns+`><sheetData>`+sheetXML(sheets[n])+`</sheetData></worksheet>`)
	}
	wb.WriteString(`</sheets></workbook>`)
	rels.WriteString(`</Relationships>`)
	put("xl/workbook.xml", wb.String())
	put("xl/_rels/workbook.xml.rels", rels.String())
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// template is the trader's workbook as Trade_Journal_v2.xlsx lays it out,
// headings on row 4 and the example row on 5, with rows typed in below.
func template(t *testing.T) []byte {
	journalHead := []string{"No", "Tarih", "Gün", "Giriş saati (TR)", "Hesap", "Parite", "Seans / KZ", "Yön", "Setup", "HTF Bias",
		"Lot", "Risk ($)", "Giriş", "Stop", "TP", "Çıkış", "Gece taşındı?", "K/Z ($)\nkomisyon dahil", "Plan R:R", "Sonuç R", "Sonuç",
		"Risk %", "Bakiye", "Günlük K/Z", "Zirveden DD %", "Kurallara uydum?", "Duygu", "Hata / Ders", "Ekran görüntüsü (link)", "Not"}
	j := map[string]any{"A1": "Trade Journal", "A2": "Demo, challenge ve funded hesaptaki gerçek işlemler.", "A3": "Mavi başlık = sen doldur"}
	cols := "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	col := func(i int) string {
		if i < 26 {
			return cols[i : i+1]
		}
		return "A" + cols[i-26:i-25]
	}
	for i, h := range journalHead {
		j[col(i)+"4"] = h
	}
	row := func(m map[string]any, r int, vals map[string]any) {
		m[fmt.Sprintf("A%d", r)] = fmt.Sprintf(`=IF(B%d="","",ROW()-4)`, r)
		m[fmt.Sprintf("T%d", r)] = fmt.Sprintf(`=IF(AND(ISNUMBER(L%d),ISNUMBER(R%d)),R%d/L%d,"")`, r, r, r, r)
		for k, v := range vals {
			m[fmt.Sprintf("%s%d", k, r)] = v
		}
	}
	// The template's example row.
	row(j, 5, map[string]any{"B": 46308.0, "D": 0.6284722222222222, "E": "Challenge Faz 1", "F": "XAUUSD", "H": "Short", "M": 3718.5, "N": 3723.5, "AD": "ÖRNEK SATIR — silebilirsin"})
	// Closed at the target, prices typed as Turkish text.
	row(j, 6, map[string]any{"B": 46310.0, "D": 0.6284722222222222, "E": "Funded", "F": "xauusd", "G": "NY AM KZ", "H": "Short", "I": "Sweep + CHoCH + FVG",
		"J": "Bearish", "K": 0.02, "L": 10.0, "M": "3718,5", "N": 3723.5, "O": 3708.5, "P": 3708.5, "Q": "Hayır", "R": 19.4, "Z": "Evet", "AA": "Sakin",
		"AB": "Plana sadık kaldım", "AC": "https://www.tradingview.com/x/abc/", "AD": "iyi işlem"})
	// Still open; the date typed as text, the screenshot a file name.
	row(j, 7, map[string]any{"B": "14.10.2026", "D": "09:30", "F": "EURUSD", "H": "Long", "M": 1.0850, "N": 1.0830, "AC": "ekran.png"})
	// Formulas only: an empty row.
	row(j, 8, nil)
	// A stop on the wrong side.
	row(j, 9, map[string]any{"B": 46311.0, "F": "GBPUSD", "H": "Long", "M": 1.30, "N": 1.31})
	// A side that is neither.
	row(j, 10, map[string]any{"B": 46311.0, "F": "GBPUSD", "H": "Yukarı", "M": 1.30})

	btHead := []string{"No", "Tarih", "Gün", "Saat (TR)", "Parite", "Seans / KZ", "Yön", "Setup", "HTF Bias", "Giriş TF", "Kural sürümü", "Örneklem",
		"Giriş", "Stop", "TP", "Çıkış", "Manuel R (fiyatsız)", "MFE (R)", "Plan R:R", "Brüt R", "Maliyet (R)", "Net R", "Sonuç",
		"Kümülatif net R", "Drawdown (R)", "Tüm kurallar sağlandı?", "Ekran görüntüsü (link)", "Not"}
	bt := map[string]any{"A1": "Backtest"}
	for i, h := range btHead {
		bt[col(i)+"4"] = h
	}
	row(bt, 5, map[string]any{"B": 46280.0, "E": "XAUUSD", "G": "Long", "M": 3712.4, "N": 3706.9, "AB": "ÖRNEK SATIR — silebilirsin"})
	row(bt, 6, map[string]any{"B": 46280.0, "D": 0.6319444444444444, "E": "XAUUSD", "F": "NY AM KZ", "G": "Long", "H": "Sweep + CHoCH + FVG", "I": "Bullish",
		"J": "5m", "K": "v1", "L": "Geliştirme", "M": 3712.4, "N": 3706.9, "O": 3723.4, "P": 3706.9, "R": 0.4, "Z": "Evet"})
	row(bt, 7, map[string]any{"B": 46281.0, "E": "EURUSD", "G": "Short", "K": "v2", "L": "Kör test", "Q": -1.0, "R": 0.3})
	row(bt, 8, map[string]any{"B": 46282.0, "E": "EURUSD", "G": "Short", "K": "v2"})

	ay := map[string]any{
		"A1": "Ayarlar", "A3": "Hesap ayarları",
		"A4": "Başlangıç bakiyesi ($)", "B4": 25000.0, "A5": "İşlem başı risk hedefi", "B5": 0.005,
		"A6": "Günlük maks. kayıp limiti", "B6": 0.04, "A7": "Maks. toplam drawdown limiti", "B7": 0.08,
		"A8": "Kâr hedefi", "B8": 0.1, "A9": "Breakeven eşiği (R)", "B9": 0.2, "A10": "Fiyatsız işlem maliyeti (R)", "B10": 0.07,
		"A12": "Parite", "B12": "Seans", "C12": "Setup", "D12": "Hesap", "E12": "Yön", "G12": "Duygu", "K12": "Giriş TF", "L12": "Kural sürümü",
		"A13": "XAUUSD", "A14": "EURUSD", "A15": "DOGEUSD", "B13": "Asya", "D13": "Funded", "E13": "Long", "E14": "Short", "L13": "v1", "L14": "v2",
		"A29": "Yön, HTF Bias, Evet/Hayır, Gün ve Örneklem listeleri formüllerde kullanıldığı için değiştirme.",
		"A31": "Parite maliyetleri (Backtest net R için)", "A32": "Parite", "B32": "Spread + komisyon",
		"A33": `=IF(A13="","",A13)`, "B33": 0.35, "A34": `=IF(A14="","",A14)`, "B34": 0.00012, "A35": `=IF(A15="","",A15)`, "B35": 0.0004,
		"A36": `=IF(A16="","",A16)`,
	}
	return workbookFile(t, map[string]map[string]any{"Başla": {"A1": "Başla"}, "Journal": j, "Backtest": bt, "Ayarlar": ay})
}

func importBody(file []byte, commit, settings bool) string {
	b, _ := json.Marshal(importRequest{File: base64.StdEncoding.EncodeToString(file), Commit: commit, Settings: settings})
	return string(b)
}

func decodeReport(t *testing.T, w *httptest.ResponseRecorder) importReport {
	t.Helper()
	var rep importReport
	if err := json.Unmarshal(w.Body.Bytes(), &rep); err != nil {
		t.Fatalf("yanıt: %v: %s", err, w.Body.String())
	}
	return rep
}

func TestBookImport(t *testing.T) {
	h := newServer(t)
	file := template(t)

	// A dry run says what the file holds and records nothing.
	w, _ := do(t, h, "POST", "/api/book/import", importBody(file, false, false))
	wantStatus(t, w, http.StatusOK)
	rep := decodeReport(t, w)
	jr, bt := rep.Sheets[0], rep.Sheets[1]
	if !jr.Found || jr.New != 2 || jr.Sample != 1 || jr.Failed != 2 || jr.Dup != 0 {
		t.Fatalf("Journal raporu: %+v", jr)
	}
	if jr.Errors[0].Row != 9 || !strings.Contains(jr.Errors[0].Msg, "stop") || jr.Errors[1].Row != 10 || !strings.Contains(jr.Errors[1].Msg, "Long ya da Short") {
		t.Errorf("Journal hataları: %+v", jr.Errors)
	}
	if len(jr.Warnings) != 1 || jr.Warnings[0].Row != 7 {
		t.Errorf("Journal uyarıları: %+v", jr.Warnings)
	}
	if bt.New != 2 || bt.Failed != 1 || bt.Errors[0].Row != 8 {
		t.Errorf("Backtest raporu: %+v", bt)
	}
	if rep.Committed || rep.Settings == nil {
		t.Fatalf("kuru koşu: %+v", rep)
	}
	s := rep.Settings
	if s.StartBalance != 25000 || s.RiskTarget != 0.005 || s.ProfitTarget != 0.1 || s.PricelessCostR != 0.07 {
		t.Errorf("ayar değerleri: %+v", s)
	}
	if got := strings.Join(s.Lists["symbol"], ","); got != "XAUUSD,EURUSD,DOGEUSD" {
		t.Errorf("parite listesi (not satırı karışmamalı): %s", got)
	}
	if got := strings.Join(s.Lists["version"], ","); got != "v1,v2" {
		t.Errorf("sürüm listesi: %s", got)
	}
	if len(s.Costs) != 3 || s.Costs["DOGEUSD"] != 0.0004 || s.Costs["XAUUSD"] != 0.35 {
		t.Errorf("maliyetler formülden okunmadı: %v", s.Costs)
	}
	if w, list := doList(t, h, "GET", "/api/journal"); w.Code != 200 || len(list) != 0 {
		t.Fatalf("kuru koşu kaydetti: %d", len(list))
	}

	// Recorded.
	w, _ = do(t, h, "POST", "/api/book/import", importBody(file, true, false))
	wantStatus(t, w, http.StatusOK)
	if rep := decodeReport(t, w); !rep.Committed || rep.Imported != 4 || rep.SettingsSaved {
		t.Fatalf("kayıt: %+v", rep)
	}
	_, list := doList(t, h, "GET", "/api/journal")
	by := map[string]map[string]any{}
	for _, tr := range list {
		by[tr["symbol"].(string)+"/"+tr["book"].(string)] = tr
	}
	x := by["XAUUSD/"]
	if x == nil || x["entryTime"] != "2026-10-15T12:05:00Z" || x["entryPrice"] != 3718.5 || x["outcome"] != "target" ||
		x["exitTime"] != x["entryTime"] || x["r"] != 2.0 || x["account"] != "Funded" || x["pnl"] != 19.4 || x["riskUsd"] != 10.0 ||
		x["sessionTag"] != "NY AM KZ" || x["bias"] != "Bearish" || x["lots"] != 0.02 || x["shot"] != "https://www.tradingview.com/x/abc/" || x["lesson"] != "Plana sadık kaldım" {
		t.Errorf("Journal işlemi: %v", x)
	}
	if e := by["EURUSD/"]; e == nil || e["entryTime"] != "2026-10-14T06:30:00Z" || e["outcome"] != "open" || e["shot"] != "" {
		t.Errorf("açık işlem: %v", e)
	}
	if b := by["XAUUSD/backtest"]; b == nil || b["outcome"] != "stop" || b["interval"] != "5m" || b["ruleVersion"] != "v1" || b["sample"] != "Geliştirme" || b["mfeR"] != 0.4 || b["entryTime"] != "2026-09-15T12:10:00Z" {
		t.Errorf("backtest işlemi: %v", b)
	}
	if b := by["EURUSD/backtest"]; b == nil || b["manualR"] != -1.0 || b["entryPrice"] != 0.0 || b["sample"] != "Kör test" || b["account"] != "" {
		t.Errorf("fiyatsız backtest: %v", b)
	}

	// The same file again brings nothing new.
	w, _ = do(t, h, "POST", "/api/book/import", importBody(file, false, false))
	rep = decodeReport(t, w)
	if rep.Sheets[0].New != 0 || rep.Sheets[0].Dup != 2 || rep.Sheets[1].Dup != 2 {
		t.Errorf("ikinci aktarım: %+v %+v", rep.Sheets[0], rep.Sheets[1])
	}
	w, _ = do(t, h, "POST", "/api/book/import", importBody(file, true, false))
	wantStatus(t, w, http.StatusBadRequest)

	// The settings only when asked.
	w, _ = do(t, h, "POST", "/api/book/import", importBody(file, true, true))
	wantStatus(t, w, http.StatusOK)
	if rep := decodeReport(t, w); rep.Imported != 0 || !rep.SettingsSaved {
		t.Fatalf("ayarlar: %+v", rep)
	}
	_, got := do(t, h, "GET", "/api/book/settings", "")
	if got["startBalance"] != 25000.0 || got["breakevenR"] != 0.2 {
		t.Errorf("ayarlar kaydedilmedi: %v", got)
	}
	if _, list := doList(t, h, "GET", "/api/journal"); len(list) != 4 {
		t.Errorf("ayar aktarımı işlem ekledi: %d", len(list))
	}
}

func TestBookImportRejects(t *testing.T) {
	h := newServer(t)
	w, _ := do(t, h, "POST", "/api/book/import", importBody([]byte("PK not really"), false, false))
	wantStatus(t, w, http.StatusBadRequest)
	other := workbookFile(t, map[string]map[string]any{"Sayfa1": {"A1": "x"}})
	w, _ = do(t, h, "POST", "/api/book/import", importBody(other, false, false))
	wantStatus(t, w, http.StatusBadRequest)
	w, _ = do(t, h, "POST", "/api/book/import", `{"file":"%%%"}`)
	wantStatus(t, w, http.StatusBadRequest)

	// A form post from another page cannot carry the JSON content type.
	r := httptest.NewRequest("POST", "/api/book/import", strings.NewReader(importBody(template(t), true, true)))
	r.Header.Set("Content-Type", "text/plain")
	r.Host = "127.0.0.1:8711"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	wantStatus(t, rec, http.StatusBadRequest)

	// Settings asked for from a file without them.
	noAy := workbookFile(t, map[string]map[string]any{"Journal": {"B4": "Tarih", "F4": "Parite", "H4": "Yön", "B5": 46310.0, "F5": "BTCUSD", "H5": "Long", "M4": "Giriş", "M5": 90000.0}})
	w, _ = do(t, h, "POST", "/api/book/import", importBody(noAy, true, true))
	wantStatus(t, w, http.StatusBadRequest)
	if _, list := doList(t, h, "GET", "/api/journal"); len(list) != 0 {
		t.Errorf("reddedilen istek işlem kaydetti: %d", len(list))
	}
}

func TestImportNumbersAndDates(t *testing.T) {
	book := &xlsx.Book{}
	for in, want := range map[string]float64{"3718,5": 3718.5, "1.234,5": 1234.5, "1,234.5": 1234.5, " 10 $": 10, "-1": -1, "0,00012": 0.00012} {
		sheet := sheetOf(t, map[string]any{"A1": in})
		got, err := importRow{book: book, sheet: sheet, r: 1, cols: map[string]int{"entry": 1}}.number("entry")
		if err != nil || got == nil || *got != want {
			t.Errorf("%q = %v %v, istenen %v", in, got, err, want)
		}
	}
	for in, want := range map[string]string{"2026-10-14": "2026-10-14T06:30:00Z", "14.10.2026": "2026-10-14T06:30:00Z", "4/1/2026": "2026-01-04T06:30:00Z"} {
		sheet := sheetOf(t, map[string]any{"A1": in, "B1": "09:30"})
		got, err := importRow{book: book, sheet: sheet, r: 1, cols: map[string]int{"date": 1, "time": 2}}.entry()
		if err != nil || got.Format("2006-01-02T15:04:05Z") != want {
			t.Errorf("%q = %v %v", in, got, err)
		}
	}
	for _, in := range []string{"31.02.2026", "yarın", "2026-13-01"} {
		sheet := sheetOf(t, map[string]any{"A1": in})
		if _, err := (importRow{book: book, sheet: sheet, r: 1, cols: map[string]int{"date": 1}}).entry(); err == nil {
			t.Errorf("%q kabul edildi", in)
		}
	}
}

func sheetOf(t *testing.T, cells map[string]any) *xlsx.Sheet {
	t.Helper()
	b, err := xlsx.Read(workbookFile(t, map[string]map[string]any{"S": cells}))
	if err != nil {
		t.Fatal(err)
	}
	return b.Sheet("S")
}
