package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"trader/internal/xlsx"
)

// TestBookExportRoundTrip: the workbook written out holds the trades and the
// settings as the trader's own Trade_Journal lays them out, and read back in
// it brings nothing new and nothing it cannot read.
func TestBookExportRoundTrip(t *testing.T) {
	h := newServer(t)
	for _, body := range []string{
		// 2026-10-14 15:05 Türkiye: target hit, K/Z and risk given.
		`{"symbol":"XAUUSD","side":"short","entryTime":"2026-10-14T12:05:00Z","entryPrice":3718.5,"stopPrice":3723.5,"targetPrice":3708.5,
		  "exitPrice":3708.5,"exitTime":"2026-10-14T12:05:00Z","outcome":"target","lots":0.02,"riskUsd":10,"pnl":19.4,"account":"Funded",
		  "sessionTag":"NY AM KZ","setup":"Sweep + CHoCH + FVG","bias":"Bearish","rulesOk":"Evet","emotion":"Sakin","lesson":"Plana sadık kaldım","note":"iyi"}`,
		// Still open.
		`{"symbol":"EURUSD","side":"long","entryTime":"2026-10-15T06:30:00Z","entryPrice":1.085,"stopPrice":1.083}`,
		// Backtest, priceless.
		`{"book":"backtest","symbol":"EURUSD","side":"short","entryTime":"2026-09-16T09:00:00Z","manualR":-1,"mfeR":0.3,"ruleVersion":"v2","sample":"Kör test"}`,
	} {
		w, _ := do(t, h, "POST", "/api/journal", body)
		wantStatus(t, w, http.StatusOK)
	}
	w, _ := do(t, h, "POST", "/api/book/settings", `{"startBalance":25000,"riskTarget":0.005,"dailyLimit":0.04,"maxDrawdown":0.08,"profitTarget":0.1,"breakevenR":0.2,"pricelessCostR":0.07,
		"lists":{"symbol":["XAUUSD","EURUSD"],"session":["Asya","NY AM KZ"],"version":["v1","v2"]},"costs":{"XAUUSD":0.35,"EURUSD":0.00012}}`)
	wantStatus(t, w, http.StatusOK)

	r := httptest.NewRequest("GET", "/api/book/export", nil)
	r.Host = "127.0.0.1:8711"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	wantStatus(t, rec, http.StatusOK)
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, `attachment; filename="Trade_Journal_`) || !strings.HasSuffix(cd, `.xlsx"`) {
		t.Errorf("dosya adı: %q", cd)
	}
	file := rec.Body.Bytes()

	book, err := xlsx.Read(file)
	if err != nil {
		t.Fatal(err)
	}
	j := book.Sheet("Journal")
	if j == nil || j.Rows() != 3 {
		t.Fatalf("Journal sayfası: %v satır", j)
	}
	col := map[string]int{}
	for c := 1; c <= 30; c++ {
		col[j.Cell(1, c).Text] = c
	}
	x := func(head string) xlsx.Cell { return j.Cell(2, col[head]) }
	if x("Üst zaman yönü").Text != "Düşüş" {
		t.Errorf("yön: %q", x("Üst zaman yönü").Text)
	}
	// 46309 is 2026-10-14; 15:05 is 0.62847 of a day.
	if x("Tarih").Num != 46309 || x("Giriş saati (TR)").Num < 0.6284 || x("Giriş saati (TR)").Num > 0.6285 {
		t.Errorf("tarih/saat: %v %v", x("Tarih").Num, x("Giriş saati (TR)").Num)
	}
	if x("Parite").Text != "XAUUSD" || x("Yön").Text != "Short" || x("K/Z ($)").Num != 19.4 || x("Sonuç R").Num != 1.94 || x("Sonuç").Text != "Win" ||
		x("Plan R:R").Num != 2 || x("Hesap").Text != "Funded" || x("Hata / Ders").Text != "Plana sadık kaldım" {
		t.Errorf("Journal satırı: %+v %+v %+v %+v", x("Parite"), x("K/Z ($)"), x("Sonuç R"), x("Sonuç"))
	}
	if j.Cell(3, col["Çıkış"]).IsNum || j.Cell(3, col["Sonuç"]).Text != "" {
		t.Errorf("açık işlemin çıkışı ya da sonucu yazılmış")
	}
	if bt := book.Sheet("Backtest"); bt == nil || bt.Rows() != 2 {
		t.Fatalf("Backtest sayfası")
	}

	// Read back in: everything is already there, nothing fails, the settings
	// come back as they were.
	w, _ = do(t, h, "POST", "/api/book/import", importBody(file, false, false))
	wantStatus(t, w, http.StatusOK)
	rep := decodeReport(t, w)
	for _, sh := range rep.Sheets {
		if sh.New != 0 || sh.Failed != 0 {
			t.Errorf("%s geri okununca: %+v", sh.Name, sh)
		}
	}
	if rep.Sheets[0].Dup != 2 || rep.Sheets[1].Dup != 1 {
		t.Errorf("mükerrer sayısı: %d %d", rep.Sheets[0].Dup, rep.Sheets[1].Dup)
	}
	s := rep.Settings
	if s == nil || s.StartBalance != 25000 || s.BreakevenR != 0.2 || s.PricelessCostR != 0.07 || s.Costs["EURUSD"] != 0.00012 ||
		strings.Join(s.Lists["version"], ",") != "v1,v2" || strings.Join(s.Lists["session"], ",") != "Asya,NY AM KZ" {
		t.Errorf("ayarlar geri okunamadı: %+v (%s)", s, rep.SettingsError)
	}
}
